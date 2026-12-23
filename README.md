<p align="center">
  <img src="resources/icon.png" alt="PaneSSH 图标" width="112" height="112">
</p>

<h1 align="center">PaneSSH</h1>

<p align="center">给习惯用 tmux 跑训练的人用的桌面 SSH 客户端：打开就能看到每台服务器的 GPU、有哪些 tmux 会话、训练跑到第几轮，点一下就进去。</p>

PaneSSH 是原生桌面程序，不用网页内核。目前主要在 Windows x64 上使用，Mac 版能打包，还没有充分试过。

**下载**：[Releases](../../releases)　·　**怎么安装、怎么用**：[使用说明.md](使用说明.md)　·　下面的内容面向要看代码、改代码的人。

## 界面

| 指标：CPU / 内存 / GPU / 磁盘 | 服务器页：tmux 实时预览 |
| --- | --- |
| ![指标页，每台服务器一张卡片](docs/images/metrics.png) | ![服务器页，每个 tmux 会话一张卡片，显示训练进度和最新输出](docs/images/server-tmux.png) |
| **终端：所有活跃会话** | **终端和右侧的 AI** |
| ![终端页，列出活跃的 tmux 会话和服务器](docs/images/terminals.png) | ![终端里正在跑任务，右边是 AI 面板](docs/images/terminal-ai.png) |
| **服务器文件** | **更多：设置** |
| ![SFTP 文件列表，带上传按钮](docs/images/files.png) | ![更多页，设置按卡片分组](docs/images/more.png) |

*截图使用演示数据。*

## 功能

- **tmux**：列出每台服务器上的会话，不进入会话就能看到正在运行的命令和屏幕最后几行；可以新建、重命名、结束会话。
- **训练进度**：从屏幕输出里识别第几轮、百分比、速度和剩余时间，支持 Ultralytics（YOLO）、tqdm、Lightning 和 Keras。
- **指标**：CPU、内存、GPU、磁盘、网络和 I/O；多张 GPU 时逐卡显示占用、显存和温度。
- **终端**：多标签、分屏、自动补全、关键字高亮、断线重连、任务跑完通知，深浅色主题各一套配色。
- **文件**：SFTP 浏览、上传、下载、续传，用内置编辑器直接改远程文件；没有 SFTP 的服务器改用 scp。
- **AI**：在终端右边打开，可以读服务器状态、执行命令，会改动系统的操作先问你；支持 OpenAI、Anthropic 等接口格式，也可以让本机的智能体通过 MCP / Skill 使用你的服务器。
- **登录**：密码、私钥、SSH Agent、一次性验证码，支持跳板机和代理；密码加密保存在本机。

## 从源码构建

