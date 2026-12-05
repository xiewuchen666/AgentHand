<p align="center">
  <img src="assets/agenthand-appicon-1024.png" alt="AgentHand" width="96" height="96" />
</p>

<h1 align="center">AgentHand</h1>

<p align="center">
  <strong>赋予 AI 一双万能的手</strong><br />
  面向 Windows 与 macOS 的自托管本地 MCP 运行时与桌面控制台
</p>

<p align="center">
  <a href="https://github.com/xiewuchen666/AgentHand/releases">下载发行版</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="#内置-mcp-能力">内置能力</a> ·
  <a href="#远程-oauth-接入指南">远程 OAuth 接入</a> ·
  <a href="#从源码构建">从源码构建</a>
</p>

---

## 项目简介

**AgentHand** 是一个零商业云依赖、纯本地可控的跨平台 MCP（Model Context Protocol）运行时与桌面控制面板，基于 **Go + Wails v2 + React + TypeScript** 构建为单二进制桌面应用：

- **双端原生体验**：Windows 系统托盘 + UAC 管理员切换、macOS 顶部状态栏常驻（`LSUIElement`，不占程序坞）+ 自适应单色模板图标 + 原生系统隐私权限检测。
- **灵活可控的连接模式**：首次使用由你明确选择 **本地连接** 或 **Cloudflare Tunnel 公网穿透（临时域名 / 固定域名）**，确认后永久记住并每次启动自动沿用；主页顶部醒目标注当前连接方式。
- **开箱即用的安全认证**：首次运行自动生成高熵 Bearer Token 与 OAuth 密码，启用公网隧道时自动同步 OAuth 授权入口，支持标准远程 MCP OAuth 浏览器登录。
- **代理/TUN 环境自愈隧道**：内置 DoH 边缘节点兜底发现、物理网卡自动绑定绕过 TUN 阻断，以及 `/ready` 真实探活与断线自动重连守护。
- **纯本地 Recall 记忆库**：所有记忆以可读 Markdown 文档与结构化记忆卡存储在 `~/.agenthand/recall`，支持全文检索、Lint 巡检与可视化管理，数据完全留在你自己的设备上。

---

## 内置 MCP 能力

AgentHand 内置 **26 个**开箱即用的 MCP 工具（关闭浏览器开关时自动裁剪为 23 个）：

| 能力模块 | 工具清单 | 说明 |
| :--- | :--- | :--- |
| **上下文与工作区规则** | `agenthand_context`, `workspace_context` | 自动提供设备环境、规则、共享 Skill 索引与 `AGENTS.md` 继承链 |
| **本地文件与 WSL** | `list_dir`, `read_file`, `search_text`, `file_edit` | 目录枚举、分段读取、全文搜索、Diff/Patch 精准编辑；Windows 端支持原生 WSL 文件读写 |
| **命令与交互终端** | `exec_command`, `session_observe`, `session_act` | 同步/异步命令执行、长任务实时输出观察、终端输入与进程树回收 |
| **本地 Recall 记忆库** | `recall_write`, `recall_read`, `recall_search`, `recall_maintain` | 纯本地 `~/.agenthand/recall` Markdown 与结构化卡片记忆读写、检索与巡检 |
| **可恢复本地任务** | `task_create`, `task_manage` | 长任务持久化检查点、阻塞/恢复、终审与完成状态流转 |
| **浏览器自动化（可选）** | `browser_session`, `browser_act`, `browser_snapshot` | 原生 CDP 控制本机 Chrome/Edge/Chromium，支持复用已登录会话与页面截图 |
| **动态 MCP 网关** | `mcp_manage`, `mcp_tool_search`, `mcp_tool_inspect`, `mcp_tool_call` | 运行时动态挂载第三方 `stdio` / `streamable_http` MCP 服务并按需调用 |
| **Skills 与 Plugins** | `skill_manage`, `plugin_manage` | 安装维护独立 Skill 与便携/OpenAI/Claude 插件，隔离注入环境变量 |
| **图片与签名文件发布** | `view_image`, `file_publish` | 本地/远程图片缩放检视，以及生成带过期时间与 HMAC 签名的临时公网下载链接 |

---

## 快速开始

### 1. 安装运行

