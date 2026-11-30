# FileVault 开机输入

在 Windows x64 上，带 FileVault 的 Intel macOS 虚拟机会先进入由 OpenCore 支持的开机解锁界面。此处的输入由固件处理。脚本为使用 OpenCore 1.0.8 的 Reims x86-64 虚拟机生成一份新的启动镜像。应用仍使用原有的 QEMU USB 平板和键盘。

- 鼠标按虚拟平板的绝对坐标定位，可移动光标并点击。
- 小键盘数字在 FileVault 解锁时可直接输入。使用 OpenCore 的 `OpenUsbKbDxe.efi` 并关闭通用 `KeySupport`，避免两个键盘驱动同时处理输入。

## 开机解锁预览

| 点击输入法菜单 | 小键盘输入测试数字 |
| --- | --- |
| ![鼠标点开输入法菜单](screenshots/filevault-pointer.png) | ![测试数字进入密码框](screenshots/filevault-keypad.png) |

## 生成和使用

使用 Windows 上的 Python 3.11 或更新版本、Clang、`lld-link` 和便携运行时的 `qemu-img.exe`。将虚拟机正常关机。以下示例从本仓库根目录运行，`$vmDir` 是虚拟机目录，`$runtimeDir` 是便携运行时目录，`$depsDir` 是存放依赖的目录。

```powershell
python -m pip install pyfatfs==1.1.0
git clone --depth 1 --branch 1.0.8 https://github.com/acidanthera/OpenCorePkg.git "$depsDir\OpenCorePkg"
git clone --depth 1 --filter=blob:none --sparse --branch edk2-stable202608 https://github.com/tianocore/edk2.git "$depsDir\edk2"
git -C "$depsDir\edk2" sparse-checkout set MdePkg/Include
```

`$openCoreZip` 指向缓存中的 `OpenCore-1.0.8-RELEASE.zip`，也可以从 [OpenCore 1.0.8 发布页](https://github.com/acidanthera/OpenCorePkg/releases/tag/1.0.8)下载。以下命令保留原镜像并校验新镜像。

```powershell
python scripts/filevault-input/build-image.py --image "$vmDir\opencore.qcow2" --output "$vmDir\opencore-filevault.qcow2" --qemu-img "$runtimeDir\qemu\bin\qemu-img.exe" --opencore-zip $openCoreZip --opencore-source "$depsDir\OpenCorePkg" --edk2 "$depsDir\edk2"
```

停机时用新镜像替换启动镜像并保留回退文件。确保备份名尚未使用。

```powershell
[IO.File]::Replace("$vmDir\opencore-filevault.qcow2", "$vmDir\opencore.qcow2", "$vmDir\opencore-before-filevault.qcow2")
```

要回退，在停机后将备份恢复为 `opencore.qcow2`。使用应用的「重建 OpenCore」后，需要对重建后的镜像重新运行此脚本。
