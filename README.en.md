<p align="center">
  <a href="https://github.com/Nwflower/Reims-Go">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="./.github/readme/banner-dark.svg" />
      <img src="./.github/readme/banner-light.svg" width="440" alt="Reims-Go" />
    </picture>
  </a>
</p>

<p align="center">
  <strong>Run a GPU-accelerated macOS virtual machine on Windows — prebuilt, ready out of the box.</strong><br />
  Built on <a href="https://github.com/steelbrain/reims-vgpu">reims-vgpu</a>: QEMU + WHPX virtualization, with macOS Metal calls run on your Windows GPU through Vulkan.
</p>

<p align="center">
  <img src="https://img.shields.io/badge/macOS-Tahoe%2026-16182e?logo=apple&logoColor=white" alt="macOS Tahoe 26" />
  <img src="https://img.shields.io/badge/host-Windows%2010%20%7C%2011-0078D4?logo=data:image/svg%2bxml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAyNCAyNCI+PHBhdGggZmlsbD0id2hpdGUiIGQ9Ik0wIDMuNCA5LjggMnY5LjRIMHptMTEtMS42TDI0IDB2MTEuM0gxMXpNMCAxMi42aDkuOFYyMkwwIDIwLjZ6bTExIDBoMTNWMjRsLTEzLTEuOHoiLz48L3N2Zz4=" alt="Windows 10 | 11" />
  <img src="https://img.shields.io/badge/GPU-Metal%20over%20Vulkan-6d5dfc" alt="Metal over Vulkan" />
  <a href="https://github.com/Nwflower/Reims-Go/releases"><img src="https://img.shields.io/github/v/release/Nwflower/Reims-Go?label=release&color=3b8cff" alt="release" /></a>
  <a href="https://github.com/Nwflower/Reims-Go/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Nwflower/Reims-Go/ci.yml?branch=main&label=CI&logo=github" alt="CI" /></a>
  <a href="./LICENSE"><img src="https://img.shields.io/badge/license-Apache--2.0-ff7a9a" alt="license Apache-2.0" /></a>
</p>

<p align="center">
  <a href="https://github.com/Nwflower/Reims-Go/releases"><strong>Download</strong></a> ·
  <a href="#quick-start">Quick Start</a> ·
  <a href="#screenshots">Screenshots</a> ·
  <a href="./docs/roadmap.md">Roadmap</a>
</p>

<p align="center">
  <a href="./README.md">简体中文</a> · <strong>English</strong>
</p>

<br />

<p align="center">
  <img src="./.github/readme/hero.webp" width="100%" alt="Reims-Go main window showing the VM page in light mode and the Engine page in dark mode" />
</p>

<br />

