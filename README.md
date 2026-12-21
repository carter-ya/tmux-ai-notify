# tmux-notify

在每台机器的 tmux 状态栏里查看 Codex CLI、Claude Code 和 Antigravity CLI（agy），在本地终端用 SSH 汇总多台机器。每个前台窗格占一行，需要处理的会话排在前面。

```text
AI WAIT 1  RUN 2  DONE 1

STATE      HOST     AGENT    PANE  SESSION:WIN.PANE  窗口名 · 标题 / 项目
! WAIT     dev-box  claude   %2    infra:2.0
⠼ RUN      macbook  codex    %2    api:1.0           接口 · 校验订单状态
⠼ RUN      dev-box  agy      %7    agent:0.0
✓ DONE     macbook  claude   %5    web:0.1           前端 · 登录页
```

上例中，先到 dev-box 处理 infra 会话。已经在该机器的 tmux 中时，可用 `tmux switch-client -t 'infra:2.0'` 跳转。不同机器的 %2 是两个独立窗格。

## 安装和卸载

每台机器独立安装。需要 tmux 和想监控的 CLI 在 PATH 中可执行。建议使用支持弹窗的 tmux 3.3+，已在 tmux 3.4、3.6、3.7b 和 3.8a 上运行测试。二进制安装包不需要 Go、Python、Node 或 sudo。源码安装建议使用 Go 1.27.5 或更新的安全补丁版本，默认允许 Go 自动选择工具链时会读取 `go.mod` 中的 `toolchain` 设置。

### 从 GitHub Pages 快速安装

在本机或每台要监控的远端机器上运行以下命令。需要 curl、tar 和 sha256sum 或 shasum。

```sh
curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh | sh
```

