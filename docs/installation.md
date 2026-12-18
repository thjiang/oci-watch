# 安装 OCI Watch

从 [GitHub Releases](https://github.com/thjiang/oci-watch/releases) 选择同一版本的安装包和 SHA256SUMS。macOS 在「关于本机」查看芯片，Windows 在「设置 → 系统 → 关于」查看系统类型。

| 设备 | 文件结尾 | 安装方式 |
| --- | --- | --- |
| macOS 13+，Apple 芯片 | macos-arm64.dmg | 打开镜像，将 OCI Watch 拖到 Applications，推出镜像后启动 |
| macOS 13+，Intel | macos-amd64.dmg | 同上 |
| Windows，Intel 或 AMD 64 位 | windows-amd64.exe | 放入固定目录直接运行，需 WebView2 Runtime |
| Windows，ARM64 | windows-arm64.exe | 同上 |

打开前，在下载目录执行以下对应命令，逐字比对 SHA256SUMS 中同名文件的 64 位十六进制摘要。

- macOS 运行 `shasum -a 256 OCI-Watch-*.dmg`
- Windows PowerShell 运行 `Get-FileHash .\OCI-Watch-*.exe -Algorithm SHA256`

摘要不一致请停止安装。macOS 仅有本机临时签名，未做 Developer ID 签名及公证。Windows 未做代码签名。系统可能阻止启动，请保留安全防护，无法确认来源时请勿运行。

首次打开后进入「设置」，选择「导入 OCI 配置」。先使用默认的只读模式。macOS 关闭窗口后监控仍会继续，从菜单栏 OCI 退出。升级前先停止任务并完全退出，保留应用数据目录，替换程序后检查配置和历史。
