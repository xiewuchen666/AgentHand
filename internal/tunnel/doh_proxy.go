package tunnel

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

type dohJSONResponse struct {
	Answer []struct {
		Type int    `json:"type"`
		Data string `json:"data"`
	} `json:"Answer"`
}

var dohJSONEndpoints = []string{
	"https://cloudflare-dns.com/dns-query",
	"https://dns.alidns.com/resolve",
}

var virtualInterfaceKeywords = []string{
	"tun", "tap", "wintun", "xray", "clash", "mihomo", "sing", "v2ray", "meta",
	"tailscale", "zerotier", "wireguard", "docker", "vethernet", "hyper-v",
	"vmware", "virtualbox", "vbox", "wsl", "loopback", "teredo", "isatap",
}

// needsEdgeDiscoveryFallback 检测系统默认 DNS 能否解析 Cloudflare 隧道所需的 SRV 记录。
// 代理客户端的 TUN/FakeDNS 模式常会剥离 SRV 记录，导致 cloudflared 无法发现边缘节点。
func needsEdgeDiscoveryFallback(ctx context.Context) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	probeCtx, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
	defer cancel()
	_, addrs, err := net.DefaultResolver.LookupSRV(probeCtx, "v2-origintunneld", "tcp", "argotunnel.com")
	return err != nil || len(addrs) == 0
}

// resolveEdgeAddrsViaDoH 在系统 DNS 无法解析 SRV 时，通过 DoH(HTTPS 443) 解析 Cloudflare 边缘节点 IP:7844。
func resolveEdgeAddrsViaDoH(ctx context.Context) []string {
	if ctx == nil {
		ctx = context.Background()
	}
	client := &http.Client{Timeout: 4 * time.Second}
	hosts := []string{"region1.v2.argotunnel.com", "region2.v2.argotunnel.com"}
	seen := make(map[string]struct{})
	var result []string

	for _, host := range hosts {
		ips := queryDoHARecords(ctx, client, host)
		addedForHost := 0
		for _, ip := range ips {
			addr := net.JoinHostPort(ip, "7844")
			if _, ok := seen[addr]; ok {
				continue
			}
			seen[addr] = struct{}{}
			result = append(result, addr)
			addedForHost++
			if addedForHost >= 2 {
				break
			}
		}
	}
	return result
}

// detectDirectPhysicalBindIP 在 TUN 代理接管默认路由时，探测可直接与 Cloudflare 7844 建立 TLS 握手的物理网卡 IPv4。
// 通过显式绑定物理源 IP，可让 cloudflared 自动绕过阻断 7844 端口的 TUN 虚拟网卡，无需用户关闭代理。
func detectDirectPhysicalBindIP(ctx context.Context, edgeAddrs []string) string {
	if len(edgeAddrs) == 0 {
		return ""
	}
	if ctx == nil {
		ctx = context.Background()
	}
	candidates := listPhysicalIPv4Candidates()
	if len(candidates) == 0 {
		return ""
	}
	// 对每个候选物理网卡并发探测多个边缘 IP，避免单个 Anycast 节点抖动导致漏绑物理网卡。
	targets := edgeAddrs
	if len(targets) > 4 {
		targets = targets[:4]
	}
	for _, ip := range candidates {
		if canReachAnyEdgeDirectly(ctx, ip, targets) {
			return ip.String()
		}
	}
	// 若本机明确存在活跃 TUN 代理虚拟网卡且仅有唯一物理私有 IPv4，兜底绑定该物理网卡避免流量落入 TUN 死胡同。
	if hasActiveTUNInterface() && len(candidates) == 1 {
		return candidates[0].String()
	}
	return ""
}

func canReachAnyEdgeDirectly(ctx context.Context, localIP net.IP, edgeAddrs []string) bool {
	probeCtx, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
	defer cancel()
	results := make(chan bool, len(edgeAddrs))
	for _, addr := range edgeAddrs {
		go func(target string) {
			results <- canReachEdgeDirectly(probeCtx, localIP, target)
		}(addr)
	}
	for range edgeAddrs {
		if <-results {
			cancel()
			return true
		}
	}
	return false
}

