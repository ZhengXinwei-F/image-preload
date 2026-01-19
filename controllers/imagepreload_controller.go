package controllers

import (
	"context"
	"crypto/md5"
	"fmt"
	"strings"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"

	imagepreloadv1alpha1 "github.com/devcontainers/demo/image-preload/api/v1alpha1"
)

const (
	finalizerName       = "imagepreload.devcontainers.io/finalizer"
	daemonSetNamePrefix = "image-preload-"
	daemonSetNamespace  = "image-preload-system"
)

// ImagePreloadReconciler reconciles a ImagePreload object
type ImagePreloadReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

//+kubebuilder:rbac:groups=imagepreload.devcontainers.io,resources=imagepreloads,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups=imagepreload.devcontainers.io,resources=imagepreloads/status,verbs=get;update;patch
//+kubebuilder:rbac:groups=imagepreload.devcontainers.io,resources=imagepreloads/finalizers,verbs=update
//+kubebuilder:rbac:groups=apps,resources=daemonsets,verbs=get;list;watch;create;update;patch;delete
//+kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch
//+kubebuilder:rbac:groups="",resources=nodes,verbs=get;list;watch
//+kubebuilder:rbac:groups="",resources=events,verbs=get;list;watch;create;patch

// Reconcile is part of the main kubernetes reconciliation loop
func (r *ImagePreloadReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	// Fetch the ImagePreload instance
	imagePreload := &imagepreloadv1alpha1.ImagePreload{}
	if err := r.Get(ctx, req.NamespacedName, imagePreload); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		logger.Error(err, "unable to fetch ImagePreload")
		return ctrl.Result{}, err
	}

	// Add finalizer if it doesn't exist
	if !controllerutil.ContainsFinalizer(imagePreload, finalizerName) {
		controllerutil.AddFinalizer(imagePreload, finalizerName)
		if err := r.Update(ctx, imagePreload); err != nil {
			return ctrl.Result{}, err
		}
	}

	// Handle deletion
	if !imagePreload.DeletionTimestamp.IsZero() {
		return r.handleDeletion(ctx, imagePreload)
	}

	// Initialize status if needed
	if imagePreload.Status.StartTime == nil {
		// Get latest version to avoid conflicts
		latest := &imagepreloadv1alpha1.ImagePreload{}
		if err := r.Get(ctx, types.NamespacedName{Name: imagePreload.Name}, latest); err != nil {
			return ctrl.Result{}, err
		}

		// Check again in case another reconcile already initialized it
		if latest.Status.StartTime == nil {
			now := metav1.Now()
			latest.Status.StartTime = &now
			latest.Status.Phase = imagepreloadv1alpha1.PreloadPhasePreloading
			if err := r.Status().Update(ctx, latest); err != nil {
				if apierrors.IsConflict(err) {
					return ctrl.Result{Requeue: true}, nil
				}
				return ctrl.Result{}, err
			}
		}
		// Re-fetch for next operations
		if err := r.Get(ctx, types.NamespacedName{Name: imagePreload.Name}, imagePreload); err != nil {
			return ctrl.Result{}, err
		}
	}

	// Skip DaemonSet creation if already completed
	if imagePreload.Status.Phase == imagepreloadv1alpha1.PreloadPhaseCompleted {
		logger.Info("ImagePreload already completed, skipping reconciliation")
		return ctrl.Result{}, nil
	}

	// Create or update DaemonSet
	daemonSet, err := r.reconcileDaemonSet(ctx, imagePreload)
	if err != nil {
		logger.Error(err, "failed to reconcile DaemonSet")
		return ctrl.Result{}, err
	}
	imagePreload.Status.Phase = imagepreloadv1alpha1.PreloadPhasePreloading

	// Update status based on DaemonSet and Pod status
	if err := r.updateStatus(ctx, imagePreload, daemonSet); err != nil {
		// Ignore conflict errors, controller will retry
		if apierrors.IsConflict(err) {
			return ctrl.Result{Requeue: true}, nil
		}
		logger.Error(err, "failed to update status")
		return ctrl.Result{}, err
	}

	// Check if preloading is complete
	isComplete, isFailed := r.isPreloadComplete(imagePreload)
	if isComplete {
		targetPhase := imagepreloadv1alpha1.PreloadPhaseCompleted
		if isFailed {
			targetPhase = imagepreloadv1alpha1.PreloadPhaseFailed
		}

		if imagePreload.Status.Phase != targetPhase {
			// Get latest version to avoid conflicts
			latest := &imagepreloadv1alpha1.ImagePreload{}
			if err := r.Get(ctx, types.NamespacedName{Name: imagePreload.Name}, latest); err != nil {
				return ctrl.Result{}, err
			}

			now := metav1.Now()
			latest.Status.CompletionTime = &now
			latest.Status.Phase = targetPhase
			if err := r.Status().Update(ctx, latest); err != nil {
				if apierrors.IsConflict(err) {
					return ctrl.Result{Requeue: true}, nil
				}
				return ctrl.Result{}, err
			}
		}

		// Delete the DaemonSet after completion
		if err := r.deleteDaemonSet(ctx, imagePreload); err != nil {
			logger.Error(err, "failed to delete DaemonSet")
			return ctrl.Result{}, err
		}

		return ctrl.Result{}, nil
	}

	// Requeue to check status again
	return ctrl.Result{RequeueAfter: 10 * time.Second}, nil
}

