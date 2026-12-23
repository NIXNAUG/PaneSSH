<div align="center">

<img src="resources/icon.png" alt="PaneSSH" width="104" height="104">

# PaneSSH

给在服务器上跑训练的人用的 SSH 客户端

[![Release](https://img.shields.io/github/v/release/NIXNAUG/PaneSSH?label=%E6%9C%80%E6%96%B0%E7%89%88%E6%9C%AC)](https://github.com/NIXNAUG/PaneSSH/releases/latest)
[![License](https://img.shields.io/badge/license-AGPL--3.0-blue)](LICENSE)
![Windows](https://img.shields.io/badge/Windows-x64-0078D4)
![macOS](https://img.shields.io/badge/macOS-Apple%20%E8%8A%AF%E7%89%87%EF%BC%88%E6%B5%8B%E8%AF%95%E7%89%88%EF%BC%89-555555)

[下载](https://github.com/NIXNAUG/PaneSSH/releases/latest) · [使用说明](使用说明.md) · [提问题](https://github.com/NIXNAUG/PaneSSH/issues)

</div>

我平时把模型放在服务器的 tmux 里跑，人走开了又总想看看跑到哪了。每次都得先连上去，`tmux ls`，`tmux attach`，看一眼再退出来，服务器一多就很烦。

所以有了 PaneSSH。打开它就能看到每台服务器上开着哪些 tmux 会话，训练跑到第几轮，大概还要多久。想进去看看或者敲两行命令，点一下那张卡片就行。

<p align="center">
<img src="docs/images/server-tmux.png" alt="一台服务器的页面，每个 tmux 会话是一张卡片，上面有训练进度和最后几行输出" width="820">
</p>

YOLO（Ultralytics）、tqdm、Lightning 和 Keras 的进度条它都认得。自己写的 `print` 认不出进度，不过最后几行输出照样看得到。

## 还能干什么

### 找一台空着的显卡

几台服务器的显卡、CPU、内存和硬盘都在一页上。一台机器有好几张卡的话会分开列，哪张闲着一看就知道。

![指标页，每台服务器一张卡片](docs/images/metrics.png)

### 传文件、改配置

直接拖进窗口就能上传。双击文件可以打开来改，保存就写回服务器，改个参数不用再开别的软件。

![文件页](docs/images/files.png)

### 报错了让 AI 看看

终端右边可以打开 AI，让它看报错、翻日志，也可以让它帮你跑命令。默认它只能自己查看，要动服务器上的东西会先问你。密钥填你自己的，DeepSeek、OpenAI、Anthropic 都可以。

![终端右边开着 AI](docs/images/terminal-ai.png)

标签页、分屏、命令补全、断线重连这些终端常用的也都有，任务跑完还会弹个通知。

服务器那边什么都不用装，能 SSH 上去就能用。显卡信息是从 `nvidia-smi` 读的，所以目前只支持 NVIDIA 的卡。

## 下载

都在 [Releases](https://github.com/NIXNAUG/PaneSSH/releases/latest) 里：

- Windows 10 / 11：下载 `panessh-setup-…-amd64.exe`，双击安装。不想安装就下载 zip，解压出来直接运行。
- Mac：下载 `PaneSSH-…-arm64.dmg`，只支持 M 系列芯片。Mac 版刚做出来，还在测试，碰到毛病请告诉我。

我没有买签名证书，所以第一次打开时系统会拦一下。Windows 上点“更多信息 → 仍要运行”，Mac 上去“系统设置 → 隐私与安全性”里点“仍要打开”，之后就正常了。

Mac 上是这个样子（服务器地址和用户名换过了）：

![Mac 版，正在看一个训练任务](docs/images/mac-server.png)

## 第一次用

点右上角的 **+**，选“添加服务器”，填上地址、用户名和密码，用密钥登录也行。保存后点开这台服务器，就能看到上面的会话了。

电脑里已经有 `~/.ssh/config` 的话可以直接导入，不用一台台填。

分屏快捷键、跳板机、换电脑怎么搬数据这些，都写在[使用说明](使用说明.md)里。

## 密码存在哪

加密后存在你自己的电脑上。PaneSSH 不用注册账号，也不会上传你的使用数据。

用 AI 的时候要留意一下：你问的话，还有它读到的服务器内容，会发给你填的那家 AI 服务商。

## 提问题和改代码

用着不顺手，或者想要什么功能，直接开个 [Issue](https://github.com/NIXNAUG/PaneSSH/issues) 就好。

代码是用 Go 写的，怎么编译、代码怎么分的，看[开发说明](docs/开发.md)。动手改之前，先看一眼 [AGENTS.md](AGENTS.md)。

## 感谢

PaneSSH 是在 [SSHYard](https://github.com/Licoy/sshyard) 1.15.1 的基础上改出来的，谢谢 Licoy 和各位贡献者把它开源。我在 2026 年 12 月换了界面，加了 tmux 预览和显卡监控，也去掉了一些自己用不到的功能，具体写在 [NOTICE](NOTICE) 里。

它不是 SSHYard 的官方版本。用 PaneSSH 遇到问题请来这里提，不要去麻烦原作者。

代码和 SSHYard 一样用 [AGPL-3.0](LICENSE) 许可，可以自由使用和修改。如果要把软件发给别人，请把源码也一起给，并留着 `LICENSE` 和 `NOTICE` 这两个文件。用到的第三方图标，许可放在 `resources/licenses/`、`internal/ui/icons/` 和 `internal/ai/brands/`。
