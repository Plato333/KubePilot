# KubePilot 产品设计文档（PRD）

**项目名称：** KubePilot  
**项目定位：** 基于 Go 与 Kubernetes 的轻量级应用管理与自动化运维平台  
**文档版本：** V1.1  
**文档状态：** MVP 开发基线  
**目标开发周期：** 14 天  
**核心技术栈：** Go、Gin、Kubebuilder、controller-runtime、Kubernetes、Docker

---

# 1. 项目概述

## 1.1 项目背景

随着微服务架构和容器化技术的发展，企业应用逐渐从传统单机部署转向 Kubernetes 集群部署。

在 Kubernetes 环境中，开发人员通常需要通过 kubectl 命令或 YAML 文件管理应用，包括应用部署、实例扩缩容、运行状态查询以及服务配置等。

直接操作 Kubernetes 原生资源具有一定的学习和使用门槛，同时缺少面向应用层的统一管理入口。

因此，本项目计划开发一套轻量级 Kubernetes 应用管理平台，通过 Go 后端封装 Kubernetes API，并结合 CRD 与自定义 Controller，实现应用资源的统一管理和自动化协调。

## 1.2 项目目标

本项目主要实现以下目标：

1. 通过 Go 后端统一查询 Kubernetes 集群中的 Node、Pod 等基础资源。
2. 提供 RESTful API，实现容器化应用的创建、查询、扩缩容和删除。
3. 使用自定义资源 CRD 抽象应用资源，实现声明式应用管理。
4. 使用 controller-runtime 开发自定义 Controller，通过 Reconcile 机制协调应用的期望状态和实际状态。
5. 监听 App、Deployment、Service 三类资源的变化，实现上游配置与下游资源的双向事件驱动协调。
6. 支持应用环境变量及 CPU、Memory 资源配置。
7. 将 Feed 流项目中的 Go 服务容器化，并部署到本地 Kubernetes 集群，验证平台的实际运行效果。

## 1.3 产品定位

KubePilot 是一个面向开发人员的轻量级 Kubernetes 应用管理工具。

它不重新实现 Kubernetes 的容器调度、网络和存储能力，而是基于 Kubernetes 原生 API，为用户提供更简单的应用管理入口。

核心价值：

- 降低 Kubernetes 应用管理的操作门槛。
- 使用 Go 实现 Kubernetes 资源的程序化管理。
- 通过 CRD 扩展 Kubernetes 原生 API。
- 通过 Controller 和 Reconcile 实现自动化资源协调。
- 通过资源事件监听提高应用状态管理的及时性和可靠性。

# 2. 产品范围与用户场景

## 2.1 目标用户

**开发人员：**

希望通过统一的 HTTP API 管理 Kubernetes 应用，不需要频繁编写 YAML 或执行 kubectl 命令。

**平台运维人员：**

希望快速了解集群节点、Pod 和应用的运行情况，掌握基础资源状态。

## 2.2 核心使用场景

### 场景一：查看集群资源

用户进入平台后，可以查看当前 Kubernetes 集群中的 Node 信息，包括节点名称、运行状态、CPU 和内存容量等。

同时可以查询指定 Namespace 下的 Pod 列表及运行状态。

### 场景二：部署应用

用户提交应用名称、镜像地址、副本数量、容器端口、环境变量和资源配置。

平台创建对应的 App 自定义资源，Controller 监听到资源变化后，自动创建对应的 Deployment 和 Service。

### 场景三：应用扩缩容

用户修改应用的期望副本数量。

平台更新 App 资源的 spec.replicas，Controller 观察到资源变化后，自动调整 Deployment 的副本数量。

### 场景四：下游资源异常恢复

应用创建后，管理员可能手动删除对应的 Deployment 或 Service，或者应用运行过程中发生异常。

Controller 通过监听 Deployment 和 Service 的变化，重新触发 Reconcile，使实际资源逐渐恢复到期望状态。

### 场景五：应用运行状态同步

Controller 监听 Deployment 状态变化，获取当前可用副本数，并同步更新 App.Status，使用户能够查询应用的真实运行状态。

# 3. 功能需求

## 3.1 功能总览

| 模块 | 功能 | 优先级 |
|---|---|---|
| 集群资源管理 | Node 信息查询 | P0 |
| 集群资源管理 | Pod 信息查询 | P0 |
| 应用管理 | 创建应用 | P0 |
| 应用管理 | 查询应用列表 | P0 |
| 应用管理 | 查询应用详情 | P0 |
| 应用管理 | 应用扩缩容 | P0 |
| 应用管理 | 删除应用 | P0 |
| 应用管理 | 环境变量配置 | P0 |
| 应用管理 | CPU、Memory 资源配置 | P0 |
| 自动化控制 | App CRD 定义 | P0 |
| 自动化控制 | App Controller | P0 |
| 自动化控制 | Deployment 反向监听 | P0 |
| 自动化控制 | Service 反向监听 | P0 |
| 自动化控制 | Reconcile 状态协调 | P0 |
| 状态管理 | App Status 同步 | P0 |
| 容器化部署 | Docker 镜像构建 | P0 |
| 容器化部署 | Kubernetes 部署 | P0 |
| 运维辅助 | Pod 日志查看 | P1 |
| 运维辅助 | Kubernetes Event 查询 | P1 |
| 资源监控 | 实际 CPU、Memory 使用量 | P2 |

