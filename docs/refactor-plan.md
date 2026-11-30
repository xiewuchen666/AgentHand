# AgentHand 重构方案与目录规划

> 参考基线：`AgentDock-v1.2.0`  
> 目标产品：**AgentHand**（独立、无商业云端依赖、跨 Windows & macOS 的本地/直连 MCP 桌面与核心服务）

---

## 1. 产品定位与核心目标

**AgentHand** 是连接 AI 客户端（网页版 ChatGPT / Claude、Cursor、Claude Desktop、Codex 等）与个人电脑的本地能力网关与桌面控制台。

核心设计原则：
1. **100% 独立自主**：彻底移除 `NexusDock` 商业云端桥接与 `github.com/uvwt/agentdock-protocol` 外部私有协议依赖。
2. **双模式直连**：原生支持 **本地 MCP（Streamable HTTP + stdio）** 与 **公网直连（Cloudflare Quick/Named Tunnel 或自有域名反向代理 + Bearer Token / OAuth 2.0 鉴权）**。
3. **一套 UI 覆盖 Win & Mac**：使用 **Wails v2 + React + TypeScript** 将 Go 核心服务直接内嵌为单一桌面应用，支持系统托盘常驻、单实例唤起、开机自启与双平台统一现代界面。
4. **轻量可控**：去掉企业级双端原生 UI（WinUI 3 + SwiftUI）、重型事务回滚自更新器（`arbiter/shim`）、ACP 编程助手和云端 Workflow；将 Recall 记忆库改造为纯本地 Markdown 存储。

---

## 2. 技术栈与本机环境现状

| 层级 | 选型 | 本机环境检查结果 |
| :--- | :--- | :--- |
| **核心引擎 & 桌面宿主** | Go 1.26+ + **Wails v2** | Go `1.27.4` ✅ / Wails CLI 需安装（`go install github.com/wailsapp/wails/v2/cmd/wails@latest`） |
| **桌面端 UI** | **React 19 + TypeScript + Vite + Tailwind CSS** | Node `v24.19.0` ✅ / pnpm `11.25.0` ✅ |
| **MCP 协议** | `github.com/modelcontextprotocol/go-sdk` (Streamable HTTP + stdio) | Go 模块自动拉取 |
| **浏览器自动化** | `chromedp`（直连或拉起本机 Chrome/Edge/Chromium） | 纯 Go 依赖 |
| **内网穿透** | `cloudflared`（Quick Tunnel / Named Tunnel） | 本机已存在 `cloudflared 2026.9.1` ✅ |
| **跨系统文件支持** | `agenthand-wsl-helper`（Windows 侧调用的 Linux 交叉编译小工具） | Go 原生交叉编译支持 ✅ |

---

## 3. 能力取舍总表（26 个保留 MCP 工具）

### 3.1 保留并去品牌化的能力域（共 26 个工具）

| 能力域 | MCP 工具列表 | 数量 | 改造说明 |
| :--- | :--- | :---: | :--- |
| **上下文与规则** | `agenthand_context`, `workspace_context` | 2 | 重命名 `agentdock_context` → `agenthand_context`；规则目录改为 `~/.agenthand/AGENTS.md` |
| **文件系统（含 WSL）** | `read_file`, `list_dir`, `search_text`, `file_edit` | 4 | 保留完整原子事务 patch 引擎与 `wsl-helper` 跨系统读写支持 |
| **命令与交互终端** | `exec_command`, `session_observe`, `session_act` | 3 | 保留 Windows ConPTY / Unix PTY 交互式会话与进程树清理 |
| **浏览器自动化** | `browser_session`, `browser_act`, `browser_snapshot` | 3 | 保留 CDP 自动发现/附着已有浏览器复用登录态 + 截图 Artifact |
| **动态 MCP 网关** | `mcp_manage`, `mcp_tool_search`, `mcp_tool_inspect`, `mcp_tool_call` | 4 | 保留外部 MCP Server 动态挂载、环境变量隔离与 OAuth 回调 |
| **Skills & Plugins** | `skill_manage`, `plugin_manage` | 2 | 保留独立 Skill、便携插件包校验/启停，重写 4 个内置 `core-skills` 为 AgentHand 版本 |
| **可恢复本地任务** | `task_create`, `task_manage` | 2 | 纯本地持久化到 `~/.agenthand/tasks`，剥离 Nexus 同步逻辑 |
| **本地 Recall 记忆库** | `recall_search`, `recall_read`, `recall_write`, `recall_maintain` | 4 | **重点改造**：移除 NexusDock HTTP 依赖，改为直接读写 `~/.agenthand/recall` 下的 Markdown 文档与卡片，内置本地词法/标签/正则检索与 lint |
| **媒体与文件发布** | `view_image`, `file_publish` | 2 | 保留本地图片返回与 `~/.agenthand/public-artifacts` 临时签名下载 |

