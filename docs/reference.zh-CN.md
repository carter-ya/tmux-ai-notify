# tmux-ai-notify 配置与排查指南

[返回快速入门](../README.zh-CN.md) · [English](reference.md) · [安全说明](../SECURITY.md)

- [安装与卸载](#安装与卸载) · [命令行选项](#命令行选项) · [语言设置](#语言设置)
- [状态栏与快捷面板](#状态栏与快捷面板) · [鼠标操作](#鼠标操作) · [完成提醒与已读](#完成提醒与已读)
- [系统通知](#iterm2-和-warp-系统通知) · [标签页状态](#标签页状态)
- [排查 Codex](#排查-codex) · [自定义启动器](#注册自定义-codex-启动器) · [检查各工具的 hooks](#检查-hooks)
- [重启后恢复对话](#重启后恢复对话) · [SSH 汇总](#本机汇总多台机器) · [数据与隐私](#数据与隐私)

## 安装与卸载

每台机器独立安装。需要 tmux 和想监控的 CLI 在 PATH 中可执行。建议使用支持弹窗的 tmux 3.3+，已在 tmux 3.4、3.6、3.7b 和 3.8a 上运行测试。二进制安装包不需要 Go、Python、Node 或 sudo。

### 预览安装改动

在空目录中下载并检查脚本。以下命令只预览接入 Codex 时会修改的文件。

```sh
curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh -o tmux-ai-notify-install.sh
cat tmux-ai-notify-install.sh
sh tmux-ai-notify-install.sh --agents codex --dry-run
```

确认后，运行 `sh tmux-ai-notify-install.sh` 打开安装菜单。

非交互环境可用 `sh tmux-ai-notify-install.sh --agents codex,claude --tab auto` 指定接入范围。保留了脚本时，也可以直接运行 `sh tmux-ai-notify-install.sh --upgrade` 或 `sh tmux-ai-notify-install.sh --uninstall`。

### 手动安装

从 [最新稳定版](https://github.com/carter-ya/tmux-ai-notify/releases/latest) 的 **Assets** 下载对应的安装包和 `SHA256SUMS`。可用 `uname -sm` 查看系统和架构。

| 系统与芯片 | 安装包 |
| --- | --- |
| macOS · Apple Silicon | `tmux-ai-notify-darwin-arm64.tar.gz` |
| macOS · Intel | `tmux-ai-notify-darwin-amd64.tar.gz` |
| Linux · x86_64 | `tmux-ai-notify-linux-amd64.tar.gz` |
| Linux · aarch64 / arm64 | `tmux-ai-notify-linux-arm64.tar.gz` |

手动下载时，可用 `shasum -a 256 文件名`（macOS）或 `sha256sum 文件名`（Linux）与 `SHA256SUMS` 中对应行核对，一致后再解压。

**macOS** 解压后双击 **安装.command**，勾选要接入的工具和提醒方式。卸载双击 **卸载.command**。发布包未做 Apple 开发者签名和公证，系统可能会阻止直接打开。

**Linux 或终端用户** 在解压目录或源码根目录执行以下命令。

```sh
./install.sh
```

安装器只列出已安装并可从终端运行的工具，检测时不会启动它们。选择期间如果另一个终端更改了安装记录，本次安装会停止，重新打开即可。

### 安装菜单

```text
  tmux-ai-notify   选择安装内容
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
  [ ] 会话恢复                          已加载 tmux-resurrect

  示例  🟠 等待你确认或输入
      订单服务  🖥 dev01
  等待输入、出错或完成时，由 iTerm2 或 Warp 提醒你。
  ↑/↓ 移动   空格勾选   Enter 安装   Esc 取消
```

1. **选择工具**。用 ↑/↓ 移动，空格勾选。首次至少选一个工具。按 A 只全选或清空工具。
2. **选择提醒方式**。窗口空间足够时，菜单会预览当前选项的效果。选中标签页状态后，用 ←/→ 切换样式。上图演示了勾选系统通知后的界面。首次默认只开启标签页状态。选中任务标题会同时开启系统通知，关闭系统通知会一并隐藏标题。点击状态栏选项仅在需要设置鼠标时出现。
3. **选择是否恢复对话**。勾选「[会话恢复](#重启后恢复对话)」可在 tmux-resurrect 重建布局时自动接回 AI 对话。安装器会检测插件，缺少插件时可先保存设置。
4. **按 Enter 安装**。按 Esc 或 Ctrl+C 取消，不写入文件。安装后在 tmux 中重启选中的工具。使用 Codex 时，**新开一个 tmux 窗格，直接输入 `codex`**，再用 `/hooks` 核对并信任 tmux-ai-notify 的命令。

### 修改设置或追加工具

在任意目录运行下面的命令，也可以再次双击 **安装.command** 或运行 `./install.sh`。

```sh
~/.local/bin/tmux-ai-notify install
```

选择页显示已接入并保留的工具，以及可以新增的工具。原来的提醒设置会自动带入。**只想改提醒方式时，不用重新勾选工具**，调整后按 Enter 保存。要移除已接入的工具，先卸载再重新选择。

### 命令行选项

一键安装会尝试从当前终端读取按键。没有交互终端、终端窗口太小或 `TERM=dumb` 时，安装器改用文本提示，可输入 `1,2`、`codex,claude` 或 `all`，直接回车取消。

也可以一次指定接入范围和显示方式。

```sh
./install.sh --agents codex --desktop on
./install.sh --agents codex --tab dot
./install.sh --agents codex --mouse on
./install.sh --agents codex --sessions on
./install.sh --agents codex,claude --tab color --dry-run
./install.sh --agents all --tab off
```

- 未找到的命令会跳过。没有可接入的 Agent 时不安装、不创建配置。只在显式选择的 Agent 配置中合并 hooks，保留其他处理器。
- `--desktop on` 开启系统通知，`--desktop title` 同时显示任务标题，`--desktop off` 关闭通知。
- `--sessions on` 启用会话恢复，`--sessions off` 关闭。升级时省略此选项会沿用之前的选择。
- 脚本也能追加接入，例如 `~/.local/bin/tmux-ai-notify install --agents agy`。只有显式指定 `--tab` 才会变更原来的 Tab 模式。
- 重新启动选中的 CLI。**Codex 要求在 `/hooks` 中审核并信任新增命令**。安装程序不会代为授信。已有 tmux 服务会尝试立即加载当前实例，新服务从配置文件自动加载。
- `--dry-run` 按用途列出预计创建、修改或删除的文件。安装记录和原文件备份保存在 `~/.local/share/tmux-ai-notify/install.json`，权限为 0600，可能含原配置中的敏感值，请勿分享。卸载前请保留该文件。
- 安装二进制为 `~/.local/bin/tmux-ai-notify`，不会修改 shell 的 PATH。没有在后台启动常驻服务。
- 安装前会检查文件格式及冲突，遇到符号链接或无法安全合并的文件会停止。

### 升级与配置迁移

从[快速入门](../README.zh-CN.md#升级与卸载)在线升级，或在**新版安装包的解压目录或新版源码目录**中运行以下命令。升级会保留已接入的工具和标签页样式。找不到对应 CLI 时会跳过该工具的配置更新。

```sh
./install.sh --upgrade --dry-run
./install.sh --upgrade
~/.local/bin/tmux-ai-notify --version
```

程序版本来自 `VERSION`，安装时写入 `install.json` 的 `AppVersion`。记录中的 `Version` 表示安装记录格式。没有 `AppVersion` 的旧版安装也可以直接升级，无需先卸载。

已有安装记录时，升级会原样保留 tmux 配置段内的自定义设置、注释和空行。需要在插件加载前生效的选项可以写在 `source-file` 之前，例如下面的旧版鼠标兼容设置。

```tmux
# >>> tmux-ai-notify >>>
set -g @tmux_notify_legacy_mouse on
source-file -q ~/.local/share/tmux-ai-notify/tmux.conf
# <<< tmux-ai-notify <<<
```

卸载时只移除上面的两行标记和插件加载命令。请保留一对完整标记和段内唯一的原始加载命令。遇到标记不配对、加载命令缺失、改写或重复时，安装器会在写入前停止并提示如何修复。

在第二条加载命令末尾加 `# 说明` 仍会加载两次。请删除多余的命令，或在行首加 `#` 注释掉整行，再重试。安装器按行检查直接加载插件的命令，无法判断动态生成的路径或跨行命令是否重复。

升级 Codex 接入时，安装器会根据安装记录恢复旧版替换的全局标题，保留你后来修改或删除的标题设置。已运行的 Codex 需重启才能读取恢复后的配置。在 tmux 新窗格中输入 `codex`，打开 `/hooks` 查看并审核变更。新版为每个 Codex 事件设置独立的 `statusMessage`，例如 `tmux-ai-notify · Session Start`。升级只替换与旧版格式一致的受管条目，保留手动设置的名称、超时时间及其他命令。

#### 下载进度与纯文本输出

在终端中，升级命令会依次显示获取清单、下载安装包和 SHA-256 校验的进度。下载时会在同一行更新已下载大小、总大小、平均速度和预计剩余时间，例如 `[######----] 60%  1.04 / 1.71 MiB  355 KiB/s  剩余约 2s`。窄窗格会优先保留下载大小，按可用宽度隐藏进度条、剩余时间或速度。当窗格少于 20 列或宽度未知时，只显示步骤，隐藏实时进度和完成时的大小统计。下载中途调整窗格大小也适用。服务器未提供总大小时不显示百分比和剩余时间。

升级结果会按配置给出标签页、系统通知和状态栏操作示例。示例使用虚构的项目名和任务标题。

重定向到文件或管道时自动使用纯文本。要在终端中关闭颜色、图标和进度条，可在管道右侧设置 `NO_COLOR`。

```sh
curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh | NO_COLOR=1 sh -s -- --upgrade
```

### 手动卸载

可以[在线卸载](../README.zh-CN.md#升级与卸载)，也可以在可信安装包的解压目录或源码根目录运行以下脚本。macOS 还可双击包内的 **卸载.command**。脚本使用包内程序或从源码运行，避免执行可能已被替换的已安装文件。

```sh
./uninstall.sh
```

加 `--dry-run` 可预览。卸载按安装记录清理，即使之前已经删除对应 CLI 也可以执行。未变动的原配置按原字节恢复，安装后编辑过的文件仅移除可识别的受管内容。手动修改过的 hook、标题或配置块可能会保留。已加载配置的 Agent 需要重启。

新版只会清理自己创建且未被改动的 tmux 快捷键和断开钩子。旧版没有记录归属，卸载时会提示并保留无法确认的 `前缀键 + N` 和 `client-detached[73461]`。仅由旧版加载到内存的设置会在该 tmux 服务下次启动后消失，无需中断正在运行的会话。

### 安装记录异常

程序会在写入前停止。请先确认 HOME、ZDOTDIR、CODEX_HOME、CLAUDE_CONFIG_DIR 和 XDG_CONFIG_HOME 与安装时一致。若还存在配置块或 hooks，但安装记录丢失，请从自己的备份恢复匹配的 `install.json`，不要通过反复安装来覆盖现场。新版会校验记录完整性、受管路径和备份，旧版记录需能通过原始配置重建校验。若程序文件被替换，请先将该文件移至其他位置，再从新版包运行卸载脚本。

## 语言设置

在安装菜单按 **L** 切换中英文，按 **Enter** 确认。只有手动切换并成功保存后，安装器才会把选择写入 `~/.local/share/tmux-ai-notify/language`。取消和 `--dry-run` 都不会写入。后续命令、面板、通知、升级和卸载会沿用这个选择。卸载完成后会删除偏好。

切换语言后要立即全选，请按 **Ctrl+A**。菜单会把连续输入的 `AL`、`LA`、`LL`（不区分大小写）当作可能粘贴的文字，撤销刚才的快捷键操作并忽略回车。按 **↑** 或 **↓** 即可继续。

`TMUX_NOTIFY_LANG=zh` 或 `en` 优先于已保存的语言。`TMUX_NOTIFY_LANG=auto` 会临时跳过已保存的选择。没有保存过选择时，默认自动检测。

- **macOS** 优先读取系统首选语言 `AppleLanguages` 的第一项，读取失败时使用会话语言。
- **Linux** 先读取当前会话的语言。SSH 可能传递客户端的设置。如果会话没有指定语言，安装脚本和命令行按下表顺序查找，采用第一个含有效语言设置的文件，无需运行 systemd。

| 配置文件 | 常见用途 |
| --- | --- |
| `/etc/sysconfig/language` | openSUSE、SUSE 的 shell 语言设置，支持 `RC_LANG`、`RC_LC_ALL` 和 `RC_LC_MESSAGES` |
| `/etc/locale.conf` | Debian 13、Ubuntu 24.04、Fedora、RHEL、Arch Linux 等 |
| `/etc/default/locale` | Debian 12、Ubuntu 22.04 等 |
| `/etc/sysconfig/i18n` | 旧版 Red Hat 系发行版 |
| `/etc/env.d/02locale` | Gentoo |
| `/etc/environment` | 通用环境变量，作为最后的备选 |

会话和每个文件内都按 `LANGUAGE`（冒号分隔的首个非空项）、`LC_ALL`、`LC_MESSAGES`、`LANG` 的顺序取值。只读取直接赋值，不执行配置文件中的命令。`zh`、`zh_CN.UTF-8`、`zh-Hans` 等显示简体中文，其他值（含 C、POSIX）或未检测到语言时显示英文。

```sh
TMUX_NOTIFY_LANG=zh ~/.local/bin/tmux-ai-notify list
TMUX_NOTIFY_LANG=en ~/.local/bin/tmux-ai-notify demo
curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh | TMUX_NOTIFY_LANG=zh sh
```

在 shell 中执行 `export TMUX_NOTIFY_LANG=zh` 可指定后续命令的语言。已经运行的 tmux 服务有自己的环境。执行 `tmux set-environment -g TMUX_NOTIFY_LANG zh` 后重新打开面板，后续系统通知也会使用中文。要长期保留，在 tmux 配置中加入 `set-environment -g TMUX_NOTIFY_LANG zh`。将 `zh` 换成 `en` 可切换到英文。

[文档站](https://carter-ya.github.io/tmux-ai-notify/)默认显示英文。点击页眉的语言按钮可切换中英文，浏览器会记住你的选择。网页和终端各自设置。窗口名、任务标题、状态标识、钩子配置和 SSH 快照不随界面语言变化。

## 状态栏与快捷面板

状态栏示例为 `❯_ ! 1  ⠋ 2  ✓ 1  ○ 1`。弹窗在符号旁保留状态文字，等待处理和出错的窗格排在前面。前缀 `❯_` 占两列，符号使用 Unicode，无需安装 Nerd Font。手动执行 `status` 和重定向报告仍使用 `AI` 前缀。

| 符号 | 状态 | 含义 |
| --- | --- | --- |
| `!` 橙色 | WAIT | 等待回答或授权 |
| `✗` 红色 | ERROR | 执行失败 |
| `⠋` 黄色 | RUN | 正在执行，状态栏、Tab 标题和弹窗中旋转显示 |
| `✓` 绿色 | DONE | 本轮完成，尚未查看 |
| `○` 浅灰 | IDLE | 已查看、空闲或中断 |
| `?` 深灰 | UNKNOWN | 已检测到工具，暂时无法判断状态 |

### 统计范围与配置文件

- tmux 状态栏按当前 session 汇总所有窗口。`❯_ ? 7` 表示检测到 7 个尚未识别状态的 AI 窗格，可用 `~/.local/bin/tmux-ai-notify list` 查看说明。在全局 status-right 前添加摘要，设置全局刷新间隔为两秒、右侧宽度至少 80。已有会话局部覆盖时保留该会话的设置，因此自定义 status-right 的会话可能不会显示摘要。
- 手动运行 `status`、`list` 或 `watch` 显示整个 tmux 服务的状态，在 tmux 外默认读取默认服务。用 `TMUX_NOTIFY_SOCKET=/path/to/socket` 指定其他服务。安装和卸载只刷新当前服务，其他已运行的服务需分别重新加载或下次启动时生效。
- 默认配置入口是 `~/.tmux.conf`。若它不存在且已使用 XDG 的 `tmux/tmux.conf`，安装器沿用该文件。配置内容可见 [tmux.conf](../examples/tmux.conf)。

### 查看列表与操作窗格

设置 `NO_COLOR=1` 可关闭颜色，终端中的状态符号和任务名仍会显示。手动执行 `status` 时保留纯文本。将 `list`、`watch` 输出重定向到文件或管道时，沿用原有纯文本列，不读取任务名索引，也不输出标题和项目目录。

```sh
~/.local/bin/tmux-ai-notify demo
~/.local/bin/tmux-ai-notify list
~/.local/bin/tmux-ai-notify watch
```

- **终端列表** 用 `list` 查看一次，`watch` 持续刷新。只看本机时隐藏 HOST，查询多台机器时显示 HOST。只有本机窗格显示任务名，窄终端会把任务名放在下一行。
- **前缀键 + 大写 N** 打开本机列表，弹窗省略 HOST 列。按 ↑/↓ 选择，Enter 跳转到对应窗格，Esc、q 或 Ctrl+C 关闭。跳转只影响打开弹窗的客户端。升级时，安装器会把旧版创建且未被改动的 `watch` 快捷键更新为交互弹窗，保留用户自定义或加过注释的绑定。
- **查看任务名** 时，终端列表和弹窗显示 tmux 窗口名和窗格标题，例如 `清算算法 · 修复订单状态`。如果 Codex 只显示状态和线程 ID，程序会从本机 `$CODEX_HOME/session_index.jsonl`（默认 `~/.codex/session_index.jsonl`）和已注册的 Codex 目录中查找唯一匹配的最新会话名。跳过不可用或超过 8 MiB 的索引。没有匹配或跨目录匹配有歧义时，用项目目录名补充。若读取安装记录或索引时出错，`watch` 暂时显示项目目录名，下次刷新时重试。不会读取对话正文，也不会把标题或目录加入 SSH 快照。
- **快捷键帮助** 在列表中按 `?` 查看所有快捷键。弹窗较矮时可用 ↑/↓ 滚动。再按 `?` 或 Esc 返回列表，按 q 或 Ctrl+C 关闭弹窗。
- **标记已读** 弹窗顶部会提示 `r 标记已读 (仅 DONE)`。选中 `DONE` 行，按小写 `r` 将本轮结果标为已读。等待交互和失败的提醒会保留。
- **修改窗口名** 时，选中一行按大写 `R`，输入新名称，Backspace 删除末尾字符，Ctrl+U 清空，Enter 保存，Esc 取消。Delete、方向键和功能键不会写入名称。同一窗口的分屏共用窗口名，手动命名会关闭该窗口的自动重命名。要单独修改 Codex 会话名，可在对应的 Codex 中输入 `/rename 新名称`。

### 鼠标操作

面板支持滚轮选择和单击跳转。要点击状态栏打开面板，还需开启 tmux 鼠标并绑定摘要。在安装器中勾选「点击状态栏打开面板」会启用全局鼠标，影响滚轮和文本选择。取消勾选或卸载时，安装器会尝试恢复由它开启的全局开关，保留会话自己的设置。

- **tmux 3.4–3.6** 需要兼容模式。选择开启后仅替换 `MouseDown1Status` 的默认命令，保留点击窗口名切换窗口的功能。旧版无法可靠读取和恢复默认命令上的注释。已有的 `set -g @tmux_notify_legacy_mouse on` 仍然有效。
- **tmux 3.7 及以上** 使用专用的 `MouseDown1Control6`，如果已经启用鼠标且专用键可用，默认就能点击。自定义命令占用所需绑定时，插件保留原命令。可用前缀键 + 大写 N 打开面板。

### 完成提醒与已读

默认情况下，终端获得键盘焦点并连续查看已完成的窗格 **10 秒** 后，`✓ DONE` 在状态栏下次刷新时变为 `○ IDLE`。切换 Tab、会话、窗口或窗格，进入复制模式，或弹窗使窗格失去焦点，都会在恢复查看后重新计时。各客户端独立计时，任一客户端看满时长即可。下次任务完成会重新提醒。手动执行 `list`、`watch` 或 `snapshot` 不会把结果标为已读。

重启系统或重建 tmux 服务后，tmux-ai-notify 会忽略当前服务启动前的 Codex 事件。对于 Claude Code 和 agy，程序会根据时间戳过滤服务启动前的完成记录。即使恢复窗格时丢失了已读标记，这些旧结果也不会再次显示为 `DONE`。此规则也适用于上次未读的结果。新任务完成后照常提醒。

断开并重新连接同一个 tmux 服务会保留原有的已读和未读状态。tmux 的启动时间只精确到秒，因此启动当秒的完成记录也会保留。

程序按当前会话的 `status-interval` 判断刷新是否中断。刷新间隔较长时，确认已读也可能较晚。以下情况需要留意。

- tmux 3.6 以前无法可靠报告弹窗遮挡。使用 `tmux attach -f active-pane` 时，tmux 报告的窗格也可能与客户端实际选中的窗格不同。这两种情况下仅支持在弹窗中按 `r` 手动标记已读。
- 如果会话自己的钩子覆盖了插件的焦点或切换钩子，该会话会暂停自动已读，其他会话不受影响。恢复钩子后，切到其他终端 Tab 再切回来即可重新计时。
- 打开本插件的弹窗会重置当前客户端的计时。多个客户端同时聚焦同一窗格时，如果其中一个打开第三方弹窗，tmux 可能仍报告窗格处于聚焦状态，该客户端的计时可能继续。需要完全避免这种误判时，可关闭自动已读。

要调整时长，可在 tmux 配置的 `# >>> tmux-ai-notify >>>` 之前加入以下设置。单位为秒，设为 `0` 仅保留手动已读。

```tmux
set -g @tmux_notify_done_timeout 10
```

自动已读依赖状态栏和终端焦点报告。启用时插件会打开 tmux 服务的 `focus-events`。将时长设为 `0` 并重新加载配置后，插件会移除仍由它管理的焦点钩子、清空计时记录，并像卸载时一样尝试恢复 `focus-events` 原值。已有的已读标记会保留。

已连接的客户端可能需要先分离再重新连接。第一次连接后可切到别的 Tab 再切回来。未收到终端焦点事件时保留提醒，可按前缀键 + 大写 N，再按 `r`。如果其他客户端已经确认了更新的结果，旧面板中的 `r` 会跳过本次标记。如果 Codex 仅显示完成标题，未匹配到对应的 Stop 事件，程序会保留提醒，请检查 `/hooks`。

## 通知与标签页

### iTerm2 和 Warp 系统通知

在[安装选择页](#修改设置或追加工具)勾选 **系统通知**，按 Enter 保存，并允许终端发送通知。无需编辑配置文件。即使关闭标签页状态，通知仍会随 tmux 状态栏刷新。通过 SSH 使用 tmux 时，请在远端安装，由本地终端显示通知。

通知用 🟠 表示等待确认或输入，🔴 表示执行失败，🟢 表示已完成。默认显示项目目录名和主机名。按 tmux 前缀键再按大写 **N**，可查看窗格位置并跳转。

勾选 **通知中显示任务标题** 后，通知会优先显示任务标题。没有可用标题时，会尝试显示固定的窗口名，跳过纯数字编号和坐标。标题和窗口名可能包含敏感信息并显示在锁屏上。

例如，开启任务标题后，[iTerm2](https://iterm2.com/documentation-escape-codes.html) 可通过 OSC 1337 分别显示标题、副标题和正文。

> 🟠 **Codex · 等待你确认或输入**<br>
> 订单服务 · 校验支付接口<br>
> 🖥 dev-box

[Warp](https://docs.warp.dev/terminal/more-features/notifications/) 使用 OSC 777，把项目信息和主机名放在同一段正文里。具体排版取决于系统。无法识别终端时使用 OSC 9 单行通知。若 SSH 未传递终端类型，可在远端执行 `tmux set -g @tmux_notify_desktop iterm` 或将 `iterm` 换成 `warp`。旧版本终端可选 `osc9`。手动设置优先于安装选择，执行 `tmux set -gu @tmux_notify_desktop` 即可恢复由安装器管理。

项目名取自窗格当前目录的最后一级。Codex 的任务标题取自窗格标题或本机名称索引。若窗格已退出、前台程序与采集时的工具不符，或 tmux 查询超时，通知仅显示工具、状态和主机名。

开启任务标题后，agy 通知会核对前台进程，按钩子提供的会话 ID 查找标题。程序在运行 agy 的机器上使用 `sqlite3` 只读查询 `~/.gemini/antigravity-cli/conversation_summaries.db`。没有 `sqlite3` 或查不到标题时，会尝试同目录下的 `cache/conversation_metadata.json`（最大 8 MiB）。仍无标题时会依次尝试窗格标题和固定的窗口名。不会用对话预览或正文填充通知。

首次刷新不补发已有提醒。之后，每个已连接的普通终端客户端独立监控该 tmux 服务的所有会话。一次刷新有多条新提醒时合并为一条，优先显示等待输入的窗格，并在标题中注明总数。状态在两次刷新之间短暂出现时可能漏报。

如果有多个 Tab 连接同一个服务，想只收到一份通知，可在安装器中关闭系统通知，在 **tmux 外** 的一个终端 Tab 中运行 `~/.local/bin/tmux-ai-notify watch -notify`。也可以[同时监控多台机器](#本机汇总多台机器)。

#### 测试终端权限

在 tmux 外执行以下命令，随后切换到其他应用。

```sh
sleep 3 && printf '\033]9;tmux-ai-notify 测试通知\007'
```

如果没有弹出通知，先在系统设置中允许终端发送通知，再检查终端设置。

- [iTerm2](https://iterm2.com/documentation-preferences-profiles-terminal.html) 在 Profiles → Terminal 打开 Notification Center alerts，并检查 Filter Alerts 是否抑制了当前会话的通知。
- [Warp](https://docs.warp.dev/terminal/more-features/notifications/) 在 Settings → Features → Session 启用 Notifications。请使用支持 OSC 9 的版本。

### 标签页状态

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

#### 看不到标题时

1. 在运行 Agent 的机器上执行 `~/.local/bin/tmux-ai-notify --version`，确认版本不低于 0.2.4。使用 SSH 时，本地升级不会更新远端。可在远端运行 `curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh | sh -s -- --upgrade --tab auto`。
2. 在该机器的 tmux 内执行 `tmux show -gv @tn_tab`，确认模式为 `auto`、`emoji` 或 `title`。检查当前会话状态栏是否启用并包含状态摘要。若 `set-titles`、其他插件或手动标签名覆盖了标题，请先排除这些设置的影响。
3. [iTerm2 的 Profiles → General](https://iterm2.com/documentation-preferences-profiles-general.html) 中允许应用修改标题，并在 Title 中包含 Session Name。[Warp](https://docs.warp.dev/terminal/windows/tabs/) 若覆盖标题，请在本机 Warp 的 shell 中先执行 `export WARP_DISABLE_AUTO_TITLE=true`，再连接 SSH。
4. 同一服务有多个客户端时，程序优先使用各客户端提供的终端类型，缺失时从会话环境推断，圆点可能无法识别。控制模式、嵌套 tmux 和不支持 OSC 0 的终端可能无法显示标题。

[Tab 预览与实验记录](tab-colors.md) 包含独立演示。可在本地 iTerm2 的全新普通标签中执行 `./examples/iterm-tab-preview.sh dot` 或 `./examples/iterm-tab-preview.sh color`。

## 工具接入

### 排查 Codex

在出现问题的机器上运行 `~/.local/bin/tmux-ai-notify doctor`，再到 Codex 的 `/hooks` 中检查授权。

`tmux-ai-notify doctor` 优先列出标题异常的窗格，显示 `会话:窗口.窗格`、窗格编号、运行状态和标题检查结果。根据表格下方的命令可在 tmux 内跳转到首个异常窗格。如果设置了 `TMUX_NOTIFY_SOCKET`，请在连接到该服务的客户端内执行提示中的 `tmux -S …` 命令。交互终端还会显示窗口名和项目目录名，重定向输出时省略这两项。诊断不打印对话标题或线程 ID。

配置检查会列出启动文件和各目录的钩子命令，无法确认当前 shell 是否应用了别名，也无法代替你审核钩子。

#### 启动命令与别名

**在 tmux 内外都可以直接输入 `codex`。** 新安装不会修改 `$CODEX_HOME/config.toml`。安装器按 tmux 的 `default-shell` 选择启动文件，未连接到服务时使用 `$SHELL`。Zsh 使用 `${ZDOTDIR:-$HOME}/.zshrc`，Bash 使用 `~/.bashrc` 和登录时读取的 `~/.bash_profile`、`~/.bash_login`、`~/.profile` 三者中的首个现有文件，均不存在时使用 `~/.profile`。卸载会移除未改动的配置块。安装和卸载后请新开窗格，已有 shell 会保留启动时的别名。

别名只在 tmux 的交互式 shell 中生效，通过 [Codex 单次配置覆盖](https://developers.openai.com/codex/config-advanced/#one-off-overrides-from-the-cli) 传入标题格式。Bash 登录时只在最外层登录配置的末尾设置别名，避免提前加载 `.bashrc` 时干扰后续的函数定义。已有的 `codex` 别名和函数会优先保留。使用自定义启动命令、其他 shell 或非交互脚本时，可在 tmux 中显式运行以下命令。

```sh
command codex -c 'tui.terminal_title=["spinner","status","thread-id"]'
```

#### 注册自定义 Codex 启动器

如果你用 `qwen-codex` 等命令启动 Codex，在已安装 Codex 集成的机器上运行以下命令。请把路径换成启动器实际使用的 `CODEX_HOME`。如果使用默认目录，省略 `--home` 即可。

```sh
~/.local/bin/tmux-ai-notify codex add qwen-codex --home ~/.local/share/codex-qwen --dry-run
~/.local/bin/tmux-ai-notify codex add qwen-codex --home ~/.local/share/codex-qwen
~/.local/bin/tmux-ai-notify codex list
~/.local/bin/tmux-ai-notify doctor
```

**新开 tmux 窗格**，用 `type qwen-codex` 确认别名生效，运行 `qwen-codex`，再在 `/hooks` 中审核并信任 tmux-ai-notify 命令。已运行的会话需要重启才能使用新标题。

- 启动器名称应为单个命令名，不能使用 Bash 或 Zsh 的保留字，例如 `if`、`do`。启动器需要透传 `-c` 参数，前台进程需显示为 `codex`。`--home` 只指定钩子和会话索引所在目录，不会改变启动器的环境或模型。保留已有同名别名和函数，必要时请在自己的启动命令中加入上面的标题参数。
- 两个启动器可分别注册到同一目录，例如 `tmux-ai-notify codex add codex-qwen --home ~/.local/share/codex-qwen`。指向同一实际目录的启动器共用一份钩子和会话索引。若目标文件已由其他工具接入（例如 agy），注册会在写入前停止。安装记录包含原配置备份，请勿分享。
- 用 `tmux-ai-notify codex remove qwen-codex` 移除注册，可加 `--dry-run` 预览。要更换目录，先移除再注册。最后一个引用该额外目录的启动器移除后，工具清理自己添加的钩子。默认 Codex 集成不受影响。`install --upgrade` 和 `uninstall` 也会处理已注册的启动器。

#### Codex 标题和状态判断

Codex 自动审批或[等待后台命令](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/tui/src/chatwidget/statusline_state.rs#L257-L269)时仍显示运行中。标题为 `Working`、`Thinking`、`Waiting` 等运行状态时，单独收到 `PermissionRequest` 不会触发 `!`。需要手动授权时，Codex 的 `Action Required` 标题会触发 `!`。如果标题仍显示运行中，工具也会识别当前可见的 MCP 交互表单，例如 Computer Use 请求访问应用的授权框。表单关闭后恢复按标题和 hook 事件判断。

计划模式下，生成计划时显示运行中，等待你回答问题或选择[是否执行计划](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/tui/src/chatwidget/snapshots/codex_tui__chatwidget__tests__plan_implementation_popup.snap)时显示 `!`。确认框关闭后，继续执行会显示运行中，留在计划模式则恢复本轮完成或空闲状态。

从 v0.3.0 升级时，安装器会为未被改动的别名补上 `spinner`。Codex 通过[标题活动指示](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/tui/src/chatwidget/status_surfaces.rs#L429-L437)显示 `Action Required`，包括 [MCP 交互选择框](https://github.com/openai/codex/blob/rust-v0.179.0/codex-rs/tui/src/bottom_pane/mcp_server_elicitation.rs#L1764-L1772)。若已有自定义别名或函数，请在自己的启动命令中加入上述标题选项。已运行的 Codex 需在新窗格中重新启动才能使用新标题。

[上游问题 #48500](https://github.com/openai/codex/issues/48500) 记录了共享 app-server 沿用第一个客户端 tmux 环境的情况。Codex hook 里的 TMUX_PANE 可能为空或指向其他窗格。本工具对 Codex 忽略该变量。

每个前台 Codex TUI 都独立更新自己的 pane_title，例如 `⠋ Thinking | 11111111-1111-7111-8111-11111...`。工具在本机读取标题，只在 ID 前缀唯一匹配时使用 Codex hook 的补充事件。ID 有歧义时仅使用可识别的标题状态。无法判断时显示 UNKNOWN。没有匹配窗格的桌面、后台和历史线程不会独立计数。

可用 `type codex` 检查当前 shell 的别名，用 `tmux list-panes -a -F '#{pane_id} #{pane_current_command} #{pane_title}'` 在本机排查。当前要求前台命令名为 codex，且 tmux 允许应用更新窗格标题。标题来自 CLI 的界面，版本、语言、其他插件覆盖标题均可能影响识别。

### 检查 hooks

安装器自动合并所选 Agent 的配置。下列命令仅打印配置片段，方便核对，无需再次手动写入。Claude Code 配置路径支持 CLAUDE_CONFIG_DIR。

| 生成命令 | 合并位置 | 用途 |
| --- | --- | --- |
| `~/.local/bin/tmux-ai-notify hooks codex` | `~/.codex/hooks.json` 或 CODEX_HOME 下的 hooks.json | 按 session_id 补充审批、完成等事件 |
| `~/.local/bin/tmux-ai-notify hooks claude` | `~/.claude/settings.json` 的 hooks | 请求、工具调用、审批、完成、失败和退出 |
| `~/.local/bin/tmux-ai-notify hooks agy` | `~/.gemini/config/hooks.json` 的顶层 tmux-ai-notify 键 | SessionStart、PreInvocation、PreToolUse、PostToolUse 和 Stop |

在 CLI 内通过 `/hooks` 检查加载结果。Codex 新增或修改的 hooks 需要手动审核信任。可查阅 [Codex hooks](https://developers.openai.com/codex/hooks/)、[Claude Code hooks](https://code.claude.com/docs/en/hooks) 和 [Antigravity hooks](https://antigravity.google/docs/hooks/?tab=cli)。

### Claude Code 与 Antigravity 的状态识别

Claude 和 agy 的 hooks 会核对 TMUX_PANE 与前台命令，识别原生命令名或 CLI 符号链接所指的版本文件名。仅能看到 node 等通用启动器时，程序不会认领这个窗格。异常退出或漏报可能让相同进程名的下次启动短暂显示旧状态。

**Antigravity CLI（agy）** 在主会话调用 `ask_question` 时，`PreToolUse` 将状态切换为 WAIT，收到同一次提问的 `PostToolUse` 后恢复 RUN。两个工具钩子仅匹配 `ask_question`。等待期间，tmux 窗格只记录 `toolCall.id` 的摘要用于核对，不保存原始 ID、问题或答案。若提问和回答都缺少 ID，仍按窗格匹配，无法区分两次无 ID 的提问。普通命令没有单独的审批事件，无法据此识别等待授权的状态。已有用户运行 `--upgrade` 后需重启 agy，可在 `/hooks` 中核对这两个钩子。

agy 的 `Stop` 事件中，错误和超出调用或 Token 上限映射到 ERROR，`USER_CANCELED` 映射到 IDLE。如果取消时未收到相应事件，状态可能停留在 RUN 或 WAIT。

主会话发出完成事件后，如果输入光标下方仍有带圆点和计时的 `Agent(...)` 任务行，tmux-ai-notify 会继续显示 RUN。任务行消失后，按最新的 hook 事件和已读记录显示状态。若窗格太窄，任务行被截断或换行，可能仍会提前显示 DONE。

## 重启后恢复对话

[tmux-resurrect](https://github.com/tmux-plugins/tmux-resurrect) 保存并重建布局，tmux-ai-notify 在对应窗格中用原 ID 打开对话，等待你继续输入。不会重放提示词、历史命令或中断的任务。默认关闭此集成。

### 启用和验证

**已加载 tmux-resurrect 时**，运行 `~/.local/bin/tmux-ai-notify install`，勾选「会话恢复」并按 Enter 保存即可。也可运行 `~/.local/bin/tmux-ai-notify install --sessions on`。从旧版升级时，在新源码或安装包目录运行 `./install.sh --upgrade --sessions on`，再重启正在使用的 Agent，让标题和钩子生效。

**未检测到 tmux-resurrect 时**，勾选「会话恢复」并保存，或用 `--sessions on --dry-run` 预览安装步骤。安装器不会下载插件。按下列两种方式任选一种，配置文件路径以安装器显示的为准。本文以 `~/.tmux.conf` 和默认前缀键 **Ctrl+b** 为例。

#### 直接安装 tmux-resurrect

只需要恢复会话时，无需安装插件管理器。在终端下载插件。如果提示「tmux-resurrect 未加载」，跳过下载，使用已找到的插件路径。

```sh
git clone https://github.com/tmux-plugins/tmux-resurrect ~/.tmux/plugins/tmux-resurrect
```

在 `~/.tmux.conf` 末尾添加下面这一行，已有则跳过。

```tmux
run-shell '~/.tmux/plugins/tmux-resurrect/resurrect.tmux'
```

在 tmux 窗格中执行 `tmux source-file ~/.tmux.conf`，然后[验证恢复](#验证恢复)。

#### 使用 TPM 安装

**已经在用 [TPM](https://github.com/tmux-plugins/tpm) 时**，只需在启动 TPM 的命令之前加上 `set -g @plugin 'tmux-plugins/tmux-resurrect'`，已有则跳过。

**想开始用 TPM 管理插件时**，先在终端下载 TPM。

```sh
git clone https://github.com/tmux-plugins/tpm ~/.tmux/plugins/tpm
```

在 `~/.tmux.conf` 末尾添加以下配置。每行只保留一份。如果之前直接加载了 `resurrect.tmux`，请移除对应的 `run-shell` 行，避免重复加载。

```tmux
set -g @plugin 'tmux-plugins/tpm'
set -g @plugin 'tmux-plugins/tmux-resurrect'
run '~/.tmux/plugins/tpm/tpm'
```

在 tmux 窗格中执行 `tmux source-file ~/.tmux.conf`。按 **Ctrl+b**，松开后按 **Shift+i**（大写 I），等待 TPM 安装完成。自定义了快捷键时，请使用实际绑定的按键。

### 启动时自动恢复（可选）

如果希望重启 tmux 后自动打开上次保存的对话，可再启用 [tmux-continuum](https://github.com/tmux-plugins/tmux-continuum)。以下示例每 5 分钟保存一次。请对照示例调整已有配置，每段只保留一份。

```tmux
set -g @plugin 'tmux-plugins/tmux-resurrect'
set -g @plugin 'tmux-plugins/tmux-continuum'
set -g @continuum-save-interval '5'
set -g @continuum-restore 'on'

# >>> tmux-ai-notify >>>
source-file -q ~/.local/share/tmux-ai-notify/tmux.conf
# <<< tmux-ai-notify <<<

run '~/.tmux/plugins/tpm/tpm'
```

tmux-ai-notify 需要在恢复窗格前注册对话恢复命令。请把上例中以 `# >>> tmux-ai-notify >>>` 开头的整段配置放在运行 TPM 的命令之前。手动加载插件时，将它放在运行 `continuum.tmux` 的命令之前。如果使用 TPM，请重新加载配置，按前缀键再按 **Shift+i** 安装新增的插件。

安装器只会自动移动紧跟在独立加载命令后的原始配置段。遇到自定义配置或条件加载时，它会保留原顺序。如果已开启自动恢复，但安装器无法确认加载顺序，它会在安装结果中提示检查配置文件。

### 验证恢复

请勿同时启用其他 AI 恢复插件，也不要在 `@resurrect-processes` 中添加这些 Agent 或使用 `:all:`。

1. 运行 `tmux show-options -gqv @tn_sessions`。输出 `1` 表示已注册。若为 `conflict`，请检查 `@resurrect-hook-post-save-all`、`@resurrect-hook-pre-restore-all` 和 `@resurrect-hook-post-restore-all`。工具会保留其他插件的钩子。要禁用，在安装菜单取消勾选或运行 `~/.local/bin/tmux-ai-notify install --sessions off`。尚未通过安装器明确设置开关时，仍沿用已有的 `@tmux_notify_sessions` 设置。
2. 打开对话，按前缀键再按 **Ctrl+s** 保存。若自定义了 tmux-resurrect 的保存或恢复键，请使用安装结果显示的按键。用 `~/.local/bin/tmux-ai-notify sessions list` 核对时间、窗格、启动器和目录。关机前可再保存一次。
3. 重启后，用相同的 tmux 套接字路径启动服务。如未开启自动恢复，按前缀键再按 **Ctrl+r**。定时保存要求开启状态栏并将 `status-interval` 设为正数，存在多个服务时可能跳过自动操作。

### 手动恢复和限制

已有其他布局恢复方式时，也可单独使用以下命令。手动保存只记录对话映射。重建相同布局后，先用 `--dry-run` 预览。手动恢复会在新窗格启动 Agent，并把它换到目标位置。原 Bash 或 Zsh 终端连同未提交的输入保留在同一会话下的独立窗口中，命令会显示窗口编号。

```sh
~/.local/bin/tmux-ai-notify sessions save
~/.local/bin/tmux-ai-notify sessions list
~/.local/bin/tmux-ai-notify sessions restore --dry-run
~/.local/bin/tmux-ai-notify sessions restore
```

- 插件触发的恢复仅在重建布局时新建的普通 Bash 或 Zsh 窗格中启动 Agent，不向现有终端发送按键，且要求保存时的布局文件仍与 tmux-resurrect 的 `last` 一致。手动和自动记录分开保存，列表和手动恢复读取最新一份。没有可识别对话时保留原记录。
- 会话名、窗口和窗格编号、工作目录必须匹配。复制模式、同步输入、已识别为打开的对话会跳过。恢复依赖本机仍有原对话数据、有效登录和可执行的 CLI。
- Codex 用窗格标题中的线程 ID，缩写须在钩子缓存和已配置的索引中唯一。多个对话可共用项目目录。[自定义启动器](#注册自定义-codex-启动器) 需在 PATH 中，且能从会话索引唯一确定启动器及 `CODEX_HOME`。索引损坏或超出 8 MiB 上限时，跳过无法验证的 Codex 会话，其他工具仍可保存。Claude Code 和 agy 需要收到带有效 ID 的前台主会话事件，进程更换后需等待新事件。恢复时使用安装记录中的 Codex 和 Claude 配置目录。
- 本机记录在 `~/.local/share/tmux-ai-notify/sessions/`，权限为 `0600`，含路径、窗格位置、完整 ID 和启动器信息，不含提示词、输出或原始命令行。卸载后仍保留，可按需删除。本机进程参数和 tmux 窗格的启动命令可能包含会话 ID。tmux-resurrect 自己保存的布局可能含命令参数，请妥善保管。

## 本机汇总多台机器

每台远端都要安装与其系统和架构匹配的 tmux-ai-notify，并确保非交互 SSH 能找到 tmux。先按平常方式确认 SSH 主机身份和登录方式。下面用 dev-box、build-box 代表你自己在 SSH 配置中的主机别名。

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

```sh
~/.local/bin/tmux-ai-notify list dev-box build-box
~/.local/bin/tmux-ai-notify watch -interval 5s dev-box build-box
```

本机始终包含在内。每台机器独立刷新，默认间隔 3 秒，单次查询超时 5 秒。通过 SSH 非交互调用远端 `~/.local/bin/tmux-ai-notify snapshot`，也支持远端 PATH 中的同名命令。如果远端快照缺少有效会话名或形如 `2.0` 的窗口与窗格编号，整台主机的结果会被排除。连接失败、程序缺失或返回数据有误时，汇总中显示 OFFLINE，列表单独说明。不会自动接受新主机密钥。频繁重连时可在 SSH 配置里启用连接复用。

在 **tmux 外** 的独立终端 Tab 里加 `-title`，标题会汇总各状态数量，再列出等待或出错的机器，例如 `!2 ⠋3 ✓4 dev-box, build-box`。标题每 500 毫秒更新运行符号，`-interval` 控制列表与 SSH 查询的刷新间隔。交互式 `watch` 不回显按键或粘贴内容，按 Ctrl+C 退出并恢复终端。

```sh
~/.local/bin/tmux-ai-notify watch -title dev-box build-box
~/.local/bin/tmux-ai-notify watch -tab emoji dev-box build-box  # 标题开头加彩色圆点
~/.local/bin/tmux-ai-notify watch -tab dot dev-box build-box   # 也支持 -tab color
```

该选项发送 OSC 0，只更新正在运行 watch 的终端页。退出时发送空标题，实际恢复行为取决于终端设置。即使终端不显示动态标题，列表依然可用。

在 tmux 外加 `-notify` 可通过当前终端发送[系统通知](#iterm2-和-warp-系统通知)，可与 `-title` 或 `-tab` 一起使用。换成 `-notify-title` 可在通知中附带本机任务标题。SSH 快照不含项目目录和任务标题，所以远端通知只显示 Agent、状态和主机名。每台主机首次查询成功时只记录状态。远端快照没有完成事件编号，连续两次查询均为 DONE 时只视为一次完成。

`watch` 检测到 [iTerm2 3.5.0](https://iterm2.com/downloads.html) 或更新版本时使用富通知。若版本更早或无法识别，则自动发送 OSC 9 单行通知。

```sh
~/.local/bin/tmux-ai-notify watch -notify dev-box build-box
```

## 数据与隐私

工具从 hook 输入中读取状态和对话识别所需的字段。Codex 原生 hook 在用户缓存目录的 `tmux-ai-notify/codex/` 中以完整线程 ID 为文件名记录状态，SessionEnd 尝试清除。Claude 和 agy 使用窗格选项 `@tmux_notify` 记录状态，使用 `@tn_session` 暂存对话 ID 和前台进程标识。恢复布局期间，`@tn_before_restore` 暂存原窗格编号和已识别的 Codex 标题及进程标识，恢复后钩子读取并清除这条记录。SSH 快照包含会话名、窗口与窗格编号、Agent 名和状态，不包含标题、线程 ID、提示词、命令参数或输出。会话名本身可能含项目名。

tmux 在本地检查 Codex 的交互表单和 agy 完成事件后的后台任务行。如果首个匹配的 agy 任务行在光标所在行或上方，tmux-ai-notify 会在本机内存中检查光标下方的可见行。它不会读取滚动历史，也不会把屏幕文本写入粘贴缓冲区、日志或 SSH 快照。

- 标题显示运行中时，工具按顺序检查 MCP 表单的字段编号、表单内容和提交提示，并用光标位置排除已滚过的示例。普通表单会检查服务器名称和拒绝提示，支持必填字段、多字段和换行的页脚。工具授权框即使没有 `Server:`，也可以通过允许、取消选项和当前选中标记识别。
- 标题显示空闲或完成时，只检查计划确认框的 `Implement this plan?` 和选中的菜单项。回答中出现的 MCP 表单示例不会覆盖完成状态。

如果窗格太小导致关键提示不可见，或 Codex 更改了英文文案，可能无法识别弹窗。tmux 对每条规则只返回首个匹配行，同屏较早的相似文字可能干扰识别。运行中的输出若完整复现了表单布局和光标位置，也可能被识别为交互请求。

## TPM

在运行 TPM 的命令和 tmux-continuum 插件声明之前添加 `set -g @plugin 'carter-ya/tmux-ai-notify'`，按**前缀键 + 大写 I** 安装。第一次按**前缀键 + 大写 N** 时，插件按仓库的 `VERSION` 下载对应版本，校验 SHA-256 后打开安装菜单，无需 Go。若快捷键被占用，可在 tmux 窗格中执行 `sh "$(tmux show -gqv @tn_tpm_dir)/scripts/tpm.sh" setup`。之后可用 `~/.local/bin/tmux-ai-notify install` 修改设置。

若希望首次加载时自动安装，可在 tmux 配置中明确指定要接入的工具。这会授权安装器写入对应钩子，选择 Codex 时还会配置 shell。请只填写已安装的工具。

```tmux
set -g @tmux_notify_agents 'codex,claude,agy'
set -g @tmux_notify_tab 'emoji'
set -g @tmux_notify_mouse 'keep'
set -g @plugin 'carter-ya/tmux-ai-notify'
```

上述三个选项仅用于首次安装。系统通知和会话恢复可以继续使用 `@tmux_notify_desktop` 和 `@tmux_notify_sessions`。安装后重启工具，并在 Codex 的 `/hooks` 核对新命令。普通重载只读取本地配置。按**前缀键 + 大写 U** 更新插件，若仓库版本更高，会在后台下载对应安装包。下载失败时保留已有安装，重新加载配置即可重试。

从独立安装切换到 TPM 时，先安装插件，再执行 `curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh | sh -s -- --tpm --upgrade`。末尾加 `--dry-run` 可预览。安装器只会移除 tmux.conf 里原先由它管理的加载块。若要切换回独立安装，移除插件声明，运行 `~/.local/bin/tmux-ai-notify install --tpm=false --upgrade`。

卸载时先从配置中移除插件声明和相关选项，运行 `~/.local/bin/tmux-ai-notify uninstall`，再按**前缀键 + Alt + 小写 u**。TPM 只清理插件仓库，卸载命令会根据安装记录清理钩子和程序。卸载后请重启相关工具。