P0 是 MVP 必须完成的功能；P1 是有余力时增加的功能；P2 不纳入本次开发范围。

## 3.2 集群资源管理模块

### 3.2.1 Node 信息查询

**功能描述：**

通过 Kubernetes API 获取当前集群中的节点信息。

**展示字段：**

- 节点名称；
- 节点状态；
- 节点创建时间；
- Kubernetes 版本；
- CPU 容量；
- Memory 容量；
- CPU 可分配资源；
- Memory 可分配资源。

**功能要求：**

1. 支持查询集群全部 Node。
2. 支持识别 Ready、NotReady 等节点状态。
3. 支持展示节点的 CPU、Memory Capacity 和 Allocatable。
4. 查询失败时返回明确错误信息。

说明：本项目只负责查询 Node，不实现节点注册、加入集群或创建节点的能力。

### 3.2.2 Pod 信息查询

**功能描述：**

获取 Kubernetes 集群中指定 Namespace 的 Pod 信息。

**展示字段：**

- Pod 名称；
- 所属 Namespace；
- Pod IP；
- 所属 Node；
- Pod 状态；
- 重启次数；
- 创建时间。

**功能要求：**

1. 支持查询指定 Namespace 下的 Pod。
2. 支持根据 Pod 名称进行简单过滤。
3. 展示 Pod 当前运行状态。
4. 返回 Pod 基础运行信息。

## 3.3 应用管理模块

### 3.3.1 创建应用

**功能描述：**

用户通过 HTTP API 提交应用配置，平台创建对应的 App 自定义资源。

**输入参数：**

| 参数 | 类型 | 必填 | 说明 |
|---|---|---|---|
| name | string | 是 | 应用名称 |
| image | string | 是 | Docker 镜像地址 |
| replicas | int32 | 否 | 期望副本数，默认 1 |
| port | int32 | 是 | 容器端口 |
| env | EnvVar[] | 否 | 环境变量列表 |
| resources | ResourceRequirements | 否 | CPU、Memory 请求和限制 |

**业务流程：**

1. 接收用户创建请求。
2. 校验 Namespace、应用名称、镜像、端口及资源配置。
3. 检查 Kubernetes 集群连接状态。
4. 创建 App 自定义资源。
5. 返回资源创建结果。
6. Controller 监听 App 资源变化。
7. Controller 根据 App.Spec 创建 Deployment 和 Service。
8. Controller 持续同步应用运行状态。

注意：创建 App 成功只表示自定义资源已经提交成功，不代表 Deployment 和 Pod 已经运行成功。应用最终状态通过 App.Status 体现。

### 3.3.2 应用列表

展示指定 Namespace 下的 App 资源。

展示字段：

- 应用名称；
- 镜像地址；
- 期望副本数；
- 已就绪副本数；
- 应用运行状态；
- 创建时间。

### 3.3.3 应用详情

查询指定应用的详细信息，包括：

- 应用名称；
- Namespace；
- 镜像地址；
- 环境变量；
- 资源配置；
- 期望副本数；
- 实际就绪副本数；
- 对应 Deployment；
- 对应 Service；
- 应用运行状态；
- 最近一次状态说明。

### 3.3.4 应用扩缩容

用户提交新的副本数量。

**业务流程：**

1. 接收扩缩容请求。
2. 校验副本数量是否合法。
3. 获取对应 App 资源。
4. 更新 App.Spec.Replicas。
5. Controller 监听到 App Spec 变化。
6. Controller 调整 Deployment 的副本数。
7. Kubernetes 控制器协调实际 Pod 数量。
8. App Controller 根据 Deployment 状态更新 App.Status。

### 3.3.5 删除应用

用户发起删除请求后，平台删除 App 自定义资源。

App 创建的 Deployment 和 Service 通过 OwnerReference 与 App 建立从属关系。

删除 App 后，Kubernetes 垃圾回收机制负责清理对应的从属资源。

# 4. 核心资源设计：App CRD

## 4.1 设计目的

KubePilot 使用 App 自定义资源，将 Kubernetes 原生的 Deployment、Service 等资源封装为更加符合应用管理场景的抽象。

用户只需要定义应用期望状态，而不需要直接管理底层资源。

## 4.2 App Spec 设计

App 资源示例：

```yaml
apiVersion: apps.kubepilot.io/v1alpha1
kind: App
metadata:
  name: feed-service
  namespace: default
spec:
  image: feed-service:v1
  replicas: 3
  port: 8080
  env:
    - name: MYSQL_HOST
      value: mysql.default.svc.cluster.local
    - name: REDIS_HOST
      value: redis.default.svc.cluster.local
    - name: RABBITMQ_HOST
      value: rabbitmq.default.svc.cluster.local
    - name: MYSQL_PASSWORD
      valueFrom:
        secretKeyRef:
          name: feed-secrets
          key: mysql-password
  resources:
    requests:
      cpu: 100m
      memory: 128Mi
    limits:
      cpu: 500m
      memory: 512Mi
```