func (r *ImagePreloadReconciler) reconcileDaemonSet(ctx context.Context, imagePreload *imagepreloadv1alpha1.ImagePreload) (*appsv1.DaemonSet, error) {
	if imagePreload.Status.Phase != imagepreloadv1alpha1.PreloadPhasePreloading {
		return nil, nil
	}
	daemonSetName := r.getDaemonSetName(imagePreload)
	namespace := daemonSetNamespace // DaemonSet runs in the same namespace as controller

	daemonSet := &appsv1.DaemonSet{}
	err := r.Get(ctx, types.NamespacedName{Name: daemonSetName, Namespace: namespace}, daemonSet)

	if apierrors.IsNotFound(err) {
		// Create new DaemonSet
		daemonSet = r.buildDaemonSet(imagePreload, daemonSetName, namespace)
		if err := controllerutil.SetControllerReference(imagePreload, daemonSet, r.Scheme); err != nil {
			return nil, err
		}
		if err := r.Create(ctx, daemonSet); err != nil {
			return nil, err
		}
		imagePreload.Status.DaemonSetName = daemonSetName
		return daemonSet, nil
	} else if err != nil {
		return nil, err
	}

	return daemonSet, nil
}

func (r *ImagePreloadReconciler) buildDaemonSet(imagePreload *imagepreloadv1alpha1.ImagePreload, name, namespace string) *appsv1.DaemonSet {
	labels := map[string]string{
		"app":                           "image-preload",
		"imagepreload.devcontainers.io": imagePreload.Name,
	}

	var imagePullSecrets []corev1.LocalObjectReference
	if len(imagePreload.Spec.ImagePullSecrets) > 0 {
		imagePullSecrets = imagePreload.Spec.ImagePullSecrets
	}

	ds := &appsv1.DaemonSet{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			Labels:    labels,
		},
		Spec: appsv1.DaemonSetSpec{
			Selector: &metav1.LabelSelector{
				MatchLabels: labels,
			},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: labels,
				},
				Spec: corev1.PodSpec{
					Containers: []corev1.Container{
						{
							Name:  "preloader",
							Image: imagePreload.Spec.Image,
							Command: []string{
								"/bin/sh",
								"-c",
								"echo 'Image preloaded successfully' && sleep infinity",
							},
							ImagePullPolicy: corev1.PullAlways,
						},
					},
					ImagePullSecrets: imagePullSecrets,
					Tolerations: []corev1.Toleration{
						{
							// Tolerate all taints to ensure pods are scheduled on all nodes
							Operator: corev1.TolerationOpExists,
						},
					},
				},
			},
		},
	}

	return ds
}

