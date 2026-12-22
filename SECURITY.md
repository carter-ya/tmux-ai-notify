# 安全说明

发现安全问题时，请优先在 GitHub 仓库的 **Security → Report a vulnerability** 私下报告。如果入口未开启，请先开一个只请求私下联系的 Issue，等维护者提供渠道后再发送细节。

请提供版本、操作系统、tmux 版本、影响范围和使用虚构数据的最小复现步骤。请勿上传 `install.json`、Agent 或 SSH 配置、完整的 hook 输入、线程 ID 和未脱敏的终端截图。安装记录包含配置备份，可能含密钥。

## 使用建议

- 从受信任仓库的 Releases 页面下载并核对 SHA256SUMS。校验和可检测下载损坏，无法替代对发布来源的确认。
- 安装前可执行 `./install.sh --agents all --dry-run` 查看改动范围。仅在信任本机 PATH 和配置目录时安装。请勿使用 sudo。
- 仅查询可信的 SSH 主机，先通过独立渠道核对主机指纹。快照含 tmux 会话名，分享输出前请检查项目名称。
- 单次 SSH 快照上限为 1 MiB，单个 hook 事件上限为 8 MiB。超限时对应主机显示 OFFLINE，或本次 hook 更新失败。上次状态可能继续显示。
- 建议使用最新稳定版和已修复安全问题的 Go 工具链。维护者会在当前开发分支处理安全修复。

## Security

Please report vulnerabilities privately through **Security → Report a vulnerability** on GitHub. If private reports are unavailable, open an issue asking for a private contact channel and leave out the details.

Include the affected version, OS, tmux version, impact and a minimal reproduction using fictional data. Keep installation records, agent and SSH configuration, raw hook input, thread IDs and unredacted screenshots private. The installation record contains configuration backups and may include secrets.

- Download releases from a trusted source and verify SHA256SUMS. Checksums detect corruption. Verify the source separately.
- Review changes with `./install.sh --agents all --dry-run`. Use a trusted PATH and configuration directories. Run the installer as your regular user.
- Verify SSH host keys independently. Check session names before sharing snapshots.
- The size limits are 1 MiB per SSH snapshot and 8 MiB per hook event. Oversized snapshots show the host as OFFLINE. A rejected event can leave the previous state visible.
- Use the latest stable release and a patched Go toolchain. Security fixes are developed on the current development branch.
