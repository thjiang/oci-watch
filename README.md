# OCI Watch

[下载桌面版](https://github.com/thjiang/oci-watch/releases) · [安装与校验](docs/installation.md) · [English](README.en.md) · [更新记录](CHANGELOG.md)

OCI Watch 定期查询 Oracle Cloud 东京区域的 Ampere A1 容量，在桌面显示最近 60 轮结果。可选保存本地历史，支持暂停、恢复和代理设置。首版仅监控东京 AD-1 的 VM.Standard.A1.Flex，固定 2 OCPU、12 GB 内存，一次运行一个任务。

**默认只读。** 有容量不代表有配额或符合免费条件。启用自动创建并确认费用后，客户端可以在无人值守时提交真实的云资源创建请求。

## 第一次使用

1. 从 Releases 下载与你的[操作系统和芯片](docs/installation.md)匹配的 DMG 或 EXE，核对 SHA256SUMS。预览版没有 Apple 公证或 Windows 代码签名。
2. 按[配置说明](docs/configuration.md)准备 OCI API 配置和私钥。首次启动时，在设置中导入配置。只读模式无需 SSH 公钥。
3. 保持「自动创建 October」关闭，启动监控。若查询失败，请先看[故障排查](docs/troubleshooting.md)。
4. 如需创建实例，请完整阅读[自动创建与费用](docs/auto-create.md)，检查账户、镜像、公网访问和磁盘参数，再决定是否授权。

设置中的「检查更新」会向 GitHub 查询最新正式版。下载在浏览器中进行，客户端不会自动安装。程序在本机读取 OCI 凭证，问题反馈请遵循[安全说明](SECURITY.md)。

## 参与项目

[本地构建和发布](docs/development.md) · [CLI 和开发阶段记录](docs/phases/README.md) · [贡献指南](CONTRIBUTING.md) · [第三方许可](THIRD_PARTY_NOTICES.txt)

历史记录反映各阶段的实现，当前安装与配置以本页链接的用户指南为准。项目授权以仓库根目录的 LICENSE 为准。
