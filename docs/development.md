# 开发与发布

在装有 Xcode 命令行工具的 Apple Silicon Mac 上使用 go.mod 指定的 Go、Node 24、pnpm 12.18.0 和 Python 3。安装依赖后可离线测试，不需要真实 OCI 配置。

```sh
go mod download
go mod verify
pnpm --dir cmd/desktop/frontend install --frozen-lockfile
make frontend icons
go test ./...
go test -tags desktop ./cmd/desktop
go vet ./...
(cd cmd/desktop/frontend && node --test *.test.mjs)
python3 packaging/audit.py
make release
```

前端构建包含 TypeScript 检查。开发版用 `make desktop`。升级依赖后运行 `python3 packaging/notices.py` 并审阅许可差异。扫描脚本检查 Git 候选文件和构建中的可执行文件，不能代替人工复核或历史扫描。

## 创建发布草稿

1. 先核对远端 LICENSE、.gitignore 和提交历史，确认源码公开授权，检查 GitHub Actions 可创建草稿。检查暂存文件清单和差异，确保没有真实配置、密钥、运行数据或本机路径。
2. 更新 cmd/desktop/Info.plist 的 CFBundleShortVersionString 和 CFBundleVersion，维护 CHANGELOG.md。合入通过 CI 的版本后，从对应提交推送同名版本标签，例如下个补丁版使用 `git tag v1.0.1` 和 `git push origin v1.0.1`。
3. 工作流在 macOS 上并行交叉构建四个目标。仅最后一步有写权限。检查草稿中的四个客户端、SHA256SUMS 和更新说明，源码归档由 GitHub 提供。未签名状态必须明确。
4. 在对应架构的干净系统上逐项验收并记录系统版本和结果。未验收完成前保留草稿。

## 安装验收清单

- [ ] Apple Silicon 与 Intel Mac 分别核对摘要，挂载 DMG，拖入 Applications，推出镜像，启动并从菜单栏退出。
- [ ] Windows x64 和 ARM64 分别核对摘要，检查 WebView2、图标与版本，运行 EXE 并关闭。
- [ ] 无凭证时显示配置引导，自动创建关闭。错误文件被拒绝，重复导入不覆盖。不要用真实账户进行发布流水线测试。
- [ ] 验证历史读取、暂停和恢复、更新查询失败提示、GitHub 链接、第三方许可显示。确认升级保留配置和防重文件。
