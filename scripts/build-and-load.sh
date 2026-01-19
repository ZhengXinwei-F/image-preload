#!/bin/bash

set -e

# Default values
IMAGE_NAME="${IMAGE_NAME:-image-preload-controller}"
IMAGE_TAG="${IMAGE_TAG:-latest}"
FULL_IMAGE="${IMAGE_NAME}:${IMAGE_TAG}"
KIND_CLUSTER=""

# 解析命令行参数
function usage() {
    cat <<EOF
使用方法: $0 [选项]

选项:
  -n, --name NAME             镜像名称 (默认: image-preload-controller)
  -t, --tag TAG               镜像标签 (默认: latest)
  -c, --cluster CLUSTER       Kind 集群名称 (默认: kind)
  -h, --help                  显示此帮助信息

环境变量:
  IMAGE_NAME                  镜像名称
  IMAGE_TAG                   镜像标签
  KIND_CLUSTER_NAME           Kind 集群名称

示例:
  # 使用默认值构建并加载
  $0

  # 指定镜像标签
  $0 --tag v1.0.0

  # 指定 kind 集群
  $0 --cluster cluster1-16443

  # 组合使用
  $0 --name myregistry/image-preload --tag v1.0.0 --cluster cluster1-16443
EOF
    exit 0
}

while [[ $# -gt 0 ]]; do
    case $1 in
        -n|--name)
            IMAGE_NAME="$2"
            shift 2
            ;;
        -t|--tag)
            IMAGE_TAG="$2"
            shift 2
            ;;
        -c|--cluster)
            KIND_CLUSTER="$2"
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

# 更新完整镜像名称
FULL_IMAGE="${IMAGE_NAME}:${IMAGE_TAG}"

echo "======================================"
echo "Building and Loading Controller Image"
echo "======================================"
echo ""
echo "Image: ${FULL_IMAGE}"
echo ""

# Build the image
echo "Step 1: Building Docker image..."
docker build -t "${FULL_IMAGE}" . --load

echo ""
echo "Step 2: Loading image to kind cluster (if using kind)..."
if command -v kind &> /dev/null; then
    # 如果未指定集群名称，尝试自动检测
    if [ -z "$KIND_CLUSTER" ]; then
        CLUSTER_NAME="${KIND_CLUSTER_NAME:-kind}"
        
        # 如果默认集群不存在，尝试获取第一个可用集群
        if ! kind get clusters 2>/dev/null | grep -q "^${CLUSTER_NAME}$"; then
            FIRST_CLUSTER=$(kind get clusters 2>/dev/null | head -n 1)
            if [ -n "$FIRST_CLUSTER" ]; then
                echo "默认集群 '${CLUSTER_NAME}' 不存在，使用第一个可用集群: ${FIRST_CLUSTER}"
                CLUSTER_NAME="$FIRST_CLUSTER"
            fi
        fi
    else
        CLUSTER_NAME="$KIND_CLUSTER"
    fi
    
    if [ -n "$CLUSTER_NAME" ] && kind get clusters 2>/dev/null | grep -q "^${CLUSTER_NAME}$"; then
        echo "Loading image to kind cluster: ${CLUSTER_NAME}"
        kind load docker-image "${FULL_IMAGE}" --name "${CLUSTER_NAME}"
    else
        echo "Kind cluster '${CLUSTER_NAME}' not found"
        echo "Available clusters:"
        kind get clusters 2>/dev/null || echo "  No kind clusters found"
        echo ""
        echo "To load to a specific cluster, use:"
        echo "  $0 --cluster <cluster-name>"
    fi
else
    echo "kind not found, skipping kind load"
fi

echo ""
echo "======================================"
echo "Build Complete!"
echo "======================================"
echo ""
echo "Image: ${FULL_IMAGE}"
echo ""
echo "To deploy, update charts/image-preload/values.yaml:"
echo "  image:"
echo "    repository: ${IMAGE_NAME}"
echo "    tag: ${IMAGE_TAG}"
echo "    pullPolicy: IfNotPresent"
echo ""
echo "Then run:"
echo "  make deploy"
echo ""


