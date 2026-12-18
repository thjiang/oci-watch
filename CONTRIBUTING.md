# 贡献指南

本指南适用于 OCI Watch 的人工贡献者和 Codex。环境准备、构建与发布流程见[开发指南](docs/development.md)。安全漏洞请按[安全报告指南](SECURITY.md)私下反馈。

## 开发与测试

- 使用模拟服务和虚构数据，确保测试无需访问真实 OCI 账户。
- 修改自动创建逻辑时，为费用确认、重复提交防护、提交结果不明时的核验和任务取消补充回归测试。
- 修改 Go 依赖时检查 `go.mod` 和 `go.sum`，修改前端依赖时同步 `cmd/desktop/frontend/pnpm-lock.yaml`。运行 `python3 packaging/notices.py` 重新生成第三方许可声明，并审阅差异。

安装依赖后，从仓库根目录按改动范围运行检查。桌面端构建和打包使用 macOS 环境。

```sh
# Go 单元测试与静态检查
go test -count=1 ./...
go vet ./...

# 前端测试、绑定生成、TypeScript 类型检查与构建
(cd cmd/desktop/frontend && node --test *.test.mjs)
make frontend

# 桌面端测试前需先完成前端构建
make icons
go test -tags desktop ./cmd/desktop

# 扫描候选文件中的敏感信息
python3 packaging/audit.py
```

修改打包或发布流程时，运行 `make release` 并按[安装验收清单](docs/development.md#安装验收清单)记录各平台的验证结果。

## 提交信息

采用 Conventional Commits 格式，在冒号和空格后放一个 Gitmoji 表情符号。

```text
<type>(<scope>): <emoji> <summary>
```

- **类型**按改动的主要目的选择，见下表。
- **作用域**可选，使用简短的小写模块名，如 `desktop`、`cli`、`capacity`、`watch` 或 `release`。跨模块改动可省略。
- **表情符号**使用一个与改动含义匹配的 Unicode emoji。
- **摘要**使用简短的英文动词短语，小写开头，末尾不加句号。

| 类型 | 用途 | 常用 emoji |
| --- | --- | --- |
| `feat` | 新增功能 | ✨ |
| `fix` | 修复缺陷或行为回归 | 🐛 |
| `refactor` | 调整代码结构，保持既有行为 | ♻️ |
| `perf` | 改善性能 | ⚡️ |
| `docs` | 更新文档 | 📝 |
| `test` | 新增或调整测试 | ✅ |
| `style` | 仅调整代码格式，如缩进和空格 | 🎨 |
| `build` | 调整构建或依赖 | 📦️ |
| `ci` | 调整持续集成或发布工作流 | 👷 |
| `chore` | 初始化仓库或例行维护 | 🎉 / 🔧 |
| `revert` | 撤销已有提交 | ⏪️ |

界面外观或行为变化按目的选用 `feat` 或 `fix`。例如，修复深色模式下状态文字不可见的问题使用 `fix`。

```text
feat(desktop): ✨ import OCI profiles from local files
fix(watch): 🐛 prevent duplicate instance launch requests
test(capacity): ✅ cover ambiguous subnet selection
ci(release): 👷 create draft releases for version tags
docs: 📝 clarify how to verify download checksums
```

### 正文和页脚

简单改动可只写标题。需要说明原因、影响或迁移步骤时，在标题后空一行写正文。关联 Issue 可在页脚写 `Refs: #123`。仅在合并后应自动关闭该 Issue 时使用 `Closes #123`。

破坏性变更在类型或作用域之后、冒号之前加 `!`，并在 `BREAKING CHANGE:` 页脚说明影响和迁移方式。以下是假设更改 CLI 参数名的示例。

```text
feat(cli)!: 💥 rename the watch history flag

Make the output path explicit in the watch command.

BREAKING CHANGE: Replace watch --history with watch --history-file in scripts.
```

## 提交与拉取请求

1. 按能独立解释、验证和回退的改动组织提交，保留无关工作。
2. 用 `git status --short` 和 `git diff` 检查工作区，单独检查未跟踪文件。示例配置只用占位符。不得提交真实配置、OCID、密钥、指纹、日志、历史记录、`node_modules` 或构建产物。
3. 运行相关检查，只暂存本次改动。用 `git diff --cached --stat` 和 `git diff --cached` 核对最终范围，确认标题与暂存内容一致。
4. Codex 在提交和推送前均须获得明确授权。提交授权不包含推送授权。
5. 在拉取请求中说明用户可见变化、验证方式、结果和尚未覆盖的平台。

提交信息规范由贡献者和审查者共同检查。
