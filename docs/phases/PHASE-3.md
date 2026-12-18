# Phase 3 · 本地历史记录与回看

想知道昨晚哪些故障域曾经可用，可以在启动监控时指定一个新文件。只有第一条命令会访问 OCI，由账户所有者执行。

```sh
go run ./cmd/oci-watch watch --interval 60s --count 3 --history tokyo.ndjson
go run ./cmd/oci-watch history tokyo.ndjson
go run ./cmd/oci-watch history --available --limit 5 tokyo.ndjson
go run ./cmd/oci-watch history --json tokyo.ndjson
```

- 省略 --history 仍不写盘。每次启动请换新文件名，父目录须存在。文件按 0600 创建，已有文件会在连接 OCI 前被拒绝。写入失败会停止监控。文件没有自动轮转，请留意空间。
- 文件与 Phase 2 的 watch --json 格式一致，记录启动、采样、暂停、恢复和停止事件。去掉了租户专属的完整 AD 名称，可能含请求 ID，分享前请脱敏。建议用 .ndjson 后缀，已加入 .gitignore。
- history 离线扫描整个文件，只展示 sample。配置失败等未产生采样的情况显示 0 轮，可查看文件中的 stopped.reason。文本汇总针对全部采样，失败只计 ERROR。--available 按 AVAILABLE 筛选，连续可用也逐轮计入。「当时提醒」对应 newlyAvailable，回看不会响铃。采样次数不能换算成持续可用时长。
- 筛选后取文件末尾最近匹配的 N 轮，按原顺序显示。--limit 默认 20，范围 1 到 10000。--json 只输出匹配的采样事件，时间为 UTC。文本按本机时区显示。损坏的 JSON 会报行号，若正在写入最后一行可稍后重读。
- 重启监控仍从第一轮开始，历史文件不用于恢复提醒状态。

## Go 代码导读

[watch.go](../../cmd/oci-watch/watch.go) 用 O_EXCL 防止覆盖，并复用 printEvent 的 JSON 脱敏逻辑。[history.go](../../cmd/oci-watch/history.go) 逐行解析，通过 matched % limit 循环覆盖最早的匹配记录，内存占用随保留条数增长。[离线测试](../../cmd/oci-watch/history_test.go) 可用 `go test ./cmd/oci-watch -run 'TestHistory|TestWatchArchive'` 执行。
