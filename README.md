# KubePilot

KubePilot 是一个基于 Go、Gin、Kubebuilder 和 controller-runtime 的轻量级 Kubernetes 应用管理平台。它通过 RESTful API 查询集群 Node 和指定命名空间的 Pod，并以 `apps.kubepilot.io/v1alpha1` 的 App 自定义资源管理容器应用的部署、扩缩容、状态查询和删除。产品范围见 [PRD](docs/PRD.md)。

## 单进程双协程架构

```mermaid
flowchart LR
    User["API 调用方"] --> Gin
    subgraph Process["KubePilot · 单个 Go 进程"]
        Main["cmd/main.go"] -->|先启动| Manager["Goroutine 1 · controller-runtime Manager"]
        Main -->|缓存同步后启动| Gin["Goroutine 2 · Gin HTTP Server"]
        Gin --> Service["internal/service"]
        Manager --> Controller["App Controller · Reconcile"]
        Service --> Client["共享 client.Client"]
        Controller --> Client
        Client -->|常规读| Cache["Manager 共享缓存"]
        Cache -->|资源事件| Controller
    end
    Client -->|写入| K8s["Kubernetes API Server"]
    K8s -->|List / Watch| Cache
    K8s --- App["App · Spec / Status"]
    K8s --- Resources["Deployment / Service / Node / Pod"]
```

程序入口注册 Kubernetes 和 App 类型，先启动 Manager，等共享缓存完成同步后再启动 Gin。常规读取走缓存，写入直达 Kubernetes API Server，因此写入后立即查询可能短暂读到旧值。进程通过 `signal.NotifyContext` 统一处理退出信号与组件退出，HTTP Server 有 10 秒的关闭超时。[启动与关闭流程](cmd/main.go)

MVP 使用一个镜像和单副本 Deployment，扩展至多副本时需启用 `--leader-elect`。业务 Service `kubepilot-api` 仅暴露 Gin 的 8080 端口。Manager 探针使用 8081，默认部署配置通过独立 Service 暴露 8443 HTTPS 指标。Gin 和 Manager 均提供 `/healthz` 与 `/readyz`，就绪取决于 Manager 缓存同步。

## 核心技术亮点

- **CRD 与声明式协调**。`App.spec` 定义镜像、副本、容器端口、环境变量和资源配置。Controller 校验 Spec，补齐 CPU 和内存的 Requests/Limits，再创建或修复同命名空间、同名的 Deployment 和 ClusterIP Service。就绪和可用副本数从 Deployment Status 同步到 App Status。环境变量支持 Kubernetes `valueFrom`，可引用 Secret 或 ConfigMap。[App API 类型](api/v1alpha1/app_types.go) · [资源规范化](internal/controller/resources.go)
- **`For` / `Owns` 双向事件驱动**。`For(App)` 监听上游 App 变化，`Owns(Deployment)` 和 `Owns(Service)` 将下游事件映射回所属 App。子资源被删除时触发重建，Deployment 状态变化时触发 App Status 同步。Pod 故障通过 Deployment 状态传递。[Controller 实现](internal/controller/app_controller.go)
- **`OwnerReference` 级联回收**。Deployment 和 Service 的 Controller OwnerReference 均指向 App。删除 App 后，Kubernetes 垃圾回收机制清理两个子资源及 Deployment 下的 ReplicaSet 和 Pod。[Controller 实现](internal/controller/app_controller.go)
- **幂等与防抖**。子资源用 `CreateOrUpdate` 比较并写入变化，Service 更新保留 Kubernetes 分配的 `clusterIP` 等字段。Controller 对 App Status 做语义比较，状态相同就跳过更新，临时错误交给 controller-runtime 重试。[Controller 实现](internal/controller/app_controller.go)

## 在本地 kind 集群部署

以下命令在 Windows PowerShell 7 中从仓库根目录运行。需要运行中的 Docker Desktop（Linux 容器模式），以及 PATH 中的 `kind`、`kubectl` 和 `curl.exe`。示例使用 Linux amd64，验收环境为 kind 0.33.0 和 Kubernetes 1.37.0。

```powershell
New-Item -ItemType Directory -Force bin | Out-Null
$cluster = 'kubepilot-dev'
$kubeconfig = Join-Path $PWD "bin/$cluster.kubeconfig"

kind create cluster --name $cluster --image kindest/node:v1.37.0 --kubeconfig $kubeconfig
docker build --platform linux/amd64 --provenance=false --sbom=false -t kubepilot:dev .
kind load docker-image kubepilot:dev --name $cluster

kubectl --kubeconfig $kubeconfig apply -k config/default
kubectl --kubeconfig $kubeconfig wait --for=condition=Established crd/apps.apps.kubepilot.io --timeout=60s
kubectl --kubeconfig $kubeconfig -n kubepilot-system rollout status deployment/kubepilot-controller-manager --timeout=120s
kubectl --kubeconfig $kubeconfig -n kubepilot-system port-forward svc/kubepilot-api 18080:8080
```