需要 [Go](https://go.dev/dl/) 1.27.3 或更新版本，不需要 cgo。生成安装包要用 [NSIS](https://nsis.sourceforge.io/)，在 Windows 上打包时如果没装，会自动下载。

```sh
# 国内网络建议先设置模块代理
go env -w GOPROXY=https://goproxy.cn,direct

# 直接运行
go run .

# 打包 Windows 版，结果在 build/windows-amd64/
go tool mygo build -platform windows/amd64
```

打包得到 `PaneSSH.exe`（免安装）和 `panessh-setup-<版本>-amd64.exe`（安装包）。只要 `PaneSSH.exe` 时加 `-skip-installer`。

**Mac 版**：没有 Mac 也能打包。把源码推到 GitHub 后，在仓库页面点 Actions → 打包 Mac 版 → Run workflow，跑完在页面底部下载 `.dmg`。在自己的 Mac 上则运行 `go tool mygo build -platform darwin/arm64,darwin/amd64`。

改版本号要改两处：`mygo.json` 里的 `version`，和 `packaging/windows/install.cmd` 里的安装包文件名。

### 开发时常用

```sh
# 使用单独的数据目录，不影响正在用的 PaneSSH
# PowerShell 写法：$env:PANESSH_DATA_DIR="D:\tmp\demo"; go run .
PANESSH_DATA_DIR=/tmp/demo go run .

# 测试与检查
go test ./...
go vet ./...
gofmt -l .

# 改了 locales/*.json 之后，重新生成文案代码
GOFLAGS=-mod=mod go tool mygo generate

# 本地测试用的 SSH 服务器（macOS / Linux）
go run ./cmd/devsshd -addr 127.0.0.1:2222 -user demo -password demo -root /tmp/remote
```

## 代码结构

`main.go`、`desktop.go` 和旁边几个文件负责启动、窗口、托盘和数据目录。其余代码在 `internal/` 里分层，**上层可以用下层，下层不能反过来用上层**，`internal/layers_test.go` 会检查。

| 层 | 内容 | 主要的包 |
| --- | --- | --- |
| `app` | 界面：页面、设置、标签和分屏，把下面各层接起来 | 只有一个包，文件按前缀分组 |
| `ai` | AI 助手 | `agent` 对话与工具，`llm` 模型接口，`policy` 操作的风险判断和授权，`acp` 外部智能体，`mcp` 对外服务，`history` 对话记录，`audit` 审计 |
| `data` | 存在本机的数据 | `assets` 服务器和凭据，`settings` 设置，`layout` 标签和分屏，`backup` 备份 |
| `remote` | 和服务器打交道 | `session` SSH 连接、指标、tmux，`sftpsvc` 文件，`scpfs` 没有 SFTP 时的文件，`runprogress` 识别训练进度，`netproxy` 代理 |
| `secret` | 加密 | `keychain` 加密凭证库，`vault` 用密码加密，`keys` 私钥格式 |
| `term` | 终端 | `vt` 终端模拟，`termview` 终端控件，`highlight` 关键字高亮，`cmdline` 命令补全 |
| `ui` | 外观 | `kit` 通用控件，`theme` 颜色和字号，`icons` 图标，`keymap` 按键，`fileicons` 文件图标 |
| `platform` | 操作系统相关 | 字体、日志、防睡眠、网络变化 |

`internal/app` 的文件按前缀找：

| 前缀 | 内容 |
| --- | --- |
| `page_` | 指标、终端、文件、更多、服务器页，以及顶栏 |
| `settings_` | “更多”里的各个设置页 |
| `host_` | 添加和编辑服务器、分组、导入、后台连接 |
| `connect_` | 建立连接、登录时的询问 |
| `term_` | 终端标签和分屏、tmux、补全、剪贴板、指标栏、通知 |
| `files_`、`edit_` | 文件面板和编辑器 |
| `ai_` | AI 面板、模型设置、MCP / Skill |
| `app_` | 窗口、快捷键、解锁、布局保存、日志 |

`App` 的状态也按这些分成了几个结构体，写在各自的文件里，例如 `connectPrompts` 在 `connect_prompts.go`。

其他目录：`locales/` 五种语言的文案，`icon/` 图标源文件，`resources/` 随程序发布的资源，`packaging/` 安装包，`cmd/devsshd` 测试用的 SSH 服务器。

改代码前请先看 [AGENTS.md](AGENTS.md) 里的约定。

## 许可

PaneSSH 基于 [SSHYard](https://github.com/Licoy/sshyard) 1.15.1（作者 Licoy 及贡献者）修改，修改时间是 2026 年 12 月，改了什么见 [NOTICE](NOTICE)。感谢原作者的工作。PaneSSH 不是 SSHYard 的官方版本，使用中的问题请提到本仓库，不要反馈给原作者。

本项目和原项目一样，以 [GNU Affero General Public License v3.0](LICENSE) 发布。把程序发给别人时，要同时提供完整源码，并保留 `LICENSE` 和 `NOTICE`。第三方图标的许可在 `resources/licenses/`、`internal/ui/icons/` 和 `internal/ai/brands/`。
