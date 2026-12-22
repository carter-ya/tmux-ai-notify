# tmux-notify

[![License: MITNC-1.0](https://img.shields.io/badge/License-MITNC--1.0-red.svg)](LICENSE)

[English guide](README.en.md) · [语言设置](#语言设置)

在每台机器的 tmux 状态栏里查看 Codex CLI、Claude Code 和 Antigravity CLI（agy），在本地终端用 SSH 汇总多台机器。每个前台窗格占一行，需要处理的会话排在前面。

```text
❯_ WAIT 1  RUN 2  DONE 1  IDLE 1

STATE      HOST       AGENT    PANE  SESSION:WIN.PANE  窗口名 · 标题 / 项目
! WAIT     dev-box    claude   %2    infra:2.0
⠼ RUN      macbook    codex    %2    api:1.0           接口 · 校验订单状态
⠼ RUN      dev-box    agy      %7    agent:0.0
✓ DONE     macbook    claude   %5    web:0.1           前端 · 登录页
○ IDLE     build-box  codex    %4    ci:3.0
```

上例中，先到 dev-box 处理 infra 会话。已经在该机器的 tmux 中时，可用 `tmux switch-client -t 'infra:2.0'` 跳转。不同机器的 %2 是两个独立窗格。

## 语言设置

安装脚本和命令行依次读取 `TMUX_NOTIFY_LANG`、`LC_ALL`、`LC_MESSAGES` 和 `LANG`，采用第一个非空值。`zh`、`zh_CN.UTF-8`、`zh-Hans` 等中文环境显示简体中文，其他环境（包括 C、POSIX 和未设置语言时）显示英文。`TMUX_NOTIFY_LANG=auto` 表示跟随终端。

```sh
TMUX_NOTIFY_LANG=zh ~/.local/bin/tmux-notify list
TMUX_NOTIFY_LANG=en ~/.local/bin/tmux-notify demo
curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh | TMUX_NOTIFY_LANG=zh sh
```

在 shell 中执行 `export TMUX_NOTIFY_LANG=zh` 可指定后续命令的语言。已经运行的 tmux 服务有自己的环境。执行 `tmux set-environment -g TMUX_NOTIFY_LANG zh` 后重新打开面板，后续系统通知也会使用中文。要长期保留，在 tmux 配置中加入 `set-environment -g TMUX_NOTIFY_LANG zh`。将 `zh` 换成 `en` 可切换到英文。

[安装页面](https://carter-ya.github.io/tmux-notify/) 根据浏览器语言选择中英文，手动切换后会在当前浏览器记住选择。网页和终端各自设置。窗口名、任务标题、状态标识、钩子配置和 SSH 快照不随界面语言变化。

## 安装和卸载

每台机器独立安装。需要 tmux 和想监控的 CLI 在 PATH 中可执行。建议使用支持弹窗的 tmux 3.3+，已在 tmux 3.4、3.6、3.7b 和 3.8a 上运行测试。二进制安装包不需要 Go、Python、Node 或 sudo。源码安装建议使用 Go 1.27.5 或更新的安全补丁版本，默认允许 Go 自动选择工具链时会读取 `go.mod` 中的 `toolchain` 设置。

### 从 GitHub Pages 快速安装

在本机或每台要监控的远端机器上运行以下命令。需要 curl、tar 和 sha256sum 或 shasum。

```sh
curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh | sh
```

[安装页面](https://carter-ya.github.io/tmux-notify/) · [下载安装脚本](https://carter-ya.github.io/tmux-notify/install.sh) · [查看脚本源码](pages/install.sh)

脚本会下载并校验最新稳定版，随后打开选择页。**首次安装和修改设置都用同一条命令。** 源码用户在项目目录运行 `./install.sh` 即可。

```text
  tmux-notify   选择安装内容
  已包含 tmux 状态栏和快捷面板（前缀键 + N）

  接入工具   A 全选 / 清空
  [x] Codex CLI
  [x] Claude Code
  [ ] Antigravity (agy)

  提醒与操作
> [x] 系统通知                          等待输入、失败或完成时提醒
  [ ]   通知中显示任务标题              可能会显示在锁屏上
  [x] 标签页状态 · 彩色圆点和数量       ←/→ 切换样式
  [ ] 点击状态栏打开面板                会启用全局鼠标

  示例  🟠 等待你确认或输入
      订单服务  🖥 dev01 › api:1.0
  等待输入、出错或完成时，由 iTerm2 或 Warp 提醒你。
  ↑/↓ 移动   空格勾选   Enter 安装   Esc 取消
```

1. **选择工具**。用 ↑/↓ 移动，空格勾选。首次至少选一个工具。按 A 只全选或清空工具。
2. **选择提醒方式**。窗口空间足够时，菜单会预览当前选项的效果。选中标签页状态后，用 ←/→ 切换样式。上图演示了勾选系统通知后的界面。首次默认只开启标签页状态。选中任务标题会同时开启系统通知，关闭系统通知会一并隐藏标题。点击状态栏选项仅在需要设置鼠标时出现。
3. **按 Enter 安装**。按 Esc 或 Ctrl+C 取消，不写入文件。安装后在 tmux 中重启选中的工具。使用 Codex 时，**新开一个 tmux 窗格，直接输入 `codex`**，再用 `/hooks` 核对并信任 tmux-notify 的命令。

程序装在 `~/.local/bin/tmux-notify`，在任意目录运行 `~/.local/bin/tmux-notify list` 即可查看状态。下载的临时文件会自动清理。**升级和卸载都可以在任意目录运行，无需源码或原安装包。**

**升级到最新稳定版**

```sh
curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh | sh -s -- --upgrade
```

普通升级保留已有设置。想修改提醒方式或追加工具，直接[重新打开选择页](#修改设置或追加工具)。

在终端中，升级命令会依次显示获取清单、下载安装包和 SHA-256 校验的进度。下载时会在同一行更新已下载大小、总大小、平均速度和预计剩余时间，例如 `[######----] 60%  1.04 / 1.71 MiB  355 KiB/s  剩余约 2s`。窄窗格会优先保留下载大小，按可用宽度隐藏进度条、剩余时间或速度。当窗格少于 20 列或宽度未知时，只显示步骤，隐藏实时进度和完成时的大小统计。下载中途调整窗格大小也适用。服务器未提供总大小时不显示百分比和剩余时间。

升级结果会按配置给出标签页、系统通知和状态栏操作示例。示例使用虚构的项目名和任务标题。

重定向到文件或管道时自动使用纯文本。要在终端中关闭颜色、图标和进度条，可在管道右侧设置 `NO_COLOR`。

```sh
curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh | NO_COLOR=1 sh -s -- --upgrade
```

**卸载**

```sh
curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh | sh -s -- --uninstall
```

脚本会重新下载并校验工具，再根据本机的安装记录清理配置。要先查看哪些文件会改动，可在上述命令末尾加 `--dry-run`。

如需先检查脚本，可在空目录中保存为 `tmux-notify-install.sh`。以下命令先预览接入 Codex 的改动，再运行交互安装。

```sh
curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh -o tmux-notify-install.sh
cat tmux-notify-install.sh
sh tmux-notify-install.sh --agents codex --dry-run
sh tmux-notify-install.sh
```

非交互环境可用 `sh tmux-notify-install.sh --agents codex,claude --tab auto` 指定接入范围。保留了脚本时，也可以直接运行 `sh tmux-notify-install.sh --upgrade` 或 `sh tmux-notify-install.sh --uninstall`。

### 从 GitHub Releases 手动安装

从 [最新稳定版](https://github.com/carter-ya/tmux-notify/releases/latest) 的 **Assets** 下载对应的安装包和 `SHA256SUMS`。可用 `uname -sm` 查看系统和架构。

| 系统与芯片 | 安装包 |
| --- | --- |
| macOS · Apple Silicon | `tmux-notify-darwin-arm64.tar.gz` |
| macOS · Intel | `tmux-notify-darwin-amd64.tar.gz` |
| Linux · x86_64 | `tmux-notify-linux-amd64.tar.gz` |
| Linux · aarch64 / arm64 | `tmux-notify-linux-arm64.tar.gz` |

手动下载时，可用 `shasum -a 256 文件名`（macOS）或 `sha256sum 文件名`（Linux）与 `SHA256SUMS` 中对应行核对，一致后再解压。

**macOS** 解压后双击 **安装.command**，勾选要接入的工具和提醒方式。卸载双击 **卸载.command**。发布包未做 Apple 开发者签名和公证，系统可能会阻止直接打开。

**Linux 或终端用户** 在解压目录或源码根目录执行以下命令。

```sh
./install.sh
```

安装器只列出已安装并可从终端运行的工具，检测时不会启动它们。选择期间如果另一个终端更改了安装记录，本次安装会停止，重新打开即可。

### 修改设置或追加工具

在任意目录运行下面的命令，也可以再次双击 **安装.command** 或运行 `./install.sh`。

```sh
~/.local/bin/tmux-notify install
```

选择页显示已接入并保留的工具，以及可以新增的工具。原来的提醒设置会自动带入。**只想改提醒方式时，不用重新勾选工具**，调整后按 Enter 保存。要移除已接入的工具，先卸载再重新选择。

### 查看版本和手动升级

用 `~/.local/bin/tmux-notify --version` 查看当前版本。[一键安装](#从-github-pages-快速安装)的用户可直接使用上面的在线升级命令。手动升级时，在**新版安装包的解压目录或新版源码目录**中执行以下命令。升级会保留已接入的 Agent 和 Tab 模式。未安装的新 Agent 不会自动接入，找不到 CLI 的已有接入会跳过配置更新。

```sh
./install.sh --upgrade --dry-run
./install.sh --upgrade
~/.local/bin/tmux-notify --version
```

程序版本来自 `VERSION`，安装时写入 `install.json` 的 `AppVersion`。记录中的 `Version` 表示安装记录格式。没有 `AppVersion` 的旧版安装也可以直接升级，无需先卸载。

已有安装记录时，升级会原样保留 tmux 配置段内的自定义设置、注释和空行。需要在插件加载前生效的选项可以写在 `source-file` 之前，例如下面的旧版鼠标兼容设置。

```tmux
# >>> tmux-notify >>>
set -g @tmux_notify_legacy_mouse on
source-file -q ~/.local/share/tmux-notify/tmux.conf
# <<< tmux-notify <<<
```

卸载时只移除上面的两行标记和插件加载命令。请保留一对完整标记和段内唯一的原始加载命令。遇到标记不配对、加载命令缺失、改写或重复时，安装器会在写入前停止并提示如何修复。

在第二条加载命令末尾加 `# 说明` 仍会加载两次。请删除多余的命令，或在行首加 `#` 注释掉整行，再重试。安装器按行检查直接加载插件的命令，无法判断动态生成的路径或跨行命令是否重复。

升级 Codex 接入时，安装器会根据安装记录恢复旧版替换的全局标题，保留你后来修改或删除的标题设置。已运行的 Codex 需重启才能读取恢复后的配置。在 tmux 新窗格中输入 `codex`，打开 `/hooks` 查看并审核变更。新版为每个 Codex 事件设置独立的 `statusMessage`，例如 `tmux-notify · Session Start`。升级只替换与旧版格式一致的受管条目，保留手动设置的名称、超时时间及其他命令。

### 命令行选项

一键安装会尝试从当前终端读取按键。没有交互终端、终端窗口太小或 `TERM=dumb` 时，安装器改用文本提示，可输入 `1,2`、`codex,claude` 或 `all`，直接回车取消。

也可以一次指定接入范围和显示方式。

```sh
./install.sh --agents codex --desktop on
./install.sh --agents codex --tab dot
./install.sh --agents codex --mouse on
./install.sh --agents codex,claude --tab color --dry-run
./install.sh --agents all --tab off
```

- 未找到的命令会跳过。没有可接入的 Agent 时不安装、不创建配置。只在显式选择的 Agent 配置中合并 hooks，保留其他处理器。
- `--desktop on` 开启系统通知，`--desktop title` 同时显示任务标题，`--desktop off` 关闭通知。
- 脚本也能追加接入，例如 `~/.local/bin/tmux-notify install --agents agy`。只有显式指定 `--tab` 才会变更原来的 Tab 模式。
- 重新启动选中的 CLI。**Codex 要求在 `/hooks` 中审核并信任新增命令**。安装程序不会代为授信。已有 tmux 服务会尝试立即加载当前实例，新服务从配置文件自动加载。
- `--dry-run` 按用途列出预计创建、修改或删除的文件。安装记录和原文件备份保存在 `~/.local/share/tmux-notify/install.json`，权限为 0600，可能含原配置中的敏感值，请勿分享。卸载前请保留该文件。
- 安装二进制为 `~/.local/bin/tmux-notify`，不会修改 shell 的 PATH。没有在后台启动常驻服务。
- 安装前会检查文件格式及冲突，遇到符号链接或无法安全合并的文件会停止。

### 手动卸载

使用[一键安装](#从-github-pages-快速安装)时，直接运行上面的在线卸载命令即可。如果手头有可信的安装包或源码，也可以在解压目录或源码根目录运行下面的脚本。macOS 还可双击包内的 **卸载.command**。脚本使用包内程序或从源码运行，避免执行可能已被替换的已安装文件。

```sh
./uninstall.sh
```

加 `--dry-run` 可预览。卸载按安装记录清理，即使之前已经删除对应 CLI 也可以执行。未变动的原配置按原字节恢复，安装后编辑过的文件仅移除可识别的受管内容。手动修改过的 hook、标题或配置块可能会保留。已加载配置的 Agent 需要重启。

新版只会清理自己创建且未被改动的 tmux 快捷键和断开钩子。旧版没有记录归属，卸载时会提示并保留无法确认的 `前缀键 + N` 和 `client-detached[73461]`。仅由旧版加载到内存的设置会在该 tmux 服务下次启动后消失，无需中断正在运行的会话。

**安装记录异常时**，程序会在写入前停止。请先确认 HOME、ZDOTDIR、CODEX_HOME、CLAUDE_CONFIG_DIR 和 XDG_CONFIG_HOME 与安装时一致。若还存在配置块或 hooks，但安装记录丢失，请从自己的备份恢复匹配的 `install.json`，不要通过反复安装来覆盖现场。新版会校验记录完整性、受管路径和备份，旧版记录需能通过原始配置重建校验。若程序文件被替换，请先将该文件移至其他位置，再从新版包运行卸载脚本。

## 使用

状态栏示例为 `❯_ ! 1  ⠋ 2  ✓ 1  ○ 1`。弹窗在符号旁保留状态文字，等待处理和出错的窗格排在前面。前缀 `❯_` 占两列，符号使用 Unicode，无需安装 Nerd Font。手动执行 `status` 和重定向报告仍使用 `AI` 前缀。

| 符号 | 状态 | 含义 |
| --- | --- | --- |
| `!` 橙色 | WAIT | 等待回答或授权 |
| `✗` 红色 | ERROR | 执行失败 |
| `⠋` 黄色 | RUN | 正在执行，状态栏、Tab 标题和弹窗中旋转显示 |
| `✓` 绿色 | DONE | 本轮完成，尚未查看 |
| `○` 浅灰 | IDLE | 已查看、空闲或中断 |
| `?` 深灰 | UNKNOWN | 已检测到工具，暂时无法判断状态 |

Codex 自动审批或[等待后台命令](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/tui/src/chatwidget/statusline_state.rs#L257-L269)时仍显示运行中。标题为 `Working`、`Thinking`、`Waiting` 等运行状态时，单独收到 `PermissionRequest` 不会触发 `!`。需要手动授权时，Codex 的 `Action Required` 标题会触发 `!`。如果标题仍显示运行中，工具也会识别当前可见的 MCP 交互表单，例如 Computer Use 请求访问应用的授权框。表单关闭后恢复按标题和 hook 事件判断。

计划模式下，生成计划时显示运行中，等待你回答问题或选择[是否执行计划](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/tui/src/chatwidget/snapshots/codex_tui__chatwidget__tests__plan_implementation_popup.snap)时显示 `!`。确认框关闭后，继续执行会显示运行中，留在计划模式则恢复本轮完成或空闲状态。

设置 `NO_COLOR=1` 可关闭颜色，终端中的状态符号和任务名仍会显示。手动执行 `status` 时保留纯文本。将 `list`、`watch` 输出重定向到文件或管道时，沿用原有纯文本列，不读取任务名索引，也不输出标题和项目目录。

```sh
~/.local/bin/tmux-notify demo
~/.local/bin/tmux-notify list
~/.local/bin/tmux-notify watch
```

- **终端列表** 用 `list` 查看一次，`watch` 持续刷新。只看本机时隐藏 HOST，查询多台机器时显示 HOST。只有本机窗格显示任务名，窄终端会把任务名放在下一行。
- **前缀键 + 大写 N** 打开本机列表，弹窗省略 HOST 列。按 ↑/↓ 选择，Enter 跳转到对应窗格，Esc、q 或 Ctrl+C 关闭。跳转只影响打开弹窗的客户端。升级时，安装器会把旧版创建且未被改动的 `watch` 快捷键更新为交互弹窗，保留用户自定义或加过注释的绑定。
- **查看任务名** 时，终端列表和弹窗显示 tmux 窗口名和窗格标题，例如 `清算算法 · 修复订单状态`。如果 Codex 只显示状态和线程 ID，程序会从本机 `$CODEX_HOME/session_index.jsonl`（默认 `~/.codex/session_index.jsonl`）和已注册的 Codex 目录中查找唯一匹配的最新会话名。跳过不可用或超过 8 MiB 的索引。没有匹配或跨目录匹配有歧义时，用项目目录名补充。若读取安装记录或索引时出错，`watch` 暂时显示项目目录名，下次刷新时重试。不会读取对话正文，也不会把标题或目录加入 SSH 快照。
- **快捷键帮助** 在列表中按 `?` 查看所有快捷键。弹窗较矮时可用 ↑/↓ 滚动。再按 `?` 或 Esc 返回列表，按 q 或 Ctrl+C 关闭弹窗。
- **标记已读** 弹窗顶部会提示 `r 标记已读 (仅 DONE)`。选中 `DONE` 行，按小写 `r` 将本轮结果标为已读。等待交互和失败的提醒会保留。
- **修改窗口名** 时，选中一行按大写 `R`，输入新名称，Backspace 删除末尾字符，Ctrl+U 清空，Enter 保存，Esc 取消。Delete、方向键和功能键不会写入名称。同一窗口的分屏共用窗口名，手动命名会关闭该窗口的自动重命名。要单独修改 Codex 会话名，可在对应的 Codex 中输入 `/rename 新名称`。
- **鼠标操作** 弹窗自己接收鼠标事件。要左键点击状态栏的 状态摘要打开弹窗，还需开启 tmux 鼠标并绑定摘要。在安装器中勾选「点击状态栏打开面板」会启用全局鼠标，影响滚轮和文本选择。取消勾选或卸载时，安装器会尝试恢复由它开启的全局开关，保留会话自己的设置。
- **tmux 3.4–3.6** 需要兼容模式。选择开启后仅替换 `MouseDown1Status` 的默认命令，保留点击窗口名切换窗口的功能。旧版无法可靠读取和恢复默认命令上的注释。已有的 `set -g @tmux_notify_legacy_mouse on` 仍然有效。
- **tmux 3.7 及以上** 使用专用的 `MouseDown1Control6`，如果已经启用鼠标且专用键可用，默认就能点击。自定义命令占用所需绑定时，插件保留原命令。可用前缀键 + 大写 N 打开面板。
- tmux 状态栏按当前 session 汇总所有窗口。`❯_ ? 7` 表示检测到 7 个尚未识别状态的 AI 窗格，可用 `~/.local/bin/tmux-notify list` 查看说明。在全局 status-right 前添加摘要，设置全局刷新间隔为两秒、右侧宽度至少 80。已有会话局部覆盖时保留该会话的设置，因此自定义 status-right 的会话可能不会显示摘要。
- 手动运行 `status`、`list` 或 `watch` 显示整个 tmux 服务的状态，在 tmux 外默认读取默认服务。用 `TMUX_NOTIFY_SOCKET=/path/to/socket` 指定其他服务。安装和卸载只刷新当前服务，其他已运行的服务需分别重新加载或下次启动时生效。
- 默认配置入口是 `~/.tmux.conf`。若它不存在且已使用 XDG 的 `tmux/tmux.conf`，安装器沿用该文件。配置内容可见 [tmux.conf](examples/tmux.conf)。

### 完成提醒与已读

默认情况下，终端获得键盘焦点并连续查看已完成的窗格 **10 秒** 后，`✓ DONE` 在状态栏下次刷新时变为 `○ IDLE`。切换 Tab、会话、窗口或窗格，进入复制模式，或弹窗使窗格失去焦点，都会在恢复查看后重新计时。各客户端独立计时，任一客户端看满时长即可。下次任务完成会重新提醒。手动执行 `list`、`watch` 或 `snapshot` 不会把结果标为已读。

程序按当前会话的 `status-interval` 判断刷新是否中断。刷新间隔较长时，确认已读也可能较晚。以下情况需要留意。

- tmux 3.6 以前无法可靠报告弹窗遮挡。使用 `tmux attach -f active-pane` 时，tmux 报告的窗格也可能与客户端实际选中的窗格不同。这两种情况下仅支持在弹窗中按 `r` 手动标记已读。
- 如果会话自己的钩子覆盖了插件的焦点或切换钩子，该会话会暂停自动已读，其他会话不受影响。恢复钩子后，切到其他终端 Tab 再切回来即可重新计时。
- 打开本插件的弹窗会重置当前客户端的计时。多个客户端同时聚焦同一窗格时，如果其中一个打开第三方弹窗，tmux 可能仍报告窗格处于聚焦状态，该客户端的计时可能继续。需要完全避免这种误判时，可关闭自动已读。

要调整时长，可在 tmux 配置的 `# >>> tmux-notify >>>` 之前加入以下设置。单位为秒，设为 `0` 仅保留手动已读。

```tmux
set -g @tmux_notify_done_timeout 10
```

自动已读依赖状态栏和终端焦点报告。启用时插件会打开 tmux 服务的 `focus-events`。将时长设为 `0` 并重新加载配置后，插件会移除仍由它管理的焦点钩子、清空计时记录，并像卸载时一样尝试恢复 `focus-events` 原值。已有的已读标记会保留。

已连接的客户端可能需要先分离再重新连接。第一次连接后可切到别的 Tab 再切回来。未收到终端焦点事件时保留提醒，可按前缀键 + 大写 N，再按 `r`。如果其他客户端已经确认了更新的结果，旧面板中的 `r` 会跳过本次标记。如果 Codex 仅显示完成标题，未匹配到对应的 Stop 事件，程序会保留提醒，请检查 `/hooks`。

### iTerm2 和 Warp 系统通知

在[安装选择页](#修改设置或追加工具)勾选 **系统通知**，按 Enter 保存，并允许终端发送通知。无需编辑配置文件。即使关闭标签页状态，通知仍会随 tmux 状态栏刷新。通过 SSH 使用 tmux 时，请在远端安装，由本地终端显示通知。

通知用 🟠 表示等待确认或输入，🔴 表示执行失败，🟢 表示已完成。默认显示项目目录名、主机名和会话位置。勾选 **通知中显示任务标题** 还可看到具体任务。开启前请留意，标题可能包含敏感信息并显示在锁屏上。

例如，开启任务标题后，[iTerm2](https://iterm2.com/documentation-escape-codes.html) 可通过 OSC 1337 分别显示标题、副标题和正文。

> 🟠 **Codex · 等待你确认或输入**<br>
> 订单服务 · 校验支付接口<br>
> 🖥 dev-box › api:1.0

[Warp](https://docs.warp.dev/terminal/more-features/notifications/) 使用 OSC 777，把项目和位置放在同一段正文里。具体排版取决于系统。无法识别终端时使用 OSC 9 单行通知。若 SSH 未传递终端类型，可在远端执行 `tmux set -g @tmux_notify_desktop iterm` 或将 `iterm` 换成 `warp`。旧版本终端可选 `osc9`。手动设置优先于安装选择，执行 `tmux set -gu @tmux_notify_desktop` 即可恢复由安装器管理。

项目名取自窗格当前目录的最后一级。任务标题取自窗格标题或 Codex 本机名称索引。若窗格已退出、前台程序与采集时的工具不符，或 tmux 查询超时，通知仅显示工具、状态和位置。

首次刷新不补发已有提醒。之后，每个已连接的普通终端客户端独立监控该 tmux 服务的所有会话。一次刷新有多条新提醒时合并为一条，优先显示等待输入的窗格，并在标题中注明总数。状态在两次刷新之间短暂出现时可能漏报。

如果有多个 Tab 连接同一个服务，想只收到一份通知，可在安装器中关闭系统通知，在 **tmux 外** 的一个终端 Tab 中运行 `~/.local/bin/tmux-notify watch -notify`。也可以[同时监控多台机器](#本机汇总多台机器)。

**测试终端权限**。在 tmux 外执行以下命令，随后切换到其他应用。

```sh
sleep 3 && printf '\033]9;tmux-notify 测试通知\007'
```

如果没有弹出通知，先在系统设置中允许终端发送通知，再检查终端设置。

- [iTerm2](https://iterm2.com/documentation-preferences-profiles-terminal.html) 在 Profiles → Terminal 打开 Notification Center alerts，并检查 Filter Alerts 是否抑制了当前会话的通知。
- [Warp](https://docs.warp.dev/terminal/more-features/notifications/) 在 Settings → Features → Session 启用 Notifications。请使用支持 OSC 9 的版本。

### Tab 状态

新安装默认使用 `emoji`，标题显示彩色圆点、所有非零状态的数量和短主机名，例如 `🔴 !2 ✗1 ⠋3 ✓4 ○1 ?1 dev01`。从左到右表示 2 个等待交互、1 个失败、3 个运行中、4 个完成、1 个空闲、1 个状态未知。没有 Agent 时只显示主机名。有任务运行时，Tab 标题里的运行符号每 500 毫秒转动一帧。tmux 状态栏仍约每 2 秒采集一次状态，帧间使用同一份数据。即使同时存在等待或失败的任务，运行符号也继续转动。最后一个运行任务结束后，下一次刷新会移除运行符号。

标题汇总当前 tmux 服务的**全部会话**，包括没有客户端连接的会话。一个窗格链接到多个会话时只计一次。tmux 底部状态栏仍只统计当前会话。不同用户、不同 tmux socket 和 tmux 外的进程互不汇总。

| 标题示例 | 含义 |
| --- | --- |
| `🔴 !2 ⠋3 ✓4 dev01` | 有 2 个等待交互、3 个运行中、4 个完成 |
| `🔴 ✗1 ⠋2 dev01` | 有 1 个失败、2 个运行中 |
| `🟡 ⠋2 ✓1 dev01` | 有 2 个运行中、1 个完成 |
| `🟢 ✓3 ○3 ?1 dev01` | 有 3 个完成、3 个空闲、1 个状态未知 |
| `⚪ ○3 dev01` | 有 3 个空闲 |
| `dev01` | 没有检测到已接入的 Agent |

看到 `!` 或 `✗` 后，切到对应的 Tab，按前缀键 + 大写 N 查看所有会话，等待交互和出错的窗格排在最前面。

| 安装选项 | 效果 |
| --- | --- |
| `--tab emoji` | 新安装的默认模式。标题自带彩色圆点，后台转圈时仍可看见颜色，保留标签背景和字体颜色 |
| `--tab auto` | 发送简短标题，识别出 iTerm2 时加原生圆点。SSH 不提供终端品牌时也会发送标题 |
| `--tab dot` | iTerm2 原生圆点，保留标题文字 |
| `--tab color` | iTerm2 整张 Tab 着色 |
| `--tab title` | 仅显示带数量的标题，例如 `!2 ⠋3 dev01`，适合 Warp 或支持 OSC 0 的终端 |
| `--tab off` | 不写入外层终端标题或颜色 |

圆点或标签颜色按优先级显示。等待或失败为红色，其次运行中为黄色，再次有未读完成为绿色。未知窗格保留 `?` 计数，不会遮住其他窗格的完成提醒。只有空闲或未知窗格时，Emoji 模式显示白色圆点，其他模式清除颜色。首次连接时发送标题，之后仅在标题内容或显示模式变化时更新。任一计数变化会在下次轮询时显示。标题不变时不会定期重发，因此其他程序覆盖标题后，需等到下次更新或重新连接才能恢复。通过当前客户端的终端设备写入，无需开启全局透传。断开或卸载时尽力清除提醒，无法还原此前手工设置的颜色或标题。

**预览 Emoji 标题**

在源码或安装包目录中，用本机 iTerm2 的新标签页运行 `./examples/iterm-tab-preview.sh emoji`，切到其他标签页观察后台输出。可在 tmux 内执行 `tmux set -g @tn_tab emoji` 临时试用。普通升级会保留原模式，包括旧版的 `auto`。要长期切换，在安装选择页移到「标签页状态」，按 ←/→ 选择样式后保存。

**看不到标题时**

1. 在运行 Agent 的机器上执行 `~/.local/bin/tmux-notify --version`，确认版本不低于 0.2.4。使用 SSH 时，本地升级不会更新远端。可在远端运行 `curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh | sh -s -- --upgrade --tab auto`。
2. 在该机器的 tmux 内执行 `tmux show -gv @tn_tab`，确认模式为 `auto`、`emoji` 或 `title`。检查当前会话状态栏是否启用并包含 状态摘要。若 `set-titles`、其他插件或手动标签名覆盖了标题，请先排除这些设置的影响。
3. [iTerm2 的 Profiles → General](https://iterm2.com/documentation-preferences-profiles-general.html) 中允许应用修改标题，并在 Title 中包含 Session Name。[Warp](https://docs.warp.dev/terminal/windows/tabs/) 若覆盖标题，请在本机 Warp 的 shell 中先执行 `export WARP_DISABLE_AUTO_TITLE=true`，再连接 SSH。
4. 同一服务有多个客户端时，程序优先使用各客户端提供的终端类型，缺失时从会话环境推断，圆点可能无法识别。控制模式、嵌套 tmux 和不支持 OSC 0 的终端可能无法显示标题。

[Tab 预览与实验记录](docs/tab-colors.md) 包含独立演示。可在本地 iTerm2 的全新普通标签中执行 `./examples/iterm-tab-preview.sh dot` 或 `./examples/iterm-tab-preview.sh color`。

## Agent 接入

### Codex CLI 的共享进程

[上游问题 #48500](https://github.com/openai/codex/issues/48500) 记录了共享 app-server 沿用第一个客户端 tmux 环境的情况。Codex hook 里的 TMUX_PANE 可能为空或指向其他窗格。本工具对 Codex 忽略该变量。

**在 tmux 内外都可以直接输入 `codex`。** 新安装不会修改 `$CODEX_HOME/config.toml`。安装器按 tmux 的 `default-shell` 选择启动文件，未连接到服务时使用 `$SHELL`。Zsh 使用 `${ZDOTDIR:-$HOME}/.zshrc`，Bash 使用 `~/.bashrc` 和登录时读取的 `~/.bash_profile`、`~/.bash_login`、`~/.profile` 三者中的首个现有文件，均不存在时使用 `~/.profile`。卸载会移除未改动的配置块。安装和卸载后请新开窗格，已有 shell 会保留启动时的别名。

别名只在 tmux 的交互式 shell 中生效，通过 [Codex 单次配置覆盖](https://developers.openai.com/codex/config-advanced/#one-off-overrides-from-the-cli) 传入标题格式。Bash 登录时只在最外层登录配置的末尾设置别名，避免提前加载 `.bashrc` 时干扰后续的函数定义。已有的 `codex` 别名和函数会优先保留。使用自定义启动命令、其他 shell 或非交互脚本时，可在 tmux 中显式运行以下命令。

```sh
command codex -c 'tui.terminal_title=["spinner","status","thread-id"]'
```

#### 注册自定义 Codex 启动器

如果你用 `qwen-codex` 等命令启动 Codex，在已安装 Codex 集成的机器上运行以下命令。请把路径换成启动器实际使用的 `CODEX_HOME`。如果使用默认目录，省略 `--home` 即可。

```sh
tmux-notify codex add qwen-codex --home ~/.local/share/codex-qwen --dry-run
tmux-notify codex add qwen-codex --home ~/.local/share/codex-qwen
tmux-notify codex list
tmux-notify doctor
```

**新开 tmux 窗格**，用 `type qwen-codex` 确认别名生效，运行 `qwen-codex`，再在 `/hooks` 中审核并信任 tmux-notify 命令。已运行的会话需要重启才能使用新标题。

`tmux-notify doctor` 优先列出标题异常的窗格，显示 `会话:窗口.窗格`、窗格编号、运行状态和标题检查结果。根据表格下方的命令可在 tmux 内跳转到首个异常窗格。如果设置了 `TMUX_NOTIFY_SOCKET`，请在连接到该服务的客户端内执行提示中的 `tmux -S …` 命令。交互终端还会显示窗口名和项目目录名，重定向输出时省略这两项。诊断不打印对话标题或线程 ID。

配置检查会列出启动文件和各目录的钩子命令，无法确认当前 shell 是否应用了别名，也无法代替你审核钩子。

- 启动器名称应为单个命令名，不能使用 Bash 或 Zsh 的保留字，例如 `if`、`do`。启动器需要透传 `-c` 参数，前台进程需显示为 `codex`。`--home` 只指定钩子和会话索引所在目录，不会改变启动器的环境或模型。保留已有同名别名和函数，必要时请在自己的启动命令中加入上面的标题参数。
- 两个启动器可分别注册到同一目录，例如 `tmux-notify codex add codex-qwen --home ~/.local/share/codex-qwen`。指向同一实际目录的启动器共用一份钩子和会话索引。若目标文件已由其他工具接入（例如 agy），注册会在写入前停止。安装记录包含原配置备份，请勿分享。
- 用 `tmux-notify codex remove qwen-codex` 移除注册，可加 `--dry-run` 预览。要更换目录，先移除再注册。最后一个引用该额外目录的启动器移除后，工具清理自己添加的钩子。默认 Codex 集成不受影响。`install --upgrade` 和 `uninstall` 也会处理已注册的启动器。

#### Codex 标题和状态判断

从 v0.3.0 升级时，安装器会为未被改动的别名补上 `spinner`。Codex 通过[标题活动指示](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/tui/src/chatwidget/status_surfaces.rs#L429-L437)显示 `Action Required`，包括 [MCP 交互选择框](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/tui/src/bottom_pane/mcp_server_elicitation.rs#L1764-L1772)。若已有自定义别名或函数，请在自己的启动命令中加入上述标题选项。已运行的 Codex 需在新窗格中重新启动才能使用新标题。

每个前台 Codex TUI 都独立更新自己的 pane_title，例如 `⠋ Thinking | 11111111-1111-7111-8111-11111...`。工具在本机读取标题，只在 ID 前缀唯一匹配时使用 Codex hook 的补充事件。ID 有歧义时仅使用可识别的标题状态。无法判断时显示 UNKNOWN。没有匹配窗格的桌面、后台和历史线程不会独立计数。

可用 `type codex` 检查当前 shell 的别名，用 `tmux list-panes -a -F '#{pane_id} #{pane_current_command} #{pane_title}'` 在本机排查。当前要求前台命令名为 codex，且 tmux 允许应用更新窗格标题。标题来自 CLI 的界面，版本、语言、其他插件覆盖标题均可能影响识别。

### 手动检查 hooks（可选）

安装器自动合并所选 Agent 的配置。下列命令仅打印配置片段，方便核对，无需再次手动写入。Claude Code 配置路径支持 CLAUDE_CONFIG_DIR。

| 生成命令 | 合并位置 | 用途 |
| --- | --- | --- |
| `~/.local/bin/tmux-notify hooks codex` | `~/.codex/hooks.json` 或 CODEX_HOME 下的 hooks.json | 按 session_id 补充审批、完成等事件 |
| `~/.local/bin/tmux-notify hooks claude` | `~/.claude/settings.json` 的 hooks | 请求、工具调用、审批、完成、失败和退出 |
| `~/.local/bin/tmux-notify hooks agy` | `~/.gemini/config/hooks.json` 的顶层 tmux-notify 键 | SessionStart、PreInvocation、PreToolUse、PostToolUse 和 Stop |

在 CLI 内通过 `/hooks` 检查加载结果。Codex 新增或修改的 hooks 需要手动审核信任。可查阅 [Codex hooks](https://developers.openai.com/codex/hooks/)、[Claude Code hooks](https://code.claude.com/docs/en/hooks) 和 [Antigravity hooks](https://antigravity.google/docs/hooks/?tab=cli)。

WAIT 表示可能需要审批或回答问题，RUN 表示执行中，DONE 表示一轮结束，IDLE 表示空闲或中断，ERROR 表示收到失败事件。每种 CLI 提供的事件不同。

**Antigravity CLI（agy）** 在主会话调用 `ask_question` 时，`PreToolUse` 将状态切换为 WAIT，收到同一次提问的 `PostToolUse` 后恢复 RUN。两个工具钩子仅匹配 `ask_question`。等待期间，tmux 窗格只记录 `toolCall.id` 的摘要用于核对，不保存原始 ID、问题或答案。若提问和回答都缺少 ID，仍按窗格匹配，无法区分两次无 ID 的提问。普通命令没有单独的审批事件，无法据此识别等待授权的状态。已有用户运行 `--upgrade` 后需重启 agy，可在 `/hooks` 中核对这两个钩子。

agy 的 `Stop` 事件中，错误和超出调用或 Token 上限映射到 ERROR，`USER_CANCELED` 映射到 IDLE。如果取消时未收到相应事件，状态可能停留在 RUN 或 WAIT。

Claude 和 agy 的 hooks 会核对 TMUX_PANE 与前台命令，识别原生命令名或 CLI 符号链接所指的版本文件名。仅能看到 node 等通用启动器时，程序不会认领这个窗格。异常退出或漏报可能让相同进程名的下次启动短暂显示旧状态。

## 本机汇总多台机器

每台远端都要安装与其系统和架构匹配的 tmux-notify，并确保非交互 SSH 能找到 tmux。先按平常方式确认 SSH 主机身份和登录方式。下面用 dev-box、build-box 代表你自己在 SSH 配置中的主机别名。

```sh
~/.local/bin/tmux-notify list dev-box build-box
~/.local/bin/tmux-notify watch -interval 5s dev-box build-box
```

本机始终包含在内。每台机器独立刷新，默认间隔 3 秒，单次查询超时 5 秒。通过 SSH 非交互调用远端 `~/.local/bin/tmux-notify snapshot`，也支持远端 PATH 中的同名命令。如果远端快照缺少有效会话名或形如 `2.0` 的窗口与窗格编号，整台主机的结果会被排除。连接失败、程序缺失或返回数据有误时，汇总中显示 OFFLINE，列表单独说明。不会自动接受新主机密钥。频繁重连时可在 SSH 配置里启用连接复用。

在 **tmux 外** 的独立终端 Tab 里加 `-title`，标题会汇总各状态数量，再列出等待或出错的机器，例如 `!2 ⠋3 ✓4 dev-box, build-box`。标题每 500 毫秒更新运行符号，`-interval` 控制列表与 SSH 查询的刷新间隔。交互式 `watch` 不回显按键或粘贴内容，按 Ctrl+C 退出并恢复终端。

```sh
~/.local/bin/tmux-notify watch -title dev-box build-box
~/.local/bin/tmux-notify watch -tab emoji dev-box build-box  # 标题开头加彩色圆点
~/.local/bin/tmux-notify watch -tab dot dev-box build-box   # 也支持 -tab color
```

该选项发送 OSC 0，只更新正在运行 watch 的终端页。退出时发送空标题，实际恢复行为取决于终端设置。即使终端不显示动态标题，列表依然可用。

在 tmux 外加 `-notify` 可通过当前终端发送[系统通知](#iterm2-和-warp-系统通知)，可与 `-title` 或 `-tab` 一起使用。换成 `-notify-title` 可在通知中附带本机任务标题。SSH 快照不含项目目录和任务标题，所以远端只显示 Agent、状态和位置。每台主机首次查询成功时只记录状态。远端快照没有完成事件编号，连续两次查询均为 DONE 时只视为一次完成。

`watch` 检测到 [iTerm2 3.5.0](https://iterm2.com/downloads.html) 或更新版本时使用富通知。若版本更早或无法识别，则自动发送 OSC 9 单行通知。

```sh
~/.local/bin/tmux-notify watch -notify dev-box build-box
```

## 数据和测试

tmux 仅在前台运行 Codex 的窗格内检查可见内容。弹窗识别只返回匹配结果、行号和光标位置，不传出或保存屏幕文本。

- 标题显示运行中时，工具按顺序检查 MCP 表单的字段编号、表单内容和提交提示，并用光标位置排除已滚过的示例。普通表单会检查服务器名称和拒绝提示，支持必填字段、多字段和换行的页脚。工具授权框即使没有 `Server:`，也可以通过允许、取消选项和当前选中标记识别。
- 标题显示空闲或完成时，只检查计划确认框的 `Implement this plan?` 和选中的菜单项。回答中出现的 MCP 表单示例不会覆盖完成状态。

如果窗格太小导致关键提示不可见，或 Codex 更改了英文文案，可能无法识别弹窗。tmux 对每条规则只返回首个匹配行，同屏较早的相似文字可能干扰识别。运行中的输出若完整复现了表单布局和光标位置，也可能被识别为交互请求。

工具只从 hook 输入中解析状态匹配需要的字段。Codex 原生 hook 在用户缓存目录的 `tmux-notify/codex/` 中以完整线程 ID 为文件名记录状态，SessionEnd 尝试清除。Claude 和 agy 使用窗格选项 `@tmux_notify`。SSH 快照包含会话名、窗口与窗格编号、Agent 名和状态，不包含标题、线程 ID、提示词、命令参数或输出。会话名本身可能含项目名。

```sh
make build
make test
make dist   # 生成四个安装包和 dist/SHA256SUMS
./verify-dist.sh   # 核对安装包并在临时 HOME 中验证本机安装、升级和卸载
go test -race ./...
go vet ./...
GOOS=linux GOARCH=amd64 go build -trimpath -o bin/tmux-notify-linux-amd64 .
```

测试使用隔离 tmux 服务、模拟 hook 数据与模拟 SSH 返回值，不使用个人 Agent 配置或连接真实远端。

## 发布版本

[GitHub Actions](.github/workflows/ci.yml) 会在分支推送、拉取请求和手动运行时检查 macOS 与 Linux 上的测试及已知漏洞。Linux 任务交叉编译四个平台，校验通过后上传 `tmux-notify-packages` 构建产物。手动运行只构建，不发布。

正式发布时，先将 `VERSION` 更新为三段数字（例如 `0.1.0`），提交并推送到主分支。确认当前提交和版本无误后执行以下命令。

```sh
tag="v$(cat VERSION)"
git tag -a "$tag" -m "tmux-notify $tag"
git push origin "refs/tags/$tag"
```

只有推送匹配 `VERSION` 的 `vX.Y.Z` 标签才会触发发布。两套系统的检查都成功后，独立发布任务使用 GitHub 内置令牌创建 Release，附上四个安装包和 `SHA256SUMS`。仓库需允许 Actions 运行和发布任务写入仓库内容。已发布的版本请使用新版本号更新。

[Pages 工作流](.github/workflows/pages.yml) 在 `main` 分支的 `pages/` 或工作流本身变化时，使用最新稳定版试运行安装脚本，通过后部署网站。也可以从 Actions 手动运行 Publish installer。站点只发布 `pages/` 目录，后续发布新版无需手动更新下载地址。

## 安全与许可

本项目采用 [MIT + NO CLAUDE 许可证（MITNC-1.0）](LICENSE)。这是[基于 MIT 的源码可见许可证](https://github.com/the-shop/mitnc)。第 2 条排除 Anthropic 及条款所列相关方，并保留独立用户为自身用途选择工具的权利。tmux-notify 仍支持监控 Claude Code。

禁止 Anthropic 及许可证第 2 条所列相关方抓取、索引本项目的代码与文档，或将其用于训练、评测等用途。

网站抓取规则见 [robots.txt](https://github.com/carter-ya/tmux-notify/blob/main/pages/robots.txt)。使用 GitHub Pages 项目子路径时，需将[本项目的规则](https://github.com/carter-ya/tmux-notify/blob/main/docs/robots.github-pages.txt)合并到域名根目录的 `/robots.txt`，只限制 `/tmux-notify/`。[抓取协议](https://www.rfc-editor.org/rfc/rfc9309.html#section-2.3)按域名生效，网站规则无法控制 GitHub 上的 README。

参见[安全说明](SECURITY.md)。安装包附带 Go 和第三方依赖各自的许可证。