### Spec 字段定义

| 字段 | Go 类型 | 说明 |
|---|---|---|
| image | string | 应用镜像 |
| replicas | int32 | 期望副本数量 |
| port | int32 | 容器端口 |
| env | []corev1.EnvVar | 环境变量 |
| resources | corev1.ResourceRequirements | 容器 CPU、Memory 资源配置 |

### 4.2.1 环境变量设计

使用 Kubernetes 原生 `corev1.EnvVar` 类型。

支持：

- 普通环境变量；
- Value；
- ValueFrom；
- SecretKeyRef；
- ConfigMapKeyRef。

主要用途是为 Feed 流服务注入 MySQL、Redis、RabbitMQ 等依赖服务的连接配置。

**安全要求：**

数据库密码、消息队列密码等敏感信息不允许直接明文写入 App CRD。

应使用 Kubernetes Secret，并通过 SecretKeyRef 引用对应密钥。

注意：环境变量只负责传递连接配置，不负责自动部署 MySQL、Redis 和 RabbitMQ。实际运行 Feed 服务前，必须确保这些依赖服务已经部署并且网络可达。

### 4.2.2 CPU、Memory 资源配置

使用 Kubernetes 原生 `corev1.ResourceRequirements`。

支持：

- CPU Requests；
- CPU Limits；
- Memory Requests；
- Memory Limits。

默认配置：

| 资源 | Requests | Limits |
|---|---|---|
| CPU | 100m | 500m |
| Memory | 128Mi | 512Mi |

**默认策略：**

1. 用户未指定 resources 时，Controller 使用上述默认值。
2. 用户只指定部分资源时，未指定的 CPU、Memory 字段使用对应默认值。
3. 用户指定完整资源时，优先使用用户配置。
4. 校验 Limits 不小于 Requests。
5. 资源配置不合法时，通过 App Status 反馈异常原因，不应持续执行无意义的资源更新。

默认值在 Controller 的资源规范化逻辑中统一处理，用户的 App.Spec 保留原始配置。

## 4.3 App Status 设计

Status 用于记录 Controller 观察到的应用实际运行状态。

| 字段 | 类型 | 说明 |
|---|---|---|
| phase | string | 应用整体状态 |
| observedGeneration | int64 | 已处理的 App 资源版本 |
| desiredReplicas | int32 | 期望副本数量 |
| readyReplicas | int32 | 已就绪副本数量 |
| availableReplicas | int32 | 可用副本数量 |
| conditions | []metav1.Condition | 应用状态条件 |

状态定义：

| 状态 | 含义 |
|---|---|
| Pending | 资源尚未完成部署 |
| Running | 应用达到期望运行状态 |
| Degraded | 应用部分异常，未达到期望副本数 |
| Failed | 遇到无法正常完成的配置或运行问题 |

状态判定示例：

- Deployment 尚未创建：Pending。
- Deployment 已创建，但 Pod 尚未就绪：Pending。
- 就绪副本小于期望副本：Degraded。
- 就绪副本等于期望副本且 Service 正常：Running。
- 遇到不可恢复的配置问题：Failed。

状态同步时需要避免不必要的 Status 更新，只有实际状态发生变化时才提交更新。

# 5. 系统架构设计

## 5.1 架构原则

本项目采用：

**逻辑分模块、物理单进程部署。**

系统将 Gin API 和 Kubernetes Controller 分别封装在独立模块中，但最终编译为同一个 Go 二进制程序。

在 main.go 中通过两个主要 Goroutine 分别启动：

1. Gin HTTP Server。
2. controller-runtime Manager。

两个模块共用同一个 Manager 提供的 Kubernetes Client 和缓存体系。

这样可以：

- 避免拆分多个服务带来的联调成本。
- 共用 Kubernetes Client。
- 共用 Manager 管理的缓存。
- 只需要构建一个 Docker 镜像。
- 只需要维护一套 KubePilot Deployment 和 RBAC。
- 降低 MVP 的部署复杂度。

## 5.2 唯一 Controller 技术路线

**本项目唯一采用 Kubebuilder + controller-runtime。**

不采用手动使用 client-go Informer + WorkQueue 编写 Controller 的路线，也不维护第二套控制器实现。

### 技术选型原因

controller-runtime 建立在 Kubernetes client-go 等基础组件之上，提供了更高层的控制器开发抽象。

结合 Kubebuilder 脚手架，可以减少大量重复的工程样板代码。

主要收益：

1. 自动生成标准项目结构。
2. 自动生成 CRD YAML。
3. 自动生成 DeepCopy 方法。
4. 根据 RBAC 标记生成 RBAC 权限清单。
5. 提供标准 Manager 和 Controller 生命周期管理。
6. 提供标准 Reconcile 接口。
7. 提供 Builder、For、Owns 等资源事件监听机制。

### 代码生成规范

通过以下命令生成对应文件：

