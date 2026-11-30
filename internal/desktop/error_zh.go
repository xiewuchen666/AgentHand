package desktop

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var listenAddrPattern = regexp.MustCompile(`listen tcp[46]?\s+([^:\s]+:\d+)`)

// formatUserError 将底层系统/网络/配置英文错误转换为清晰、可操作的简体中文提示。
func formatUserError(err error) string {
	if err == nil {
		return ""
	}
	raw := strings.TrimSpace(err.Error())
	if raw == "" {
		return ""
	}
	lower := strings.ToLower(raw)

	// 1. 端口被占用（Windows / macOS / Linux）
	if strings.Contains(lower, "only one usage of each socket address") ||
		strings.Contains(lower, "address already in use") {
		if m := listenAddrPattern.FindStringSubmatch(raw); len(m) == 2 {
			return fmt.Sprintf("监听地址 %s 已被其他程序占用，请关闭占用该端口的程序，或在「连接 → 自定义端口」中更换其他端口。", m[1])
		}
		return "当前服务端口已被其他程序占用，请关闭占用该端口的程序，或在「连接 → 自定义端口」中更换其他端口。"
	}

	// 2. 绑定地址无效或不可达
	if strings.Contains(lower, "cannot assign requested address") ||
		strings.Contains(lower, "requested address is not valid in its context") {
		if m := listenAddrPattern.FindStringSubmatch(raw); len(m) == 2 {
			return fmt.Sprintf("无法绑定监听地址 %s，请检查「设置 → 运行时」中的监听地址（建议保持 127.0.0.1）。", m[1])
		}
		return "无法绑定指定的监听地址，请检查「设置 → 运行时」中的监听地址设置。"
	}

	// 3. 权限不足
	if strings.Contains(lower, "permission denied") ||
		strings.Contains(lower, "access is denied") ||
		strings.Contains(lower, "an attempt was made to access a socket in a way forbidden") {
		return "访问端口或目录权限不足，建议改用 1024 以上的高位端口或检查本机目录权限。"
	}

	// 4. 认证与配置校验错误
	if strings.Contains(lower, "requires agenthand_auth_token or oauth") {
		return "非本机监听地址存在公网暴露风险，请先在「连接」页配置 Bearer Token 或启用 OAuth 后再启动。"
	}
	if strings.Contains(lower, "port must be between 1 and 65535") {
		return "端口号无效，请填写 1 到 65535 之间的整数。"
	}
	if strings.Contains(lower, "unsupported log level") {
		return "日志级别无效，仅支持 debug、info、warn 或 error。"
	}
	if strings.Contains(lower, "browsercdpurl must") {
		return "浏览器 CDP 地址格式无效，请填写以 http://、https://、ws:// 或 wss:// 开头的完整地址。"
	}
	if strings.Contains(lower, "browserexecutablepath must resolve to an absolute path") {
		return "自定义浏览器路径必须是绝对路径，请检查路径格式。"
	}
	if strings.Contains(lower, "agenthand_server_url must") {
		return "公网 Origin 地址格式无效，请填写不包含路径和查询参数的完整 https:// 域名（如 https://hand.example.com）。"
	}
	if strings.Contains(lower, "oauth enabled") && strings.Contains(lower, "missing required") {
		return "启用 OAuth 认证前，必须配置公网地址、OAuth 密码和签名密钥。"
	}
	if strings.Contains(lower, "agenthand_oauth_password must contain at least 12") {
		return "OAuth 密码长度不足，至少需要 12 个字符。"
	}
	if strings.Contains(lower, "agenthand_oauth_token_secret must contain at least 32") {
		return "OAuth 签名密钥长度不足，至少需要 32 字节。"
	}

	// 5. Cloudflare Tunnel 相关错误
	if strings.Contains(lower, "cloudflared binary not found") ||
		strings.Contains(lower, "configured cloudflared binary not found") {
		return "未检测到 cloudflared 程序，请先安装 cloudflared 或将其放入 ~/.agenthand/bin 目录。"
	}
	if strings.Contains(lower, "named tunnel requires tunnel_token") {
		return "启动固定域名隧道前，请先填写有效的 Cloudflare Tunnel Token。"
	}
	if strings.Contains(lower, "provided tunnel token is not valid") {
		return "Cloudflare Tunnel Token 无效，请核对是否完整复制了 Cloudflare 控制台生成的令牌。"
	}
	if strings.Contains(lower, "could not lookup srv records") ||
		strings.Contains(lower, "error looking up cloudflare edge ips") {
		return "DNS 无法解析 Cloudflare 隧道边缘节点（常见于代理软件 TUN/FakeDNS 模式拦截 SRV 记录），请将 cloudflared 加入代理直连/绕过列表或暂时关闭 TUN 模式。"
	}
	if strings.Contains(lower, "http/2 connection is blocked") ||
		strings.Contains(lower, "allow outbound tcp on port 7844") ||
		strings.Contains(lower, "quic connection failed") ||
		strings.Contains(lower, "failed to dial a quic connection") {
		return "无法连接到 Cloudflare 边缘节点（出站 7844 端口被当前代理/防火墙阻断），请稍候自动回退或检查代理直连设置。"
	}
	if strings.Contains(lower, "timed out waiting for cloudflared quick tunnel url") {
		return "等待 Cloudflare 临时隧道分配公网地址超时，请检查当前网络连通性或代理设置后重试。"
	}
	if strings.Contains(lower, "cloudflared exited before publishing") {
		return "Cloudflare 隧道在分配公网地址前意外退出，请检查网络连接或隧道令牌是否有效。"
	}
	if strings.Contains(lower, "timed out stopping cloudflared tunnel") {
		return "停止 Cloudflare 隧道超时，请稍后重试。"
	}
	if strings.Contains(lower, "timed out waiting for http server shutdown") {
		return "停止本地 HTTP 服务超时，请稍后重试或重新启动应用。"
	}
	if strings.Contains(lower, "unknown directory kind") {
		return "无法识别要打开的目录类型。"
	}

	// 如果本身已包含中文，直接返回；否则补充简洁中文前缀避免只显示纯英文堆栈。
	if containsChinese(raw) {
		return raw
	}
	return "服务运行发生异常：" + raw
}

func wrapUserError(err error) error {
	if err == nil {
		return nil
	}
	return errors.New(formatUserError(err))
}

func containsChinese(text string) bool {
	for _, r := range text {
		if r >= 0x4e00 && r <= 0x9fff {
			return true
		}
	}
	return false
}
