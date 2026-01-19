package v1alpha1

import (
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ImagePreloadSpec defines the desired state of ImagePreload
type ImagePreloadSpec struct {
	// Image is the container image to preload
	// +kubebuilder:validation:Required
	Image string `json:"image"`

	// ImagePullSecrets is an optional list of references to secrets in the same namespace
	// to use for pulling the image
	// +optional
	ImagePullSecrets []corev1.LocalObjectReference `json:"imagePullSecrets,omitempty"`

	// FailureThreshold is the percentage of nodes that can fail before marking the entire preload as failed
	// Default is 30 (30%)
	// +optional
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=100
	// +kubebuilder:default=30
	FailureThreshold *int32 `json:"failureThreshold,omitempty"`

	// MaxPullRetries is the maximum number of pull failures allowed per node before marking it as failed
	// Default is 10
	// +optional
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:default=10
	MaxPullRetries *int32 `json:"maxPullRetries,omitempty"`
}

// NodePreloadStatus represents the preload status on a single node
type NodePreloadStatus struct {
	// NodeName is the name of the node
	NodeName string `json:"nodeName"`

	// Phase indicates the current phase of preloading on this node
	// +kubebuilder:validation:Enum=Pending;Pulling;Ready;Failed;Unschedulable
	Phase NodePreloadPhase `json:"phase"`

	// Message provides additional information about the node status
	// +optional
	Message string `json:"message,omitempty"`

	// ReadyTime is the timestamp when the image became ready on this node
	// +optional
	ReadyTime *metav1.Time `json:"readyTime,omitempty"`

	// Taints contains the taints that prevent scheduling on this node
	// +optional
	Taints []corev1.Taint `json:"taints,omitempty"`

	// Reason provides the reason why the pod cannot be scheduled on this node
	// +optional
	Reason string `json:"reason,omitempty"`

	// PullFailures is the number of times image pull has failed on this node
	// +optional
	PullFailures int32 `json:"pullFailures,omitempty"`

	// StartTime is the timestamp when preloading started on this node
	// +optional
	StartTime *metav1.Time `json:"startTime,omitempty"`
}

// NodePreloadPhase represents the phase of image preloading on a node
type NodePreloadPhase string

const (
	// NodePreloadPhasePending means the pod is waiting to be scheduled
	NodePreloadPhasePending NodePreloadPhase = "Pending"
	// NodePreloadPhasePulling means the image is being pulled
	NodePreloadPhasePulling NodePreloadPhase = "Pulling"
	// NodePreloadPhaseReady means the image is ready on the node
	NodePreloadPhaseReady NodePreloadPhase = "Ready"
	// NodePreloadPhaseFailed means the image pull failed
	NodePreloadPhaseFailed NodePreloadPhase = "Failed"
	// NodePreloadPhaseUnschedulable means the pod cannot be scheduled on this node
	NodePreloadPhaseUnschedulable NodePreloadPhase = "Unschedulable"
)

// ImagePreloadStatus defines the observed state of ImagePreload
type ImagePreloadStatus struct {
	// Nodes contains the preload status for each node
	// +optional
	Nodes []NodePreloadStatus `json:"nodes,omitempty"`

	// Phase indicates the overall phase of the preload operation
	// +kubebuilder:validation:Enum=Preloading;Completed;Failed
	// +optional
	Phase PreloadPhase `json:"phase,omitempty"`

	// DaemonSetName is the name of the created DaemonSet
	// +optional
	DaemonSetName string `json:"daemonSetName,omitempty"`

	// StartTime is the timestamp when preloading started
	// +optional
	StartTime *metav1.Time `json:"startTime,omitempty"`

	// CompletionTime is the timestamp when preloading completed
	// +optional
	CompletionTime *metav1.Time `json:"completionTime,omitempty"`
}

// PreloadPhase represents the overall phase of image preloading
type PreloadPhase string

const (
	// PreloadPhasePreloading means the preload is in progress
	PreloadPhasePreloading PreloadPhase = "Preloading"
	// PreloadPhaseCompleted means the preload has completed successfully
	PreloadPhaseCompleted PreloadPhase = "Completed"
	// PreloadPhaseFailed means the preload has failed
	PreloadPhaseFailed PreloadPhase = "Failed"
)

//+kubebuilder:object:root=true
//+kubebuilder:subresource:status
//+kubebuilder:resource:scope=Cluster
//+kubebuilder:printcolumn:name="Image",type=string,JSONPath=`.spec.image`
//+kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
//+kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`

// ImagePreload is the Schema for the imagepreloads API
type ImagePreload struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ImagePreloadSpec   `json:"spec,omitempty"`
	Status ImagePreloadStatus `json:"status,omitempty"`
}

//+kubebuilder:object:root=true

// ImagePreloadList contains a list of ImagePreload
type ImagePreloadList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ImagePreload `json:"items"`
}

func init() {
	SchemeBuilder.Register(&ImagePreload{}, &ImagePreloadList{})
}
