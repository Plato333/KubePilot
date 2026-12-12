# 注意事项

- 每次改动完成后，都必须创建一个对应的 Git commit，以便后续追踪和回滚。
- 每次改动后，都必须编写或更新相关测试，并在交付给用户前，确保所有测试和验证全部通过。

## 技术栈与进程架构

- 控制器唯一采用 Kubebuilder + controller-runtime。禁止自行用 client-go Informer + WorkQueue 实现控制器或维护第二套控制器。
- Gin HTTP Server 和 controller-runtime Manager 编译到同一个 Go 二进制，由 `cmd/main.go` 在两个主要 Goroutine 中启动，共用 Manager 的 `client.Client` 和缓存。常规读取使用缓存，写入通过 Kubernetes API Server，调用方须考虑缓存的最终一致性。
- Gin 业务 HTTP 监听地址独立配置。Manager 启用指标或探针监听时，使用与 Gin 业务端口不同的端口，业务 Service 只暴露 Gin 端口。
- 注册 Kubernetes 核心类型和 App 类型后启动 Manager，等待缓存同步，再启动 Gin。使用 `signal.NotifyContext` 统一处理退出信号，任一组件异常退出都触发整进程关闭，HTTP Server 使用有超时的 `Shutdown`。
- MVP 使用一个 Docker 镜像和一个单副本 Deployment。扩展为多副本时必须启用 Controller Leader Election。

## 代码生成与资源协调

- 当前开发环境为 Windows。修改 App API 类型或相关 Kubebuilder 标记后，直接调用 `bin/controller-gen object paths="./..."` 生成 DeepCopy 代码，并调用 `bin/controller-gen rbac:roleName=manager-role crd webhook paths="./..." output:crd:artifacts:config=config/crd/bases` 生成 CRD 和 RBAC 清单，替代 `make generate` / `make manifests`。RBAC 规则通过 Controller 中的 `+kubebuilder:rbac` 标记声明。生成文件随源定义更新，禁止手工维护第二套生成结果。
- Windows 下单元测试按包执行，并排除依赖 Linux envtest 的包；需要完整 Linux 验证时，通过 Docker 或 WSL 运行。
- App Controller 必须通过 `For` 监听 App，并通过 `Owns` 监听 Deployment 和 Service。创建两种下游资源时都要设置指向 App 的 Controller OwnerReference，供事件映射和垃圾回收使用。监听过滤规则须保留 Deployment 状态更新事件。
- Reconcile 以最新资源状态为依据，校验并规范化 App Spec，幂等创建或修复 Deployment 和 ClusterIP Service，再从 Deployment 状态同步 App Status。App 不存在时正常结束，子资源缺失时按期望状态重建。仅在配置或状态变化时写入，更新 Service 时保留 Kubernetes 分配的 ClusterIP 等字段。临时错误交由 controller-runtime 重试。

## RESTful API、权限与配置

- 业务 API 使用 `/api/v1` 前缀。App 和 Pod 的 Namespace 统一从 URL 的 `/namespaces/:namespace` 路径参数读取，JSON 请求体不得重复传入 Namespace。按 PRD 第 6 章保持路由和 HTTP 方法。
- 响应统一使用 `code`、`message`、`data`，错误返回相应 HTTP 状态码。创建 App 成功返回 `202 Accepted`，部署结果通过 App Status 查询。
- 使用专用 ServiceAccount，以 ClusterRole 和 ClusterRoleBinding 支持集群级 Node 查询及多 Namespace 操作。按实际调用为 App、App Status、Deployment、Service、Node 和 Pod 授予最小必要权限。
- HTTP 监听地址、Kubernetes 运行配置、日志级别和默认 CPU、内存 Requests/Limits 通过环境变量或配置文件提供。集群内优先使用 ServiceAccount 和 InClusterConfig。本地开发可使用 kubeconfig，禁止将其提交到 Git 或写入正式镜像。
- `/healthz` 检查进程健康，`/readyz` 仅在 Manager 已启动且缓存完成同步后报告就绪。

## 目录分层

- 保留 Kubebuilder 标准目录和根目录 `Makefile`。`api/v1alpha1` 定义 App API 类型、Status 和 Scheme 注册，并存放生成的 DeepCopy 代码。`cmd/main.go` 负责依赖装配、服务启动和退出。
- `internal/api` 负责 Gin 路由、请求校验、Handler、DTO 和响应。Handler 通过 `internal/service` 执行应用与集群资源操作，禁止在 Handler 中实现下游资源协调逻辑。
- `internal/service` 封装 App 操作和 Node、Pod 查询。应用管理 API 通过此层操作 App 自定义资源，Deployment 和 Service 的协调及 App Status 同步归 `internal/controller` 中的 Reconcile。Controller 不依赖 Gin、HTTP Handler 或 DTO。
- `config/crd` 和 `config/rbac` 存放生成的 CRD 和 RBAC 清单。`config/manager` 存放部署配置，`config/samples` 存放自定义资源示例。