func (r *ImagePreloadReconciler) updateStatus(ctx context.Context, imagePreload *imagepreloadv1alpha1.ImagePreload, daemonSet *appsv1.DaemonSet) error {
	// Get all nodes
	nodeList := &corev1.NodeList{}
	if err := r.List(ctx, nodeList); err != nil {
		return err
	}

	// Get all pods for this DaemonSet
	podList := &corev1.PodList{}
	labels := client.MatchingLabels{
		"imagepreload.devcontainers.io": imagePreload.Name,
	}
	if err := r.List(ctx, podList, labels, client.InNamespace(daemonSetNamespace)); err != nil {
		return err
	}

	// Get events for the pods
	eventList := &corev1.EventList{}
	if err := r.List(ctx, eventList, client.InNamespace(daemonSetNamespace)); err != nil {
		return err
	}

	// Build event map by pod name
	podEvents := make(map[string][]corev1.Event)
	for _, event := range eventList.Items {
		if event.InvolvedObject.Kind == "Pod" {
			podEvents[event.InvolvedObject.Name] = append(podEvents[event.InvolvedObject.Name], event)
		}
	}

	// Build node status map
	nodeStatusMap := make(map[string]*imagepreloadv1alpha1.NodePreloadStatus)
	for i := range imagePreload.Status.Nodes {
		nodeStatusMap[imagePreload.Status.Nodes[i].NodeName] = &imagePreload.Status.Nodes[i]
	}

	// Update status for each node
	var updatedNodes []imagepreloadv1alpha1.NodePreloadStatus
	for _, node := range nodeList.Items {
		nodeName := node.Name
		status := nodeStatusMap[nodeName]
		if status == nil {
			status = &imagepreloadv1alpha1.NodePreloadStatus{
				NodeName: nodeName,
				Phase:    imagepreloadv1alpha1.NodePreloadPhasePending,
			}
		}

		// Find pod on this node
		var nodePod *corev1.Pod
		for i := range podList.Items {
			if podList.Items[i].Spec.NodeName == nodeName {
				nodePod = &podList.Items[i]
				break
			}
		}

		if nodePod != nil {
			// Initialize start time if not set
			if status.StartTime == nil {
				now := metav1.Now()
				status.StartTime = &now
			}

			// Get max retries from spec, default to 10
			maxRetries := int32(10)
			if imagePreload.Spec.MaxPullRetries != nil {
				maxRetries = *imagePreload.Spec.MaxPullRetries
			}

			// Update status based on events and pod status
			events := podEvents[nodePod.Name]
			phase, pullFailures := r.getPhaseFromEvents(nodePod, events, status.PullFailures, maxRetries)
			status.Phase = phase
			status.PullFailures = pullFailures
			status.Message = r.getPodMessage(nodePod)

			if status.Phase == imagepreloadv1alpha1.NodePreloadPhaseReady && status.ReadyTime == nil {
				now := metav1.Now()
				status.ReadyTime = &now
			}
		} else {
			// No pod scheduled on this node - check if unschedulable
			if r.isNodeUnschedulable(&node, daemonSet) {
				status.Phase = imagepreloadv1alpha1.NodePreloadPhaseUnschedulable
				status.Taints = node.Spec.Taints
				status.Reason = "Node has taints or conditions preventing scheduling"
			}
		}

		updatedNodes = append(updatedNodes, *status)
	}

	// Get the latest version before updating to avoid conflicts
	latest := &imagepreloadv1alpha1.ImagePreload{}
	if err := r.Get(ctx, types.NamespacedName{Name: imagePreload.Name}, latest); err != nil {
		return err
	}

	latest.Status.Nodes = updatedNodes
	latest.Status.DaemonSetName = imagePreload.Status.DaemonSetName

	return r.Status().Update(ctx, latest)
}

// getPhaseFromEvents determines the node phase based on Pod events and status
func (r *ImagePreloadReconciler) getPhaseFromEvents(pod *corev1.Pod, events []corev1.Event, currentFailures, maxRetries int32) (imagepreloadv1alpha1.NodePreloadPhase, int32) {
	pullFailures := currentFailures

	// Check events for image pull failures and successes
	for _, event := range events {
		// Count pull failures
		if event.Reason == "Failed" || event.Reason == "BackOff" ||
			strings.Contains(event.Reason, "ErrImagePull") ||
			strings.Contains(event.Reason, "ImagePullBackOff") {
			if event.Type == corev1.EventTypeWarning {
				pullFailures++
			}
		}

		// Check for successful pull
		if event.Reason == "Pulled" && event.Type == corev1.EventTypeNormal {
			// Image pulled successfully
			if pod.Status.Phase == corev1.PodRunning {
				allReady := true
				for _, cs := range pod.Status.ContainerStatuses {
					if !cs.Ready {
						allReady = false
						break
					}
				}
				if allReady {
					return imagepreloadv1alpha1.NodePreloadPhaseReady, 0
				}
			}
		}
	}

	// Check if exceeded max retries
	if pullFailures >= maxRetries {
		return imagepreloadv1alpha1.NodePreloadPhaseFailed, pullFailures
	}

	// Check current pod status
	switch pod.Status.Phase {
	case corev1.PodRunning:
		// Check if all containers are ready
		allReady := true
		for _, containerStatus := range pod.Status.ContainerStatuses {
			if !containerStatus.Ready {
				allReady = false
				break
			}
		}
		if allReady {
			return imagepreloadv1alpha1.NodePreloadPhaseReady, pullFailures
		}
		return imagepreloadv1alpha1.NodePreloadPhasePulling, pullFailures

	case corev1.PodPending:
		// Check if pulling
		for _, containerStatus := range pod.Status.ContainerStatuses {
			if containerStatus.State.Waiting != nil {
				reason := containerStatus.State.Waiting.Reason
				if strings.Contains(reason, "ImagePull") ||
					strings.Contains(reason, "ContainerCreating") {
					return imagepreloadv1alpha1.NodePreloadPhasePulling, pullFailures
				}
			}
		}
		return imagepreloadv1alpha1.NodePreloadPhasePending, pullFailures

	case corev1.PodFailed:
		return imagepreloadv1alpha1.NodePreloadPhaseFailed, pullFailures

	default:
		return imagepreloadv1alpha1.NodePreloadPhasePending, pullFailures
	}
}

