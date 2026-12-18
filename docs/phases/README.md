# OCI Watch 1.0.0

[Phase 7 · 桌面版安装、配置迁移、恢复与发布](PHASE-7.md) · 使用 `make release` 打包，产物在 `bin/release/1.0.0/`。

**核心目标**是监控东京 A1 主机容量，在用户预先启用自动创建并确认配置和费用边界后，发现符合条件的容量就自动创建一台 October。目标参数见 [Phase 0](PHASE-0.md)，后续计划见 [路线图](PHASE-4.md#后续路线建议)。桌面版默认只读。启用 [自动创建 October](PHASE-5.md) 后会提交真实的创建请求，可能产生费用。CLI 仍只读。

[桌面客户端开发计划](PHASE-4.md) · 4.5 倒计时、代理设置与历史回看。从项目根目录运行 `./bin/oci-watch-desktop`。macOS 关闭窗口后任务继续运行，菜单栏「OCI」可重开或退出。运行中的只读任务下次启动会继续，自动创建需重新授权。详见 [Phase 6](PHASE-6.md)。以下命令适用于 CLI。

[本地历史记录与回看](PHASE-3.md) · 用 `watch --history tokyo.ndjson` 保存到新文件，再用 `go run ./cmd/oci-watch history --available tokyo.ndjson` 离线查看可用轮次。

用 `go run ./cmd/oci-watch watch --interval 60s --count 3` 观察三轮容量。去掉 --count 持续运行。按 p、r、q 并回车暂停、恢复、退出。仅通知，不创建实例。详见 [监控引擎与 Clash 设置](PHASE-2.md)。

[容量查询与 Go 入门](PHASE-0.md) · [October 只读计划与验收](PHASE-1.md)

从项目根目录运行 `go run ./cmd/oci-watch plan` 或 `go run ./cmd/oci-watch plan --json`，只读核对 October 的规格、镜像、网络、启动卷和两把本地 SSH 公钥。`REVIEW` 仍需人工确认费用和挂载支持。下文介绍 `check`。

单次查询东京 VM.Standard.A1.Flex（2 OCPUs、12 GB）的主机容量。不会启动实例、预留容量、判断免费资格或查询配额。

## 本机准备

从仓库根目录运行。使用 Go 1.27.5 和 Oracle 官方 SDK v65.134.0。go.mod 固定依赖版本，go.sum 保存模块校验值。CLI 无需 Node、Wails 或数据库。桌面端依赖见 Phase 4。

由账户所有者自行在 ./config/config 创建纯文本文件。下面都是占位符。key_file 填本机现有 PEM 文件的绝对路径，不要填密钥正文。确保该私钥对应 OCI 用户已登记的 API 公钥。不要提交配置或私钥。

```ini
[DEFAULT]
user=<用户 OCID>
fingerprint=<API 公钥指纹>
tenancy=<租户 OCID>
region=ap-tokyo-1
key_file=<PEM 绝对路径>
```

可设置 OCI_CONFIG_FILE 指向其他配置文件。SDK 的 common.DefaultConfigProvider() 优先查用户主目录的 .oci/config，其次才采用 OCI_CONFIG_FILE。若默认文件存在且与所选路径不同，CLI 会停止。要主动选默认文件，可执行 OCI_CONFIG_FILE="$HOME/.oci/config" go run ./cmd/oci-watch check。为避免混用身份，检测到 ~/.oraclebmc/config 或 OCI 相关 TF_VAR 备用字段也会停止。请勿开启 SDK 调试日志。分享结果前移除完整 AD 前缀和请求 ID。

## 编译与验收

以下命令只构建和执行内存模拟测试，不调用云 API。首次构建可能下载模块。

```sh
go mod verify
go test -count=1 ./...
go vet ./...
go build -o oci-watch ./cmd/oci-watch
GOOS=windows GOARCH=amd64 go build ./...
```

仅由账户所有者手动执行真实查询。每条命令单独发起一次查询，时点不同可能得到不同结果。

```sh
go run ./cmd/oci-watch check
go run ./cmd/oci-watch check --json
```

检查 AD list 是否包含完整东京名称、Shape listed 是否为 true、报告是否逐项覆盖实际 FD。JSON 中检查 availabilityDomains、availabilityDomain、shapeListed、shapeAvailabilities、outcome 和 error。成功时保留报告 request ID（如果服务提供）。二进制退出码 0 表示查询得到业务结果，1 表示发生错误，2 表示用法错误。自动化请解析 outcome，go run 自身可能重新包装退出码。

## 从入口读 Go

1. cmd/oci-watch/main.go 的 main → run 解析参数。context.WithTimeout 给整次查询 45 秒，Ctrl+C 也能取消。defer 在函数返回时释放资源。query 选择凭证并构建客户端，printResult 或 encoding/json 输出。
2. internal/capacity/oci.go 的 NewOCI 用 Tenancy OCID 作为根 compartment，保留显式 compartment 参数。两个客户端都固定到东京。SDK 使用 tenancy、user 和 fingerprint 标识公钥，以 RSA 私钥在本地签名，服务端验证签名并检查 IAM 权限。私钥不随请求发送。创建客户端成功只说明本地初始化完成。
3. internal/capacity/check.go 的 Check 接收 Source 接口。Go 按方法集合隐式满足接口，类似 TypeScript 的结构类型。每步返回值和 error 分开处理，成功的发现结果会保留。
4. Domains → ListAvailabilityDomains 是第一次签名验证。只从响应选取完整 AD。HasShape → ListShapes 按页查找，Faults → ListFaultDomains 获取实际 FD。Report → reportRequest → CreateComputeCapacityReport 一次提交全部 FD，容量报告禁用重试，列表请求仅超时时有限重试。
5. internal/capacity/errors.go 提取服务错误字段，屏蔽敏感消息和 OCID。原始本地异常不直接输出。main_test.go 验证文本，check_test.go 用内存 HTTP 分发器替代真实签名和网络，覆盖 SDK 编解码、分页、状态和错误。
6. internal/capacity/testdata/tokyo.json 将 Cloud Shell 三条记录转为 REST 风格 camelCase，外层 AD、compartment 和时间为虚构测试值。CLI 中的 available-count 对应 REST availableCount、Go AvailableCount *int64。nil 表示缺值，编码为 null，与数值 0 有区别。SDK 使用 *float32，JSON 编码可能写成 2 和 12。之前 400 的根因仍未知。

## 判读

| 结果 | 含义 |
| --- | --- |
| AVAILABLE | 完整报告中至少一个 FD 明确可用，不保证能创建或免费 |
| OUT_OF_HOST_CAPACITY | 所有 FD 明确无容量 |
| HARDWARE_NOT_SUPPORTED | 所有 FD 均不支持该硬件 |
| UNKNOWN | 无明确可用 FD，且状态未知或混合，查看每行原值 |
| SHAPE_NOT_LISTED | 目标 AD 未列出规格，跳过报告 |
| ERROR | 先看 error.operation 和 kind，不能推断无容量 |

CONFIG 检查配置路径、字段及密钥权限。AUTHENTICATION（401）检查签名密钥、用户、指纹和时钟。PERMISSION（403）检查 IAM。FORBIDDEN_OR_NOT_FOUND 无法区分权限与不存在。BAD_REQUEST 检查参数与服务码。THROTTLED（429）稍后手动重试。NETWORK、TIMEOUT、CANCELED 分别对应网络故障、超时、取消。SERVICE 表示其他 OCI 服务错误。SDK 或 UNEXPECTED_RESPONSE 需核对返回结构。缺少或重复 FD 会使整次检查失败。

[官方 Go 请求示例](https://docs.oracle.com/en-us/iaas/tools/go-sdk-examples/latest/core/CreateComputeCapacityReport.go.html) · [默认配置源码](https://github.com/oracle/oci-go-sdk/blob/v65.134.0/common/client.go) · [签名](https://docs.oracle.com/en-us/iaas/Content/API/Concepts/signingrequests.htm) · [错误码](https://docs.oracle.com/en-us/iaas/Content/API/References/apierrors.htm)



