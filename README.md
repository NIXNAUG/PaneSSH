<p align="center">
  <img src="resources/icon.png" alt="PaneSSH 图标" width="112" height="112">
</p>

<h1 align="center">PaneSSH</h1>

<p align="center">
  <a href="https://github.com/NIXNAUG/PaneSSH/releases/latest"><img src="https://img.shields.io/github/v/release/NIXNAUG/PaneSSH?label=%E7%89%88%E6%9C%AC" alt="版本"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/%E8%AE%B8%E5%8F%AF-AGPL--3.0-blue" alt="许可"></a>
  <img src="https://img.shields.io/badge/%E5%B9%B3%E5%8F%B0-Windows%20%7C%20macOS%20%7C%20Android-555555" alt="平台">
</p>

<p align="center">
  <a href="https://github.com/NIXNAUG/PaneSSH/releases/latest">下载</a> ·
  <a href="使用说明.md">使用说明</a> ·
  <a href="docs/开发.md">开发说明</a> ·
  <a href="https://github.com/NIXNAUG/PaneSSH/issues">问题反馈</a>
</p>

PaneSSH 是一款原生 SSH / SFTP 客户端，支持 Windows 和 macOS，并提供安卓简化版，主要面向在远程 GPU 服务器上使用 tmux 运行训练任务的用户。

连接服务器后，无需进入会话，即可查看每个 tmux 会话正在执行的命令、最新输出和训练进度，以及服务器的显卡、CPU、内存等状态。终端、文件管理和 AI 助手也在同一个窗口中。

## 截图

<table>
  <tr>
    <td width="50%" align="center">
      <img src="docs/images/server-tmux.png" alt="服务器页面：上方是系统指标，下方每个 tmux 会话一张卡片" width="100%"><br>
      tmux 会话与训练进度
    </td>
    <td width="50%" align="center">
      <img src="docs/images/metrics.png" alt="指标页：每台服务器一张卡片" width="100%"><br>
      服务器与显卡指标
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="docs/images/terminals.png" alt="终端页：所有服务器上的会话" width="100%"><br>
      所有服务器的会话
    </td>
    <td width="50%" align="center">
      <img src="docs/images/terminal-ai.png" alt="左侧是终端，右侧是 AI 助手" width="100%"><br>
      终端与 AI 助手
    </td>
  </tr>
  <tr>
    <td width="50%" align="center">
      <img src="docs/images/files.png" alt="分屏：两个 tmux 会话和两个文件目录在同一个界面" width="100%"><br>
      分屏：终端与文件
    </td>
    <td width="50%" align="center">
      <img src="docs/images/editor.png" alt="编辑器：左侧是文件夹，右侧是代码" width="100%"><br>
      内置编辑器（深色外观）
    </td>
  </tr>
  <tr>
    <td colspan="2" align="center">
      <img src="docs/images/android.png" alt="安卓版的三个界面：指标、服务器和 tmux 会话、AI 助手" width="80%"><br>
      安卓版
    </td>
  </tr>
</table>

## 功能

- **tmux 与训练进度**
  - 以卡片列出服务器上的 tmux 会话，显示当前命令和最近几行输出，点击进入会话
  - 识别 Ultralytics（YOLO）、tqdm、Lightning 和 Keras 的输出，显示轮次、百分比和剩余时间
  - 新建、重命名和结束会话；可为服务器指定默认会话，打开终端时自动进入
  - 任务运行结束后发送系统通知

- **指标监控**
  - 集中显示多台服务器的 CPU、内存、显卡、磁盘、网络和 I/O
  - 多张显卡逐卡显示占用率、显存和温度，并可查看占用显存的进程；支持显存与内存共用的机器
  - 登录信息已保存的服务器在启动后自动连接，可关闭

- **终端**
  - 分屏：在同一个界面中显示多个终端、文件和 tmux 会话，可来自不同服务器，自动排列
  - 滚动查看历史输出，在 tmux 会话中同样可用，无需修改 tmux 配置
  - 终端搜索和断线自动重连
  - 根据服务器的命令历史提示命令，并支持路径补全
  - 深色、浅色各 4 套配色，可导入 iTerm2（`.itermcolors`）和 Xshell（`.scs`）配色
  - 关键字高亮、输出编码、字体和光标均可设置，快捷键可自定义

- **文件管理**
  - 上传、下载、拖放和文件夹传输，传输队列支持暂停和继续
  - 内置编辑器：文件夹目录、多文件、语法高亮、查找替换和未保存改动标记，保存后直接写回服务器
  - 代码补全：Python 按项目所用的环境识别已安装的库和自己的模块，其他语言补全关键字和文件中的名称
  - 在两台服务器之间直接复制文件
  - 可通过 sudo 访问文件；服务器没有 SFTP 时自动改用 SCP

