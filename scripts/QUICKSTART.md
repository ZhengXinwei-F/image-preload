# 快速开始

## 构建镜像

```bash
# 构建并加载到 kind 集群
./scripts/build-and-load.sh --cluster cluster1-16443
```

## 安装 Controller

```bash
# 安装到指定集群
./scripts/quick-start.sh --context kind-cluster1-16443

# 或安装到默认集群
./scripts/quick-start.sh
```

## 使用示例

```bash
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
kubectl get imagepreload nginx-preload -o yaml
```

## 卸载

```bash
./scripts/uninstall.sh --context kind-cluster1-16443
```

## 脚本参数

所有脚本都支持 `--help` 查看帮助：

```bash
./scripts/quick-start.sh --help
./scripts/build-and-load.sh --help
./scripts/uninstall.sh --help
```