Reims-Go is a Windows desktop app and CLI wrapper for [reims-vgpu](https://github.com/steelbrain/reims-vgpu). Host checks, runtime installation, macOS downloads, VM creation, and day-to-day management all happen in one window.

> Early active development — features and UI are still being refined.

<br />

## Features

### Out of the Box

- **No compilation required** — Download and verify the portable runtime in one click, without installing MSYS2 or Rust. Automatically falls back to the GitCode mirror if GitHub is unreachable, and honors Windows system proxy settings.
- **Check before you start** — First launch inspects virtualization (WHPX), Vulkan GPUs, and host memory; if Hypervisor Platform is off, enable it with one click.
- **Keep C: clean** — Runtimes, installers, virtual disks, and temporary files all live in the data folder you choose.

### Installing macOS

- **Direct downloads from Apple** — Download full offline macOS installers on Windows with pause and resume; no network is required during installation.
- **No manual typing** — One click types the install command straight into macOS Recovery Terminal to erase the disk and start installation automatically.
- **Tuned for your PC** — Suggests memory based on available Windows commit memory and recommends crisp HiDPI resolutions for your display and DPI scaling.
- **Pre-configured system language** — Choose your macOS language up front so Recovery and Setup Assistant launch in your preferred language.
- **Import existing disks** — Reuse an existing `.qcow2`, VMDK, or RAW disk when creating a VM.

### Everyday Use

- **Windows interoperability** — Bidirectional clipboard (including images), shared folders with drag-and-drop file delivery, and optional read-only sharing of Windows drives to macOS Finder.
- **Native IME & Unicode input** — Type CJK characters, emoji, and Windows IME text directly into the VM.
- **Live status at a glance** — Screen preview plus live CPU, memory, and disk usage; copy a VM screenshot in one click.
- **System tray integration** — Closing the window keeps clipboard and shared folders running in the background; start, stop, or keep macOS awake from the tray.
- **Edit settings anytime** — Change VM settings even while running; the UI clearly shows whether changes apply immediately or on next start. Enter or exit Recovery mode in one click.
- **Light & dark appearance, English & Chinese UI** — Automatically detects your Windows display language on first launch.

### Performance

- **GPU acceleration** — Accelerate macOS Metal graphics with your Windows discrete Vulkan GPU.
- **Performance-core scheduling** — Automatically pins VMs to P-cores on hybrid CPUs to reduce stutter, or configure per-VM processor affinity live without restarting.
- **Pre-start memory check** — Warns before starting if Windows commit memory is too low to allocate the VM.

### Power Features

- **Instant CoW clones** — Derive an independent copy-on-write clone from any stopped VM in seconds with near-zero initial disk overhead.
- **Restore points** — Save an offline qcow2 snapshot before OS updates or major changes, and roll back with one click.
- **Disk management** — Grow virtual disks or reclaim unused sparse space from stopped VMs.
- **SSH helpers** — Port forwarding, one-click terminal launch, `~/.ssh/config` writer, and VS Code Remote-SSH integration.
- **Built-in CLI** — Run host diagnostics, manage runtimes, download installers, and create, configure, start, or stop VMs from scripts.
- **Diagnostics & Win10 compatibility** — Export a redacted diagnostics archive (`.zip`) in one click; seamless cold-reboot handling on Windows 10 when macOS restarts itself.

<br />

## Quick Start

### Requirements

- Windows 10 / 11 (64-bit) with CPU virtualization enabled in BIOS (Intel VT-x / AMD-V)
- Discrete Vulkan-capable GPU (NVIDIA RTX series recommended)
- 16 GB+ RAM recommended
- 150 GB+ free disk space recommended, 60 GB minimum (an offline installer is ~20 GB and virtual disks grow with use); an internal non-system drive is recommended

### Installation

Download the single-file `reims-go.exe` from [Releases](https://github.com/Nwflower/Reims-Go/releases) and double-click to run.

<details>
<summary>Build from source</summary>

Requires [Go](https://go.dev/dl/), [Node.js](https://nodejs.org), [pnpm](https://pnpm.io), and [Wails](https://wails.io/docs/gettingstarted/installation):

```powershell
git clone https://github.com/Nwflower/Reims-Go
cd Reims-Go
wails build
```

The binary is written to `build\bin\reims-go.exe`.

</details>

### Getting Started

1. **Initial setup** — Pick a data folder on first launch, check host readiness (enable WHPX with one click and reboot Windows if needed), and install the runtime online.
2. **Create a VM** — Click **+** in the sidebar, choose **Offline installer** (or pre-download one on the **Installers** page), and configure CPU, memory, and disk size.
3. **Install macOS** — Start the VM and follow the on-screen Recovery guide: open Terminal in Recovery and click the keyboard icon to type the install command automatically; once Setup Assistant appears, click **Exit recovery mode**.
4. **Install Guest Tools** — On the macOS desktop, click **Install…** on the Guest Tools row in Reims-Go and run the command shown in macOS Terminal to enable clipboard sync, shared folders, and IME input.
5. **Daily management** — Settings, restore points, and SSH tools are on the VM page; the **More** menu provides Send text, Recovery mode, CoW cloning, and diagnostics export.

### Command Line

The CLI lives inside the same `reims-go.exe`: running it with no arguments opens the window, while passing a subcommand executes in the terminal.

```powershell
reims-go doctor | Out-Host                    # Inspect host environment
reims-go runtime fetch | Out-Host             # Install portable runtime online
reims-go installer download tahoe | Out-Host  # Download offline installer (resumable)
reims-go vm create macos-tahoe | Out-Host     # Create a VM
reims-go vm start macos-tahoe | Out-Host      # Start the VM
reims-go vm stop macos-tahoe | Out-Host       # Shut down the VM
```

In interactive PowerShell or cmd, pipe to `| Out-Host` so the terminal waits for the command to finish and returns its exit code. Run `reims-go help` to view all commands; pass `--lang en-US` or `--lang zh-CN` to override the output language.

<br />

## Screenshots

<table>
  <tr>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./.github/readme/host-dark.webp" />
        <img src="./.github/readme/host-light.webp" alt="Engine page" />
      </picture>
      <p align="center"><sub>Engine</sub></p>
    </td>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./.github/readme/vm-dark.webp" />
        <img src="./.github/readme/vm-light.webp" alt="Virtual machine page" />
      </picture>
      <p align="center"><sub>Virtual Machine</sub></p>
    </td>
  </tr>
  <tr>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./.github/readme/settings-dark.webp" />
        <img src="./.github/readme/settings-light.webp" alt="VM settings" />
      </picture>
      <p align="center"><sub>VM Settings</sub></p>
    </td>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./.github/readme/wizard-dark.webp" />
        <img src="./.github/readme/wizard-light.webp" alt="New virtual machine wizard" />
      </picture>
      <p align="center"><sub>New Virtual Machine</sub></p>
    </td>
  </tr>
</table>

<br />

## License & Notice

- **Open-source license**: Reims-Go itself is licensed under [Apache-2.0](./LICENSE). Bundled runtime components such as QEMU are distributed as separate executables; see [`NOTICE.md`](./NOTICE.md) for third-party licenses. Every runtime release ships with its corresponding source archive.
- **About macOS**: Reims-Go does not include or distribute any Apple system files; installers are downloaded directly from Apple on the user's machine. **The macOS Software License Agreement permits virtualization only on Apple-branded hardware** — evaluate your own compliance responsibilities on non-Apple hardware. This project is not affiliated with Apple Inc.; macOS is a registered trademark of Apple Inc.

## Links

- [LINUX DO](https://linux.do/) — Community forum

<br />

## Star History

<a href="https://www.star-history.com/#Nwflower/Reims-Go&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=Nwflower/Reims-Go&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=Nwflower/Reims-Go&type=Date" />
    <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=Nwflower/Reims-Go&type=Date" />
  </picture>
</a>
