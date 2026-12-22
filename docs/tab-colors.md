# 用 Tab 颜色显示 Agent 状态

研究日期为 2026-12-20。验证环境为 macOS、tmux 3.7b、iTerm2 3.7.10 和 Warp Stable 0.2026.12.16.08.18.00。现已接入状态栏和 watch，安装时可指定 --tab dot、--tab color、--tab title 或 --tab emoji。

## iTerm2 预览

打开两个普通本地 iTerm2 Tab，在一个没有自定义颜色或状态的**新 Tab** 里执行以下任一命令。保持另一个 Tab 打开，以便在标签栏观察效果。当前应用若隐藏了标签栏，需要先让标签栏可见。

```sh
./examples/iterm-tab-preview.sh color
./examples/iterm-tab-preview.sh dot
./examples/iterm-tab-preview.sh emoji
```

`emoji` 依次演示运行中、等待与运行并存、运行结束。运行符号每 500 毫秒转动一帧，最后六秒保持完成状态。切换到其他标签页后，可同时观察标题开头的彩色圆点和 iTerm2 的活动指示器。标题通过 OSC 0 发送，不依赖终端品牌识别。颜色和字形取决于终端字体。演示结束会清空临时标题。

`color` 和 `dot` 分别演示整张标签着色和原生指示点。每两秒切换一次，按运行、待处理、完成的顺序显示黄、红、绿，最后清除。正常结束或 Ctrl+C 时，整张标签模式发送系统默认色，指示点模式清空指示点。脚本无法恢复手工设定的值。强制终止、断线等情况下可能无法清理。

[iTerm2 官方控制序列文档](https://iterm2.com/documentation-escape-codes.html)定义了 OSC 1337 的 SetColors=tab 和 OSC 21337 的 indicator。本机自带的 it2setcolor 工具也使用前者。整张标签着色保留全部标题文字，具体外观由主题和标签栏样式决定。指示点能与原有标签颜色共存，但可能与其他写入指示点的工具互相覆盖。

## Warp 的自动化边界

[Warp 官方文档](https://docs.warp.dev/terminal/windows/tabs/)提供菜单、目录规则和输入栏命令 `/set-tab-color red`。分组中的标签共享颜色。输入栏命令由 Warp 解析，远端 shell 输出该文本不会执行本地命令。

[Warp 终端解析器](https://github.com/warpdotdev/warp/blob/ba9667492417de0636f11299876a61b4303bc3f3/crates/warp_terminal/src/model/ansi/mod.rs#L1063-L1102)对 OSC 1337 的处理限于图像协议。未发现与 iTerm2 标签着色或指示点兼容的实现。

[Warp Control 的动作目录](https://github.com/warpdotdev/warp/blob/ba9667492417de0636f11299876a61b4303bc3f3/crates/local_control/src/catalog.rs#L202-L203)已有按标签设置和清除颜色的操作。[macOS 打包脚本](https://github.com/warpdotdev/warp/blob/ba9667492417de0636f11299876a61b4303bc3f3/script/macos/bundle#L397-L432)按构建渠道选择功能。本机 PATH 和应用内 Resources/bin 均没有 warpctrl，不能据此假设任何稳定版都已开放。今后可在支持的构建中核验 [Scripting 和控制接口](https://github.com/warpdotdev/warp/blob/ba9667492417de0636f11299876a61b4303bc3f3/specs/warp-control-cli/README.md)，还需可靠地将本地标签 ID 与 SSH 会话对应。建议现阶段保留标题首字符提醒或仅在 tmux 内显示。

## tmux 实验

创建临时 tmux 服务和两个伪终端客户端，分别捕获输出字节，测试标签着色、指示点和清除指令。结果与 [tmux 手册](https://man.openbsd.org/tmux.1) 的 allow-passthrough 设置一致。

| 输出路径 | 实测结果 |
| --- | --- |
| 默认 off，当前窗格发送封装序列 | 两端均未收到 |
| on，当前可见窗格发送 | 同一会话两个客户端均收到 |
| on，隐藏窗口发送 | 两端均未收到 |
| all，隐藏窗口发送 | 同一会话两个客户端均收到 |
| 保持 off，按客户端 TTY 定向发送 | 仅目标客户端收到 |

另用临时 status-right 任务为两个客户端分别发送绿、红两种颜色，单独清除红色后绿色保持。切换到同一会话后两个客户端均收到清除序列。该实验验证到外层伪终端字节流为止，未确认 GUI 渲染、真实远端 SSH、嵌套 tmux 或 iTerm2 的 tmux -CC 模式。

## 当前接入方式

1. 每个外围 Tab 对应一个普通 tmux 客户端。自 v0.2.3 起，Tab 汇总同一 tmux 服务的所有会话和窗口，包括隐藏窗口。状态栏按 session 过滤，独立的 status 命令汇总整个服务。
2. 由状态栏任务按客户端统一计算一个结果。WAIT 或 ERROR 优先显示红色，其次 RUN 为黄，再次 DONE 为绿。UNKNOWN 不影响已知状态的优先级。新安装默认使用 emoji，只有空闲或未知窗格时显示白色圆点，没有 Agent 时只显示主机名。标题列出所有非零状态数量和主机名，例如 `🔴 !2 ✗1 ⠋3 ✓4 ○1 ?1 dev01`。需要保留原有标题时用 dot、color 或 off。
3. 对明确启用的 iTerm2 客户端，借助 tmux 的 client_tty 发送固定格式的颜色指令。仅面向当前仍连接的终端设备，检查归属与类型，避免记录和复用已断开的 TTY 路径。状态栏任务约每 2 秒采集一次状态。存在运行任务时，标题每 500 毫秒转动一帧，帧间复用本次快照和已校验的终端设备，不增加 tmux 查询。颜色不变时仅更新标题。首次连接时发送标题，之后标题内容和显示模式不变时不再重发。不要让不同窗格争用同一个标签，也不必全局打开透传。
4. 原则上远端只需经普通 SSH PTY 回传控制序列。需要实测断连、重新连接、同一标签的多个外层分屏，以及主题对前后台色差的影响。退出时尽力恢复默认，无法确保断线时发出清除信号。需要保留手工颜色时，优先使用指示点。

## v0.2.3 验证

在 macOS 的 iTerm2 3.7.10 新窗口里，使用独立 tmux 服务，把模拟 Agent 放在另一会话。实际 Tab 标题随等待和完成从 `! 主机名` 变为 `✓ 主机名`。在本机伪终端上还验证了 WarpTerminal 和缺少终端标识两种情况下的 OSC 0 输出。未连接真实远端，未验证 Warp 图形界面的标题渲染。

## v0.2.4 验证

在本机独立的 tmux 服务中创建两个会话、12 个模拟 Agent 窗格，其中一个窗口链接到两个会话。实际 iTerm2 标签同时显示六种状态，每个窗格只计一次。等待数不变时，将一个运行中的任务标为完成，标题从 `!2 ✗1 ⠋3 ✓4 ○1 ?1` 更新为 `!2 ✗1 ⠋2 ✓5 ○1 ?1`，主机名保持不变。模拟 WarpTerminal 和没有终端品牌标识的伪终端收到了相同的标题。
