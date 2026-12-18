# OCI Watch

[Releases](https://github.com/thjiang/oci-watch/releases) · [中文](README.md)

Monitor OCI Ampere A1 capacity in Tokyo AD-1. This preview supports one task, fixed at 2 OCPUs and 12 GB RAM. Capacity does not guarantee quota or free usage.

1. Choose macOS 13+ DMG (Apple Silicon arm64 or Intel amd64) or Windows EXE (x64 amd64 or ARM64, requires WebView2). Compare the file's SHA-256 with SHA256SUMS. The Mac app is ad hoc signed and unnotarized. Windows builds are unsigned.
2. Copy the [example profile](config.example/config) outside your checkout. Fill in DEFAULT and use an absolute API key path. Import it via 设置 → 导入 OCI 配置. Existing files are never overwritten. For an existing ~/.oci/config, set OCI_CONFIG_FILE to its absolute path before launching.
3. Start in read-only mode. On macOS use the OCI menu to quit. Running read-only tasks can resume on restart.
4. Leave 自动创建 October disabled unless you intend to provision a billable VM. It uses Ubuntu 26.04 ARM64, public IPv4 and IPv6, a 200 GB boot volume at 120 VPUs/GB and every supplied Ed25519 public key. Check OCI before retrying an uncertain submission.

Manual update checks contact GitHub. Downloads open the project's Releases page. Never attach credentials, raw logs or resource IDs to issues. See [development](docs/development.md) and [third-party notices](THIRD_PARTY_NOTICES.txt).