func (r *ImagePreloadReconciler) getPodMessage(pod *corev1.Pod) string {
	for _, containerStatus := range pod.Status.ContainerStatuses {
		if containerStatus.State.Waiting != nil {
			return containerStatus.State.Waiting.Message
		}
		if containerStatus.State.Terminated != nil {
			return containerStatus.State.Terminated.Message
		}
	}
	return pod.Status.Message
}

func (r *ImagePreloadReconciler) isNodeUnschedulable(node *corev1.Node, daemonSet *appsv1.DaemonSet) bool {
	// Check if node is unschedulable
	if node.Spec.Unschedulable {
		return true
	}

	// Check node conditions
	for _, condition := range node.Status.Conditions {
		if condition.Type == corev1.NodeReady && condition.Status != corev1.ConditionTrue {
			return true
		}
	}

	return false
}

func (r *ImagePreloadReconciler) isPreloadComplete(imagePreload *imagepreloadv1alpha1.ImagePreload) (bool, bool) {
	if len(imagePreload.Status.Nodes) == 0 {
		return false, false
	}

	// Get failure threshold from spec, default to 30%
	failureThreshold := int32(30)
	if imagePreload.Spec.FailureThreshold != nil {
		failureThreshold = *imagePreload.Spec.FailureThreshold
	}

	// Count nodes in different states
	totalNodes := len(imagePreload.Status.Nodes)
	readyCount := 0
	failedCount := 0
	unschedulableCount := 0
	inProgressCount := 0

	for _, nodeStatus := range imagePreload.Status.Nodes {
		switch nodeStatus.Phase {
		case imagepreloadv1alpha1.NodePreloadPhaseReady:
			readyCount++
		case imagepreloadv1alpha1.NodePreloadPhaseFailed:
			failedCount++
		case imagepreloadv1alpha1.NodePreloadPhaseUnschedulable:
			unschedulableCount++
		case imagepreloadv1alpha1.NodePreloadPhasePending, imagepreloadv1alpha1.NodePreloadPhasePulling:
			inProgressCount++
		}
	}

	// Calculate failure percentage
	// Only count schedulable nodes (exclude unschedulable nodes from total)
	schedulableNodes := totalNodes - unschedulableCount
	if schedulableNodes == 0 {
		// All nodes are unschedulable
		return true, true
	}

	failurePercentage := float64(failedCount) / float64(schedulableNodes) * 100

	// Check if failure threshold exceeded
	if failurePercentage > float64(failureThreshold) {
		// Too many failures - mark as failed
		return true, true
	}

	// Complete if no nodes in progress
	isComplete := inProgressCount == 0
	isFailed := false

	return isComplete, isFailed
}

func (r *ImagePreloadReconciler) handleDeletion(ctx context.Context, imagePreload *imagepreloadv1alpha1.ImagePreload) (ctrl.Result, error) {
	if controllerutil.ContainsFinalizer(imagePreload, finalizerName) {
		// Delete DaemonSet
		if err := r.deleteDaemonSet(ctx, imagePreload); err != nil {
			return ctrl.Result{}, err
		}

		// Remove finalizer
		controllerutil.RemoveFinalizer(imagePreload, finalizerName)
		if err := r.Update(ctx, imagePreload); err != nil {
			return ctrl.Result{}, err
		}
	}

	return ctrl.Result{}, nil
}

func (r *ImagePreloadReconciler) deleteDaemonSet(ctx context.Context, imagePreload *imagepreloadv1alpha1.ImagePreload) error {
	if imagePreload.Status.DaemonSetName == "" {
		return nil
	}

	daemonSet := &appsv1.DaemonSet{}
	err := r.Get(ctx, types.NamespacedName{
		Name:      imagePreload.Status.DaemonSetName,
		Namespace: daemonSetNamespace,
	}, daemonSet)

	if apierrors.IsNotFound(err) {
		return nil
	}

	if err != nil {
		return err
	}

	return r.Delete(ctx, daemonSet)
}

func (r *ImagePreloadReconciler) getDaemonSetName(imagePreload *imagepreloadv1alpha1.ImagePreload) string {
	// Generate a hash from the image name to create a valid DNS name
	hash := fmt.Sprintf("%x", md5.Sum([]byte(imagePreload.Name)))
	return fmt.Sprintf("%s%s", daemonSetNamePrefix, hash[:8])
}

// SetupWithManager sets up the controller with the Manager.
func (r *ImagePreloadReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&imagepreloadv1alpha1.ImagePreload{}).
		Owns(&appsv1.DaemonSet{}).
		Complete(r)
}
