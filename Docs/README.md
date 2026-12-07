# API v2 开发笔记

维修服务群机器人按 QQ 机器人 API v2 实现. 原文在 [QQ 机器人官方文档](https://bot.q.qq.com/wiki/develop/api-v2/), 站点资源版本 v1.52.0. 这里只保留写代码要用的流程, 接口, 参数和限制, 整理日期 2026-12-07.

统一主机是 `https://api.bot.qq.com`. 除换票接口外, 请求头带 `Authorization: QQBot {access_token}`.

| 文档 | 内容 |
| --- | --- |
| [访客机器人](访客机器人.md) | 命令, 三份 SQLite, 本机怎么跑 |
| [接入](接入.md) | 票据, 换票, 调用约定, 身份, 错误码 |
| [事件](事件.md) | WebSocket, Webhook, Intents, 事件字段 |
| [消息](消息.md) | 单聊和群聊的收发, 富媒体, 按钮, Markdown |
| [群与账号](群与账号.md) | 群管理, 用户, 菜单, 指令面板 |
| [频道](频道.md) | 频道侧接口目录 |

维修服务群优先看群聊: 订阅 `GROUP_AND_C2C_EVENT`, 处理 `GROUP_AT_MESSAGE_CREATE`, 用 `POST /v2/groups/{group_openid}/messages` 回复. 频道接口保留作对照, 当前服务群不依赖它们.