func hasActiveTUNInterface() bool {
	ifaces, err := net.Interfaces()
	if err != nil {
		return false
	}
	tunKeywords := []string{"tun", "tap", "wintun", "xray", "clash", "mihomo", "sing", "v2ray", "meta"}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		lower := strings.ToLower(iface.Name)
		for _, kw := range tunKeywords {
			if strings.Contains(lower, kw) {
				return true
			}
		}
	}
	return false
}

func listPhysicalIPv4Candidates() []net.IP {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []net.IP
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 ||
			iface.Flags&net.FlagLoopback != 0 ||
			iface.Flags&net.FlagPointToPoint != 0 {
			continue
		}
		if isLikelyVirtualInterface(iface.Name) {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			v4 := ipNet.IP.To4()
			if v4 == nil || v4.IsLoopback() || v4.IsLinkLocalUnicast() || v4.IsUnspecified() {
				continue
			}
			// 跳过常见虚拟网桥/代理保留网段（如 198.18.0.0/15 FakeIP、100.64.0.0/10 CGNAT/Tailscale）。
			if v4[0] == 198 && (v4[1] == 18 || v4[1] == 19) {
				continue
			}
			out = append(out, v4)
		}
	}
	return out
}

func isLikelyVirtualInterface(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	for _, kw := range virtualInterfaceKeywords {
		if strings.Contains(lower, kw) {
			return true
		}
	}
	return false
}

func canReachEdgeDirectly(ctx context.Context, localIP net.IP, edgeAddr string) bool {
	probeCtx, cancel := context.WithTimeout(ctx, 3200*time.Millisecond)
	defer cancel()
	dialer := &net.Dialer{
		LocalAddr: &net.TCPAddr{IP: localIP},
		Timeout:   3200 * time.Millisecond,
	}
	rawConn, err := dialer.DialContext(probeCtx, "tcp4", edgeAddr)
	if err != nil {
		return false
	}
	defer rawConn.Close()
	_ = rawConn.SetDeadline(time.Now().Add(3200 * time.Millisecond))
	// 做真实 TLS 握手探活以排除 TUN 虚拟网卡伪造 TCP SYN-ACK 的假连通；
	// 实际隧道通信的证书校验仍由 cloudflared 严格执行，此处仅验证直连链路能完成 TLS 握手。
	tlsConn := tls.Client(rawConn, &tls.Config{
		ServerName:         "region1.v2.argotunnel.com",
		NextProtos:         []string{"h2"},
		InsecureSkipVerify: true, //nolint:gosec // 仅做物理网卡 7844 端口可达性探活，不传输任何业务数据
	})
	if err := tlsConn.HandshakeContext(probeCtx); err != nil {
		return false
	}
	_ = tlsConn.Close()
	return true
}

func queryDoHARecords(ctx context.Context, client *http.Client, host string) []string {
	for _, base := range dohJSONEndpoints {
		reqCtx, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
		url := fmt.Sprintf("%s?name=%s&type=A", base, host)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
		if err != nil {
			cancel()
			continue
		}
		req.Header.Set("Accept", "application/dns-json")
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 32768))
		_ = resp.Body.Close()
		cancel()
		if readErr != nil || resp.StatusCode != http.StatusOK {
			continue
		}
		var parsed dohJSONResponse
		if err := json.Unmarshal(body, &parsed); err != nil {
			continue
		}
		var ips []string
		for _, ans := range parsed.Answer {
			if ans.Type != 1 {
				continue
			}
			ip := net.ParseIP(strings.TrimSpace(ans.Data))
			if ip != nil && ip.To4() != nil {
				ips = append(ips, ip.String())
			}
		}
		if len(ips) > 0 {
			return ips
		}
	}
	return nil
}
