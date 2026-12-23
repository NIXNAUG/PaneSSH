<div align="center">

<img src="resources/icon.png" alt="PaneSSH" width="104" height="104">

# PaneSSH

**一打开，就知道训练跑到哪了。**

为 tmux 和 GPU 服务器设计的桌面 SSH 客户端

[![Release](https://img.shields.io/github/v/release/NIXNAUG/PaneSSH?label=%E6%9C%80%E6%96%B0%E7%89%88%E6%9C%AC)](https://github.com/NIXNAUG/PaneSSH/releases/latest)
[![License](https://img.shields.io/badge/license-AGPL--3.0-blue)](LICENSE)
![Windows](https://img.shields.io/badge/Windows-x64-0078D4)
![macOS](https://img.shields.io/badge/macOS-Apple%20%E8%8A%AF%E7%89%87%EF%BC%88%E6%B5%8B%E8%AF%95%E7%89%88%EF%BC%89-555555)

[**下载**](https://github.com/NIXNAUG/PaneSSH/releases/latest) · [使用说明](使用说明.md) · [反馈问题](https://github.com/NIXNAUG/PaneSSH/issues)

<img src="docs/images/server-tmux.png" alt="服务器页面：每个 tmux 会话一张卡片，显示训练进度和最新输出" width="820">

</div>

## 它解决什么问题

在服务器上用 tmux 跑训练，想看一眼进度，通常要先连上服务器、`tmux ls`、`tmux attach`，看完再退出来，几台服务器就要重复几遍。

PaneSSH 把这些直接放在界面上：**每台服务器有哪些 tmux 会话、训练到第几轮、还要多久、GPU 空不空，打开就能看到。** 想操作时点一下就进入会话。

## 功能

| | |
| --- | --- |
| **tmux 预览** | 不进入会话，就能看到正在运行的命令和最新输出；可以新建、重命名、结束会话 |
| **训练进度** | 自动识别第几轮、百分比、速度和剩余时间，支持 YOLO（Ultralytics）、tqdm、Lightning、Keras |
| **GPU 和系统指标** | 多台服务器的 GPU、显存、温度、CPU、内存、磁盘、网络放在一页；多张显卡逐卡显示 |
| **终端** | 标签页、分屏、命令补全、断线重连、任务跑完通知 |
| **文件管理** | 浏览、上传、下载、拖放，直接编辑服务器上的文件 |
| **AI 助手** | 在终端旁边帮你查问题、执行命令；接入你自己的 API 密钥，支持 DeepSeek、OpenAI、Anthropic 等 |

服务器上不需要安装任何东西。看 tmux 会话需要服务器有 `tmux`，看显卡需要 NVIDIA 驱动自带的 `nvidia-smi`。

## 截图

| 所有服务器的状态 | 所有正在跑的会话 |
| --- | --- |
| ![指标页](docs/images/metrics.png) | ![终端页](docs/images/terminals.png) |
| **终端和 AI 助手** | **文件管理** |
| ![终端和 AI](docs/images/terminal-ai.png) | ![文件页](docs/images/files.png) |

<sub>截图使用演示数据。</sub>

### Mac 版

| 服务器和 tmux 会话 | 指标 |
| --- | --- |
| ![Mac 版服务器页面](docs/images/mac-server.png) | ![Mac 版指标页](docs/images/mac-metrics.png) |

<sub>Mac 版跟随系统使用深色外观。截图来自真实服务器，服务器地址和用户名已替换。</sub>

## 下载和安装

到 [Releases](https://github.com/NIXNAUG/PaneSSH/releases/latest) 下载：

| 系统 | 文件 | 说明 |
| --- | --- | --- |
| Windows 10 / 11（x64） | `panessh-setup-…-amd64.exe` | 安装版，推荐 |
| Windows 10 / 11（x64） | `PaneSSH-…-windows-x64.zip` | 免安装版，解压后运行 `PaneSSH.exe` |
| macOS（Apple 芯片） | `PaneSSH-…-arm64.dmg` | 测试版，仅支持 M 系列芯片，不支持 Intel |

> 安装包没有代码签名，Windows 会提示“未知发布者”，点「更多信息 → 仍要运行」即可；Mac 首次打开被拦时，到“系统设置 → 隐私与安全性”点“仍要打开”。安装出错见[使用说明](使用说明.md#一安装和升级)。

## 三步开始

1. 点右上角的 **+** →「添加服务器」，填地址、用户名、密码或密钥。已有 `~/.ssh/config` 可以直接导入。
2. 保存后点开它，确认主机密钥。
3. 页面上就是这台服务器的指标和 tmux 会话，点会话卡片进入。

更多用法见[使用说明](使用说明.md)。

## 隐私和安全

- 没有账号，不收集使用数据。
- 密码、私钥和 API 密钥加密保存在本机，主密钥放在系统钥匙串里。
- AI 默认只能直接执行只读操作，其他操作先征求你的同意。你的问题和它读到的服务器输出，会发给你选的 AI 服务商。

## 参与开发

用 Go 编写，原生界面，不使用网页内核。构建方法和代码结构见[开发说明](docs/开发.md)，改代码的约定见 [AGENTS.md](AGENTS.md)。

遇到问题或有建议，欢迎提 [Issue](https://github.com/NIXNAUG/PaneSSH/issues)。

## 许可

PaneSSH 基于 [SSHYard](https://github.com/Licoy/sshyard) 1.15.1（作者 Licoy 及贡献者）修改，修改时间是 2026 年 12 月，改了什么见 [NOTICE](NOTICE)。感谢原作者的工作。PaneSSH 不是 SSHYard 的官方版本，使用中的问题请提到本仓库，不要反馈给原作者。

本项目和原项目一样，以 [GNU Affero General Public License v3.0](LICENSE) 发布。把程序发给别人时，要同时提供完整源码，并保留 `LICENSE` 和 `NOTICE`。第三方图标的许可在 `resources/licenses/`、`internal/ui/icons/` 和 `internal/ai/brands/`。
