# 维修组 QQ 机器人

维修组维修服务群使用的 QQ 机器人. 程序名是 qqbot, 用 Go 编写, 仓库名是 MClubQQBot.

不在本机编译. 推送到 GitHub 后, Actions 检查格式和语法, 跑测试, 并编译 linux-x64 和 windows-x64.

访客命令, 数据库和运行方式见 `Docs/访客机器人.md`. 本机测试把 Windows 版放到 `Bin/qqbot.exe`, 不部署到服务器.

## 目录

| 路径 | 内容 |
| --- | --- |
| `Src` | Go 源码, 入口是 `Src/cmd/qqbot` |
| `Docs` | 开发笔记, 入口是 `Docs/README.md` |
| `Res` | 资源文件, 配置样例是 `Res/qqbot.env.example` |
| `Bin` | 本机运行的 Windows 程序, 不提交二进制 |
| `Publish/linux-x64` | Linux x64 二进制 |
| `Publish/windows-x64` | Windows x64 二进制 |

二进制在 Actions 的 artifact `Publish` 里, 不提交进 git. 增加依赖后, 若流水线因 `go.sum` 失败, 下载 artifact `go-mod` 再提交.

只改 `Docs` 的提交不会触发编译. 编译固定 `GOAMD64=v1`, `CGO_ENABLED=0`. 构建使用 `-trimpath` 和 `-s -w`. SQLite 使用纯 Go 驱动, 这样不开 CGO 也能编译.

## 命令

```text
qqbot serve
qqbot selftest
qqbot version
```
