# OCI Watch 1.0.0 · 安装与恢复

发布文件位于 `bin/release/1.0.0/`。本次发布保留东京 A1 单任务模式。

- macOS 13 及以上的 Apple Silicon 设备使用 `OCI-Watch-1.0.0-macos-arm64.dmg`。打开镜像，将 OCI Watch 拖入 Applications，推出镜像后从应用程序目录打开。也可直接从 Finder 打开同目录的 .app。
- Windows x64 使用 `OCI-Watch-1.0.0-windows-amd64.exe`，需 WebView2 Runtime。关闭窗口退出程序，菜单栏和系统通知仅在 macOS 实现。
- macOS 使用本机 ad hoc 签名，未做 Developer ID 签名或 Apple 公证。Windows 未做 Authenticode 签名。下载分发时系统可能提示来源未经验证。请勿关闭系统安全防护。
- 发布目录内运行 `shasum -a 256 -c SHA256SUMS` 检查文件完整性。Windows 可用 PowerShell 的 Get-FileHash 比对 EXE 的 SHA256。

## 配置与升级

先退出旧客户端，避免另一个实例继续运行。开发版 `make desktop` 仍使用项目根目录的 config。发布版以当前用户的应用数据目录为工作目录，不从应用旁边或下载目录读取密钥。

| 系统 | 发布版目录 |
| --- | --- |
| macOS | `~/Library/Application Support/oci-watch/` |
| Windows | `%AppData%\oci-watch\` |

在上述目录内建立 config 子目录。将原来的 `config/config` 放入该子目录，保留文件名 config，检查 key_file 是否指向本机私钥的绝对路径。若同名文件已存在，先核对账户，不要覆盖。也可在进程环境指定 OCI_CONFIG_FILE 的绝对路径。若使用 SDK 默认的 ~/.oci/config，需显式指定它，避免凭证来源冲突。详细格式见 [README](README.md)。

自动创建另需 `config/october_authorized_keys.pub`，包含两把不同的 Ed25519 公钥。发布包不包含用户配置或密钥。不要删除已有 .pending 防重记录。开发版与发布版共用当前用户的 settings.json、history 和防重记录。

## 异常处理

- 上次运行中的只读监控在下次启动时恢复一次。暂停或手动停止后不恢复。读取设置失败时使用默认值并保持空闲。
- 自动创建中断后只进行只读核查。出现提交状态不明时，先在 OCI 控制台核对已有实例，再决定是否重新授权。重连窗口不会重新提交操作。
- 查询异常按现有退避策略处理。连续五轮临时失败或永久失败后停止。查询线程出现内部异常时停止任务，不输出异常原文。切回窗口会重新同步状态。
- 桌面历史读取遇到未写完的最后一个 JSON 对象时展示完整记录并提示，保留原文件。完整行损坏时仍报错，CLI 保持严格读取。

## 构建与校验

在 macOS 上安装项目所需 Go、Node、pnpm、Python 3.9+ 和 Xcode 命令行工具，在 cmd/desktop/frontend 执行 pnpm install --frozen-lockfile，再回到根目录执行以下命令。

```sh
go test -race -tags desktop ./...
go vet -tags desktop ./...
node --test cmd/desktop/frontend/*.test.mjs
make release
```

make release 生成本机架构的 macOS 包和 Windows x64 程序，校验签名结构、映像校验和及 PE 图标和版本资源。安装启动、系统通知和 Windows WebView2 交互仍需真机验收。
