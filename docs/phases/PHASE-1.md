# Phase 1 · October 只读配置检查

## 本地验收

从仓库根目录运行。前置条件是 [Phase 0](PHASE-0.md) 的本地 API 签名配置，以及 config/october_authorized_keys.pub 中的两行不同 Ed25519 公钥。不要在公钥文件中填写 PEM、私钥或配置内容。

```sh
go run ./cmd/oci-watch plan
go run ./cmd/oci-watch plan --json
```

每条命令都会执行独立的只读检查。DRY RUN 是本地检查模式，程序不会提交创建请求，也不会调用容量报告、查询额度、分配地址、上传 SSH 密钥或修改资源。检查实时容量请单独运行 `go run ./cmd/oci-watch check`。

| outcome | 二进制退出码 | 如何处理 |
| --- | --- | --- |
| REVIEW | 0 | 检查已完成，逐项查看人工复核项，尤其是费用。不能当作创建授权或可免费创建的保证 |
| BLOCKED | 1 | 在 checks 中定位未满足的条件，修正后重新检查 |
| ERROR | 1 | 查看 error.operation 和 kind。此前完成的检查仍保留，未出现的项还没有执行 |
| 参数错误 | 2 | 用法为 oci-watch plan [--json] |

JSON 的 dryRun 始终为 true。每条 checks 记录包含 check、status 和 detail。只有出现 subnet 检查结果后才解读 eligibleSubnets。分享前移除完整 AD 前缀和请求 ID。

## 检查逻辑

1. [CLI](../../cmd/oci-watch/plan.go) 用 golang.org/x/crypto/ssh 逐行解析公钥。允许空行、注释和行末备注。要求恰好两把不同的 ssh-ed25519 公钥，不带 authorized_keys 选项。按密钥二进制内容去重。校验失败时不连接云端。仅验证格式，不验证私钥持有权。
2. [October](../../internal/capacity/plan.go) 使用东京 ap-tokyo-1、AD 后缀 AP-TOKYO-1-AD-1、VM.Standard.A1.Flex、2 OCPUs 和 12 GB。200 GB、120 VPUs/GB 仅校验参数范围。120 属于超高性能，仍需核对挂载类型和费用，不降档、不推断免费。
3. ListAvailabilityDomains 取得完整名称。ListShapes 查询 AD 内规格，并检查 CPU、内存和服务返回的每 OCPU 内存限制。缺少必要范围时标记 REVIEW。
4. [ListImages](../../internal/capacity/plan_oci.go) 按 Shape 和 AVAILABLE 分页查询。在无客户 compartment 的平台镜像中匹配版本 26.04 和标准 Canonical-Ubuntu-26.04-aarch64-日期-序号 名称，按创建时间优先取最新，校验 SizeInMBs。东京实际名称、版本字段及可见性尚待实测。未匹配会停止在 BLOCKED，不会替换为 Minimal、其他版本或自定义镜像。
5. ListSubnets 分页读取当前根区间。候选需为区域级或同 AD、可用、允许公网 IPv4、具备 IPv4 网段与全局 IPv6 /64 候选前缀。按 2000::/3 做初筛，不保证路由可达。公网 IPv4、IPv6 都计划自动分配。未检查网关、路由、安全组、地址余量和 SSH 实际连通性。
6. 若 eligibleSubnets 超过一条，从 OCI 控制台的网络 → VCN → 子网选择目标子网，在本机指定 OCID。这个变量仅从已有候选中选择，不扩大查询区间，不会输出该 ID。

```sh
OCI_WATCH_SUBNET_ID='<子网 OCID>' go run ./cmd/oci-watch plan
```

## 代码 Review 与 Go 学习

- 先看 [plan.go](../../internal/capacity/plan.go) 中的 Plan 和 Finding。Plan 嵌入 Target 以复用 check 的参数。指针接收者可以逐步更新检查结果。局部条件不满足时尽量继续其他独立检查，SDK 错误则立即返回。
- [plan_oci.go](../../internal/capacity/plan_oci.go) 中 pages[T any] 类似 TypeScript 泛型。调用者用闭包提供单页读取函数，泛型负责处理取消、空页和重复分页令牌。
- [命令入口](../../cmd/oci-watch/main.go) 共用配置提供器和 45 秒超时，check 和 plan 走不同分支。plan 不会复用会发送 POST 的容量报告流程。
- [业务测试](../../internal/capacity/plan_test.go) 在内存中替换 SDK 的签名器和 HTTP 发送器，拒绝所有非 GET 请求。镜像和网络均为合成测试数据，不代表真实东京库存。[CLI 测试](../../cmd/oci-watch/plan_test.go) 使用合成公钥，验证去重、格式、JSON 和退出码。

```sh
go test -count=1 -cover ./...
go vet ./...
go build ./...
GOOS=windows GOARCH=amd64 go build ./...
```

[Oracle 镜像列表](https://docs.oracle.com/en-us/iaas/api/#/en/iaas/20160918/Image/ListImages) · [实例网络配置](https://docs.oracle.com/en-us/iaas/Content/Compute/Tasks/launchinginstance.htm) · [超高性能与启动卷](https://docs.oracle.com/en-us/iaas/Content/Block/Concepts/blockvolumeultrahighperformance.htm)


## 列表请求超时

首次本地 plan 在 ListShapes 超时，SSH 和 AD 已通过，镜像、子网尚未查询。Image 显示“未检查”时无法判断镜像是否存在。

check 和 plan 的列表查询按页重试，仅在超时时生效。每次最多 12 秒，每页最多 3 次（含首次），两次等待分别为 300、600 毫秒加不足 200 毫秒的随机抖动。整个命令共享 45 秒预算，取消或预算耗尽时可能提前结束。容量报告不会重试。超时信息包含最后观察到的网络阶段，帮助区分 DNS、连接、TLS 和等待响应。该阶段不能单独证明根因。