已有同名集群时，用 `kind export kubeconfig --name $cluster --kubeconfig $kubeconfig` 获取 kubeconfig，继续执行后续步骤。`config/default` 一次部署 CRD、专用 ServiceAccount、集群级 RBAC、KubePilot 和 HTTPS 指标 Service。重新导入同标签镜像后，执行 `kubectl --kubeconfig $kubeconfig -n kubepilot-system rollout restart deployment/kubepilot-controller-manager` 重新启动 Pod。[部署清单](config/default/kustomization.yaml)

保持端口转发运行，在另一个终端验证业务探针。

```powershell
$base = 'http://127.0.0.1:18080'
curl.exe -fsS "$base/healthz"
curl.exe -fsS "$base/readyz"
```

## RESTful API 示例

业务路由使用 `/api/v1`，App 和 Pod 的命名空间来自 URL，JSON 请求体只提交应用参数。响应统一包含 `code`、`message`、`data`，成功时 `code` 为 `0`。App 创建返回 HTTP `202 Accepted`，部署进度通过详情里的 `phase`、`readyReplicas` 和 `availableReplicas` 查询。[路由与响应实现](internal/api/api.go)

在刚才验证探针的终端中执行以下命令。示例使用 kind 自带的 `default` 命名空间和名为 `web-demo` 的 App。创建和扩容后可重复查询详情，等 `phase` 为 `Running` 且就绪副本数达到期望值。

```powershell
$v1 = "$base/api/v1"
$scope = "$v1/namespaces/default"
$apps = "$scope/apps"
$app = "$apps/web-demo"

# 查询集群 Node
curl.exe -fsS "$v1/nodes"

# 创建 App，使用 -i 查看 HTTP 202
@'
{
  "name": "web-demo",
  "image": "nginx:1.28-alpine",
  "replicas": 2,
  "port": 80,
  "env": [{"name": "DEMO", "value": "true"}],
  "resources": {
    "requests": {"cpu": "10m", "memory": "8Mi"},
    "limits": {"cpu": "100m", "memory": "32Mi"}
  }
}
'@ | curl.exe -fsSi -X POST -H 'Content-Type: application/json' --data-binary '@-' "$apps"

# 查询 App 列表和详情
curl.exe -fsS "$apps"
curl.exe -fsS "$app"

# 查询 Pod，可选的 name 按名称子串过滤。等待 App 就绪后可再次查询
curl.exe -fsS "$scope/pods?name=web-demo"

# 将期望副本数调为 4，再通过详情查询就绪进度
'{"replicas":4}' | curl.exe -fsS -X PATCH -H 'Content-Type: application/json' --data-binary '@-' "$app/scale"
curl.exe -fsS "$app"
```

验证完成后删除示例 App。

```powershell
curl.exe -fsSi -X DELETE "$app"
```

## 7 项异常场景测试与微服务联调

2026 年 12 月 12 日，PRD §11.5 的 7 项场景在本地 kind 集群全部通过。KubePilot 单副本为 `1/1 Running`，Gin 与 Manager 的健康和就绪探针均返回 HTTP 200。复现步骤和原始输出见 [验收报告](docs/acceptance.md) · [实测日志](docs/acceptance.log)。

| 场景 | 实测结果 |
| --- | --- |
| 1. 正常创建 | POST 返回 202，生成一个 Deployment、一个 ClusterIP Service 和两个 Running Pod。App 达到 `Running 2/2`，两个子资源的 OwnerReference 均指向 App，环境变量和资源配置写入 Pod 模板。 |
| 2. 扩容 2 → 4 | PATCH 返回 200，Deployment 期望和就绪副本数均达到 4，App 达到 `Running 4/4`。 |
| 3. 删除 Deployment | Controller 重建同名、不同 UID 的 Deployment，恢复 `4/4` 就绪并关联原 App。 |
| 4. 删除 Service | Controller 重建同名、不同 UID 的 ClusterIP Service，OwnerReference 指向原 App。 |
| 5. 删除 Pod | 借助测试用的 8 秒就绪探针延迟，观测到 Deployment 就绪副本降至 3，App 变为 `Degraded 3/4`，替代 Pod 就绪后恢复 `Running 4/4`。 |
| 6. 删除 App | DELETE 返回 200，后续 GET 返回 404，Deployment、Service 和关联 Pod 均被级联回收。 |
| 7. 重复协调 | 连续修改 App annotation 三次，观测到三次成功 Reconcile。两个子资源的数量、UID 和 `resourceVersion` 稳定，App Status 保持稳定。 |

Feed 联调从已有的 `feedsystem_video_go-main-backend:latest` 镜像开始，重新打标签后导入 kind。测试临时启动 MySQL、Redis 和 RabbitMQ，通过 App 环境变量与 Secret 引用注入连接配置。创建 Feed App 返回 HTTP 202，Deployment 和 Pod 达到 `1/1`，App 详情返回 `Running 1/1`。日志确认 Redis、RabbitMQ 连接成功及 Feed 监听 8080，从 kind 节点访问 Feed ClusterIP 的 `/healthz` 得到 HTTP 200 和 `{"status":"ok"}`。本轮实测覆盖集群启动、依赖连通和健康检查。[联调记录](docs/acceptance.md#feed-后端验证)
