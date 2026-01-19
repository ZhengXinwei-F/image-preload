#!/bin/bash

set -e

# 默认值
KUBECONFIG_FILE=""
CONTEXT=""
KUBECTL_OPTS=""
HELM_OPTS=""

# 解析命令行参数
function usage() {
    cat <<EOF
使用方法: $0 [选项]

选项:
  -c, --context CONTEXT       指定 Kubernetes 上下文
  -k, --kubeconfig FILE       指定 kubeconfig 文件路径
  -h, --help                  显示此帮助信息
  --image-repository REPOSITORY 指定镜像仓库

示例:
  # 使用默认集群
  $0

  # 指定 kind 集群上下文
  $0 --context kind-cluster1-16443

  # 指定 kubeconfig 文件
  $0 --kubeconfig ~/.kube/my-config

  # 组合使用
  $0 --kubeconfig ~/.kube/config --context my-cluster

  # 指定镜像仓库
  $0 --image-repository image-preload-controller
EOF
    exit 0
}

while [[ $# -gt 0 ]]; do
    case $1 in
        -c|--context)
            CONTEXT="$2"
            shift 2
            ;;
        -k|--kubeconfig)
            KUBECONFIG_FILE="$2"
            shift 2
            ;;
        -i|--image-repository)
            IMAGE_REPOSITORY="$2"
            shift 2
            ;;
        -h|--help)
            usage
            ;;
        *)
            echo "未知选项: $1"
            usage
            ;;
    esac
done

# 构建 kubectl 和 helm 选项
if [ -n "$KUBECONFIG_FILE" ]; then
    KUBECTL_OPTS="--kubeconfig $KUBECONFIG_FILE"
    HELM_OPTS="--kubeconfig $KUBECONFIG_FILE"
fi

if [ -n "$CONTEXT" ]; then
    KUBECTL_OPTS="$KUBECTL_OPTS --context $CONTEXT"
    HELM_OPTS="$HELM_OPTS --kube-context $CONTEXT"
fi

echo "======================================"
echo "Image Preload Controller Quick Start"
echo "======================================"
echo ""

# Check if helm is installed
if ! command -v helm &> /dev/null; then
    echo "Error: helm is not installed. Please install helm first."
    exit 1
fi

# Check if kubectl is installed
if ! command -v kubectl &> /dev/null; then
    echo "Error: kubectl is not installed. Please install kubectl first."
    exit 1
fi

# 显示当前集群信息
echo "当前集群信息:"
if ! kubectl $KUBECTL_OPTS cluster-info 2>/dev/null | head -n 1; then
    echo "Error: Cannot connect to Kubernetes cluster. Please configure kubectl."
    exit 1
fi

# 显示当前上下文
CURRENT_CONTEXT=$(kubectl $KUBECTL_OPTS config current-context 2>/dev/null || echo "unknown")
echo "当前上下文: $CURRENT_CONTEXT"
echo ""

echo "Step 1: Installing Image Preload Controller..."
helm upgrade --install image-preload ./charts/image-preload \
  --create-namespace \
  --namespace image-preload-system \
  --set image.repository=${IMAGE_REPOSITORY} \
  --set image.tag=latest \
  --set image.pullPolicy=Always \
  --wait \
  $HELM_OPTS

echo ""
echo "Step 2: Waiting for controller to be ready..."
kubectl $KUBECTL_OPTS wait --for=condition=available --timeout=120s \
  deployment/image-preload -n image-preload-system

echo ""
echo "Step 3: Creating a sample ImagePreload resource..."
kubectl $KUBECTL_OPTS apply -f config/samples/imagepreload_v1alpha1_imagepreload.yaml

echo ""
echo "======================================"
echo "Installation Complete!"
echo "======================================"
echo ""
echo "集群: $CURRENT_CONTEXT"
echo ""
echo "You can check the status with:"
if [ -n "$KUBECTL_OPTS" ]; then
    echo "  kubectl $KUBECTL_OPTS get imagepreloads"
    echo "  kubectl $KUBECTL_OPTS get imagepreload nginx-example -o yaml"
    echo ""
    echo "To watch the preload progress:"
    echo "  watch kubectl $KUBECTL_OPTS get imagepreloads"
    echo ""
    echo "To view controller logs:"
    echo "  kubectl $KUBECTL_OPTS logs -n image-preload-system -l app.kubernetes.io/name=image-preload -f"
else
    echo "  kubectl get imagepreloads"
    echo "  kubectl get imagepreload nginx-example -o yaml"
    echo ""
    echo "To watch the preload progress:"
    echo "  watch kubectl get imagepreloads"
    echo ""
    echo "To view controller logs:"
    echo "  kubectl logs -n image-preload-system -l app.kubernetes.io/name=image-preload -f"
fi
echo ""