### 3.2 明确移除的模块

- **NexusDock 云端体系**：`internal/nexusbridge`、`internal/nexusclient`、`internal/resourcelibrary`、`cmd/agentdock/command_nexus.go`、`workflow_template_manage`
- **ACP 编程助手**：`internal/acp`、`internal/tool/acp`、`internal/app/specs_acp.go`
- **MCP Apps 聊天卡片（首版移除）**：移除 `github.com/uvwt/agentdock-protocol` 依赖及 `internal/mcp/apps.go`（预留扩展接口）
- **重型事务自更新与发布流水线**：`internal/selfupdate`、`internal/updateengine`、`internal/updateplatform`、`internal/authenticode`、`cmd/agentdock-arbiter`、`cmd/agentdock-shim`、`tools/release`（首版改用轻量的 GitHub Release 版本检查提示）
- **原双端原生桌面工程**：`desktop/windows` (WinUI 3)、`desktop/macos` (SwiftUI/AppKit)、`packaging/windows/AgentDock.iss` 等旧打包资产，统一替换为 Wails 构建体系

---

## 4. 目录结构规划

```text
AgentHand/
├── .gitignore
├── go.mod                              # module github.com/<you>/agenthand
├── go.sum
├── wails.json                          # Wails v2 应用与打包配置
├── Makefile                            # 统一开发、测试、交叉编译与打包入口
├── README.md                           # 项目文档（简体中文）
├── .env.example                        # 环境变量配置示例（AGENTHAND_*）
│
├── assets/                             # 品牌视觉原稿与生成图标
│   ├── agenthand-icon-1024.png
│   ├── agenthand-icon.svg
│   └── agenthand-logo.svg
│
├── build/                              # Wails 平台打包资源（Windows ico / macOS icns / plist）
│   ├── appicon.png                     # 从 agenthand-icon-1024.png 同步
│   ├── darwin/
│   └── windows/
│
├── cmd/
│   ├── agenthand/                      # 无头 CLI / 后台独立服务模式（适合纯 CLI / 后台 / stdio）
│   │   ├── main.go
│   │   ├── server.go
│   │   ├── command_tunnel.go
│   │   ├── command_skill.go
│   │   └── command_version.go
│   ├── agenthand-desktop/              # Wails 桌面主程序（内嵌 Go Core + 系统托盘 + React UI）
│   │   ├── main.go
│   │   ├── app.go                      # 暴露给前端的 Wails Bindings API
│   │   ├── tray_windows.go             # Windows 托盘与单实例
│   │   ├── tray_darwin.go              # macOS 菜单栏托盘
│   │   └── autostart.go                # Win/Mac 开机自启
│   └── agenthand-wsl-helper/           # Linux 辅助二进制（Windows 下安全读写 WSL 文件）
│       └── main.go
│
├── core-skills/                        # 内置核心 Skill（全面去品牌化）
│   ├── agenthand-user-guide/
│   ├── plugin-import/
│   ├── skill-authoring/
│   └── skill-installation/
│
├── internal/
│   ├── app/                            # Runtime 组装、工具注册表、上下文汇总、参数校验
│   ├── auth/                           # Bearer Token & 持久化 OAuth 2.0 Server
│   ├── buildinfo/                      # 版本号、Commit、构建时间
│   ├── config/                         # 配置模型、环境变量（AGENTHAND_*）、JSON 配置文件持久化
│   ├── envstore/                       # Skill / MCP 隔离环境变量安全存储
│   ├── fs/                             # atomicfile / filelock / pipeio / processlock / securepath
│   ├── httpx/                          # HTTP 服务（/mcp, /healthz, /oauth, /artifacts/public, /internal/runtime/*）
│   ├── logfile/                        # 结构化日志与轮转
│   ├── mcp/                            # MCP Streamable HTTP & stdio Server 封装
│   ├── observability/                  # 工具调用统计、耗时分位数、运行资源指标（供活动页实时消费）
│   ├── plugin/                         # Portable/OpenAI/Claude 插件包解析与生命周期管理
│   ├── process/                        # 跨平台进程组与子进程回收
│   ├── publicartifacts/                # 签名临时下载文件存储与过期清理
│   ├── recallstore/                    # 【新增】纯本地 Recall Markdown/卡片存储与检索内核
│   ├── runtimeapi/                     # Core 与桌面 UI 共享的内部接口定义
│   ├── skill/                          # Skill 安装、校验、资源解析与租约管理
│   ├── skillspec/                      # SKILL.md frontmatter 解析规范
│   ├── taskstate/                      # 本地可恢复任务持久化
│   ├── textutil/                       # 文本截断、编码、规范化工具
│   ├── tunnel/                         # 【精简重构】Cloudflare Quick/Named Tunnel 托管与状态监控
│   ├── workspace/                      # 默认目录解析、Git 边界识别、WSL 路径检测
│   ├── wslfilehelper/                  # WSL 文件事务协议实现
│   └── tool/                           # 9 大 MCP 工具域实现
│       ├── browser/
│       ├── command/
│       ├── contract/
│       ├── core/
│       ├── file/
│       ├── mcp/
│       ├── media/
│       ├── plugin/
│       ├── recall/                     # 对接 internal/recallstore
│       ├── skill/
│       └── task/
│
├── frontend/                           # Wails 前端（React + TypeScript + Vite + Tailwind）
│   ├── package.json
│   ├── tsconfig.json
│   ├── vite.config.ts
│   ├── index.html
│   └── src/
│       ├── main.tsx
│       ├── App.tsx
│       ├── types/                      # 与 Go Bindings 对应的 TypeScript 类型定义
│       ├── hooks/                      # useRuntimeStatus / useConfig / useActivity 等自定义 Hook
│       ├── components/                 # AppShell / Sidebar / SectionCard / StatusBadge 等组件
│       └── pages/
│           ├── HomePage.tsx            # 主页：服务启停、健康状态、快速复制连接信息、能力概览
│           ├── ConnectionsPage.tsx     # 连接：Local MCP、Bearer/OAuth 凭据、Cloudflare Tunnel、自有域名反代
│           ├── CapabilitiesPage.tsx    # 能力：Browser 开关/CDP 配置、动态 MCP/Skills/Plugins/Recall 数量与快捷入口
│           ├── ActivityPage.tsx        # 活动：调用统计、最近调用记录、内存/Goroutine 指标、打开日志与数据目录
│           └── SettingsPage.tsx        # 设置：端口/日志级别、开机自启、外观主题（浅色/深色/跟随系统）、语言与关于
│
├── scripts/                            # 构建与交叉编译脚本（build-wsl-helper, package-win, package-mac）
└── docs/
    └── refactor-plan.md                # 本文档
```

