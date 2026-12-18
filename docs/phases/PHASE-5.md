# Phase 5 · 有可用容量时自动创建一台 October

桌面版默认只读。CLI 的 check、plan、watch 均不创建实例。4.6 安装包暂缓。

## 启用前

从项目根目录运行 `./bin/oci-watch-desktop`。凭证选择、根区间与公钥要求见 [Phase 1](PHASE-1.md)。需要两把不同的 Ed25519 公钥，放入 config/october_authorized_keys.pub。使用现有的双栈公有子网。有多个候选时，启动前设置 OCI_WATCH_SUBNET_ID 指定唯一子网。请核对其路由和公网安全规则。

账户所有者可先运行 `go run ./cmd/oci-watch plan` 只读核对。确认账户、网络、权限、配额和计费条件后，勾选「自动创建 October」，阅读参数并确认授权，点击「启动自动创建」。**首轮就可能发起真实创建，不会再弹出确认框。** 每个新任务需重新授权。未确认费用时请保持只读。

| 项目 | 创建请求 |
| --- | --- |
| 目标 | 东京 ap-tokyo-1，AD-1，根区间，October |
| 规格 | VM.Standard.A1.Flex，2 OCPUs，12 GB 内存 |
| 系统 | 预检时选中的最新匹配标准 Ubuntu 26.04 ARM64 平台镜像 |
| 网络 | 主网卡自动分配公网 IPv4 和指定全局 /64 前缀内的 IPv6 |
| 引导卷 | 200 GB、120 VPUs/GB、半虚拟化挂载 |
| 故障域 | 任一 FD 明确可用且数量未返回或大于零时触发，由 OCI 决定最终放置 |

不自动更换镜像版本、降低卷性能或创建网络。程序不能判定免费资格、保证配额充足或设置预算上限。预检只验证本地参数和可查询到的云端条件，不能保证该账户或规格能使用目标性能。[Oracle 卷性能说明](https://docs.oracle.com/en-us/iaas/Content/Block/Concepts/blockvolumeultrahighperformance.htm)

## 创建、停止与恢复

1. 验证公钥、密钥配置、目标 AD、规格、镜像大小和子网。发现非 TERMINATED 的同名实例（包括已关机实例）就停止。除用户已确认的卷性能与费用检查外，其余 REVIEW 或 BLOCKED 均阻止创建。
2. 查询容量后再次查重。提交前使用本地独占文件记录重试令牌，LaunchInstance 禁用 SDK 自动重试。仅在明确的主机容量耗尽响应后继续正常轮询。明确的参数或权限拒绝会停止，修正后需要重新授权。
3. 已受理后最多等待五分钟，检查运行状态、实例名、AD、规格、镜像、引导卷大小和 VPUs、主网卡双栈地址。核验成功后在当前窗口显示地址并停止，不写入历史文件。核验超时、权限不足或不匹配时请在 OCI 控制台检查实例和引导卷，不会自动销毁或重建。
4. 停止或退出不能撤回已经发出的请求。结果不明时尝试重新列出同名实例并停止。重新启动不会主动恢复创建。即使未启用历史，自动创建也会写防重文件。macOS 默认在 `~/Library/Application Support/oci-watch/october-<摘要>.pending`，同一租户和区域共用。成功或结果不明时保留。仅在账户所有者确认没有在途请求、没有目标资源且确实要重新申请时，才可手动移走对应记录。不同设备或不同系统用户之间不共享该文件，请勿并行开启多个创建任务。

## 离线验收

[桌面控制](../../internal/bridge/october.go) 将预检和创建接入 [监控引擎](../../internal/watch/watch.go)。[创建请求](../../internal/capacity/october.go) 和 [核验](../../internal/capacity/verify.go) 使用已有 OCI SDK。测试通过内存 HTTP 响应模拟 OCI，无需访问账户。

```sh
make desktop
node --test cmd/desktop/frontend/*.test.mjs
go test -count=1 -tags desktop ./...
go test -race ./...
go vet -tags desktop ./...
```
