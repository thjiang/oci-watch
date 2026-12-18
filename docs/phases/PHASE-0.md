# OCI Watch · Phase 0 工程导读与验收手册

[快速启动](README.md) · [运行与验收](#运行与验收) · [调用链](#调用链) · [Go 入门](#go-入门) · [结果与排错](#结果与排错)

本阶段回答一个问题。用本地 API 签名凭证，能否查询东京指定规格在各个故障域的容量？仅执行一次查询。没有实例创建、资源修改、定时任务、数据库或前端。报告不预留资源，也不能确认免费资格。

## 运行与验收

从项目根目录执行。先做离线验证，依赖未缓存时 Go 可能联网下载模块。

```sh
go mod verify
go test -count=1 -cover ./...
go vet ./...
go build -o oci-watch ./cmd/oci-watch
GOOS=windows GOARCH=amd64 go build -o oci-watch.exe ./cmd/oci-watch
```

### 本机身份

在 OCI 控制台的个人资料 → API 密钥，找到对应指纹的菜单，选择“查看配置文件”。新建密钥时，下载私钥后还要点击“添加”登记公钥。已有匹配的密钥无需重新生成。

把预览内容保存在本地 ./config/config，填写本机现有私钥绝对路径。示意字段如下，切勿提交真实值。

```ini
[DEFAULT]
user=<用户 OCID>
fingerprint=<该用户已登记的 API 公钥指纹>
tenancy=<租户 OCID>
region=ap-tokyo-1
key_file=<本机 PEM 私钥绝对路径>
```

Tenancy 是租户，User 是租户中的身份，一个用户可有多个公钥。SDK 在本机用私钥签署请求，OCI 根据用户和指纹选择公钥验签，再检查 IAM 权限。私钥不随请求发送。Cloud Shell 的调用身份与本地 API 密钥可能不同。

CLI 优先采用显式 OCI_CONFIG_FILE，否则把 ./config/config 转为绝对路径写到当前进程环境。SDK 默认提供器本身先查 ~/.oci/config，再看 OCI_CONFIG_FILE。为避免选错账户，CLI 检查默认文件冲突、~/.oraclebmc/config 和相关 TF_VAR 字段。详见 [配置入口](../../cmd/oci-watch/main.go)。无需设置 SDK 调试日志。

### 真实查询仅由账户所有者执行

```sh
go run ./cmd/oci-watch check
go run ./cmd/oci-watch check --json
```

两条命令各查询一次。编译后也可以运行 ./oci-watch check。二进制退出码 0 表示得到业务结果，1 表示失败，2 表示用法错误。go run 还会显示子进程退出状态。自动化应解析 JSON 的 outcome 和 error。

验收顺序为 AD list 出现真实完整域名 → 选中东京 AD → Shape listed 为 true → 每个实际 FD 都有报告条目。不要要求实时容量一定与历史样本相同。

## 工程结构与 Review 路线

| 建议顺序 | 文件 | 阅读重点 |
| --- | --- | --- |
| 1 | [check.go](../../internal/capacity/check.go) | Target、Source、Result、业务流程、完整性和状态聚合 |
| 2 | [oci.go](../../internal/capacity/oci.go) | SDK 客户端、Compartment、分页、请求和响应映射 |
| 3 | [errors.go](../../internal/capacity/errors.go) | 错误链、服务诊断、脱敏 |
| 4 | [check_test.go](../../internal/capacity/check_test.go) 和 [tokyo.json](../../internal/capacity/testdata/tokyo.json) | 内存 HTTP 模拟、真实样本转换、表驱动测试 |
| 5 | [main.go](../../cmd/oci-watch/main.go) 和 [main_test.go](../../cmd/oci-watch/main_test.go) | 参数、超时、取消、输出与退出码 |
| 6 | [go.mod](../../go.mod)、[go.sum](../../go.sum)、[.gitignore](../../.gitignore) | 依赖版本、完整性、排除凭证和构建产物 |

cmd 放可执行程序入口，internal 限制外部项目导入。未来 Wails、CLI、Linux 服务可以分别管理生命周期和展示，共用 capacity.Check。Source 是当前业务需要的四种能力。客户端接收显式 compartment，空字符串时使用 Tenancy OCID 作为根区间。

### 技术选择

初始化环境为 macOS ARM64、Go 1.27.5、Node 24.11.1、pnpm 12.18.0。唯一直接第三方依赖是 Oracle OCI Go SDK v65.134.0，最低 Go 1.26。签名和模型由 SDK 维护。参数、JSON、错误、超时、测试都使用 Go 标准库。

最初调研的版本快照为 Wails v3.1.0 / v2.17.3、React 19.3.1、TypeScript 7.0.2、Vite 8.4.4、pnpm 12.29.0。这些没有安装到本项目。Vite 8 统一使用 Rolldown，开发环境的 HMR 与生产产物仍有区别。桌面阶段再核实兼容性，SQLite 按持久化需求评估。

## 调用链

```text
main → run → query → common.DefaultConfigProvider → capacity.NewOCI
  → capacity.Check
    → Domains  → Identity.ListAvailabilityDomains
    → HasShape → Compute.ListShapes（按页）
    → Faults   → Identity.ListFaultDomains
    → Report   → reportRequest → Compute.CreateComputeCapacityReport
  → Result → printResult 或 json.Encoder → 退出码
```

1. run 创建支持 Ctrl+C 的上下文，整次查询共用 45 秒。SDK 内置重试关闭。只读列表请求的超时重试见 PHASE-1.md，容量报告仍只提交一次。
2. NewOCI 初始化两个客户端，显式指定 ap-tokyo-1。初始化成功不能证明签名已获服务端接受。
3. 首次签名查询列出 AD，匹配 AP-TOKYO-1-AD-1 或带冒号前缀的完整名称，全程复用 API 原值。缺失或歧义就停止。
4. 在目标 AD 的分页结果中查找 VM.Standard.A1.Flex。列出 Shape 只表示规格可见。
5. 获取实际 FD，拒绝空值和重复项。将同一 AD 的所有 FD 合入一次报告请求，每项均指定 2 OCPUs、12 GB。
6. 核对报告 AD、Shape、规格和 FD 覆盖范围，再聚合状态。失败时保留已完成的发现结果。

### 从 Cloud Shell 到 Go

| OCI CLI 输出 | REST JSON | Go SDK |
| --- | --- | --- |
| fault-domain | faultDomain | FaultDomain *string |
| instance-shape | instanceShape | InstanceShape *string |
| memory-in-gbs | memoryInGBs | MemoryInGBs *float32 |
| ocpus | ocpus | Ocpus *float32 |
| nvmes | nvmes | Nvmes *int |
| available-count | availableCount | AvailableCount *int64 |
| availability-status | availabilityStatus | AvailabilityStatus 字符串枚举 |

脱敏 Fixture 将 Cloud Shell 的三个 OUT_OF_HOST_CAPACITY、空数量和实际规格转换为 REST 风格。外层租户、AD 前缀和时间是测试值。请求中 nvmes 留空，历史响应为 0。Go 编码浮点值时可能输出 2 和 12。历史 400 CannotParseRequest 的原因尚未确定，不能单独归因于整数或未传 FD。

## Go 入门

对熟悉 TypeScript 的读者，先读下面这段简化的调用，再回到 Check 看每一步。

```go
domains, err := s.Domains(ctx)
if err != nil {
    r.Failure = diagnose("ListAvailabilityDomains", err)
    return r
}
r.Domains = domains
```

- package main 和 func main() 是程序入口。go run 编译并执行，go build 只编译。./... 表示递归匹配当前模块下的包。
- go.mod 声明模块与版本，go.sum 校验模块内容。go get 调整依赖，go mod tidy 按实际导入整理依赖。gofmt 统一格式，go vet 查找常见错误。
- := 在函数内声明并推断变量类型，= 给已有变量赋值。单次调用可返回多个值，err 为 nil 表示没有错误。[]string 是字符串切片。
- struct 是实际数据结构。首字母大写的字段可跨包访问。结构体标签如 `json:"availableCount"` 控制 JSON 字段名。
- &cpu 取地址，*ptr 解引用，解引用前要确认非 nil。*int64 在这个模型里类似 TypeScript 的 number | null。指向 0 的指针和 nil 含义不同。
- func (o *OCI) Domains(...) 中 o 是接收者，类似实例方法里的 this。方法集合满足接口即可，无需 implements。Source 让业务判断和 SDK 请求实现分离。
- context.Context 类似带截止时间的 AbortSignal，逐层传递。defer cancel() 在函数退出时释放资源，包括提前 return 的情况。
- errors.Is 按错误值检查取消等原因，errors.As 从包装链中取得某类错误。测试用 t.Run 逐例运行。模拟签名器和 HTTP 分发器使 SDK 能在内存中编解码，不加载凭证、不访问 OCI。

## 结果与排错

| outcome | 判断 |
| --- | --- |
| AVAILABLE | 完整报告至少一个 FD 明确可用，不能保证实际创建成功 |
| OUT_OF_HOST_CAPACITY | 所有 FD 均明确无容量 |
| HARDWARE_NOT_SUPPORTED | 所有 FD 都不支持该硬件 |
| UNKNOWN | 没有明确可用项，且状态混合或未知 |
| SHAPE_NOT_LISTED | 未列出目标规格，未请求容量 |
| ERROR | 查询失败，先看 operation 和 kind |

availableCount 为 null 表示数量未知，保留 null。状态优先于数量。报告少了 FD 或重复返回 FD 时不能据此得出无容量结论。

- CONFIG 检查路径、配置冲突和密钥权限。401 AUTHENTICATION 检查用户、指纹、密钥配对和系统时间。403 PERMISSION 检查 IAM。NotAuthorizedOrNotFound 可能为权限不足或资源不存在。
- BAD_REQUEST 检查服务码和参数。THROTTLED 表示 429，稍后手动重试。SERVICE 查 HTTP 状态和服务错误码。保留 request ID 供 Oracle 支持定位。
- NETWORK 表示请求链路出错。若卡在 ListAvailabilityDomains，尚未查询 Shape 和容量。检查具体诊断、终端代理和 DNS，不要为此重新生成密钥或关闭 TLS 验证。TIMEOUT 表示超时，CANCELED 表示取消。
- SDK 或 UNEXPECTED_RESPONSE 需检查响应结构和客户端行为。分享诊断前隐藏账户标识、AD 前缀和请求 ID。不要分享原始请求、配置、签名和密钥。

### 验证边界

已通过 macOS ARM64 编译、Windows AMD64 交叉编译、go vet、模块校验及离线测试。

账户所有者在本地执行 `go run ./cmd/oci-watch check` 成功。签名请求获接受，程序取得东京完整 AD、确认 VM.Standard.A1.Flex 可见，并获取了 2 OCPUs、12 GB 的容量报告。三个 FD 均返回 OUT_OF_HOST_CAPACITY 和 availableCount=null，与此前 Cloud Shell 的观测一致。这是查询时的快照。

真实 JSON 模式已验证两条路径。首次在 ListShapes 超时，保留已发现的 AD，返回 ERROR / NETWORK 和退出码 1。第二次成功，三个 FD 均为 OUT_OF_HOST_CAPACITY，availableCount 均为 null。此前 ListAvailabilityDomains 也曾出现 NETWORK。两次异常的根因未确定，未使用环境代理不足以排除其他网络因素。Windows 实机运行仍待验证。

### October 目标配置（仅记录，check 不创建资源）

- Japan East (Tokyo)，ap-tokyo-1，AP-TOKYO-1-AD-1。使用 API 返回的完整 AD。无需查询账户限额或额度。
- October，VM.Standard.A1.Flex，2 OCPUs、12 GB，Ubuntu 26.04 ARM64。东京适配镜像尚待确认。
- 自动分配公网 IPv4 和 IPv6。需选择允许公网 IPv4 且已配置 IPv6 前缀的公有双栈子网。
- 两把 Ed25519 公钥按行保存在本地 config/october_authorized_keys.pub，不随 Git 提交。与 OCI API 签名密钥用途不同。
- 引导卷 200 GB，120 VPUs/GB（超高性能）。尚未确认该规格的适用性及免费资格，不自动降档或接受费用。
- [Oracle 卷性能](https://docs.oracle.com/en-us/iaas/Content/Block/Concepts/blockvolumeperformance.htm) · [实例网络配置](https://docs.oracle.com/en-us/iaas/Content/Compute/Tasks/launchinginstance.htm)

### 官方参考

[Oracle 配置预览](https://docs.oracle.com/en-us/iaas/Content/Identity/access/to_get_the_config_file_snippet_for_an_API_signing_key.htm) · [SDK 配置源码](https://github.com/oracle/oci-go-sdk/blob/v65.134.0/common/client.go) · [请求签名](https://docs.oracle.com/en-us/iaas/Content/API/Concepts/signingrequests.htm) · [容量报告](https://docs.oracle.com/en-us/iaas/tools/go-sdk-examples/latest/core/CreateComputeCapacityReport.go.html) · [错误码](https://docs.oracle.com/en-us/iaas/Content/API/References/apierrors.htm) · [Wails](https://v3.wails.io/quick-start/installation/) · [Vite 8](https://vite.dev/blog/announcing-vite8)
