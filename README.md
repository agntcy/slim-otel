# SLIM OpenTelemetry Collector

A custom distribution of the OpenTelemetry Collector with the SLIM exporter and receiver for sending and receiving observability data over secure, low-latency SLIM channels.

## Installation

### Linux and macOS

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/agntcy/slim-otel/main/install.sh)
```

The script downloads the release binary for your platform, verifies it against
`sha256sums.txt`, and installs it as `slim-otelcol`. Set `SLIM_OTEL_VERSION` or
`SLIM_OTEL_INSTALL_DIR` to pin a version or choose the install directory; see the
header of [`install.sh`](install.sh) (or run `bash install.sh --help`) for all
environment overrides.

On macOS, only Apple silicon (`arm64`) is supported. There is no Intel macOS build,
use [Building the Collector](#building-the-collector) instead.

### Windows

Install with PowerShell (Windows PowerShell 5.1 or PowerShell 7+):

```powershell
irm https://raw.githubusercontent.com/agntcy/slim-otel/main/install.ps1 | iex
```

The script downloads `slim-otelcol-windows-amd64.zip` from the latest release,
verifies it against `sha256sums.txt`, installs `slim-otelcol.exe` to
`%LOCALAPPDATA%\Programs\slim-otelcol`, and adds that directory to your user `PATH`
(open a new terminal afterwards). To pin a version or change the install directory,
set the environment variables in the same session before running it:

```powershell
$env:SLIM_OTEL_VERSION = '0.4.0'
$env:SLIM_OTEL_INSTALL_DIR = "$env:USERPROFILE\bin"
irm https://raw.githubusercontent.com/agntcy/slim-otel/main/install.ps1 | iex
```

Other overrides are listed in the header of [`install.ps1`](install.ps1), for example
`SLIM_OTEL_NO_MODIFY_PATH=1` to leave `PATH` untouched. To inspect the script before
running it, download it first with `irm ... -OutFile install.ps1`.

Once the package is available, you can also install it with
[WinGet](https://learn.microsoft.com/windows/package-manager/winget/):

```powershell
winget install AGNTCY.slim-otelcol
```

The package becomes available through WinGet once its manifest has been merged into
[microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs) after a release.

For a fully manual install, download `slim-otelcol-windows-amd64.zip` from the
[releases page](https://github.com/agntcy/slim-otel/releases), extract it, and run
`slim-otelcol.exe` (it sits at the root of the archive).

Windows 11 on ARM runs the x64 build through emulation, so the same package and zip
work there.

## Supported platforms

| Platform      | Architecture | Release asset                      | Status        |
|---------------|--------------|------------------------------------|---------------|
| Linux         | amd64        | `slim-otelcol-linux-amd64`         | Supported     |
| Linux         | arm64        | `slim-otelcol-linux-arm64`         | Supported     |
| macOS         | arm64        | `slim-otelcol-macos-arm64`         | Supported     |
| Windows       | amd64        | `slim-otelcol-windows-amd64.zip`   | Supported     |
| Windows       | arm64        | -                                  | Not yet supported |

Native Windows arm64 builds are blocked upstream, see
[agntcy/slim-bindings#181](https://github.com/agntcy/slim-bindings/issues/181).

## Building the Collector

To build the SLIM OpenTelemetry Collector:

```bash
task collector:build
```

This command will:
1. Download OCB if not already present
2. Generate collector sources based on `builder-config.yaml`
3. Output the binary to `./slim-otelcol/slim-otelcol` (`.\slim-otelcol\slim-otelcol.exe` on Windows)

### Building on Windows

Building from source on Windows (amd64) needs:

- [Go](https://go.dev/doc/install)
- [Task](https://taskfile.dev/installation/)
- [Git for Windows](https://git-scm.com/download/win), which provides the `bash`
  used by the build tasks
- A MinGW-w64 `gcc` toolchain for cgo, for example from [MSYS2](https://www.msys2.org/):
  open the **MINGW64** shell and run `pacman -S mingw-w64-x86_64-gcc`, then make sure
  `C:\msys64\mingw64\bin` is on your `PATH`
- `CGO_ENABLED=1`

Then, from Git Bash:

```bash
export CGO_ENABLED=1
task collector:build
```

The binary is written to `slim-otelcol\slim-otelcol.exe`.

## Running the Collector

### Run Exporter Locally

To run the SLIM OpenTelemetry Collector with the exporter configuration:

```bash
task collector:run:exporter
```

The collector will use the configuration defined in `tests/config/base/exporter.yaml`.

### Run Receiver Locally

To run the SLIM OpenTelemetry Collector with the receiver configuration:

```bash
task collector:run:receiver
```

The collector will use the configuration defined in `tests/config/base/receiver.yaml`.

## Testing

### Run Tests

To run unit tests for the SLIM exporter, receiver, and internal components:

```bash
task test
```
