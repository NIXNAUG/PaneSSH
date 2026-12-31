# 改代码的约定

给改 PaneSSH 代码的人和 AI 看。动手前先读一遍。代码结构见 [开发说明](docs/开发.md#代码结构)。

## 不能破坏的

- **加密标记一个字都不能改**，改了之后已保存的密码和旧备份全部打不开：
  - `mygo.json` 的 `identifier`（`com.panessh.desktop`）和 `main.go` 里的 `Scope: "PaneSSH"`
  - `internal/secret/keychain` 的 `PANESSH-SECRETS`、`PANESSH-SEALED`、`panessh/seal/`
  - `internal/secret/vault` 的 `panessh-vault`、`internal/data/backup` 的 `panessh-backup`
- **密码、私钥、API 密钥只进加密凭证库**（`secrets.enc`），不写进 JSON、设置、日志和测试文件。系统钥匙串里只有一把随机主密钥。系统钥匙串不能用时，由用户自己选择改用主密码，程序不能自动退回明文。
- **只在用户主动操作时弹窗要求解锁**。启动时只尝试不打扰用户的解锁，失败就保持锁定，软件照常能用。
- **备份在本机加密后才写出**，不包含主密钥、MCP 访问令牌和连接前命令。
- **AI 的每个操作都要经过 `internal/ai/policy`**。新增工具时，同时给出它的风险分级和测试。判断不出风险的，除“完全允许”外都要问用户。
- **“本会话允许类似操作”只放行同一类**：同样的命令、同一个用户、同一个下载网站、同样的敏感文件。上传数据、多条命令连写、由别的命令代跑的，每次都要问。改分级时先看 `grants_test.go`。
- **给智能体看的内容里不能有 MCP 访问令牌**，包括 `SKILL.md`、安装提示词和示例命令。令牌只写进数据目录的 `agent-auth.txt`，由 curl 自己读取。
- **更新只装签过名的文件**。`internal/platform/update` 的 `PublicKey` 不能改，改了之后已安装的软件收不到更新。不要为了测试放宽校验，也不要加能换下载地址或公钥的开关。
- **不提交密钥文件**（`*.key` 和安卓的 `*.keystore` 已忽略）。
- **保留 `LICENSE` 和 `NOTICE`**，它们随程序和源码一起发布。

## 分层

`internal/` 下的目录是层：`platform`、`ui`、`term`、`secret`、`remote`、`data`、`ai`、`app`。允许的依赖方向写在 `internal/layers_test.go` 里，新包放进对应的层，不要为了省事改允许的方向。

`internal/app` 里的文件按前缀分组（`page_`、`settings_`、`host_`、`connect_`、`term_`、`files_`、`edit_`、`ai_`、`phone_`、`app_`）。文件名不要以 `_windows`、`_linux`、`_darwin` 结尾，除非它真的只给那个系统用，Go 会按文件名决定是否编译。

多个地方都要用的控件放 `internal/ui/kit`，不要在页面里重写一份。

## 界面

- **纯原生**，用 MyGo `ui`（v0.11.1）画。不用网页、HTML 或 xterm.js。
- **颜色、字号、圆角、间距只取自 `internal/ui/theme`**，不在页面里写死。浅色和深色都要看一遍。
- **所有文案写进五种语言**：`en`、`zh-Hans`、`zh-Hant`、`ja`、`ko`，包括提示、无障碍标签和错误信息。改完运行：

  ```sh
  GOFLAGS=-mod=mod go tool mygo generate
  ```

- **设置项下面不加说明文字**。名字要自己说得清；只有涉及权限、AI 会不会直接执行命令，或者输入框的取值范围，才加一行短的。
- 设置项用 `settings_group.go` 里的 `row`、`toggle`、`choice`、`pick`，并登记到 `settings_search.go` 的 `settingEntries`，否则搜不到（有测试检查）。
- 界面主题在 `internal/app/skins.go`，新主题加一项即可；已有主题的 `id` 存在用户设置里，不要改。
- 只有图标的按钮用 `kit.IconButton`，必须有 `Label`。
- 分屏之间用 `kit.GutterSplit`：平时没有分隔线，鼠标移上去才出现。
- 弹出的表单用 `kit.Sheet`，第一个输入框要自动获得焦点（`kit.FocusHold`）。外面包 `kit.Modal`，宽度用 `kit.SheetWidth`，手机上才放得下、不被键盘挡住。
- 手机和平板的界面在 `phone_` 开头的文件里，和电脑版用同一个 `App`，只重做排布，不另写一份逻辑。能点的地方高度不小于 44；只有右键才能打开的，手机上要能长按打开。改完用 `go run ./mobile` 看 350 宽的手机、横过来的手机（800×360）和 1280×800 的平板。
- 名称、地址、命令和代码的输入框用 `kit.TextInput`、`kit.TextArea`，自己画的包一层 `kit.Literal`，否则手机键盘会把首字母改成大写。写句子的地方（例如和 AI 对话）不用。

## 图标

- 操作图标只用 Remix Icon **v4.8.0**（`internal/ui/icons/svg/`）。4.9 起换了许可，不要升级。
- 文件图标只用 Material Icon Theme，AI 品牌图标只用 LobeHub，都已放在仓库里，不在运行时下载。
- 软件图标的源文件是 `icon/logo.jpg`，改完运行 `go run icon/gen.go`，不要手改生成的文件。26.5 用的是新年图标，由 `icon/newyear.go` 画出；换回平时的图标，运行 `go run icon/gen.go` 和 `go run icon/traygen.go`。

## 快捷键

- 全局快捷键登记在 `app_keymap.go` 的 `actions`，用户可以改键，不要在页面里写死。
- 全局快捷键用 `Ctrl+Shift`（macOS 用 `⌘`），把单独的 `Ctrl+字母` 留给终端。
- 不占用系统的编辑快捷键（全选、复制、粘贴）。

## 指标和 tmux

- `host_watch.go` 给每台服务器保持一条不开终端的后台连接。自动建立的连接不能弹窗，只在登录信息已保存、主机密钥已信任时才连。
- 读 tmux 屏幕用 `capture-pane`，不要用 attach，attach 会改变会话的窗口大小。
- `internal/remote/runprogress` 识别训练进度。屏幕上没有写明的进度就不要给，新格式要加进它的测试。

## 测试

- 改了行为就补测试，测行为和状态，不测颜色、位置和截图。
- 提交前运行 `gofmt -l .`、`go vet ./...`，和改动涉及的包的测试。
- 打包只用 `go tool mygo build`。