```bash
# 生成 DeepCopy 代码
make generate

# 生成 CRD、RBAC 等 Kubernetes 配置清单
make manifests
```

说明：

- CRD 结构根据 Go API 类型和 Kubebuilder 标记生成。
- DeepCopy 实现由 controller-gen 自动生成。
- RBAC 规则需要开发者在 Controller 中使用 `+kubebuilder:rbac` 标记声明，再通过 `make manifests` 生成。
- Reconcile 中实际的业务协调逻辑仍由开发者实现。

## 5.3 单进程双协程架构

### 总体架构

```text
                 KubePilot 单一 Go 二进制
+--------------------------------------------------+
|                                                  |
|                  main.go                         |
|                                                  |
|       +----------------+   +----------------+    |
|       | Gin API Server |   | Controller     |    |
|       |                |   | Manager        |    |
|       | Goroutine 1    |   | Goroutine 2    |    |
|       +-------+--------+   +--------+-------+    |
|               |                     |            |
|               +----------+----------+            |
|                          |                       |
|               Shared Kubernetes Client           |
|                          |                       |
|               Shared Manager Cache               |
|                                                  |
+--------------------------+-----------------------+
                           |
                           v
                  Kubernetes API Server
                           |
              +------------+------------+
              |                         |
              v                         v
          App CRD                  Core Resources
              |                  Deployment / Service
              |
              v
       App Controller
```

### 组件职责

**Gin API Server：**

- 处理 HTTP 请求；
- 校验用户参数；
- 查询 Node、Pod；
- 创建和修改 App CRD；
- 查询 App Status；
- 返回统一 JSON 响应。

**Controller Manager：**

- 管理自定义 Controller；
- 启动和管理资源 Watch；
- 管理共享缓存；
- 调用 Reconcile；
- 管理控制器运行生命周期。

**共享 Kubernetes Client：**

API 和 Controller 使用 Manager 提供的同一个 `client.Client` 实例。

该 Client 通过 Manager 管理的缓存完成常规读取，通过 Kubernetes API Server 执行资源写入。

说明：缓存读取具有最终一致性，API 查询到的数据可能短暂滞后于 API Server 的最新状态。

## 5.4 main.go 启动流程

启动顺序：

1. 创建 Kubernetes Scheme。
2. 注册核心资源类型，包括 corev1、appsv1。
3. 注册 KubePilot 自定义 App 资源类型。
4. 创建 controller-runtime Manager。
5. 注册 App Controller。
6. 获取 Manager 提供的共享 Client。
7. 初始化 Gin API Server，并注入共享 Client。
8. 创建统一的根 Context。
9. 启动 Manager Goroutine。
10. 等待缓存完成同步。
11. 启动 Gin Server Goroutine。
12. 监听系统退出信号，执行优雅关闭。

伪代码：

```go
func main() {
    // 1. 注册 Scheme
    scheme := runtime.NewScheme()
    _ = corev1.AddToScheme(scheme)
    _ = appsv1.AddToScheme(scheme)
    _ = appsv1alpha1.AddToScheme(scheme)

    // 2. 创建 Manager
    mgr, err := ctrl.NewManager(
        ctrl.GetConfigOrDie(),
        ctrl.Options{
            Scheme: scheme,
        },
    )
    if err != nil {
        panic(err)
    }

    // 3. 注册 Controller
    if err := (&AppReconciler{
        Client: mgr.GetClient(),
        Scheme: mgr.GetScheme(),
    }).SetupWithManager(mgr); err != nil {
        panic(err)
    }

    // 4. 创建共享 API Server
    apiServer := NewAPIServer(mgr.GetClient())

    // 5. 创建统一根 Context
    ctx := context.Background()

    // 6. 启动 Manager
    // 由 Goroutine 负责 Manager 生命周期

    // 7. 等待 Cache 同步完成

    // 8. 启动 Gin Server
    // 由另一个 Goroutine 负责 HTTP 生命周期

    // 9. 接收退出信号并优雅关闭
}
```

以上为结构示意，实际实现必须补充：

- signal.NotifyContext；
- Manager 启动错误处理；
- Cache 同步等待；
- HTTP Server.Shutdown；
- 超时退出处理；
- 两个运行组件的错误传播。

**生命周期要求：**

- Manager 未启动完成前，API 的 Readiness 不应标记为就绪。
- Manager 异常退出时，应触发整个进程退出流程。
- 收到 SIGTERM 或 SIGINT 时，Gin 和 Manager 使用统一的退出 Context。
- 不允许 HTTP Server 或 Manager 出现单方面退出后，进程仍假装正常运行。

MVP 阶段采用单副本 Deployment，暂不实现多副本 Leader Election。后续扩展为多副本部署时，必须启用 Controller Leader Election，避免多个实例同时运行同一套 Controller。

## 5.5 Controller 事件监听设计

本项目采用 controller-runtime Builder 模式注册资源监听。

**这是本项目非常关键的架构设计。**

不能只监听 App，因为 App 创建后，下游 Deployment 或 Service 仍可能发生变化。

