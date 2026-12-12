# KubePilot 集群部署与验收报告

实测日期为 2026 年 12 月 12 日（北京时间）。环境为 Docker Desktop 4.99.0、kind 0.33.0 和 Kubernetes 1.37.0。复用了 `kubepilot-dev` 的单个 Ready 节点。

## 部署验证

| 检查 | 实测结果 |
| --- | --- |
| App CRD | `apps.apps.kubepilot.io` 的 `Established=True` |
| 镜像 | `kubepilot:dev`，Linux amd64，运行用户 `65532:65532`，由 `kind load docker-image` 导入 |
| KubePilot | `kubepilot-system/kubepilot-controller-manager` 单副本，Pod `1/1 Running`，重启 0 次 |
| 业务端口 | `kubepilot-api` 为 ClusterIP，唯一端口为 TCP 8080 |
| 管理端口 | Manager 探针为 8081。默认 overlay 的 HTTPS 指标通过独立 Service 暴露在 8443 |
| 健康与就绪 | Gin 和 Manager 的 `/healthz`、`/readyz` 均返回 HTTP 200 |
| 权限与资源查询 | 专用 ServiceAccount 使用生成的 ClusterRole。节点查询返回 Ready 节点，测试命名空间的 Pod 查询返回两个 Running Pod |

## PRD 11.5 验收结果

| 场景 | 实测结果 |
| --- | --- |
| 1. 正常创建 | POST 返回 202，生成一个 Deployment、一个 ClusterIP Service 和两个 Running Pod，App 为 `Running 2/2`。两个子资源的 Controller OwnerReference 指向 App，环境变量和资源配置写入 Pod 模板 |
| 2. 扩容 2 → 4 | PATCH 返回 200，Deployment 规格和就绪副本数均为 4，App 为 `Running 4/4` |
| 3. 删除 Deployment | Controller 创建同名、不同 UID 的 Deployment，恢复至 `4/4`，OwnerReference 指向原 App |
| 4. 删除 Service | Controller 创建同名、不同 UID 的 ClusterIP Service，OwnerReference 指向原 App |
| 5. 删除 Pod | 删除一个活跃 Pod 后，Deployment 就绪副本数降至 3，App 变为 `Degraded 3/4`。替代 Pod 就绪后恢复至 `Running 4/4` |
| 6. 删除 App | DELETE 返回 200，后续 GET 返回 404。Deployment、Service 和关联 Pods 被级联回收 |
| 7. 重复协调 | 连续三次更新 App annotation，各观察到一次成功 Reconcile。Deployment、Service 的数量、UID 和 resourceVersion 保持稳定。App 的每次 resourceVersion 变化均来自测试写入的 annotation |

第 11.5 节使用 `nginx:1.28-alpine` 作为工作负载。第 5 项在测试 Deployment 上加了 8 秒就绪探针延迟，以便观测替代 Pod 就绪前的状态。运行中观察到缓存写入冲突后 controller-runtime 自动重试，资源最终收敛。完整命令输出见 [实测日志](acceptance.log)。

## 回归测试与环境清理

- Windows 按包运行 Go 测试，并执行 `go vet ./...`。Linux 容器中通过 Kubernetes 1.37.0 envtest 运行全量 Go 测试及 `go vet ./...`。
- 原有 Ginkgo 端到端套件在独立的 kind 集群通过两项测试，覆盖 Deployment 启动和从 Pod 读取 HTTPS 指标。该轮使用 `CERT_MANAGER_INSTALL_SKIP=true`。
- 两套 Kustomize 配置均通过 Kubernetes 服务端 dry-run。验收后恢复 `kubepilot-dev` 上的默认日志级别 `info`，再次确认 Pod 为 `1/1 Running`，Gin 和 Manager 的 `/readyz` 均返回 200。
- 初次手动试跑时误删了集群中已有的 `default/app-sample`。原始规格未能找回，该对象尚未恢复。后续所有自动化验收均使用各自创建的测试命名空间。

## Feed 后端验证

复用 Docker Desktop 上已有的 `feedsystem_video_go-main-backend:latest` 镜像，添加本地测试 tag 后导入 kind。临时启动 MySQL、Redis 和 RabbitMQ，通过 App 环境变量和 Secret 引用传入连接配置。

- KubePilot 创建 Feed App 返回 HTTP 202，Feed Deployment 和 Pod 均达到 `1/1`，App 详情返回 `Running 1/1`。
- Redis 和 RabbitMQ 连接成功，Feed 完成初始化并监听 8080。kind 节点访问 Feed ClusterIP 的 `/healthz` 返回 HTTP 200 与 `{"status":"ok"}`。
- Feed 容器的构建从已有镜像开始。该轮验证覆盖集群启动、依赖连通和健康检查。测试结束后删除 Feed App、测试命名空间和临时依赖容器。

## 复现

在 Windows PowerShell 7 中从仓库根目录执行。以下命令使用已有的 `kubepilot-dev` 集群。新集群可先用 `kind create cluster --name kubepilot-dev` 创建。

```powershell
New-Item -ItemType Directory -Force bin | Out-Null
$kubeconfig = 'bin/kubepilot-dev.kubeconfig'
kind export kubeconfig --name kubepilot-dev --kubeconfig $kubeconfig
kubectl --kubeconfig $kubeconfig apply -f config/crd/bases
kubectl --kubeconfig $kubeconfig wait --for=condition=Established crd/apps.apps.kubepilot.io --timeout=60s
docker build --platform linux/amd64 --provenance=false --sbom=false -t kubepilot:dev .
kind load docker-image kubepilot:dev --name kubepilot-dev
kubectl --kubeconfig $kubeconfig apply -k config/default
kubectl --kubeconfig $kubeconfig -n kubepilot-system set env deployment/kubepilot-controller-manager LOG_LEVEL=5
try {
    ./test/e2e/acceptance.ps1 -Kubeconfig $kubeconfig
} finally {
    kubectl --kubeconfig $kubeconfig -n kubepilot-system set env deployment/kubepilot-controller-manager LOG_LEVEL=info
}
```

`config/manager` 可独立部署 KubePilot 业务组件与 RBAC。需要预先安装 CRD。`config/default` 同时引入 CRD 和 HTTPS 指标服务。重复导入同名镜像后，可用 `kubectl rollout restart` 令 Pod 重新加载镜像。
