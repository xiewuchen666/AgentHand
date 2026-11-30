---
name: agenthand-user-guide
description: 当用户询问 AgentHand 是什么、如何使用、配置在哪里、如何在 Windows 或 macOS 上修改配置并生效、如何开启 Cloudflare Tunnel 或自有域名反代直连、以及如何管理本地 Recall 记忆库、浏览器自动化、Skills、Plugins 和动态 MCP 时使用。
---

# AgentHand 使用指南

这是随 AgentHand 内置的核心用户指南 Skill，用于在对话中准确解释与配置当前设备上的 AgentHand 运行时。

## AgentHand 是什么

AgentHand 是运行在个人电脑（Windows / macOS）上的独立 MCP 能力网关与桌面控制台。它为 AI 客户端（网页版 ChatGPT / Claude、Cursor、Claude Desktop 等）提供统一、安全、可控的本地设备操作能力：

- **文件与命令**：读写搜索文件（支持原子 Patch 与 Windows WSL 安全读写）、执行命令与交互式终端。
- **浏览器自动化**：通过 CDP 拉起独立浏览器或附着已有 Chrome/Edge 复用登录态并截图。
- **扩展体系**：管理受管 Skills、Plugins 与动态挂载外部 MCP Server。
- **可恢复任务与本地记忆**：本地持久化多步骤任务（`task_create` / `task_manage`）与纯本地 Markdown/卡片长期记忆库（`recall_*`）。
- **直连与内网穿透**：默认监听本机 `http://127.0.0.1:8765/mcp`，支持 Bearer Token / OAuth 2.0 认证、Cloudflare Quick/Named Tunnel 与自有域名反向代理直连，不依赖任何第三方商业云端服务。

## 目录与配置模型

| 路径 | 用途 |
| :--- | :--- |
| `~/AgentHand` | 相对路径文件操作与命令执行的默认工作目录 |
| `~/.agenthand/config.json` | 持久化运行配置（端口、日志、浏览器开关、Cloudflare Tunnel 等） |
| `~/.agenthand/AGENTS.md` | 全局工作区规则（与项目内 `AGENTS.md` 逐级继承） |
| `~/.agenthand/recall/` | 纯本地 Recall 记忆库（`docs/` 与 `cards/`） |
| `~/.agenthand/skills/` | 受管 Skill 安装目录 |
| `~/.agenthand/plugins/` | 已安装 Plugin 目录 |
| `~/.agenthand/tasks/` | 本地可恢复任务状态目录 |

环境变量 `AGENTHAND_*` 优先级高于 `~/.agenthand/config.json`。在桌面端修改配置并应用后，运行时会自动重启生效。

## 安全提醒

- 公网直连（无论通过 Cloudflare Tunnel 还是自有域名反代）必须开启 Bearer Token 或 OAuth 2.0 认证并使用 HTTPS。
- 切勿在公开聊天、截图或工单中暴露认证 Token、OAuth 密码或 Tunnel Token。
