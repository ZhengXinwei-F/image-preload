# Image Preload Controller

Kubernetes controller 用于在集群所有节点上预加载容器镜像。

## 功能

- 通过 CRD 定义需要预加载的镜像
- 使用 DaemonSet 在所有节点上预加载镜像
- 实时监控每个节点的加载状态和时间
- 检测无法调度的节点（污点、NotReady 等）
- 完成后自动回收 DaemonSet

## 快速开始

详见 [scripts/QUICKSTART.md](scripts/QUICKSTART.md)

```bash
# 构建镜像并加载到 kind 集群
./scripts/build-and-load.sh --cluster cluster1-16443

# 安装 controller
./scripts/quick-start.sh --context kind-cluster1-16443

# 预加载镜像
kubectl apply -f - <<EOF
apiVersion: imagepreload.devcontainers.io/v1alpha1
kind: ImagePreload
metadata:
  name: nginx-preload
spec:
  image: nginx:latest
EOF

# 查看状态
kubectl get imagepreloads
```

## CRD 定义

### Spec

```yaml
spec:
  image: nginx:latest              # 必填：镜像名称
  imagePullSecrets:                # 可选：私有仓库密钥
  - name: my-registry-secret
```

### Status

```yaml
status:
  phase: Completed                 # Preloading | Completed | Failed
  daemonSetName: image-preload-xxx
  startTime: "2024-01-19T10:00:00Z"
  completionTime: "2024-01-19T10:05:00Z"
  nodes:
  - nodeName: node-1
    phase: Ready                   # Pending | Pulling | Ready | Failed | Unschedulable
    readyTime: "2024-01-19T10:02:30Z"
    message: ""
  - nodeName: node-2
    phase: Unschedulable
    taints:
    - key: node.kubernetes.io/disk-pressure
      effect: NoSchedule
    reason: "Node has taints preventing scheduling"
```

## 使用示例

### 公共镜像

```bash
kubectl apply -f config/samples/imagepreload_v1alpha1_imagepreload.yaml
```

### 私有镜像

```bash
# 创建 Secret
kubectl create secret docker-registry my-secret \
  --docker-server=harbor.example.com \
  --docker-username=admin \
  --docker-password=password

# 预加载
kubectl apply -f - <<EOF
apiVersion: imagepreload.devcontainers.io/v1alpha1
kind: ImagePreload
metadata:
  name: private-app
spec:
  image: harbor.example.com/myapp:v1.0.0
  imagePullSecrets:
  - name: my-secret
EOF
```

### 批量预加载

```bash
kubectl apply -f - <<EOF
apiVersion: imagepreload.devcontainers.io/v1alpha1
kind: ImagePreload
metadata:
  name: nginx
spec:
  image: nginx:latest
---
apiVersion: imagepreload.devcontainers.io/v1alpha1
kind: ImagePreload
metadata:
  name: redis
spec:
  image: redis:7-alpine
EOF
```

## 查看状态

```bash
# 列表
kubectl get imagepreloads

# 详情
kubectl get imagepreload nginx -o yaml

# 监控进度
watch kubectl get imagepreloads

# 查看 Ready 的节点
kubectl get imagepreload nginx -o jsonpath='{.status.nodes[?(@.phase=="Ready")].nodeName}'

# 查看无法调度的节点
kubectl get imagepreload nginx -o jsonpath='{.status.nodes[?(@.phase=="Unschedulable")]}'

# Controller 日志
kubectl logs -n image-preload-system -l app.kubernetes.io/name=image-preload -f
```

## 清理

```bash
# 删除资源
kubectl delete imagepreload nginx

# 卸载 controller
./scripts/uninstall.sh --context kind-cluster1-16443
```

## 开发

```bash
# 构建
make build

# 构建 Docker 镜像
docker build -t image-preload-controller:latest .

# 部署
helm install image-preload ./charts/image-preload \
  --namespace image-preload-system \
  --create-namespace
```

## 注意事项

- DaemonSet 在 `image-preload-system` 命名空间运行
- DaemonSet 容忍所有污点以覆盖所有节点
- 完成后自动删除 DaemonSet，保留状态信息
- ImagePreload 是集群级别资源（Cluster-scoped）


