package tunnel

import (
	"context"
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
