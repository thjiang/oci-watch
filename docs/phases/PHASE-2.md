# Phase 2 · 单任务容量监控

watch 固定查询东京 AD1 的 VM.Standard.A1.Flex（2 OCPUs、12 GB）。只调用 check 的三个列表接口和容量报告。不会读取 SSH 公钥、执行 plan、查询额度、上传数据到通知服务、创建实例或修改资源。

## 首次验收

从仓库根目录运行。沿用 [Phase 0](PHASE-0.md) 凭证。以下真实查询由账户所有者手动执行，选一条即可。

```sh
# 显式使用本地 Clash 的 HTTP 代理，完成三轮后退出
go run ./cmd/oci-watch watch --interval 60s --count 3 --proxy http://127.0.0.1:7897

# 继承终端环境，持续运行
go run ./cmd/oci-watch watch

# 禁用进程内 HTTP 环境代理，每行输出一个 JSON 对象
go run ./cmd/oci-watch watch --proxy direct --count 2 --json
```

第一轮立即开始。每次输入命令后按回车。p / pause 取消并等待当前请求结束，未完成的轮次不计数。r / resume 恢复，原计划的等待时间尚未结束时继续等待，已经到期则立即查询。q / quit / stop 或 Ctrl+C 停止。stdin 关闭后仍可继续后台轮询。重启不恢复上次的状态。

| 参数 | 语义 |
| --- | --- |
| --interval | 默认 1m，允许 1s 到 24h，表示本轮完成到下轮开始的等待时间。建议先按默认值运行 |
| --count | 默认 0 表示持续，正整数限制已完成轮数，失败轮次也计数 |
| --proxy | env 默认继承环境变量；direct 清除进程内 HTTP(S) 代理；显式 URL 同时覆盖大小写变量并清除 NO_PROXY。仅影响当前命令，不改 shell 和系统设置 |
| --json | NDJSON 事件流。可用 shell 重定向保存到本机，默认不落盘 |

显式代理支持 http、https、socks5 和 socks5h，必须带主机名和端口，不接受账号密码。代理失效不会自动切换为直连。direct 无法绕过操作系统级 VPN 或 TUN。代理模式仅表示配置意图，不能证明实际出口。

## 看懂事件

started → sample → … → stopped。中间可能有 paused 和 resumed。time 是 UTC 时间，round 是已完成轮数，nextIn 为下一次等待时长。终端时间采用本地时区。JSON 保留 result 中的规格、FD、原始状态、可空数量和服务诊断，不记录完整 AD 名称。日志可能包含请求 ID，分享前请脱敏。

- changed 比较最近两次成功观察的整体结果和各 FD 的状态，忽略返回顺序和数量变化。首次观察为 false。
- newlyAvailable 列出本次首次或再次明确可用的 FD。首次采样就可用也会提醒。连续可用只通知一次。查询失败或未知状态不会清除提醒记录。明确无容量或硬件不支持后，下一次可用重新提醒。
- 文本模式使用醒目提示与终端响铃字符，是否发声由终端设置决定。JSON 模式仅输出结构化事件。没有系统通知、Webhook 或自动申请。容量可用也不能保证创建成功或免费。

## 超时和退出

每轮最多 45 秒，列表超时按 [Phase 1](PHASE-1.md) 每页最多三次。报告请求本轮不重发。网络错误、超时、429 和 5xx 在下一轮退避，等待间隔逐次翻倍，基础退避上限为 15 分钟或配置间隔中的较大值，再加不足 20% 随机抖动。成功后恢复正常间隔。连续五次失败停止。认证、权限、参数和无法识别的错误立即停止。正常无容量或未知状态继续轮询。

二进制退出码 0 表示手动停止或轮数达到且最后一轮成功，1 表示配置错误、写入失败、不可重试错误、连续失败到限或最后一轮失败，2 表示参数不合法。停止原因见 stopped.reason。go run 会另行报告子进程失败。

## Go 学习与 Review

1. [internal/watch/watch.go](../../internal/watch/watch.go) 的 Run 通过函数参数接收查询和事件输出，独立于终端和 SDK 客户端。一个 goroutine 独占调度状态，每轮另起一个查询 goroutine。select 等待控制命令、计时器、结果或父上下文取消。将 channel 设为 nil 就能暂时禁用对应分支。
2. 一次性 Timer 从每轮完成后开始等待，慢请求不会积压。停止和暂停调用 cancel，再接收本轮结果确认工作退出。历史状态使用按 FD 索引的 map，只有主循环更新。
3. [CLI](../../cmd/oci-watch/watch.go) 处理参数、进程级代理、标准输入和终端或 NDJSON 输出。标准输入的 Scanner 在独立 goroutine 阻塞，CLI 进程退出即释放。未来桌面端直接调用 Run 并传入自己的命令通道。
4. [引擎测试](../../internal/watch/watch_test.go) 使用 testing/synctest 虚拟时间，无需真的等待数分钟。[CLI 测试](../../cmd/oci-watch/watch_test.go) 覆盖输入、通知、代理及输出格式。

```sh
go run ./cmd/oci-watch watch --help
go test -count=1 ./...
go test -race ./...
go vet ./...
go build ./...
GOOS=windows GOARCH=amd64 go build ./...
```

上述验证不调用 OCI。真实连续轮询、Clash 出口、终端响铃效果和 Windows 实机表现仍需手动验收。