---

## 5. 关键设计细节

### 5.1 统一品牌与数据目录规范
- 应用名：`AgentHand` / 二进制名：`agenthand`（CLI）、`AgentHand`（桌面端）、`agenthand-wsl-helper`
- 默认工作目录：`~/AgentHand`
- 状态与配置目录：`~/.agenthand`
  - `~/.agenthand/config.json`：统一持久化配置（桌面端修改直接保存，替代原版散落在注册表/plist/env 里的配置）
  - `~/.agenthand/recall/`：本地 Recall 记忆库（Markdown 文档与卡片）
  - `~/.agenthand/skills/`、`~/.agenthand/plugins/`、`~/.agenthand/tasks/`、`~/.agenthand/logs/`
- 环境变量前缀：全部统一为 `AGENTHAND_*`（如 `AGENTHAND_PORT`、`AGENTHAND_AUTH_TOKEN`、`AGENTHAND_BROWSER_ENABLED` 等）。

### 5.2 纯本地 Recall 记忆库设计（`internal/recallstore`）
- 保持 `recall_search` / `recall_read` / `recall_write` / `recall_maintain` 四个 MCP 工具契约稳定，方便 AI 无缝上手：
  - `docs/`：存放自由格式 Markdown 文档；`cards/`：存放带 YAML Frontmatter（`title`, `type`, `scope`, `tags`, `updated_at`, `facts`）的结构化记忆卡片。
  - 检索采用纯 Go 实现的本地分词 + 词频打分 + 标签/标题加权 + 正则匹配，零外部数据库依赖，毫秒级响应。
  - 写入使用 `atomicfile` 原子替换与路径逃逸防护，支持 `dry_run` 预览和 `diff` 返回。