[安装页面](https://carter-ya.github.io/tmux-notify/) · [下载安装脚本](https://carter-ya.github.io/tmux-notify/install.sh) · [查看脚本源码](pages/install.sh)

脚本会下载并校验最新稳定版。用 ↑/↓ 移动，空格勾选，Enter 确认。首次交互安装会检测 tmux 版本。若提示开启状态栏点击，按 **Y** 启用全局鼠标，按 **Enter** 保留原设置，按 **Esc** 取消整个安装。Agent 全选不影响鼠标选项。安装后在 tmux 中重启选中的工具。使用 Codex 时，输入 `/hooks` 核对并信任 tmux-notify 的命令。

程序装在 `~/.local/bin/tmux-notify`，在任意目录运行 `~/.local/bin/tmux-notify list` 即可查看状态。下载的临时文件会自动清理。**升级和卸载都可以在任意目录运行，无需源码或原安装包。**

**升级到最新稳定版**

```sh
curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh | sh -s -- --upgrade
```

**已安装，想点击状态栏的 AI 摘要打开面板？**

在运行 tmux 的那台机器上执行以下命令。需要 tmux 3.4 及以上。开启全局鼠标会影响滚轮和文本选择。tmux 3.4–3.6 无法恢复默认鼠标绑定的注释，手动添加过注释时请保留原设置。

```sh
curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh | sh -s -- --upgrade --mouse on
```

普通升级保留原选择。将 `--mouse on` 换成 `--mouse keep` 可改回由 tmux 自身配置鼠标。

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

**macOS** 解压后双击 **安装.command**，勾选要接入的 Agent。卸载双击 **卸载.command**。发布包未做 Apple 开发者签名和公证，系统可能会阻止直接打开。

**Linux 或终端用户** 在解压目录或源码根目录执行以下命令。

```sh
./install.sh
```

用 **↑/↓** 移动，**空格** 勾选或取消勾选，**A** 全选或清空，**Enter** 确认。默认不勾选任何项。空选回车、Esc 或 Ctrl+C 均取消安装。只显示 PATH 中可执行的 CLI，检测时不会启动 Agent。

复选框只接受按键操作。要按名称指定 Agent，请在终端运行 `./install.sh --agents codex,claude`。如果选择期间另一个终端更新或删除了安装记录，本次安装会停止。重新运行安装器即可按最新状态选择。

### 以后追加 Agent

装好新的 CLI 后，在同一台机器上运行以下命令。也可以再次双击 **安装.command** 或运行 `./install.sh`。

```sh
~/.local/bin/tmux-notify install
```

例如已经接入 Codex，后来安装了 Claude Code 和 agy，勾选 Claude Code 后会看到以下内容。

```text
已接入并保留  Codex CLI
选择要新增的 Agent
  ↑/↓ 移动   空格勾选   A 全选/清空
  Enter 确认   Esc 取消

> [x] Claude Code
  [ ] Antigravity (agy)
```

确认后会保留 Codex 和原来的 Tab 模式，只新增 Claude Code，agy 的配置保持原样。没有新增 CLI 时，可以勾选已有接入进行更新。要缩小接入范围，先卸载再重新选择。

### 查看版本和手动升级

用 `~/.local/bin/tmux-notify --version` 查看当前版本。[一键安装](#从-github-pages-快速安装)的用户可直接使用上面的在线升级命令。手动升级时，在**新版安装包的解压目录或新版源码目录**中执行以下命令。升级会保留已接入的 Agent 和 Tab 模式。未安装的新 Agent 不会自动接入，找不到 CLI 的已有接入会跳过配置更新。

```sh
./install.sh --upgrade --dry-run
./install.sh --upgrade
~/.local/bin/tmux-notify --version
```

程序版本来自 `VERSION`，安装时写入 `install.json` 的 `AppVersion`。记录中的 `Version` 表示安装记录格式。没有 `AppVersion` 的旧版安装也可以直接升级，无需先卸载。

升级后重启 Codex，打开 `/hooks` 查看并审核变更。新版为每个 Codex 事件设置独立的 `statusMessage`，例如 `tmux-notify · Session Start`。升级只替换与旧版格式一致的受管条目，保留手动设置的名称、超时时间及其他命令。

### 命令行选项

一键安装会尝试从当前终端读取按键。没有交互终端、终端窗口太小或 `TERM=dumb` 时，安装器改用文本提示，可输入 `1,2`、`codex,claude` 或 `all`，直接回车取消。

也可以一次指定接入范围和显示方式。

```sh
./install.sh --agents codex --tab dot
./install.sh --agents codex --mouse on
./install.sh --agents codex,claude --tab color --dry-run
./install.sh --agents all --tab off
```

- 未找到的命令会跳过。没有可接入的 Agent 时不安装、不创建配置。只在显式选择的 Agent 配置中合并 hooks，保留其他处理器。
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

**安装记录异常时**，程序会在写入前停止。请先确认 HOME、CODEX_HOME、CLAUDE_CONFIG_DIR 和 XDG_CONFIG_HOME 与安装时一致。若还存在配置块或 hooks，但安装记录丢失，请从自己的备份恢复匹配的 `install.json`，不要通过反复安装来覆盖现场。新版会校验记录完整性、受管路径和备份，旧版记录需能通过原始配置重建校验。若程序文件被替换，请先将该文件移至其他位置，再从新版包运行卸载脚本。

## 使用

状态栏示例为 `AI ! 1  ⠋ 2  ✓ 1`。弹窗在符号旁保留状态文字，等待处理和出错的窗格排在前面。符号使用 Unicode，无需安装 Nerd Font。

| 符号 | 状态 | 含义 |
| --- | --- | --- |
| `!` 橙色 | WAIT | 等待回答或授权 |
| `✗` 红色 | ERROR | 执行失败 |
| `⠋` 黄色 | RUN | 正在执行，弹窗中旋转显示 |
| `✓` 绿色 | DONE | 本轮完成 |
| `○` 浅灰 | IDLE | 空闲或中断 |
| `?` 深灰 | UNKNOWN | 已检测到工具，暂时无法判断状态 |

设置 `NO_COLOR=1` 可关闭颜色，终端中的状态符号和任务名仍会显示。手动执行 `status` 时保留纯文本。将 `list`、`watch` 输出重定向到文件或管道时，沿用原有纯文本列，不读取任务名索引，也不输出标题和项目目录。

```sh
~/.local/bin/tmux-notify demo
~/.local/bin/tmux-notify list
~/.local/bin/tmux-notify watch
```

- **终端列表** 用 `list` 查看一次，`watch` 持续刷新。只看本机时隐藏 HOST，查询多台机器时显示 HOST。只有本机窗格显示任务名，窄终端会把任务名放在下一行。
- **前缀键 + 大写 N** 打开本机列表，弹窗省略 HOST 列。按 ↑/↓ 选择，Enter 跳转到对应窗格，Esc、q 或 Ctrl+C 关闭。跳转只影响打开弹窗的客户端。升级时，安装器会把旧版创建且未被改动的 `watch` 快捷键更新为交互弹窗，保留用户自定义或加过注释的绑定。
- **查看任务名** 时，终端列表和弹窗显示 tmux 窗口名和窗格标题，例如 `清算算法 · 修复订单状态`。如果 Codex 只显示状态和线程 ID，程序会从本机 `$CODEX_HOME/session_index.jsonl`（默认 `~/.codex/session_index.jsonl`）读取唯一匹配的最新会话名。索引不可用、超过 8 MiB 或 ID 有歧义时，用项目目录名补充。不会读取对话正文，也不会把标题或目录加入 SSH 快照。
- **修改窗口名** 时，选中一行按 `r`，输入新名称，Backspace 删除末尾字符，Ctrl+U 清空，Enter 保存，Esc 取消。Delete、方向键和功能键不会写入名称。同一窗口的分屏共用窗口名，手动命名会关闭该窗口的自动重命名。要单独修改 Codex 会话名，可在对应的 Codex 中输入 `/rename 新名称`。
- **鼠标操作** 弹窗自己接收鼠标事件。要左键点击状态栏的 AI 摘要打开弹窗，还需开启 tmux 鼠标并绑定摘要。v0.2.5 起可运行 `~/.local/bin/tmux-notify install --upgrade --mouse on`，无需手改配置。非交互安装、追加 Agent 和普通升级不会询问鼠标设置。使用 `--mouse keep` 或卸载时，安装器会尝试恢复由它开启的全局开关，保留会话自己的设置。
- **tmux 3.4–3.6** 需要兼容模式。选择开启后仅替换 `MouseDown1Status` 的默认命令，保留点击窗口名切换窗口的功能。旧版无法可靠读取和恢复默认命令上的注释。已有的 `set -g @tmux_notify_legacy_mouse on` 仍然有效。
- **tmux 3.7 及以上** 使用专用的 `MouseDown1Control6`，如果已经启用鼠标且专用键可用，默认就能点击。自定义命令占用所需绑定时，插件保留原命令。可用前缀键 + 大写 N 打开面板。
- tmux 状态栏按当前 session 汇总所有窗口。`AI ? 7` 表示检测到 7 个尚未识别状态的 AI 窗格，可用 `~/.local/bin/tmux-notify list` 查看说明。在全局 status-right 前添加摘要，设置全局刷新间隔为两秒、右侧宽度至少 80。已有会话局部覆盖时保留该会话的设置，因此自定义 status-right 的会话可能不会显示摘要。
- 手动运行 `status`、`list` 或 `watch` 显示整个 tmux 服务的状态，在 tmux 外默认读取默认服务。用 `TMUX_NOTIFY_SOCKET=/path/to/socket` 指定其他服务。安装和卸载只刷新当前服务，其他已运行的服务需分别重新加载或下次启动时生效。
- 默认配置入口是 `~/.tmux.conf`。若它不存在且已使用 XDG 的 `tmux/tmux.conf`，安装器沿用该文件。配置内容可见 [tmux.conf](examples/tmux.conf)。

### Tab 状态

默认标题同时显示所有非零状态的数量和短主机名，例如 `!2 ✗1 ⠋3 ✓4 ○1 ?1 dev01`。从左到右表示 2 个等待交互、1 个失败、3 个运行中、4 个完成、1 个空闲、1 个状态未知。没有 Agent 时只显示主机名。运行符号在标题里保持静止。

标题汇总当前 tmux 服务的**全部会话**，包括没有客户端连接的会话。一个窗格链接到多个会话时只计一次。tmux 底部状态栏仍只统计当前会话。不同用户、不同 tmux socket 和 tmux 外的进程互不汇总。

| 标题示例 | 含义 |
| --- | --- |
| `!2 ⠋3 ✓4 dev01` | 有 2 个等待交互、3 个运行中、4 个完成 |
| `✗1 ⠋2 dev01` | 有 1 个失败、2 个运行中 |
| `✓4 ?1 dev01` | 有 4 个完成、1 个状态未知 |
| `○3 dev01` | 有 3 个空闲 |
| `dev01` | 没有检测到已接入的 Agent |

看到 `!` 或 `✗` 后，切到对应的 Tab，按前缀键 + 大写 N 查看所有会话，等待交互和出错的窗格排在最前面。

| 安装选项 | 效果 |
| --- | --- |
| `--tab auto` | 默认发送简短标题，识别出 iTerm2 时加原生圆点。SSH 不提供终端品牌时也会发送标题 |
| `--tab dot` | iTerm2 原生圆点，保留标题文字 |
| `--tab color` | iTerm2 整张 Tab 着色 |
| `--tab title` | 仅显示带数量的标题，例如 `!2 ⠋3 dev01`，适合 Warp 或支持 OSC 0 的终端 |
| `--tab off` | 不写入外层终端标题或颜色 |

圆点或标签颜色只表示最高优先级。等待或失败显示红色，其次运行中显示黄色，有完成且无未知状态时显示绿色，其余情况清除颜色。标题由状态栏任务更新，即使颜色没变，任一计数变化也会在下次轮询发送，保持不变时约每 15 秒补发一次。通过当前客户端的终端设备写入，无需开启全局透传。断开或卸载时尽力清除提醒，无法还原此前手工设置的颜色或标题。

**看不到标题时**

1. 在运行 Agent 的机器上执行 `~/.local/bin/tmux-notify --version`，确认版本不低于 0.2.4。使用 SSH 时，本地升级不会更新远端。可在远端运行 `curl -fsSL https://carter-ya.github.io/tmux-notify/install.sh | sh -s -- --upgrade --tab auto`。
2. 在该机器的 tmux 内执行 `tmux show -gv @tn_tab`，确认模式为 `auto` 或 `title`。检查当前会话状态栏是否启用并包含 AI 摘要。若 `set-titles`、其他插件或手动标签名覆盖了标题，请先排除这些设置的影响。
3. [iTerm2 的 Profiles → General](https://iterm2.com/documentation-preferences-profiles-general.html) 中允许应用修改标题，并在 Title 中包含 Session Name。[Warp](https://docs.warp.dev/terminal/windows/tabs/) 若覆盖标题，请在本机 Warp 的 shell 中先执行 `export WARP_DISABLE_AUTO_TITLE=true`，再连接 SSH。
4. 同一服务有多个客户端时，程序优先使用各客户端提供的终端类型，缺失时从会话环境推断，圆点可能无法识别。控制模式、嵌套 tmux 和不支持 OSC 0 的终端可能无法显示标题。

[Tab 预览与实验记录](docs/tab-colors.md) 包含独立演示。可在本地 iTerm2 的全新普通标签中执行 `./examples/iterm-tab-preview.sh dot` 或 `./examples/iterm-tab-preview.sh color`。

## Agent 接入

### Codex CLI 的共享进程

[上游问题 #48500](https://github.com/openai/codex/issues/48500) 记录了共享 app-server 沿用第一个客户端 tmux 环境的情况。Codex hook 里的 TMUX_PANE 可能为空或指向其他窗格。本工具对 Codex 忽略该变量。

首次接入 Codex 时，安装器会自动在 `$CODEX_HOME/config.toml`（默认 `~/.codex/config.toml`）中设置以下字段。该设置会替换 Codex 原有的标题格式，重启 TUI 生效。后续重新安装会保留用户对该字段的修改或删除。若标题不再提供状态和线程 ID，识别能力会受到影响。

```toml
[tui]
terminal_title = ["status", "thread-id"]
```

每个前台 Codex TUI 都独立更新自己的 pane_title，例如 `Thinking | 11111111-1111-7111-8111-11111...`。工具在本机读取标题，只在 ID 前缀唯一匹配时使用 Codex hook 的补充事件。ID 有歧义时仅使用可识别的标题状态。无法判断时显示 UNKNOWN。没有匹配窗格的桌面、后台和历史线程不会独立计数。

可用 `tmux list-panes -a -F '#{pane_id} #{pane_current_command} #{pane_title}'` 在本机排查。当前要求前台命令名为 codex，且 tmux 允许应用更新窗格标题。标题来自 CLI 的界面，版本、语言、其他插件覆盖标题均可能影响识别。默认保留共享 daemon，无需更改它的启动配置。

### 手动检查 hooks（可选）

安装器自动合并所选 Agent 的配置。下列命令仅打印配置片段，方便核对，无需再次手动写入。Claude Code 配置路径支持 CLAUDE_CONFIG_DIR。

| 生成命令 | 合并位置 | 用途 |
| --- | --- | --- |
| `~/.local/bin/tmux-notify hooks codex` | `~/.codex/hooks.json` 或 CODEX_HOME 下的 hooks.json | 按 session_id 补充审批、完成等事件 |
| `~/.local/bin/tmux-notify hooks claude` | `~/.claude/settings.json` 的 hooks | 请求、工具调用、审批、完成、失败和退出 |
| `~/.local/bin/tmux-notify hooks agy` | `~/.gemini/config/hooks.json` 的顶层 tmux-notify 键 | SessionStart、PreInvocation 和 Stop |

在 CLI 内通过 `/hooks` 检查加载结果。Codex 新增或修改的 hooks 需要手动审核信任。可查阅 [Codex hooks](https://developers.openai.com/codex/hooks/)、[Claude Code hooks](https://code.claude.com/docs/en/hooks) 和 [Antigravity hooks](https://antigravity.google/docs/hooks/?tab=cli)。

WAIT 表示可能需要审批或回答问题，RUN 表示执行中，DONE 表示一轮结束，IDLE 表示空闲或中断，ERROR 表示收到失败事件。每种 CLI 提供的事件不同。agy 的 Stop 事件中，ERROR 和超出调用或 Token 上限映射到 ERROR，USER_CANCELED 映射到 IDLE。agy 没有单独的审批事件，取消时若未收到 Stop，状态可能停留在 RUN。Claude 和 agy 的 hooks 会核对 TMUX_PANE 与前台命令，识别原生命令名或 CLI 符号链接所指的版本文件名。仅能看到 node 等通用启动器时，程序不会认领这个窗格。异常退出或漏报可能让相同进程名的下次启动短暂显示旧状态。

## 本机汇总多台机器

每台远端都要安装与其系统和架构匹配的 tmux-notify，并确保非交互 SSH 能找到 tmux。先按平常方式确认 SSH 主机身份和登录方式。下面用 dev-box、build-box 代表你自己在 SSH 配置中的主机别名。

```sh
~/.local/bin/tmux-notify list dev-box build-box
~/.local/bin/tmux-notify watch -interval 5s dev-box build-box
```

本机始终包含在内。每台机器独立刷新，默认间隔 3 秒，单次查询超时 5 秒。通过 SSH 非交互调用远端 `~/.local/bin/tmux-notify snapshot`，也支持远端 PATH 中的同名命令。如果远端快照缺少有效会话名或形如 `2.0` 的窗口与窗格编号，整台主机的结果会被排除。连接失败、程序缺失或返回数据有误时，汇总中显示 OFFLINE，列表单独说明。不会自动接受新主机密钥。频繁重连时可在 SSH 配置里启用连接复用。

在 **tmux 外** 的独立终端 Tab 里加 `-title`，标题会汇总各状态数量，再列出等待或出错的机器，例如 `!2 ⠋3 ✓4 dev-box, build-box`。交互式 `watch` 不回显按键或粘贴内容，按 Ctrl+C 退出并恢复终端。

```sh
~/.local/bin/tmux-notify watch -title dev-box build-box
~/.local/bin/tmux-notify watch -tab dot dev-box build-box   # 也支持 -tab color
```

该选项发送 OSC 0，只更新正在运行 watch 的终端页。退出时发送空标题，实际恢复行为取决于终端设置。即使终端不显示动态标题，列表依然可用。

## 数据和测试

不抓取终端正文。工具只从 hook 输入中解析状态匹配需要的字段。Codex 原生 hook 在用户缓存目录的 `tmux-notify/codex/` 中以完整线程 ID 为文件名记录状态，SessionEnd 尝试清除。Claude 和 agy 使用窗格选项 `@tmux_notify`。SSH 快照包含会话名、窗口与窗格编号、Agent 名和状态，不包含标题、线程 ID、提示词、命令参数或输出。会话名本身可能含项目名。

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

参见[安全说明](SECURITY.md)和 [MIT 许可证](LICENSE)。安装包附带 Go 和第三方依赖的许可证。
