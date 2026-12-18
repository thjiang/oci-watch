# OCI Watch

[English](README.en.md) · [下载桌面版](https://github.com/thjiang/oci-watch/releases) · [更新日志](CHANGELOG.md) · [常见问题](docs/troubleshooting.md)

OCI Watch 是一款适用于 macOS 和 Windows 的桌面工具，用来监控 Oracle Cloud（OCI）东京区的 Ampere A1 实例容量并自动创建实例。

目前支持东京 **`ap-tokyo-1` 的 AD-1**，实例规格为 `VM.Standard.A1.Flex`（2 OCPU、12 GB 内存）。

![OCI Watch 在 macOS 上的实时监控界面，显示东京 AD-1 最近 60 轮容量查询和运行日志](docs/screenshots/monitor.png)

「实时监控」按时间排列最近 60 轮查询，最右边是最新结果。灰色表示暂无资源，红色表示查询失败。遇到超时，程序会继续下一轮查询。可以在运行日志里查看耗时和重试次数，也可以开启本地历史记录，方便日后回看。

## 下载安装

从 [GitHub Releases](https://github.com/thjiang/oci-watch/releases) 下载对应的安装包和同一版本的 `SHA256SUMS`。打开前请按[安装指南](docs/installation.md)校验文件。

| 系统 | 处理器 | 安装方式 |
| --- | --- | --- |
| macOS 13 及以上 | Apple 芯片 - arm64，Intel 芯片 - amd64 | 打开 DMG，将 OCI Watch 拖到「应用程序」 |
| Windows | Intel 或 AMD 选 amd64，ARM 设备选 arm64 | 直接运行 EXE，需安装 WebView2 Runtime |

## 开始监控

1. **准备 OCI 配置。** 将[配置示例](config.example/config)复制到个人目录，填写 `[DEFAULT]` 下的用户 OCID、租户 OCID、API 公钥指纹和私钥的绝对路径。已有 `~/.oci/config` 的用户请参阅[账户配置](docs/configuration.md)。
2. **导入配置。** 打开「设置」→「导入 OCI 配置」，选择上一步的配置文件。程序只保存私钥路径，请保留原文件。
3. **启动只读监控。** 保持「自动创建」关闭，在「实时监控」中启动任务。首次查询可以验证凭证和权限。只读监控无需 SSH 公钥。

在 macOS 上，关闭窗口后监控仍会继续。要完全退出，请使用菜单栏中的 OCI 菜单选择退出应用。

## 自动创建实例

默认情况下，OCI Watch 只查询容量。**查到可用容量，不代表账户有足够的配额，也不代表实例免费。**

开启「自动创建」并确认费用后，程序会在预检通过且容量可用时尝试创建一台实例。默认配置包含公网 IPv4 和 IPv6，以及 200 GB 启动卷。启用前请阅读[自动创建与费用](docs/auto-create.md)，核对磁盘性能、网络设置和 SSH 公钥。

如果创建请求超时，请先到 OCI 控制台检查实例和启动卷，再决定是否重试。

## 开发与贡献

在 Apple 芯片的 Mac 上构建桌面版需要 Xcode 命令行工具、[go.mod](go.mod) 指定的 Go 版本、Node.js 24、pnpm 12.18.0 和 Python 3。

```sh
go mod download
pnpm --dir cmd/desktop/frontend install --frozen-lockfile
make desktop
```

构建产物位于 `bin/OCI Watch.app`。测试和打包命令见[开发指南](docs/development.md)。

欢迎按[贡献指南](CONTRIBUTING.md)提交问题或改动。报告安全问题请参阅[安全说明](SECURITY.md)。

[CLI 与早期开发记录](docs/phases/README.md)

## 许可证

本项目采用 [Apache License 2.0](LICENSE)。