### 5.3 桌面端与核心服务的生命周期整合
- 在 **桌面模式（`cmd/agenthand-desktop`）** 下：
  - Go MCP Server 作为进程内 Goroutine 启动，由 `App` 结构体统一管理启动/停止/热重启。
  - 前端 React 通过 Wails 绑定直接调用 Go 方法，无需暴露额外的管理端口或处理跨进程认证。
  - 关闭主窗口默认最小化到系统托盘（保留后台 MCP 服务和 Tunnel），托盘右键可切换窗口、复制 MCP 地址或彻底退出（退出时优雅关闭 HTTP、Tunnel、Browser 和所有子进程）。
- 同时保留 **`cmd/agenthand` 独立 CLI 二进制**：方便用户在无界面场景（如 `stdio` 接入本地客户端、后台脚本或容器）单独运行。

---

## 6. 分阶段实施路线

| 阶段 | 核心交付 | 验收标准 |
| :--- | :--- | :--- |
| **Phase 1：Go 核心底座搭建与去品牌化** | 初始化 `go.mod`，迁移 `config / fs / auth / httpx / mcp / workspace / wslfilehelper / observability / publicartifacts / tunnel`，彻底剔除 NexusDock、ACP、MCP Apps、SelfUpdate | `go test ./...` 通过；`cmd/agenthand` 可启动 `/healthz` 与 `/mcp` |
| **Phase 2：全量 26 个 MCP 工具迁移 + 本地 Recall 实现** | 迁移 `file / command / browser / mcp / skill / plugin / task / media`，实现纯本地 `internal/recallstore` 与 `tool/recall`，重写 4 个 `core-skills` | 全量工具单测通过；使用 MCP Inspector / curl 验证工具列表与调用 |
| **Phase 3：Wails 桌面宿主与 React/TS 五页控制台** | 安装 Wails v2 CLI，搭建 `cmd/agenthand-desktop` + 系统托盘 + 开机自启；实现 React + TS 五页 UI（主页/连接/能力/活动/设置）并集成 AgentHand Logo | Windows 真机运行桌面端，可启停服务、配置 Cloudflare Tunnel、查看实时调用活动 |
| **Phase 4：双端打包与收尾验收** | 编写 Windows（含 `wsl-helper` 交叉编译）与 macOS 打包脚本、生成 `.ico`/`.icns`、补充 `README.md` 与端到端回归测试 | Windows 可直接产出可执行文件/安装包，macOS 构建脚本就绪 |
