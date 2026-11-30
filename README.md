<p align="center">
  <a href="https://github.com/Nwflower/Reims-Go">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="./.github/readme/banner-dark.svg" />
      <img src="./.github/readme/banner-light.svg" width="440" alt="Reims-Go" />
    </picture>
  </a>
</p>

<p align="center">
  <strong>在 Windows 上开一台带 GPU 加速的 macOS 虚拟机——免编译，开箱即用。</strong><br />
  基于 <a href="https://github.com/steelbrain/reims-vgpu">reims-vgpu</a>：QEMU + WHPX 虚拟化，macOS 的 Metal 调用经 Vulkan 交给 Windows 显卡执行。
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
  <a href="https://github.com/Nwflower/Reims-Go/releases"><strong>下载</strong></a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="#界面">界面</a> ·
  <a href="./docs/roadmap.md">路线图</a>
</p>

<p align="center">
  <strong>简体中文</strong> · <a href="./README.en.md">English</a>
</p>

<br />

<p align="center">
  <img src="./.github/readme/hero.webp" width="100%" alt="Reims-Go 主窗口：浅色外观下的虚拟机页与深色外观下的内核页" />
</p>

<br />

Reims-Go 是 [reims-vgpu](https://github.com/steelbrain/reims-vgpu) 的 Windows 桌面应用。从检查电脑、安装运行时、下载 macOS，到创建和日常使用虚拟机，都在一个窗口里完成。

> 早期迭代中，功能与界面仍在持续打磨。

<br />

## 特性

### 开箱即用

- **不用编译** — 运行时在应用里一键下载安装，不用装 MSYS2、Rust，也不用自己编译。GitHub 连不上时自动改从 GitCode 国内镜像下载，并沿用 Windows 的系统代理设置。
- **先检查再开工** — 首次打开会检查虚拟化、显卡和内存；虚拟化没开的话可以一键开启。
- **不占 C 盘** — 运行时、安装包、虚拟磁盘和临时文件都放在你选的数据目录里。

### 装机

- **安装包直接从 Apple 下载** — 在 Windows 上下载完整安装包，可以暂停和续传；装机过程不用联网。
- **不用手敲命令** — 装机命令点一下就自动键入到 macOS 的恢复终端，抹盘和安装都会自动完成。
- **按本机配置推荐** — 内存大小按电脑的空闲内存推荐，分辨率按显示器和缩放推荐清晰的 HiDPI 档位。
- **装机界面用中文** — 可以提前选好 macOS 系统语言，恢复模式和设置助理不再只有英文。
- **导入已有磁盘** — 新建时可以直接用现成的 VMDK 或 RAW 磁盘。

### 日常使用

- **和 Windows 互通** — 双向剪贴板（包括图片）和共享文件夹，把文件拖到窗口里就能传进 macOS；还可以把 Windows 磁盘以只读方式共享给 macOS。
- **直接打中文** — 中文、emoji 和 Windows 输入法都能直接输入到虚拟机。
- **一眼看清状态** — 页面上有屏幕预览，以及 CPU、内存、磁盘的实时占用；一键截屏并复制。
- **常驻托盘** — 关掉窗口后剪贴板和共享照常工作，可以从托盘启动或关闭虚拟机，也可以让 macOS 保持唤醒。
- **随时修改设置** — 虚拟机运行时也能改设置，界面会说明改动是立即生效还是下次启动生效；一键进入或退出恢复模式。
- **浅色、深色外观，中英双语** — 首次启动自动识别 Windows 系统语言。

### 性能

- **显卡加速** — 用 Windows 上的独立显卡加速 macOS 的图形显示。
- **自动挑选性能核** — 在大小核处理器上，虚拟机自动跑在性能核上，减少卡顿；也可以给每台虚拟机单独指定用哪些核，运行中修改立即生效。
- **启动前检查内存** — 内存不够时会先提示，避免启动到一半失败。

### 进阶

- **秒级派生副本** — 已关机的虚拟机可以秒级派生出一台独立副本，副本只记录与原机的差异，刚派生时几乎不占额外空间。
- **恢复点** — 升级系统或大改环境前留一个恢复点，出问题时一键回滚。
- **磁盘管理** — 关机后可以给虚拟磁盘扩容，或回收没有用到的空间。
- **SSH** — 端口转发，一键打开终端、写入 `~/.ssh/config` 或用 VS Code 远程连接。
- **命令行** — 检查环境、安装运行时、下载安装包，以及新建、修改、启动和关闭虚拟机，都能在命令行里完成，方便写脚本。
- **排障** — 一键导出已去掉隐私信息的日志包；Windows 10 上 macOS 自己重启时也能正常回到系统。

<br />

## 快速开始

### 环境要求

- Windows 10 / 11（64 位），处理器支持虚拟化，并已在 BIOS 里开启 Intel VT-x / AMD-V
- 支持 Vulkan 的独立显卡（推荐 NVIDIA RTX 系列）
- 内存建议 16 GB 以上
- 可用磁盘空间建议 150 GB 以上，至少 60 GB（一个安装包约 20 GB，虚拟磁盘会随使用增长）；最好不要放在系统盘或外置盘

### 安装

前往 [Releases](https://github.com/Nwflower/Reims-Go/releases) 下载单文件 `reims-go.exe`，双击即可运行。

<details>
<summary>从源码构建</summary>

需预先安装 [Go](https://go.dev/dl/)、[Node.js](https://nodejs.org)、[pnpm](https://pnpm.io) 与 [Wails](https://wails.io/docs/gettingstarted/installation)：

```powershell
git clone https://github.com/Nwflower/Reims-Go
cd Reims-Go
wails build
```

产物位于 `build\bin\reims-go.exe`。

</details>

### 上手步骤

1. **初始化** — 首次打开时按引导选好数据目录，完成电脑检查（虚拟化没开可以一键开启，之后需要重启 Windows），再在线安装运行时。
2. **新建虚拟机** — 点侧边栏的 **+**，安装来源选「离线安装包」（也可以先到「安装包」页下载好），再设好 CPU、内存和磁盘。
3. **安装 macOS** — 启动虚拟机，按页面上的装机引导操作：在恢复终端里点键盘图标，装机命令会自动键入，抹盘和安装随即开始；看到「设置助理」后点「退出恢复模式」。
4. **安装 Guest Tools** — 进入 macOS 桌面后，在虚拟机页 Guest Tools 一行点「安装…」，再到 macOS 终端里运行页面给出的命令。装好后剪贴板、共享文件夹和中文输入就能用了。
5. **日常管理** — 设置、恢复点和 SSH 都在虚拟机页上；「更多」菜单里还有发送文本、进入恢复模式、派生副本、导出排障日志等操作。

### 命令行

命令行就在同一个 `reims-go.exe` 里：不带参数会打开窗口，带上子命令就在终端里执行。

```powershell
reims-go doctor | Out-Host                    # 检查电脑环境
reims-go runtime fetch | Out-Host             # 在线安装运行时
reims-go installer download tahoe | Out-Host  # 下载安装包（支持续传）
reims-go vm create macos-tahoe | Out-Host     # 新建虚拟机
reims-go vm start macos-tahoe | Out-Host      # 启动虚拟机
reims-go vm stop macos-tahoe | Out-Host       # 关闭虚拟机
```

在 PowerShell 或 cmd 里直接输入命令时，要加上 `| Out-Host`，终端才会等命令执行完再返回。运行 `reims-go help` 可以查看全部子命令，加 `--lang en-US` 会改成英文输出。

<br />

## 界面

<table>
  <tr>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./.github/readme/host-dark.webp" />
        <img src="./.github/readme/host-light.webp" alt="内核页" />
      </picture>
      <p align="center"><sub>内核</sub></p>
    </td>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./.github/readme/vm-dark.webp" />
        <img src="./.github/readme/vm-light.webp" alt="虚拟机页" />
      </picture>
      <p align="center"><sub>虚拟机</sub></p>
    </td>
  </tr>
  <tr>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./.github/readme/settings-dark.webp" />
        <img src="./.github/readme/settings-light.webp" alt="虚拟机设置" />
      </picture>
      <p align="center"><sub>虚拟机设置</sub></p>
    </td>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./.github/readme/wizard-dark.webp" />
        <img src="./.github/readme/wizard-light.webp" alt="新建虚拟机向导" />
      </picture>
      <p align="center"><sub>新建虚拟机</sub></p>
    </td>
  </tr>
</table>

<br />

## 许可与声明

- **开源协议**：Reims-Go 本身采用 [Apache-2.0](./LICENSE) 协议。运行时里的 QEMU 等组件作为独立程序随附，各自的许可证见 [`NOTICE.md`](./NOTICE.md)；每个运行时 Release 都附带对应的源码包。
- **关于 macOS**：Reims-Go 不包含、不分发任何 Apple 系统文件，安装包由本机直连 Apple 服务器获取。**macOS 软件许可协议仅允许在 Apple 硬件上虚拟化**，在非 Apple 硬件上使用请自行评估合规责任。本项目与 Apple Inc. 无关，macOS 为 Apple Inc. 注册商标。

## 友情链接

- [LINUX DO](https://linux.do/) — 新的理想型社区

<br />

## Star History

<a href="https://www.star-history.com/#Nwflower/Reims-Go&Date">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=Nwflower/Reims-Go&type=Date&theme=dark" />
    <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=Nwflower/Reims-Go&type=Date" />
    <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=Nwflower/Reims-Go&type=Date" />
  </picture>
</a>