- **AI 助手**
  - 在终端右侧打开，可读取服务器状态、分析日志、执行命令和编辑文件
  - 使用自己的 API 密钥接入 DeepSeek、OpenAI、Anthropic 等服务商，或使用本机已安装的 Claude Code、Codex 等智能体
  - 提供询问、自动审核和完全允许三种权限

- **服务器与凭据**
  - 从 `~/.ssh/config` 导入，或通过 `user@host:port` 快速连接
  - 支持密码、OpenSSH / PEM / PuTTY 密钥、OpenSSH 证书和 SSH Agent
  - 支持多级跳板机和 HTTP / SOCKS5 代理
  - 加密备份服务器、凭据和设置，可在其他电脑上恢复

- **手机和平板**
  - 安卓版包含指标、tmux 会话、终端、文件、编辑器和 AI 助手，平板上可并排显示
  - 从电脑版的加密备份导入服务器和设置

- **界面**
  - 浅色与深色主题，支持背景图片和界面缩放
  - 简体中文、繁体中文、英文、日文和韩文

- **更新**
  - 自动检查新版本，可选择提醒、自动更新或关闭；更新文件经过签名校验

## 安装

从 [Releases](https://github.com/NIXNAUG/PaneSSH/releases/latest) 下载对应系统的文件：

| 系统 | 文件 | 说明 |
| --- | --- | --- |
| Windows 10 / 11（x64） | `panessh-setup-<版本>-amd64.exe` | 安装版 |
| Windows 10 / 11（x64） | `PaneSSH-<版本>-windows-x64.zip` | 免安装版，解压后运行 `PaneSSH.exe` |
| macOS 13 及以上（Apple 芯片） | `PaneSSH-<版本>-arm64.dmg` | 打开后将 PaneSSH 拖入 Applications |
| macOS 13 及以上（Intel 芯片） | `PaneSSH-<版本>-intel.dmg` | 同上 |
| Android 8.0 及以上（arm64） | `PaneSSH-<版本>-android-arm64.apk` | 手机和平板通用，新版本需手动下载安装 |

安装包未购买代码签名证书，首次运行时系统会拦截：

- **Windows**：选择「更多信息 → 仍要运行」
- **macOS**：在「系统设置 → 隐私与安全性」中选择「仍要打开」

服务器端只需能通过 SSH 登录，不用部署 PaneSSH 的组件。显示会话依赖服务器上的 `tmux`；显卡信息通过 `nvidia-smi` 读取，目前仅支持 NVIDIA 显卡。

## 快速开始

1. 点击右上角的 **+**，选择「添加服务器」，填写地址、用户名，以及密码或密钥
2. 保存后打开该服务器，首次连接时核对并确认主机密钥
3. 在服务器页面查看指标和 tmux 会话，点击会话卡片进入终端

分屏、跳板机、AI 配置、备份和常见问题见[使用说明](使用说明.md)。

## 数据与隐私

- 不需要注册账号，不收集使用数据
- 每天向 GitHub 查询一次新版本，可在「更多 → 关于」中关闭
- 密码、私钥和 API 密钥加密保存在本机，主密钥由系统钥匙串（安卓为系统密钥库）保管
- 使用 AI 助手时，提问内容和助手读取到的服务器输出会发送给所选的 AI 服务商

## 开发

使用 Go 和 [MyGo](https://github.com/egoist/mygo) 编写，界面为原生绘制。需要 Go 1.27.3 或更新版本，不需要 cgo。

```sh
# 运行
go run .

# 测试
go test ./...

# 打包 Windows 版
go tool mygo build -platform windows/amd64
```

代码结构和其他平台的打包方法见[开发说明](docs/开发.md)，提交代码前请阅读 [AGENTS.md](AGENTS.md)。

## 致谢与许可

PaneSSH 基于 Licoy 及贡献者开发的 [SSHYard](https://github.com/Licoy/sshyard) 1.15.1 修改而来，感谢原作者的工作。本项目不是 SSHYard 的官方版本，使用中的问题请在本仓库反馈。修改内容见 [NOTICE](NOTICE)。

本项目以 [GNU Affero General Public License v3.0](LICENSE) 发布。分发本软件时须同时提供完整源码，并保留 `LICENSE` 和 `NOTICE`。第三方图标的许可见 `resources/licenses/`、`internal/ui/icons/` 和 `internal/ai/brands/`。