### 5.5.1 监听范围

Controller 需要监听三种资源：

| 资源 | 监听方式 | 作用 |
|---|---|---|
| App | For | 监听应用期望状态变化 |
| Deployment | Owns | 监听下游 Deployment 变化 |
| Service | Owns | 监听下游 Service 变化 |

注册结构：

```go
func (r *AppReconciler) SetupWithManager(
    mgr ctrl.Manager,
) error {
    return ctrl.NewControllerManagedBy(mgr).
        For(&appsv1alpha1.App{}).
        Owns(&appsv1.Deployment{}).
        Owns(&corev1.Service{}).
        Complete(r)
}
```

### 5.5.2 App 主资源监听

当 App 发生以下事件时触发 Reconcile：

- 创建；
- Spec 更新；
- 删除。

Controller 根据 App 的期望状态协调下游资源。

### 5.5.3 Deployment 反向监听

**问题场景：**

App 创建之后，Deployment 已经正常运行。

突然有人通过 kubectl 手动删除对应 Deployment。

如果 Controller 只监听 App，那么 App 本身没有变化，Controller 不会主动重新执行协调逻辑，下游 Deployment 就可能一直处于缺失状态。

**解决方案：**

使用：

```go
Owns(&appsv1.Deployment{})
```

当 Controller 观察到由 App 所拥有的 Deployment 发生创建、更新或删除等事件时，controller-runtime 会根据 OwnerReference 找到对应的 App，并将其重新加入 Reconcile 队列。

这样就能够实现：

- Deployment 被删除后自动重建；
- Deployment 配置被修改后自动协调；
- Deployment 就绪副本变化后重新同步 App.Status；
- Deployment 状态发生异常后重新执行状态协调。

特别是 Pod 异常退出的场景：

1. Pod 出现异常。
2. Deployment 控制器发现实际可用副本数发生变化。
3. Deployment Status 随之更新。
4. App Controller 通过 Deployment Watch 接收到更新事件。
5. 触发 Reconcile。
6. App.Status 同步为对应的 Pending 或 Degraded 状态。

### 5.5.4 Service 反向监听

使用：

```go
Owns(&corev1.Service{})
```

当对应 Service 被手动删除或修改时，Controller 会根据 OwnerReference 找到所属 App，重新触发 Reconcile。

从而实现：

- Service 丢失后自动重建；
- Service 配置偏离期望状态后自动修复；
- App 与 Service 的资源关系保持一致。

### 5.5.5 OwnerReference 设计

Owns 监听正确工作的前提是为下游资源设置 Controller OwnerReference。

创建 Deployment 时：

```go
if err := controllerutil.SetControllerReference(
    app,
    deployment,
    r.Scheme,
); err != nil {
    return ctrl.Result{}, err
}
```

创建 Service 时同样设置对应的 OwnerReference。

OwnerReference 主要解决两个问题：

1. 告诉 Kubernetes 哪个 App 是 Deployment 或 Service 的控制者。
2. 让 controller-runtime 能够在子资源发生变化时找到对应的父资源并触发 Reconcile。

同时，OwnerReference 还支持 Kubernetes 垃圾回收机制，在删除 App 时清理其关联资源。

**注意：** Deployment 与 Service 的 OwnerReference 都必须正确设置。不能只创建资源而忘记关联关系。

### 5.5.6 Watch 实现注意事项

- 不应使用会过滤 Deployment 状态更新的 Predicate，否则可能丢失 ReadyReplicas 变化事件。
- 子资源事件必须能够正确映射到所属 App。
- Reconcile 应通过最新资源状态进行判断，而不是依赖事件对象中的旧数据。
- 删除事件到达后，如果子资源已经不存在，应正确处理 NotFound。
- 子资源被重复创建时，不应造成重复资源或反复无意义更新。

Pod Watch 暂不列为 MVP 必须功能。首版通过 Deployment Status 感知副本运行情况。

## 5.6 Reconcile 核心流程

Reconcile 是整个项目最重要的业务逻辑。

### 核心目标

让 Deployment 和 Service 的实际配置逐渐达到 App.Spec 所描述的期望状态，并持续更新 App.Status。

### 处理流程

1. 根据 namespace/name 获取 App。
2. 如果 App 已不存在，正常结束协调。
3. 校验 App.Spec 配置。
4. 规范化资源配置，为未指定资源补充默认值。
5. 检查 Deployment 是否存在。
6. 不存在则创建 Deployment。
7. 存在但配置不一致则更新 Deployment。
8. 检查 Service 是否存在。
9. 不存在则创建 Service。
10. 存在但配置不一致则协调 Service。
11. 获取 Deployment 最新运行状态。
12. 根据 ReadyReplicas 等信息计算 App.Phase。
13. 更新 App.Status。
14. 如果遇到暂时性错误，则交由 controller-runtime 的重试机制重新协调。

### Reconcile 核心原则

**1. 幂等性**

多次处理相同的 App 资源，不应产生重复的 Deployment 或 Service。

**2. 最终一致性**

期望状态与实际状态不一致时，通过持续协调让两者最终达到一致。

