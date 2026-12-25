# 开发与发布

## 从源码构建

在仓库根目录运行以下命令。测试需要 tmux。源码安装建议使用 Go 1.27.5 或更新的安全补丁版本，允许 Go 自动选择工具链时会读取 `go.mod` 中的 `toolchain` 设置。

```sh
make build
make test
make dist   # 生成四个安装包和 dist/SHA256SUMS
./verify-dist.sh   # 核对安装包并在临时 HOME 中验证本机安装、升级和卸载
go test -race ./...
go vet ./...
GOOS=linux GOARCH=amd64 go build -trimpath -o bin/tmux-ai-notify-linux-amd64 .
```

测试使用隔离 tmux 服务、模拟 hook 数据与模拟 SSH 返回值，不使用个人 Agent 配置或连接真实远端。

要从源码安装，运行 `./install.sh`。可先用 `./install.sh --agents all --dry-run` 预览改动。发现安全问题时，请按[安全说明](SECURITY.md)私下报告。

## 发布版本

[GitHub Actions](.github/workflows/ci.yml) 会在分支推送、拉取请求和手动运行时检查 macOS 与 Linux 上的测试及已知漏洞。Linux 任务交叉编译四个平台，校验通过后上传 `tmux-ai-notify-packages` 构建产物。手动运行只构建，不发布。

正式发布时，先将 `VERSION` 更新为三段数字（例如 `0.1.0`），提交并推送到主分支。确认当前提交和版本无误后执行以下命令。

```sh
tag="v$(cat VERSION)"
git tag -a "$tag" -m "tmux-ai-notify $tag"
git push origin "refs/tags/$tag"
```

只有推送匹配 `VERSION` 的 `vX.Y.Z` 标签才会触发发布。两套系统的检查都成功后，独立发布任务使用 GitHub 内置令牌创建 Release，附上四个安装包和 `SHA256SUMS`。仓库需允许 Actions 运行和发布任务写入仓库内容。已发布的版本请使用新版本号更新。

## 发布安装页面

[Pages 工作流](.github/workflows/pages.yml) 在 `main` 分支的 `pages/` 或工作流本身变化时，使用最新稳定版试运行安装脚本，通过后部署网站。也可以从 Actions 手动运行 Publish installer。站点只发布 `pages/` 目录，后续发布新版无需手动更新下载地址。

网站抓取规则见 [robots.txt](https://github.com/carter-ya/tmux-ai-notify/blob/main/pages/robots.txt)。使用 GitHub Pages 项目子路径时，需将[本项目的规则](https://github.com/carter-ya/tmux-ai-notify/blob/main/docs/robots.github-pages.txt)合并到域名根目录的 `/robots.txt`，只限制 `/tmux-ai-notify/`。[抓取协议](https://www.rfc-editor.org/rfc/rfc9309.html#section-2.3)按域名生效，网站规则无法控制 GitHub 上的 README。
