# OCI Watch

[中文](README.md) · [Download](https://github.com/thjiang/oci-watch/releases) · [Changelog](CHANGELOG.md) · [Troubleshooting](docs/troubleshooting.md)

OCI Watch is a desktop app for macOS and Windows that monitors Ampere A1 capacity in the Oracle Cloud (OCI) Tokyo region. It can automatically launch an instance when capacity becomes available.

OCI Watch currently supports **Tokyo AD-1** (`ap-tokyo-1`) with the `VM.Standard.A1.Flex` shape (2 OCPUs and 12 GB of memory).

![OCI Watch on macOS showing the last 60 capacity checks in Tokyo AD-1 and the activity log](docs/screenshots/monitor.png)

The timeline shows the last 60 checks, newest on the right. Gray means no capacity was available. Red means the check failed. Monitoring continues after a timeout. The activity log shows how long each check took and how often it retried. Enable local history to review earlier sessions.

## Installation

Download the package for your system and the matching `SHA256SUMS` from [GitHub Releases](https://github.com/thjiang/oci-watch/releases). [Verify the checksum](docs/installation.md) before opening the file.

| System | Architecture | Installation |
| --- | --- | --- |
| macOS 13 or later | Apple Silicon (arm64) or Intel (amd64) | Open the DMG and drag OCI Watch to Applications |
| Windows | x64 (amd64) or ARM64 | Run the EXE directly. Requires WebView2 Runtime |

## Start monitoring

1. **Prepare your OCI configuration.** Copy the [example configuration](config.example/config) to your home directory. Under `[DEFAULT]`, enter your user OCID, tenancy OCID, API key fingerprint and the absolute path to your private key. If you already use `~/.oci/config`, see [account configuration](docs/configuration.md).
2. **Import the configuration.** Open **设置 → 导入 OCI 配置** and select the file you just edited. The app stores only the path to your private key, so keep the key in its original location.
3. **Start read-only monitoring.** Leave **自动创建** off and start a task under **实时监控**. The first check verifies your credentials and permissions. Read-only monitoring requires no SSH public key.

On macOS, monitoring continues after you close the window. To exit the app, open the OCI menu in the menu bar and choose Quit.

## Automatic provisioning

OCI Watch only checks capacity by default. **Available capacity does not guarantee sufficient quota or free usage.**

Once you enable **自动创建** and confirm the potential charges, OCI Watch will attempt to launch an instance when preflight checks pass and capacity is available. The default configuration includes public IPv4 and IPv6 addresses and a 200 GB boot volume. Before enabling this option, read the [provisioning and cost guide](docs/auto-create.md) and review the volume performance settings, network configuration and SSH public keys.

If a launch request times out, check for instances and boot volumes in the OCI console before retrying.

## Development and contributing

To build on an Apple Silicon Mac, install Xcode Command Line Tools, the Go version specified in [go.mod](go.mod), Node.js 24, pnpm 12.18.0 and Python 3.

```sh
go mod download
pnpm --dir cmd/desktop/frontend install --frozen-lockfile
make desktop
```

The build produces `bin/OCI Watch.app`. See the [development guide](docs/development.md) for test and packaging commands.

See the [contributing guide](CONTRIBUTING.md) to report an issue or propose a change. To report a vulnerability, follow the [security policy](SECURITY.md).

[CLI and early development notes](docs/phases/README.md)

## License

OCI Watch is licensed under the [Apache License 2.0](LICENSE).