**3. 错误重试**

不自行维护一套重复的 Worker 任务队列。使用 controller-runtime 自带的调谐和错误重试机制。

**4. 状态同步**

App.Spec 表示期望状态，App.Status 表示观察到的实际状态。

**5. 减少无效更新**

只有配置真正发生变化时才更新下游资源；只有 Status 真正变化时才提交 Status 更新，避免产生无意义的循环事件。

**6. 资源生命周期管理**

创建下游资源时设置 OwnerReference；删除 App 时由 Kubernetes 垃圾回收机制管理关联资源。

## 5.7 Deployment 与 Service 设计

### Deployment

由 App Controller 根据 App.Spec 创建或更新。

需要同步的配置：

- 镜像地址；
- 副本数量；
- 容器端口；
- 环境变量；
- CPU Requests；
- Memory Requests；
- CPU Limits；
- Memory Limits；
- 标签和选择器。

### Service

由 App Controller 根据 App.Spec 创建或更新。

首版采用 ClusterIP 类型。

配置：

- Service Port；
- TargetPort；
- Selector；
- 对应应用标签。

更新 Service 时要保留 Kubernetes 分配的 ClusterIP 等不可随意修改的字段，避免因直接覆盖整个对象而触发不可变字段错误。

# 6. RESTful API 接口设计

## 6.1 接口设计原则

本项目采用 Kubernetes 风格的 Namespace 路径设计。

**所有命名空间作用域的 App 和 Pod 接口，统一将 Namespace 放入 URL 路径，不在 JSON Body 中重复传递 Namespace。**

基础路径：

`/api/v1`

## 6.2 集群资源接口

| 方法 | 路径 | 功能 |
|---|---|---|
| GET | /api/v1/nodes | 查询全部 Node |
| GET | /api/v1/namespaces/:namespace/pods | 查询指定 Namespace 的 Pod |

## 6.3 应用管理接口

| 方法 | 路径 | 功能 |
|---|---|---|
| POST | /api/v1/namespaces/:namespace/apps | 创建应用 |
| GET | /api/v1/namespaces/:namespace/apps | 查询应用列表 |
| GET | /api/v1/namespaces/:namespace/apps/:name | 查询应用详情 |
| PATCH | /api/v1/namespaces/:namespace/apps/:name/scale | 修改应用副本数 |
| DELETE | /api/v1/namespaces/:namespace/apps/:name | 删除应用 |

Namespace 统一通过路径参数获取。

## 6.4 创建应用请求

```http
POST /api/v1/namespaces/default/apps
Content-Type: application/json
```

```json
{
  "name": "feed-service",
  "image": "feed-service:v1",
  "replicas": 3,
  "port": 8080,
  "env": [
    {
      "name": "MYSQL_HOST",
      "value": "mysql.default.svc.cluster.local"
    },
    {
      "name": "MYSQL_PASSWORD",
      "valueFrom": {
        "secretKeyRef": {
          "name": "feed-secrets",
          "key": "mysql-password"
        }
      }
    }
  ],
  "resources": {
    "requests": {
      "cpu": "100m",
      "memory": "128Mi"
    },
    "limits": {
      "cpu": "500m",
      "memory": "512Mi"
    }
  }
}
```

## 6.5 扩缩容请求

```http
PATCH /api/v1/namespaces/default/apps/feed-service/scale
Content-Type: application/json
```

```json
{
  "replicas": 5
}
```

## 6.6 统一响应格式

```json
{
  "code": 0,
  "message": "success",
  "data": {}
}
```

错误响应需要提供合理的 HTTP 状态码及错误信息。

建议：

| HTTP 状态码 | 场景 |
|---|---|
| 200 | 查询或修改成功 |
| 202 | App 资源已提交，等待 Controller 协调 |
| 400 | 参数错误 |
| 404 | 资源不存在 |
| 409 | 资源冲突 |
| 500 | 服务内部错误 |
| 503 | Kubernetes API 不可用 |

创建 App 接口返回 202，明确区分资源创建成功和应用部署完成。

# 7. 权限与配置管理

## 7.1 RBAC 权限

KubePilot 运行时使用专用 ServiceAccount。

权限遵循最小权限原则。

需要的主要权限包括：

| API Group | 资源 | 权限 |
|---|---|---|
| apps.kubepilot.io | apps | get、list、watch、create、update、patch、delete |
| apps.kubepilot.io | apps/status | get、update、patch |
| apps | deployments | get、list、watch、create、update、patch、delete |
| core | services | get、list、watch、create、update、patch、delete |
| core | nodes | get、list、watch |
| core | pods | get、list、watch |

根据实际代码中使用的 API 操作进一步收紧权限。

由于 Node 是集群级资源，同时 MVP 支持多个 Namespace，因此需要通过 ClusterRole 和 ClusterRoleBinding 配置相应权限。

RBAC 规则通过 Kubebuilder 标记声明并使用 `make manifests` 生成，不手工维护两套不一致的权限定义。

## 7.2 配置管理

以下配置应支持通过环境变量或配置文件提供：

