# PaneSSH 隐私政策

[English](#panessh-privacy-policy)

更新日期：2026 年 12 月 26 日。适用于 PaneSSH 的 Windows、macOS 和安卓版，包括微软商店版。

**PaneSSH 不收集个人信息。** 它没有账号，没有统计、广告或崩溃上报，开发者没有接收你数据的服务器。

## 保存在你设备上的内容

| 内容 | 保存方式 |
| --- | --- |
| 服务器地址、用户名、分组和软件设置 | 保存在本机的数据文件夹 |
| 密码、私钥、AI 服务的 API 密钥 | 加密后保存在本机，主密钥由系统的凭据管理器、钥匙串或密钥库保管，也可以改用你设置的主密码 |
| AI 对话记录、命令记录、日志 | 保存在本机，可以在软件里删除 |
| 导出的备份 | 用你设置的密码加密，保存到你选的位置 |

## 发送到其他地方的内容

只在你使用对应功能时发送：

- **你的服务器**：连接时发送用户名和登录凭据，以及你输入的命令和上传的文件。编辑 Python 文件时，会把补全程序放到服务器的 `~/.cache/panessh`，可以在设置里关闭。
- **你选择的 AI 服务商**：使用 AI 助手时，你的问题、附件和助手读取到的服务器输出会发送给你配置的服务商，由该服务商的隐私政策约束。不配置 AI 就不会发送。
- **models.dev**：配置 AI 模型时，从这里下载公开的模型列表，不发送你的数据。
- **GitHub**：检查更新和下载新版本时访问 GitHub。微软商店版由商店更新，不检查。

访问以上地址时，对方能看到你的 IP 地址，这是网络连接本身决定的。

PaneSSH 不出售数据，也不与其他第三方共享。

## 查看和删除

- 数据文件夹的位置在「更多 → 关于」里，可以直接打开。
- 在软件里可以删除服务器、凭据和 AI 对话。
- 卸载微软商店版或安卓版时，本机数据会一起删除。其他版本卸载后，请自行删除数据文件夹。

## AI 生成的内容

AI 助手的回答由你选择的模型实时生成，可能有错误或不当内容。可以在对话的「⋯」菜单里选「举报 AI 内容」告诉开发者。

## 儿童

PaneSSH 面向管理服务器的用户，不面向儿童。

## 联系方式

有疑问请在 <https://github.com/NIXNAUG/PaneSSH/issues> 提出。请不要在公开的问题里写密码、密钥或服务器地址。

政策有变化时会更新本页，历史版本可以在仓库的提交记录里查看。

---

# PaneSSH Privacy Policy

Last updated: December 26, 2026. This policy covers PaneSSH for Windows, macOS and Android, including the Microsoft Store version.

**PaneSSH does not collect personal information.** It has no accounts, analytics, advertising or crash reporting, and the developer runs no server that receives your data.

## Stored on your device

| Data | How it is stored |
| --- | --- |
| Server addresses, user names, groups and settings | In the app's data folder on your device |
| Passwords, private keys and AI API keys | Encrypted on your device. The master key is held by the system's credential manager, keychain or keystore, or replaced by a master password you set |
| AI conversations, command history and logs | On your device; you can delete them in the app |
| Exported backups | Encrypted with a password you set, saved where you choose |

## Sent elsewhere

Data is sent only when you use the feature in question:

- **Your servers** receive the user name and credentials you sign in with, the commands you enter and the files you upload. When you edit a Python file, a completion helper is placed in `~/.cache/panessh` on the server; this can be turned off in the settings.
- **The AI provider you choose** receives your questions, attachments and the server output the assistant reads. That provider's privacy policy applies. Nothing is sent unless you configure a provider.
- **models.dev** supplies a public list of AI models when you configure one. None of your data is sent.
- **GitHub** is contacted to check for and download updates. The Microsoft Store version is updated by the Store and does not do this.

As with any connection, these services can see your IP address.

PaneSSH does not sell data or share it with any other third party.

## Access and deletion

- The location of the data folder is shown under More → About, where you can open it.
- Servers, credentials and AI conversations can be deleted in the app.
- Uninstalling the Microsoft Store or Android version deletes its data. For other versions, delete the data folder after uninstalling.

## AI-generated content

Answers of the AI assistant are generated live by the model you choose and may be wrong or inappropriate. Use "Report AI Content" in the conversation's ⋯ menu to tell the developer.

## Children

PaneSSH is made for people who manage servers and is not directed at children.

## Contact

Open an issue at <https://github.com/NIXNAUG/PaneSSH/issues>. Do not include passwords, keys or server addresses in a public issue.

Changes to this policy are published on this page; earlier versions are in the repository's history.
