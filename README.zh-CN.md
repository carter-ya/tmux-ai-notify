# tmux-ai-notify

**[GitHub Pages 文档站与交互演示](https://carter-ya.github.io/tmux-ai-notify/?lang=zh-CN)** · [English](README.md) · [下载稳定版](https://github.com/carter-ya/tmux-ai-notify/releases/latest)

不用逐个切换 tmux 窗格，就能知道哪些任务在等你确认。tmux-ai-notify 在状态栏显示 **Codex CLI**、**Claude Code** 和 **Antigravity CLI**（`agy`）的状态。打开面板，等待输入和执行失败的任务会排在最前面。

```text
  STATE     AGENT    SESSION:WIN.PANE  窗口名 · 标题 / 项目
> ! WAIT    codex    work:1.0          订单 · 测试支付接口
  ⠋ RUN     claude   web:0.1           前端 · 修复登录页
  ✓ DONE    agy      work:2.0          文档 · 更新安装说明
```

这里 Codex 正等你确认。按 **Enter** 就能跳到 `work:1.0`，Claude 会继续运行。

## 快速开始

支持 macOS 和 Linux（arm64、amd64）。先装好 tmux（建议 3.3 及以上版本）和至少一个要用的命令行工具。在运行这些工具的机器上执行以下命令。

```sh
curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh | sh
```

1. **选择工具**。用 ↑/↓ 移动，空格勾选，按 **L** 可切换中英文，按 Enter 安装并保存选择。默认开启标签页状态。想收到桌面提醒，请同时勾选「系统通知」。
2. **在 tmux 里启动选中的工具**。已经在运行的工具需要重启。使用 Codex 时，**新开一个 tmux 窗格**，输入 `codex`，再用 `/hooks` 核对并信任 tmux-ai-notify 的命令。
3. **打开快捷面板**。按 tmux 前缀键（默认 **Ctrl+b**），松开后按大写 **N**。用 ↑/↓ 选中窗格，按 Enter 跳转。

脚本会下载并校验最新稳定版。需要 `curl`、`tar` 和 `sha256sum` 或 `shasum`，无需 Go 或 sudo。也可以先[预览安装改动](docs/reference.zh-CN.md#预览安装改动)，或[下载安装包手动安装](docs/reference.zh-CN.md#手动安装)。

## 通过 TPM 安装

已使用 [TPM](https://github.com/tmux-plugins/tpm) 时，在 tmux 配置中运行 TPM 的命令之前加入这一行。使用自动会话恢复时，请放在 tmux-continuum 前面。

```tmux
set -g @plugin 'carter-ya/tmux-ai-notify'
```

按 **前缀键 + 大写 I** 安装插件，再按 **前缀键 + 大写 N** 下载并校验对应版本，打开安装菜单。勾选工具，按 **Enter** 保存，再按一次关闭提示。重启已接入的工具，并在 Codex 的 `/hooks` 中核对并信任新命令。之后按 **前缀键 + 大写 N** 即可打开面板。若该键已有绑定，插件会保留它。可在 tmux 窗格中运行 `sh "$(tmux show -gqv @tn_tpm_dir)/scripts/tpm.sh" setup` 手动打开安装菜单。

已经通过脚本安装过？按 **前缀键 + 大写 I** 后，再执行一次 `curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh | sh -s -- --tpm --upgrade` 即可移除原安装器管理的加载配置并保留设置。之后按 **前缀键 + 大写 U** 更新。[自动安装与卸载](docs/reference.zh-CN.md#tpm)

## 看懂状态栏

`❯_ ! 1  ⠋ 2  ✓ 1` 表示 1 个任务在等你回答，2 个正在运行，1 个有新结果。状态栏只统计**当前会话**，快捷面板和终端标签页汇总**同一 tmux 服务下的所有会话**。

| 状态 | 含义 |
| --- | --- |
| `! WAIT` | 等你回答问题或授权 |
| `✗ ERROR` | 执行失败 |
| `⠋ RUN` | 正在运行 |
| `✓ DONE` | 本轮已完成，结果未读 |
| `○ IDLE` | 空闲、已中断或结果已读 |
| `? UNKNOWN` | 检测到了工具，暂时无法判断状态 |

在面板中按小写 **r** 将 DONE 标为已读，按大写 **R** 修改 tmux 窗口名，按 **?** 查看帮助，按 **Esc** 关闭。使用 tmux 3.6 及以上版本时，连续聚焦已完成的窗格 10 秒后，通常会[自动标为已读](docs/reference.zh-CN.md#完成提醒与已读)。

在命令行运行 `~/.local/bin/tmux-ai-notify list` 可查看一次状态。如果 Codex 一直显示 UNKNOWN，运行 `~/.local/bin/tmux-ai-notify doctor`，再到 `/hooks` 检查授权。[排查 Codex](docs/reference.zh-CN.md#排查-codex) · [自定义启动器](docs/reference.zh-CN.md#注册自定义-codex-启动器)

## 修改提醒方式或添加工具

随时可以重新打开菜单，已接入的工具和原有设置会保留。

```sh
~/.local/bin/tmux-ai-notify install
```

- **系统通知**会在任务等待输入、失败或完成时提醒你。请允许 iTerm2 或 Warp 发送通知。任务标题可能出现在锁屏上，默认隐藏。
- **标签页状态**会显示 `🔴 !1 ⠋2 ✓1 dev01` 这样的计数。按 ←/→ 切换样式，按空格可关闭。
- **点击状态栏打开面板**会启用 tmux 全局鼠标模式，影响滚动和文本选择。

[预览标签页样式](https://carter-ya.github.io/tmux-ai-notify/?lang=zh-CN#alerts) · [排查系统通知](docs/reference.zh-CN.md#iterm2-和-warp-系统通知) · [切换界面语言](docs/reference.zh-CN.md#语言设置)

## 重启后恢复对话

在安装菜单勾选 **会话恢复** 并保存。如果缺少 tmux-resurrect，按安装器提示直接安装或通过 TPM 安装。插件加载后，按前缀键再按 **Ctrl+s** 保存布局和对话。重启后打开 tmux，按前缀键再按 **Ctrl+r**，把 Codex、Claude Code 和 agy 接回原窗格。也可以让 tmux-continuum 定时保存并在 tmux 启动时恢复。[插件配置与验证](docs/reference.zh-CN.md#重启后恢复对话)

## 通过 SSH 查看多台机器

在每台机器上安装 tmux-ai-notify，确认 SSH 可以免交互登录。把下面的主机别名换成自己的，在本机打开一个**没有运行 tmux 的终端**，执行以下命令即可持续查看状态并接收系统通知。

```sh
~/.local/bin/tmux-ai-notify watch -notify dev-box build-box
```

列表始终包含本机，按 **Ctrl+C** 退出。SSH 会传回会话名和窗格位置，任务标题和项目目录留在各自的机器上。[更多 SSH 示例](docs/reference.zh-CN.md#本机汇总多台机器)

## 升级与卸载

**从 tmux-notify（v0.8.3 或更早版本）升级**时，直接运行下方命令即可迁移设置和钩子，无需提前卸载。请重启已接入的工具，在 Codex 的 `/hooks` 中重新核对并信任新命令。自写脚本里的命令名需改为 `tmux-ai-notify`，原有 `TMUX_NOTIFY_*` 环境变量和 `@tmux_notify_*` 选项继续有效。

**升级**到最新稳定版会保留现有设置。

```sh
curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh | sh -s -- --upgrade
```

**卸载**时会按本机安装记录清理配置。完成后请重启受影响的工具。

```sh
curl -fsSL https://carter-ya.github.io/tmux-ai-notify/install.sh | sh -s -- --uninstall
```

两条命令都可以在末尾加 `--dry-run` 预览改动。卸载完成前请保留 `~/.local/share/tmux-ai-notify/install.json`。其中的配置备份可能含有密钥，请勿分享。

## 安全与许可

[安全说明](SECURITY.md) · [MIT + NO CLAUDE 许可证（MITNC-1.0）](LICENSE)

tmux-ai-notify 支持独立用户使用 Claude Code。许可证第 2 条禁止 Anthropic 及所列相关方抓取、索引本项目的代码与文档，或将其用于训练、评测等用途。安装包附带 Go 和第三方依赖各自的许可证。
