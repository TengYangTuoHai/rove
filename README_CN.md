<div align="center">
  <img src="internal/assets/files/img/rove.png" alt="Rove 标志" width="112">
  <h1>Rove</h1>
  <p><strong>给终端和代理，多一点空间。</strong></p>
  <p>把本地会话、远程计算机和手头的工作，放在同一个桌面工作空间。</p>
  <p>
    <a href="https://github.com/TengYangTuoHai/rove/releases"><strong>下载安装</strong></a> ·
    <a href="#功能">功能</a> ·
    <a href="#开发">开发</a> ·
    <a href="README.md">English</a>
  </p>
  <p>
    <a href="https://github.com/TengYangTuoHai/rove/actions/workflows/build.yml"><img src="https://github.com/TengYangTuoHai/rove/actions/workflows/build.yml/badge.svg?branch=master" alt="构建状态"></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-8ab8a9" alt="MIT 许可证"></a>
    <img src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-647d7b" alt="支持 macOS、Windows 和 Linux">
  </p>
  <img src="docs/rove-workspace.svg" alt="Rove 工作空间示意图，展示侧边栏和分屏终端" width="100%">
  <p><sub>工作空间示意图</sub></p>
</div>

Rove 使用 Go 和 [MyGo](https://github.com/egoist/mygo) 构建，通过 [herdr-core](https://github.com/herdrdev/herdr-core) 在后台运行终端。只要计算机保持运行，关闭窗口也不会中断会话。

## 功能

**专注手头的工作。** 使用空间、标签页和分屏组织终端，调整面板大小、切换焦点或缩放面板，也可以搜索终端输出和历史记录。

**连接你的计算机。** 通过 SSH 连接远程机器，在同一个工作空间使用本地和远程终端、文件及 Git 更改。

**随时了解代理进度。** 查看代理状态和后台任务；代理完成任务或需要处理时，可通过系统通知和提示音提醒。

**按自己的习惯使用。** 自定义主题、字体、外观和快捷键；浏览文件、预览更改、创建 Git 提交，或通过命令面板快速查找操作。界面支持英语、简体中文、繁体中文和日语。

**保持最新。** Rove 会从 GitHub Releases 检查经过签名的更新，可在后台安装，并在你准备好时重启到新版本。

## 安装

从 [GitHub Releases](https://github.com/TengYangTuoHai/rove/releases) 下载适合系统的安装包：

| 平台 | 支持的架构 | 发布文件 |
| --- | --- | --- |
| macOS | Apple 芯片、Intel | `.dmg` |
| Windows | x86-64 | 安装程序 `.exe` |
| Linux | x86-64、ARM64 | `.deb` |

发布包包含应用、`herdr-core` 和所需原生库。其他 Linux 发行版可从源码构建便携包或 Arch 软件包。

### macOS

当前 macOS 构建使用临时签名，尚未经过 Apple 公证。安装后，macOS 可能阻止首次启动。如果你信任下载的应用，请先尝试打开，再进入 **系统设置 → 隐私与安全性 → 仍要打开** 并确认。具体操作可参阅 [Apple 说明](https://support.apple.com/en-us/102445)。

### 通知

点击系统通知会打开对应的代理任务，即使需要先把 Rove 带回前台也一样。macOS 的系统通知需要打包后的应用或通过 `go tool mygo dev` 运行，并在系统提示时授权。Linux 通过 `notify-send` 发送通知，需要图形桌面会话和对应软件包（Debian/Ubuntu 为 `libnotify-bin`，Fedora/Arch 为 `libnotify`）。Windows 使用原生通知；如有需要，请在 **设置 → 系统 → 通知** 中允许 Rove 发送通知。

## 开发

安装 Go 1.27.3 或更高版本以及 [herdr-core](https://github.com/herdrdev/herdr-core#install)，然后运行：

```sh
git clone https://github.com/TengYangTuoHai/rove.git
cd rove
go run .
```

Rove 会先查找应用自带的核心，再查找 `PATH` 中的 `hc` 或 `herdr-core`，最后查找核心的默认安装位置。除非已准备开发用应用包，否则 `go run .` 和 `go tool mygo dev` 需要预先安装核心。

### Goroutine 栈

窗口卡住时，向进程发送 SIGUSR1，写出全部 goroutine 的栈；macOS 的 stackshot 展不开 Go 栈：

```sh
kill -USR1 $(pgrep -x Rove)   # Linux 上是 rove
```

转储覆盖写入 `<日志目录>/goroutines.txt`：macOS 为 `~/Library/Logs/Rove`，其他平台为配置目录下的 `Rove/logs`。Windows 没有 SIGUSR1，不写。

### 构建安装包

为指定平台构建：

```sh
go tool mygo build -platform darwin/arm64
```

按需将平台替换为 `darwin/amd64`、`windows/amd64`、`linux/arm64` 或 `linux/amd64`。构建全部五个目标：

```sh
./scripts/build-all.sh
```

Windows 上可使用 Bash 或 Git Bash。构建结果位于 `build/<os>-<arch>/`。构建钩子会下载固定版本的核心、校验 SHA-256，并将其加入应用包。构建需要网络；下载或校验失败时会停止打包。核心版本及校验值见 [cmd/prepare-hc/release.json](cmd/prepare-hc/release.json)。

MyGo 可构建 macOS `.app`、Windows 应用目录和 Linux 软件包。生成 DMG 需要 macOS；生成 Windows 安装程序需要 NSIS（MyGo 可在 Windows 上自动安装）。在其他系统上生成 Windows 安装程序时，请先安装 NSIS。分发时请保留完整应用目录或使用安装包，包括 `bin/` 目录及原生库；单独的 Windows `.exe` 无法满足运行要求。自带核心的发布版本不支持 Windows ARM64。

### 配置

Rove 默认将 `settings.json`、`keys.json` 和 `view.json` 保存在 `~/.config/rove`。设置 `XDG_CONFIG_HOME` 后，配置位于其 `rove` 子目录；设置 `ROVE_HOME` 可直接指定配置目录。设置和快捷键可在应用内修改。

更新在 **设置 → 更新** 中管理。**稳定版**只跟随正式版本；**预览版**还会包含开发版本。可在此关闭自动安装和后台检查。通过 `go run .` 运行的构建，以及由包管理器安装的版本，无法自行更新；请使用安装它的包管理器更新。

Spaces 的拖动顺序、Agents 的分组选择和工作中列表的收起状态会保存在 `view.json` 和 `settings.json`，并在重启后恢复。

Rove 支持 Kitty 图片协议，新建终端会通过 `DSH_TUI_IMAGE_PROTOCOL=kitty` 告知 dsh-tui，避免核心与窗口的探测回包乱序导致图片被误判为不可用。Rove 启动环境中显式设置的协议会保留。已存在的终端保留原环境，可新建终端，或用 `DSH_TUI_IMAGE_PROTOCOL=kitty dsh-tui` 启动。

### Rex 服务器

默认情况下，Rove 展示 [herdr-core](https://github.com/herdrdev/herdr-core) 服务器。设置 `ROVE_SERVER=rex` 后改为展示正在运行的 [Rex](https://github.com/superlogical/rex) 服务器；两种情况下窗口和快捷键完全一致。Rove 从 `REX_SERVER` 读取服务器地址，其值为 `unix:///run/user/1000/rex/server.sock` 或 `tcp://127.0.0.1:7123` 这样的 URL；未设置时，Rove 会检查 `XDG_RUNTIME_DIR` 和常见安装位置。

```sh
ROVE_SERVER=rex go run .
```

Rex 在自己的机器上运行自己的块，因此部分 herdr 功能没有对应实现：没有可添加的远程机器列表、没有可显示的分支或 Git 状态、也没有文件上传命令。应用会禁用这些操作，而不是假装它们成功。其余功能——空间、标签页、面板、代理、通知、搜索和渲染——都可在 Rex 服务器上正常使用。

| 操作 | macOS | Linux（Omarchy） | Windows |
| --- | --- | --- | --- |
| 命令面板 | `Cmd+Shift+P` | `Super+Shift+P` | `Ctrl+Shift+P` |
| 新建空间 | `Cmd+N` | `Super+N` | `Ctrl+Shift+N` |
| 新建标签页 | `Cmd+T` | `Super+T` | `Ctrl+Shift+T` |
| 关闭标签页 | `Cmd+Shift+W` | `Super+W` | `Ctrl+Shift+W` |
| 向右分屏 | `Cmd+D` | `Super+D` | `Ctrl+Shift+O` |
| 向下分屏 | `Cmd+Shift+D` | `Super+Shift+D` | `Ctrl+Shift+E` |
| 搜索终端 | `Cmd+F` | `Ctrl+Shift+F` | `Ctrl+Shift+F` |
| 设置 | `Cmd+,` | `Super+,` | `Ctrl+,` |
| 切换空间 | `Ctrl+1…9` | `Super+1…0` | `Alt+1…9` |
| 切换标签页 | `Ctrl+Tab` | `Super+Tab` | `Ctrl+Tab` |
| 聚焦窗格 | `Cmd+Alt+←↑→↓` | `Super+←↑→↓` | `Alt+H/J/K/L` |
| 退出 | `Cmd+Q` | `Super+Q` | — |

在 Omarchy 上，Rove 跟随桌面的 `SUPER`（Command）键位，不再单独维护一套
Alt/Ctrl 逻辑。Hyprland 会先截获这些组合键，所以请按
[docs/omarchy.md](docs/omarchy.md) 加一段透传：Rove 获焦时把组合键交给应用，
其它窗口仍使用原来的 Omarchy 快捷键。`Super+F` 仍是全屏，因此终端搜索保留
`Ctrl+Shift+F`。

终端里的程序接管鼠标时（btop、tmux 等全屏 TUI），按住 `Shift` 拖拽可在本地选中文字；也可以右键面板标题选择“复制终端文本”，或在命令面板运行同一命令。本地和远端空间行为一致。

### 翻译

在 `internal/i18n/locales` 的每个翻译文件中添加同一条消息。CI 会重新生成访问代码，`catalog_gen.go` 过期或任一语言缺少消息都会失败。

### 签名的更新

发布构建会为应用内更新器签名。公钥位于 [mygo.json](mygo.json) 的 `updates` 段；对应的私钥不得提交到仓库。请将 `mygo-update.key` 的内容保存为 GitHub Actions 密钥 `MYGO_UPDATER_PRIVATE_KEY`。

设置该密钥后，`go tool mygo build` 会为每个平台生成 `update-<target>.json`、签名压缩包和可选的增量更新。`scripts/collect-installers.sh` 会把它们与安装包一起收集，发布工作流再将它们全部发布到 `v<version>` 标签下。应用会读取最新匹配版本的清单。未设置密钥时，发布任务会失败，避免发布无法更新的安装包。

## 发布

[构建工作流](.github/workflows/build.yml) 会测试并构建五个受支持的目标。推送到 `master` 时发布开发预览版；推送与 `mygo.json` 中版本一致的 `v*` 标签时发布对应版本。手动运行工作流只上传构建产物，不发布 Release。

计划发布的版本保存在 `mygo.json`，`go run ./cmd/version` 会打印用法。预览版停在它所预览的那个版本上：下一个正式版是 `0.1.5` 时，预览版就是 `0.1.5-preview.1`、`0.1.5-preview.2`……，在 `0.1.5` 发布前只递增 preview 序号。

## 许可证

Rove 使用 [MIT 许可证](LICENSE)。第三方资源和依赖保留各自的许可证及声明。
