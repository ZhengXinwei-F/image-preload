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

示例:
  # 从默认集群卸载
  $0

  # 从指定 kind 集群卸载
  $0 --context kind-cluster1-16443

  # 指定 kubeconfig 文件
  $0 --kubeconfig ~/.kube/my-config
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
echo "Uninstalling Image Preload Controller"
echo "======================================"
echo ""

# 显示当前集群信息
CURRENT_CONTEXT=$(kubectl $KUBECTL_OPTS config current-context 2>/dev/null || echo "unknown")
echo "目标集群: $CURRENT_CONTEXT"
echo ""

# Delete sample resources
echo "Step 1: Deleting sample ImagePreload resources..."
kubectl $KUBECTL_OPTS delete imagepreload --all --ignore-not-found=true

echo ""
echo "Step 2: Waiting for cleanup..."
sleep 5

echo ""
echo "Step 3: Uninstalling controller..."
helm uninstall image-preload --namespace image-preload-system --ignore-not-found $HELM_OPTS

echo ""
echo "Step 4: Deleting namespace..."
kubectl $KUBECTL_OPTS delete namespace image-preload-system --ignore-not-found=true

echo ""
echo "Step 5: Deleting CRD..."
kubectl $KUBECTL_OPTS delete crd imagepreloads.imagepreload.devcontainers.io --ignore-not-found=true

echo ""
echo "======================================"
echo "Uninstallation Complete!"
echo "======================================"
echo ""
echo "已从集群 '$CURRENT_CONTEXT' 卸载"
echo ""


