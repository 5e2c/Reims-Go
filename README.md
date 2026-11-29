<p align="center">
  <a href="https://github.com/Nwflower/Reims-Go">
    <img src="./assets/logo.png" width="76" height="76" alt="Reims-Go" />
  </a>
</p>

<h1 align="center">Reims-Go</h1>

<p align="center">
  在 Windows 上开一台带 GPU 加速的 macOS 虚拟机——免编译，开箱即用。
</p>

<p align="center">
  <a href="https://github.com/Nwflower/Reims-Go/releases"><strong>下载</strong></a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="#界面">界面</a> ·
  <a href="./docs/roadmap.md">路线图</a>
</p>

<br />

<p align="center">
  <img src="./.github/readme/hero.webp" width="100%" alt="Reims-Go 主窗口：浅色外观下的虚拟机详情页与深色外观下的宿主与运行时页" />
</p>

<br />

Reims-Go 是 [reims-vgpu](https://github.com/steelbrain/reims-vgpu) 的 Windows 桌面应用。环境体检、运行时安装、下载 macOS 到创建并管理虚拟机，都在一个窗口里完成。

> 早期迭代中，功能与界面仍在持续打磨。

<br />

## 特性

- **开箱即用** — 预编译便携运行时一键在线安装，无需配置 MSYS2、Rust 或本地编译。
- **体检与调优** — 一键启用 WHPX、启动前校验提交内存、混合架构智能绑核（P-Core / 避开 LP-E 核），新建默认 NVMe。
- **离线装机** — 宿主机直连 Apple 断点续传下载；内置离线辅助盘与「粘贴为键入」，装机无需手敲长命令。
- **随时调整** — 运行中即可修改配置并标明生效时机，支持一键进出恢复模式；全部数据留在指定目录，不占 C 盘。
- **双端一致** — 浅色 / 深色外观与中英双语，GUI 与命令行共用同一套内核。

<br />

## 快速开始

### 环境要求

- Windows 10 / 11（64 位），支持 WHPX 虚拟化
- 支持 Vulkan 的独立显卡（推荐 NVIDIA RTX 系列）
- 150 GB 以上可用磁盘空间（建议非 C 盘）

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

1. **初始化** — 首次打开按引导选好数据目录、完成宿主机体检（未开 WHPX 可一键启用并重启），在线安装运行时。
2. **新建虚拟机** — 点侧边栏 **+**，选择「离线安装包（推荐）」或先在「安装包」页下载镜像，设定 CPU、内存与磁盘。
3. **安装 macOS** — 启动后在恢复终端点右侧键盘图标一键键入安装命令，脚本会自动抹盘并完成离线安装；看到「设置助理」后点「退出恢复模式」。
4. **日常管理** — 点齿轮图标随时调整设置，或在「更多」菜单中使用「粘贴为键入」与「进入恢复模式」。

### 命令行

命令行模式就在同一个 `reims-go.exe` 里：不带参数打开窗口，带子命令就在终端里执行。

```powershell
reims-go doctor | Out-Host                    # 环境体检
reims-go runtime fetch | Out-Host             # 在线安装运行时
reims-go installer download tahoe | Out-Host  # 下载离线安装包（支持续传）
reims-go vm create macos-tahoe | Out-Host     # 新建虚拟机
reims-go vm start macos-tahoe | Out-Host      # 启动虚拟机（交给托盘里的 Reims-Go，带剪贴板与共享目录）
```

`reims-go.exe` 是窗口程序，交互式 PowerShell / cmd 不会等它结束；加 `| Out-Host`（或任何管道、重定向）就会等命令执行完并给出退出码。脚本和 Agent 通过管道调用，不受影响。运行 `reims-go help` 查看全部子命令，加 `--lang en-US` 切换英文输出。

<br />

## 界面

<table>
  <tr>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./.github/readme/host-dark.webp" />
        <img src="./.github/readme/host-light.webp" alt="宿主与运行时页" />
      </picture>
      <p align="center"><sub>宿主与运行时</sub></p>
    </td>
    <td width="50%">
      <picture>
        <source media="(prefers-color-scheme: dark)" srcset="./.github/readme/vm-dark.webp" />
        <img src="./.github/readme/vm-light.webp" alt="关于此虚拟机页" />
      </picture>
      <p align="center"><sub>关于此虚拟机</sub></p>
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