- HTTP 服务监听地址；
- Kubernetes 运行配置；
- 日志级别；
- 默认 CPU Requests；
- 默认 CPU Limits；
- 默认 Memory Requests；
- 默认 Memory Limits。

集群内运行时优先使用 ServiceAccount 和 InClusterConfig。

本地运行时可以使用开发环境 kubeconfig，但不能将 kubeconfig 提交到 Git 仓库或写入正式镜像。

## 7.3 健康检查

首版提供：

- `/healthz`：进程健康检查；
- `/readyz`：Manager 和缓存完成初始化后的就绪检查。

Controller Manager 缓存尚未完成同步时，Ready 状态不能标记为正常。

# 8. Docker 化与 Kubernetes 部署

## 8.1 Feed 服务容器化

选择视频 Feed 项目中的一个 Go 服务进行容器化。

完成：

1. 编写 Dockerfile。
2. 构建 Go 服务镜像。
3. 确认容器可以正常运行。
4. 确认服务监听地址和端口正确。
5. 配置应用所需环境变量。
6. 确认 MySQL、Redis、RabbitMQ 等依赖服务从 Pod 网络中可以访问。

环境变量用于注入依赖地址和连接参数，依赖服务本身需要预先可用。

## 8.2 KubePilot 自身部署

KubePilot 采用单个二进制程序，构建一个 Docker 镜像。

部署时只需要：

- Namespace；
- ServiceAccount；
- ClusterRole；
- ClusterRoleBinding；
- Deployment；
- ClusterIP Service。

MVP 阶段 KubePilot 只部署一个副本。

API Server 和 Controller Manager 在该 Pod 中运行，共享同一个进程和 Kubernetes Manager。

## 8.3 整体部署验证

最终需要验证：

1. KubePilot 能够连接 Kubernetes 集群。
2. Gin API 可以访问。
3. Manager 和 Controller 正常启动。
4. API 可以创建 App。
5. Controller 可以自动创建 Deployment 和 Service。
6. Feed Go 服务能在 Kubernetes 中运行。
7. 修改 App.Spec.Replicas 后 Deployment 自动扩缩容。
8. 手动删除 Deployment 后 Controller 自动重建。
9. 手动删除 Service 后 Controller 自动重建。
10. Deployment ReadyReplicas 发生变化时 App.Status 能够更新。

# 9. 项目结构设计

建议采用以下项目结构，并尽量保留 Kubebuilder 生成的标准目录和 Makefile。

```text
kubepilot/
├── api/
│   └── v1alpha1/
│       ├── app_types.go
│       ├── groupversion_info.go
│       └── zz_generated.deepcopy.go
│
├── cmd/
│   └── main.go
│
├── internal/
│   ├── api/
│   │   ├── server.go
│   │   ├── router.go
│   │   ├── handler/
│   │   └── dto/
│   │
│   ├── controller/
│   │   └── app_controller.go
│   │
│   └── service/
│       ├── app_service.go
│       └── cluster_service.go
│
├── config/
│   ├── crd/
│   │   └── bases/
│   ├── rbac/
│   ├── manager/
│   └── samples/
│
├── Dockerfile
├── Makefile
├── PROJECT
├── go.mod
└── README.md
```

目录职责：

- `api/v1alpha1`：自定义 App API 类型和 Status 定义。
- `cmd`：程序入口，负责 Manager 和 Gin Server 的统一初始化。
- `internal/api`：HTTP 路由、Handler、请求和响应结构。
- `internal/service`：业务逻辑和资源操作封装。
- `internal/controller`：Reconcile 实现与资源监听。
- `config/crd`：自动生成的 CRD YAML。
- `config/rbac`：自动生成的 RBAC 配置。
- `config/manager`：KubePilot 的 Kubernetes 部署配置。

# 10. 开发计划与里程碑

目标周期：14 天。

| 阶段 | 时间 | 主要任务 | 阶段成果 |
|---|---|---|---|
| 第一阶段 | 第 1～2 天 | Docker、kind、Kubebuilder 项目初始化 | 本地集群和项目骨架可运行 |
| 第二阶段 | 第 3～4 天 | App 类型定义、CRD、DeepCopy、RBAC 生成 | App CRD 可安装 |
| 第三阶段 | 第 5～6 天 | Gin API、Node/Pod 查询、App CRUD | 基础管理 API 可用 |
| 第四阶段 | 第 7～9 天 | App Controller、Deployment、Service 管理 | App 能够自动创建下游资源 |
| 第五阶段 | 第 10～11 天 | Owns 监听、Status 同步、资源配置 | 能处理下游资源变化 |
| 第六阶段 | 第 12～14 天 | 单进程联调、Docker 化、异常测试、文档 | 完整 MVP 可演示 |

开发原则：

1. 不先开发完整前端，使用 Postman 或 Apifox 调试 API。
2. 优先跑通 App 到 Deployment、Service 的完整链路。
3. Controller 只实现必要的协调逻辑。
4. 下游资源反向监听必须纳入 P0，不允许因为赶进度而省略。
5. 项目运行稳定后再考虑日志、事件等增强功能。

