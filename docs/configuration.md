# 配置 OCI 账户

准备已在 OCI 登记的 API 签名密钥对。将[示例](../config.example/config)复制到个人目录，保留 DEFAULT 段。填入用户 OCID、API 公钥指纹、租户 OCID 和本机私钥的绝对路径。不要把私钥正文写入配置。区域使用 ap-tokyo-1。只向运行客户端的用户开放文件权限。

打开设置，点击「导入 OCI 配置」，选择刚填写的文件。客户端仅复制上述五个字段，保留原私钥位置，不复制其他配置段。导入成功仅表示写入本机，启动只读监控后才能验证凭证和权限。

| 发布版 | 数据目录 |
| --- | --- |
| macOS | `~/Library/Application Support/oci-watch/` |
| Windows | `%APPDATA%\oci-watch\` |

也可退出程序后手动放置数据目录下的 `config/config`。已有文件不会被导入功能覆盖，换账户前先停任务、退出并备份。开发版使用项目根目录下的 config。

若已有 `~/.oci/config`，请将进程环境变量 OCI_CONFIG_FILE 指向这个文件的绝对路径并重新启动。SDK 备用配置冲突时程序会停止，避免误用账户。

启用自动创建还需导入[公钥文件](../config.example/october_authorized_keys.pub.example)，每行一把不同的 Ed25519 公钥，无额外选项。保存位置为 `config/october_authorized_keys.pub`。请确认每把公钥都应获得实例访问权，切勿导入 SSH 私钥。
