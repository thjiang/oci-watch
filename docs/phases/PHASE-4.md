# Phase 4 · Wails 桌面客户端

保留 cmd/oci-watch 命令行入口。桌面入口放在 cmd/desktop，内嵌 React + TypeScript 前端，与 CLI 共用根 go.mod 和 internal 下的业务代码。前端通过 Wails 绑定调用 Go 方法，Go 通过事件推送状态，无需独立 REST 服务。

| 步骤 | 工作与验收目标 |
| --- | --- |
| 4.1 | 确定 Wails 版本，整合脚手架，构建桌面入口，保持 CLI 可独立编译和测试 |
| 4.2 | 注册 Go 服务，生成 TypeScript 绑定，用模拟事件验证双向通信和取消订阅 |
| 4.3 | 搭建监控仪表盘，显示运行状态、各 FD 容量、最近查询和错误 |
| 4.4 | 接入 internal/watch，支持开始、暂停、恢复和停止，关闭窗口时取消任务 |
| 4.5 | 从 CLI 抽取历史读写和配置逻辑，接入历史筛选、代理和配置管理 |
| 4.6 | 暂缓打包，先接入 Phase 5 自动创建 |

Phase 4 的监控保持只读。项目最终目标包括发现符合条件的容量后自动创建 October。[后续路线建议](#后续路线建议)按这一目标安排。

## 4.1 · 工程整合（已验收）

选用 Wails v3.1.0，版本和校验值来自本机 Go 模块元数据。初始化时没有 wails3 命令，参照 [Wails 官方入门](https://v3.wails.io/quick-start/first-app/) 手动搭建。前端使用本机有缓存的 Rsbuild 2.3.10、React 19.3.1 和 TypeScript 7.0.2。未引入第二个 Go 模块。

- [桌面入口](../../cmd/desktop/main.go) 使用 desktop 构建标签，嵌入 frontend/dist。普通 go test ./... 和 go build ./... 不覆盖桌面代码。
- [前端入口](../../cmd/desktop/frontend/src/index.tsx) 在 4.1 仅显示本地启动状态。4.4 起手动启动监控会查询 OCI。
- [Makefile](../../Makefile) 先检查 TypeScript 并打包静态资源，再编译 Go。改动前端后需重新构建。

在可访问 Go 模块代理和 npm 仓库的 macOS 环境，从项目根目录运行以下命令。依赖已通过 go mod tidy 补齐，构建使用 -mod=readonly。

```sh
pnpm --dir cmd/desktop/frontend install --frozen-lockfile
make desktop
./bin/oci-watch-desktop
```

4.1 已由用户确认窗口正常打开。4.2 的本地双向通信也已由用户确认通过。

## 4.2 · Go 与 React 双向通信

1. [桌面入口](../../cmd/desktop/main.go) 注册 [Service](../../internal/bridge/service.go)。make frontend 自动运行 go generate ./internal/bridge，从 Go 类型和事件常量生成 Probe 专用的 [TypeScript 绑定](../../cmd/desktop/frontend/src/bindings.ts)。当前生成器只覆盖这个方法。
2. [React](../../cmd/desktop/frontend/src/index.tsx) 加载 Wails 内置的 /wails/runtime.js。[通信测试](../../cmd/desktop/frontend/src/check.ts) 先订阅事件，再调用 Probe。Go 发出模拟事件并返回同一个序号。
3. 事件和返回值可以按任意顺序到达。只有两者序号都匹配才显示成功。完成、调用失败、等待超过 5 秒、重新测试或卸载时释放监听，忽略迟到的结果。

验收时关闭旧窗口，执行 ./bin/oci-watch-desktop。展开右上角「通信诊断」，确认显示「双向通信正常 · 已取消订阅」，连续点击「重新测试」后序号递增，最终只显示最新一轮。此阶段不访问 OCI。

离线检查使用 Node 24 和 Go，先构建以生成内嵌资源。

```sh
make desktop
node --test cmd/desktop/frontend/*.test.mjs
go test -tags desktop ./...
go vet -tags desktop ./...
```

本机 macOS 链接器仍提示部分目标文件的部署版本高于 11.0。构建通过，低版本兼容性待 4.6 验证。

## 4.3 · 监控仪表盘

4.3 使用本地模拟数据。4.4 移除了演示计时器，保留状态、故障域卡片、最近 24 轮趋势、运行日志和通信诊断。

## 4.4 · 只读容量监控

从项目根目录运行 `./bin/oci-watch-desktop`。窗口打开后默认空闲。「通信诊断」只做本地测试。账户所有者点击「开始监控」后才会读取配置并访问 OCI。

- 与 CLI 共用 [凭证检查](../../internal/ociconfig/config.go) 和东京 AD-1 的 VM.Standard.A1.Flex（2 OCPUs、12 GB）。默认使用 ./config/config，支持 OCI_CONFIG_FILE，默认继承启动进程的代理环境。凭证冲突排查见 [README](README.md)。
- 首轮立即查询，正常每轮完成后默认等待 60 秒。错误退避、暂停取消、恢复等待和失败停止规则见 [Phase 2](PHASE-2.md)。日志中的等待时间是事件产生时的计划值。不会创建实例或发送外部通知，历史默认不落盘。
- [Go 服务](../../internal/bridge/monitor.go) 限制同一时间只有一个任务，推送最近 100 条事件。关闭窗口时取消并等待请求退出。停止后保留最后快照，再次启动时清空。配置错误不计轮次。
- [前端](../../cmd/desktop/frontend/src/monitor.ts) 先订阅再读取快照，按版本号忽略迟到的状态。卡片按实际 FD 名称匹配，数量未知显示横线。失败轮次不沿用上次可用数量。新增可用 FD 显示在日志里。

账户所有者可手动检查首轮结果、暂停后轮数保持不变、恢复后按计划继续、停止后保留最后结果。离线测试沿用 4.2 命令，另可运行 `go test -race ./internal/bridge ./internal/watch`。自动化测试使用模拟查询。

## 4.5 · 倒计时、任务设置与历史

- 「距下轮查询」按照 Go 调度器在 sample 和 resumed 事件中发送的 nextAt（Unix 毫秒）计算。出现限流时包含退避和随机延迟。暂停期间保留原定时点，恢复时若已到期则立即查询。到点显示「查询中」，停止后显示横线。前端计时器只刷新显示。
- 开始前可修改基础间隔（1 至 86400 整秒，默认 60 秒），选择继承环境、直连或自定义代理。Clash 示例为 http://127.0.0.1:7897，请按实际端口填写。支持 http、https、socks5、socks5h，不接受账号密码。直连只关闭 SDK 的 HTTP 代理，无法绕过系统 TUN。设置只影响本次任务，运行或暂停时需先停止才能修改，退出应用后恢复默认值。
- 「保存历史」默认关闭。开启后每个成功初始化的任务创建独立 NDJSON 文件，记录脱敏事件。macOS 默认目录为 `~/Library/Application Support/oci-watch/history/`，Windows 为 `%AppData%\oci-watch\history`。文件不自动轮转，写入失败时停止任务。
- 「历史记录」按文件回看，汇总全文件的总轮次、可用轮次和失败轮次，按时间倒序显示最近 100 条匹配采样。选择「仅看可用」包含连续可用轮次。查看当前任务时点「刷新」获取最新结果，不会产生额外 OCI 查询。桌面端只列出专用目录下符合命名规则的文件，其他文件仍可用 CLI history 读取。
- [历史解析](../../internal/history/read.go) 由桌面和 CLI 共用。[代理配置](../../internal/capacity/proxy.go) 在每次启动时为新建的 Identity、Compute 客户端设置传输策略，保留 SDK 的 TLS 配置刷新机制。

## 4.6 · 分发计划

开发阶段从项目根目录运行二进制。计划为 macOS 提供可双击的 .app 和用于分发的 .dmg，为 Windows 提供 .exe。打包时需要解决双击启动后的凭证定位，避免依赖终端工作目录。安装包不得包含个人配置、密钥或历史数据。

## 后续路线建议

用户已明确自动创建 October 是核心需求。[Phase 5](PHASE-5.md) 已进入调试，[Phase 6](PHASE-6.md) 已实现，[Phase 7](PHASE-7.md) 完成稳定性与桌面打包，多任务留待后续版本。

- **Phase 5 · 自动创建 October**。复用 Phase 0 目标和 Phase 1 预检。用户预先确认目标、子网、两把公钥和允许的费用范围并启用后，在目标 FD 出现可用主机容量时自动提交创建，无需临时点击。不得静默更换镜像、降档或扩大费用授权。容量报告不代表账户配额或免费资格。
- **Phase 6 · 后台运行与通知**。加入托盘、配置持久化、任务恢复和创建结果通知。恢复时先核对已有资源和未完成请求，避免重复创建。
- **后续 · 多任务**。扩展多区域、规格和账户，隔离各任务的创建授权，完善统计与分发。

Phase 5 验收需覆盖容量在提交前耗尽、请求超时且结果不明、进程重启和已存在目标实例。结果不明时先核对，避免重复提交。确认创建成功后停止该任务，核验实例名、规格、双栈地址、引导卷容量与性能并报告结果。