# 11. MVP 验收标准

## 11.1 基础资源管理

- 能够连接本地 Kubernetes 集群。
- 能够查询 Node。
- 能够查询指定 Namespace 的 Pod。

## 11.2 应用管理

- 能够通过 API 创建 App。
- 能够查询应用列表和详情。
- 能够修改应用副本数量。
- 能够删除应用。
- 能够配置环境变量。
- 能够配置 CPU 和 Memory 资源限制。

## 11.3 Controller

- 使用 Kubebuilder + controller-runtime。
- 能够正确注册 App CRD。
- 能够监听 App 资源变化。
- 能够创建 Deployment 和 Service。
- 能够通过 Reconcile 修复实际资源与期望状态之间的差异。
- 能够通过 Owns 监听 Deployment。
- 能够通过 Owns 监听 Service。
- 能够通过 OwnerReference 找到所属 App。
- 能够同步 App.Status。
- 能够处理重复事件和临时错误。

## 11.4 单进程部署

- Gin API 和 Controller Manager 在同一个二进制程序中运行。
- 通过两个主要 Goroutine 启动两个运行组件。
- 共用一个 Manager Client 和缓存体系。
- 只构建一个 Docker 镜像。
- 使用一个 KubePilot Deployment。
- 使用专用 ServiceAccount 和 RBAC。

## 11.5 异常场景测试

必须完成以下场景：

**测试一：正常创建**

创建 App，验证 Deployment、Service 和 Pod 正常生成。

**测试二：应用扩缩容**

将副本数量从 2 修改为 4，验证 Deployment 自动调整。

**测试三：Deployment 删除恢复**

手动删除对应 Deployment，验证 Controller 自动重建。

**测试四：Service 删除恢复**

手动删除对应 Service，验证 Controller 自动重建。

**测试五：Pod 异常**

让一个 Pod 进入异常或退出状态，验证 Kubernetes 调整 Deployment 状态，Controller 通过 Deployment Watch 更新 App.Status。

**测试六：App 删除**

删除 App，验证关联 Deployment 和 Service 被 Kubernetes 垃圾回收。

**测试七：重复协调**

多次触发相同 App 的 Reconcile，验证不会创建重复资源或产生无意义更新。

# 12. MVP 范围限制

为了保证项目能够在规定时间内完成，V1.1 明确不实现以下功能：

1. 多 Kubernetes 集群统一管理。
2. Kubernetes 集群创建、节点加入与集群升级。
3. 自定义 Kubernetes Scheduler。
4. CNI、CSI 网络和存储插件开发。
5. etcd 内部机制和 Raft 共识算法。
6. GPU、RDMA 资源管理与调度。
7. Volcano 任务队列集成。
8. 复杂多租户与完整权限系统。
9. 完整 Web 前端。
10. Prometheus 监控与复杂告警平台。
11. 独立部署的多个 API 和 Controller 微服务。
12. 自行实现 client-go Informer 和 WorkQueue 控制器框架。

这些内容均不属于当前 MVP 的必要交付范围。

# 13. 项目最终价值

KubePilot 重点体现以下能力：

1. Go 后端开发与 RESTful API 设计。
2. 使用 Kubernetes Client 进行资源管理。
3. 使用 Kubebuilder 和 controller-runtime 开发 Kubernetes Controller。
4. 使用 CRD 扩展 Kubernetes API。
5. 理解 For、Owns、Watch 等事件监听机制。
6. 理解 OwnerReference 与 Kubernetes 垃圾回收机制。
7. 理解 Reconcile、期望状态、实际状态与最终一致性。
8. 理解环境变量、容器资源 Requests/Limits。
9. 理解 Manager、共享 Client 和缓存的使用方式。
10. 具备 Docker 容器化与 Kubernetes 应用部署实践。

**项目最终定位：**

KubePilot 是一个基于 Go、Kubebuilder 和 controller-runtime 开发的轻量级 Kubernetes 应用管理平台。通过自定义 App CRD 抽象应用配置，利用自定义 Controller 监听 App、Deployment 和 Service 的变化，并通过 Reconcile 机制持续协调应用资源的期望状态与实际状态。

平台采用 Gin API 与 Controller Manager 单进程双协程架构，共用 Kubernetes Client 和缓存体系，实现应用管理、资源查询、自动化部署及状态同步。

**项目重点不是简单封装 Kubernetes API，而是通过真实的资源管理场景，展示对 Kubernetes 声明式控制器机制和云原生应用开发流程的理解。**

# 14. 官方技术参考资料

1. Kubebuilder 官方开发指南：  
   https://book.kubebuilder.io/getting-started

2. Kubebuilder CRD 生成机制：  
   https://book.kubebuilder.io/reference/generating-crd

3. Kubebuilder Controller 与 Owns 事件监听：  
   https://book.kubebuilder.io/getting-started.html

4. Controller-gen 代码与配置生成：  
   https://book.kubebuilder.io/reference/controller-gen

5. controller-runtime 官方项目：  
   https://github.com/kubernetes-sigs/controller-runtime

---

**文档结束**