前往 [GitHub Releases](https://github.com/xiewuchen666/AgentHand/releases) 下载对应平台包：

- **Windows（amd64）**：解压 `AgentHand-v*-windows-amd64.zip`，直接双击运行 `AgentHand.exe`（压缩包内同步提供无头命令行 `agenthand-cli.exe` 与 `agenthand-wsl-helper`）。
- **macOS（Apple Silicon / Intel 通用）**：打开 `AgentHand-v*-macos-universal.dmg`，将 `AgentHand.app` 拖入「应用程序」后启动。软件会常驻顶部状态栏，不占用底部程序坞。

> 首次启动时，AgentHand 默认开启「开机自启」（可随时在 **设置 → 开机启动** 中关闭），并停留在待配置状态等待你确认连接方式。

### 2. 选择连接方式

打开软件后进入 **连接** 页面，任选其一即可（确认后下次打开自动沿用）：

1. **Local MCP（仅本机）**：点击 **启用本地连接**，按需展开 **自定义端口**（默认 `8765`）。
2. **Cloudflare 临时域名**：确保「组件状态」已安装 `cloudflared`（可一键安装/更新），点击 **生成临时地址** 自动获取 `https://*.trycloudflare.com/mcp`。
3. **Cloudflare 固定域名（推荐长期使用）**：
   - 在 Cloudflare Zero Trust 创建 Tunnel 并复制 Token；
   - 在 AgentHand 中填写你的 `https://你的域名` 与 Token，点击 **应用固定域名**；
   - 待状态变为绿色 **已连接** 后，在 Cloudflare 隧道路由中添加公共主机名指向 `http://127.0.0.1:<你的端口>`，点击 **测试** 验证 `HTTP 200`。

---

## 远程 OAuth 接入指南

支持标准远程 MCP OAuth 的客户端（如 Antigravity、Claude、Cursor 等），**无需在配置文件里明文写入密码或 Token**，只需填写公网 `/mcp` 地址：

```json
{
  "mcpServers": {
    "AgentHand": {
      "serverUrl": "https://你的域名/mcp"
    }
  }
}
```

刷新 MCP 列表后点击 **Authenticate**，浏览器会自动跳转到 AgentHand 授权页，输入软件 **连接 → 访问凭据** 中的 **OAuth 密码** 确认即可完成授权。

如果客户端仅支持静态 Bearer Token，也可直接使用 `Authorization: Bearer <认证令牌>` 接入。

---

## 平台权限与签名说明

- **Windows**：从普通桌面打开 AgentHand，在 **设置 → 权限** 开启「本机管理员核心」并确认 UAC。重新打开桌面应用时会恢复已授权的核心。已提权的本机 MCP 客户端可用 `agenthand-cli.exe admin-connect` 作为 stdio 入口。普通连接和公网 MCP 继续使用原配置和普通权限。
- **macOS**：
  - 在 **设置 → 权限** 中可实时查看「完全磁盘访问」「桌面 / 文稿 / 下载」「辅助功能」「屏幕录制」的授权状态，并一键直达系统隐私设置页。
  - 同一份安装包放进 `/Applications` 后，退出重开权限会保持有效。如果你在本地反复重编开发版，建议在「钥匙串访问」创建一个名为 `AgentHand Local` 的自签名代码签名证书，`scripts/build-macos.sh` 会自动识别并用其签名，避免每次重编后 macOS TCC 要求重新授权。

---

## 目录结构与数据位置

所有用户数据默认保存在你的本机主目录中，不上传任何第三方云服务：

```text
~/.agenthand/
├── config.json          # 持久化运行配置与自动生成的访问凭据
├── recall/              # 本地 Recall 记忆库（Markdown 文档与记忆卡）
├── tasks/               # 可恢复本地任务检查点
├── skills/              # 受管独立 Skills
├── plugins/             # 已安装 Plugins
├── oauth/               # OAuth 持久化授权状态
├── public-artifacts/    # file_publish 临时签名发布文件快照
├── bin/                 # 托管下载的 cloudflared 组件
└── logs/                # 运行日志

~/AgentHand/             # 默认工作目录（工具相对路径基准）
```

---

## 从源码构建

### 环境要求

- Go >= 1.26
- Node.js >= 22（npm）
- [Wails CLI v2](https://wails.io/)：`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1`

### 一键打包

```powershell
# Windows 本地构建（产出 dist/AgentHand-v*-windows-amd64.zip）
.\scripts\build-windows.ps1 -Version "1.0.0"
```

```bash
# macOS 本地构建（支持 arm64 / amd64 / universal，产出 .dmg 与 .zip）
chmod +x scripts/build-macos.sh
./scripts/build-macos.sh arm64 1.0.0
```

### 常用开发命令

```bash
make frontend         # 构建 React + TypeScript 前端
make vet              # 执行 go vet ./...
make test             # 运行全部 Go 单元测试
make build-cli        # 构建无头 CLI（bin/agenthand）
make build-wsl-helper # 交叉编译 Linux amd64 WSL 文件助手
```

---

## 通过 GitHub Releases 自动发布与更新

仓库已内置 [`.github/workflows/release.yml`](.github/workflows/release.yml) 与 [`.github/workflows/ci.yml`](.github/workflows/ci.yml)：

```bash
git tag v1.0.0
git push origin v1.0.0
```

推送 `v*` 标签后，GitHub Actions 会自动并行构建 **Windows (amd64)** 与 **macOS (universal `.dmg` / `.zip`)** 发行包并发布到 GitHub Releases。已安装客户端在 **设置 → 关于 → 检测更新** 中即可自动检测到新版本并直达下载页。
