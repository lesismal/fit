# 038：模块的代码只随模块链接

[English](038-optional-modules-link-alone.md) | [简体中文](038-optional-modules-link-alone.zh-CN.md)

状态：提议（2026-12-02），待用户审定。规划见[开发计划](../dev-plan.zh-CN.md)的 I244。

## 背景

fit 的每个模块都是在 `init` 里注册自己的包，`main` 包（或 `fit build -with/-without`）选择 import 哪些模块。
但 `cli` 包，以及经由它的 `admin` 包，为了 Admin API 端点、指标、控制台接线以及 `fit bt`、`fit sync`、
`fit media-token`，直接 import 了 BitTorrent 客户端和 tracker、sync、媒体库、media_auth、流媒体频道、
vod/websockify/mediatokens handler、cache 中间件和 AI 助手。只 import `handler/static` 和 `handler/proxy`
的 `main` 仍链接了它们全部：39 MB，全量 56 MB。

## 决定

1. **`cli` 和 `admin` 不 import 任何可选包。** 可选包指 `modules/standard`、`app/standard`、
   `provider/standard` import 的包及其子包（角色框架 `app` 除外），以及 AI 助手。`cli` 的
   `TestNoOptionalDeps` 用 `go list -deps` 检查。
2. **模块所需的东西由模块自己的包注册**，注册表在 `module` 包，不 import 任何可选包：
   - `module.RegisterAdmin`：Admin API 端点和指标。端点的 `Serve` 拿到 `module.AdminHost`（引擎、
     请求体上限、运行中的配置、API 关闭信号、审计日志），无需 `admin` 包。
   - `module.RegisterCommand`：`fit` 的子命令，列在 `fit help` 里。
   - `module.RegisterConfigCheck`：`fit validate` 运行的检查。
   - `module.RegisterDriftCheck`：`GET /config/check` 列出的模块状态与运行中配置的差异，如路由用到却无人持有的缓存 zone。
   - `module.AdminEndpoint.Console` 和 `module.RegisterConsole`：模块在控制台自身连接上服务的内容（流、上传）及其页面需要的源。
   - `module.RegisterAssistant`：控制台的 AI 助手，由 `assistant/attach` 注册，`app/standard` import 它。
   - `module.RegisterConsolePages`：工作台页面，由 `app/workbench` 注册，`app/standard` import 它；构建中没有它时控制台被拒绝。
   - `cli.RegisterRunHook`：包在 `fit run` 中 Admin API 之外启动的部分，如管理其他 fit 的管理端和成员到管理端的连接，
     由 `cluster/clustercli` 注册（它也注册 `fit cluster`），`app/standard` import 它。
3. **端点和命令共用的东西放在不链接可选包的包里**：`module/adminapi`（JSON 应答和错误、
   `max_config_bytes` 内读请求体、控制台用户）和 `cli/adminclient`（`-c`、`-timeout`、TLS、`-json`
   参数，读取 Admin API 地址和 token 的配置，客户端）。
4. **只改结构。** 注册在 `init` 里执行一次；注册表只在 Admin API 启动、抓取 `/metrics`、命令行启动时读取，
   数据路径上的请求不经过它们。模块编译进来时，端点、应答、命令、参数和指标名不变。

## 影响

- 没有某模块的 fit，其 Admin API 路径答 404，命令行不认识它的命令（`fit: unknown command`），
  与工作台隐藏缺失功能页面一致。
- `GET /node` 列出每个注册包的 capability（与 `webdav` 已有的一样），`GET /metrics` 按 capability 顺序写出注册包的指标。
- 代码搬动会改变函数在二进制中的位置；唯一需要的测量是 HttpArena HTTP/1 与前一提交的对比，留给压测任务。
