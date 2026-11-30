package desktop

import (
	"errors"
	"strings"
	"testing"
)

func TestFormatUserErrorLocalizesCommonErrors(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "windows port in use",
			raw:  "listen tcp 127.0.0.1:8765: bind: Only one usage of each socket address (protocol/network address/port) is normally permitted.",
			want: "监听地址 127.0.0.1:8765 已被其他程序占用",
		},
		{
			name: "unix port in use",
			raw:  "listen tcp 127.0.0.1:8765: bind: address already in use",
			want: "监听地址 127.0.0.1:8765 已被其他程序占用",
		},
		{
			name: "non-loopback auth",
			raw:  `non-loopback host "0.0.0.0" requires AGENTHAND_AUTH_TOKEN or OAuth`,
			want: "非本机监听地址存在公网暴露风险",
		},
		{
			name: "cloudflared missing",
			raw:  "cloudflared binary not found; install cloudflared",
			want: "未检测到 cloudflared 程序",
		},
		{
			name: "fallback english",
			raw:  "unexpected dial timeout",
			want: "服务运行发生异常：unexpected dial timeout",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := formatUserError(errors.New(tc.raw))
			if !strings.Contains(got, tc.want) {
				t.Fatalf("formatUserError(%q) = %q, want substring %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestCompareVersionSegments(t *testing.T) {
	if compareVersionSegments("2026.9.1", "2026.10.0") != -1 {
		t.Fatal("expected 2026.9.1 < 2026.10.0")
	}
	if compareVersionSegments("2026.10.0", "2026.9.1") != 1 {
		t.Fatal("expected 2026.10.0 > 2026.9.1")
	}
	if compareVersionSegments("2026.9.1", "v2026.9.1") != 0 {
		t.Fatal("expected equal versions")
	}
}
