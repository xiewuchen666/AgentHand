package recallstore

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalRecallCRUDAndSearch(t *testing.T) {
	store, err := New(filepath.Join(t.TempDir(), "recall"))
	if err != nil {
		t.Fatalf("New store: %v", err)
	}

	// 创建结构化记忆卡片
	res, err := store.Write(WriteInput{
		Target: KindCard,
		Action: "create",
		Path:   "prefs/dev-stack",
		Meta: CardMeta{
			Title:   "开发技术栈偏好",
			Summary: "前端使用 React + TS，后端使用 Go + Wails",
			Type:    "preference",
			Tags:    []string{"react", "golang", "wails"},
		},
		Facts:   map[string]string{"frontend": "React + TypeScript", "desktop": "Wails v2"},
		Content: "桌面端统一使用 Wails + React，无需维护双端原生代码。",
	})
	if err != nil {
		t.Fatalf("create card: %v", err)
	}
	if res.Path != "cards/prefs/dev-stack.md" || !res.Changed {
		t.Fatalf("unexpected create result: %+v", res)
	}

	// 更新单个 Fact
	if _, err := store.Write(WriteInput{
		Target: KindCard,
		Action: "update_fact",
		Path:   "cards/prefs/dev-stack.md",
		Facts:  map[string]string{"tunnel": "Cloudflare Tunnel"},
	}); err != nil {
		t.Fatalf("update_fact: %v", err)
	}

	// 读取验证
	entry, err := store.Read("prefs/dev-stack", false)
	if err != nil {
		t.Fatalf("read card: %v", err)
	}
	if entry.Meta == nil || entry.Meta.Facts["tunnel"] != "Cloudflare Tunnel" || entry.Meta.Facts["desktop"] != "Wails v2" {
		t.Fatalf("unexpected card meta: %+v", entry.Meta)
	}

	// 创建自由格式 Markdown 并测试 Patch 与搜索
	if _, err := store.Write(WriteInput{
		Target:  KindMarkdown,
		Action:  "create",
		Path:    "notes/deploy",
		Meta:    CardMeta{Title: "部署笔记"},
		Content: "使用 cloudflared 启动临时隧道。",
	}); err != nil {
		t.Fatalf("create markdown: %v", err)
	}
	if _, err := store.Write(WriteInput{
		Target: KindMarkdown,
		Action: "patch",
		Path:   "docs/notes/deploy.md",
		Old:    "临时隧道",
		New:    "Quick 或 Named 隧道",
	}); err != nil {
		t.Fatalf("patch markdown: %v", err)
	}

	hits, err := store.Search("Wails Cloudflare", KindAll, 10)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(hits) == 0 || hits[0].Path != "cards/prefs/dev-stack.md" {
		t.Fatalf("unexpected search hits: %+v", hits)
	}

	// 路径穿越拦截
	if _, err := store.Write(WriteInput{Target: KindMarkdown, Action: "create", Path: "../evil.md", Content: "x"}); err == nil {
		t.Fatal("expected path traversal rejection")
	}

	// Lint & Stats
	findings, checked, err := store.Lint(20)
	if err != nil || checked != 2 || len(findings) != 0 {
		t.Fatalf("unexpected lint: checked=%d findings=%+v err=%v", checked, findings, err)
	}
	stats, err := store.Stats()
	if err != nil || stats["total_count"] != 2 {
		t.Fatalf("unexpected stats: %+v err=%v", stats, err)
	}

	// Delete
	delRes, err := store.Write(WriteInput{Target: KindMarkdown, Action: "delete", Path: "docs/notes/deploy.md"})
	if err != nil || !delRes.Changed {
		t.Fatalf("delete failed: %+v err=%v", delRes, err)
	}
	if _, err := store.Read("docs/notes/deploy.md", false); err == nil || !strings.Contains(err.Error(), "cannot find") && !strings.Contains(err.Error(), "no such file") {
		t.Fatalf("expected missing file error after delete, got: %v", err)
	}
}
