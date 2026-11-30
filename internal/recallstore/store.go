package recallstore

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"agenthand/internal/fs/atomicfile"
	"gopkg.in/yaml.v3"
)

const (
	MaxEntryBytes    = 256 * 1024
	DefaultMaxResult = 20
	MaxSearchResult  = 100
)

// Kind 表示 Recall 条目类别：markdown 或 card。
type Kind string

const (
	KindAll      Kind = "all"
	KindMarkdown Kind = "markdown"
	KindCard     Kind = "card"
)

// CardMeta 是记忆卡片的 YAML Frontmatter 结构。
type CardMeta struct {
	Title      string            `yaml:"title,omitempty" json:"title,omitempty"`
	Summary    string            `yaml:"summary,omitempty" json:"summary,omitempty"`
	Type       string            `yaml:"type,omitempty" json:"type,omitempty"`
	Scope      string            `yaml:"scope,omitempty" json:"scope,omitempty"`
	Project    string            `yaml:"project,omitempty" json:"project,omitempty"`
	Source     string            `yaml:"source,omitempty" json:"source,omitempty"`
	Confidence string            `yaml:"confidence,omitempty" json:"confidence,omitempty"`
	Status     string            `yaml:"status,omitempty" json:"status,omitempty"`
	Tags       []string          `yaml:"tags,omitempty" json:"tags,omitempty"`
	Facts      map[string]string `yaml:"facts,omitempty" json:"facts,omitempty"`
	UpdatedAt  string            `yaml:"updated_at,omitempty" json:"updated_at,omitempty"`
}

// Entry 表示读取到的单条本地记忆。
type Entry struct {
	Path      string    `json:"path"`
	Kind      Kind      `json:"kind"`
	Title     string    `json:"title,omitempty"`
	Summary   string    `json:"summary,omitempty"`
	Meta      *CardMeta `json:"meta,omitempty"`
	Content   string    `json:"content"`
	Raw       string    `json:"raw,omitempty"`
	SizeBytes int       `json:"size_bytes"`
	UpdatedAt string    `json:"updated_at"`
}

// SearchHit 是单条搜索命中结果。
type SearchHit struct {
	Path      string   `json:"path"`
	Kind      Kind     `json:"kind"`
	Title     string   `json:"title,omitempty"`
	Summary   string   `json:"summary,omitempty"`
	Tags      []string `json:"tags,omitempty"`
	Score     int      `json:"score"`
	Snippet   string   `json:"snippet"`
	UpdatedAt string   `json:"updated_at"`
}

// ListItem 是维护列表的轻量摘要。
type ListItem struct {
	Path      string   `json:"path"`
	Kind      Kind     `json:"kind"`
	Title     string   `json:"title,omitempty"`
	Tags      []string `json:"tags,omitempty"`
	SizeBytes int      `json:"size_bytes"`
	UpdatedAt string   `json:"updated_at"`
}

// LintFinding 描述记忆库健康检查发现的问题。
type LintFinding struct {
	Path     string `json:"path"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
}

// Store 管理 ~/.agenthand/recall 下的纯本地 Markdown 与卡片记忆库。
type Store struct {
	root string
}

// New 创建并初始化本地 Recall 存储目录（docs/ 与 cards/）。
func New(root string) (*Store, error) {
	cleaned := filepath.Clean(strings.TrimSpace(root))
	if cleaned == "" || cleaned == "." || !filepath.IsAbs(cleaned) {
		return nil, fmt.Errorf("recall store root must be an absolute path: %q", root)
	}
	for _, sub := range []string{"", "docs", "cards"} {
		dir := filepath.Join(cleaned, sub)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("create recall directory %s: %w", dir, err)
		}
	}
	return &Store{root: cleaned}, nil
}

// Root 返回记忆库根目录。
func (s *Store) Root() string { return s.root }

// NormalizePath 将逻辑路径标准化为相对 recall 根目录的 POSIX 路径（docs/... 或 cards/...），防止目录穿越。
func NormalizePath(rawPath string, target Kind) (string, Kind, error) {
	p := strings.TrimSpace(strings.ReplaceAll(rawPath, "\\", "/"))
	p = strings.TrimLeft(p, "/")
	if p == "" {
		return "", "", errors.New("recall path is required")
	}
	if strings.ContainsRune(p, 0) {
		return "", "", errors.New("recall path contains NUL byte")
	}
	cleaned := path.Clean(p)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "/../") {
		return "", "", fmt.Errorf("recall path escapes store root: %q", rawPath)
	}
	if !strings.HasSuffix(strings.ToLower(cleaned), ".md") {
		cleaned += ".md"
	}

	inferred := target
	switch {
	case strings.HasPrefix(cleaned, "cards/"):
		inferred = KindCard
	case strings.HasPrefix(cleaned, "docs/"):
		inferred = KindMarkdown
	default:
		if inferred == KindCard {
			cleaned = "cards/" + cleaned
		} else {
			inferred = KindMarkdown
			cleaned = "docs/" + cleaned
		}
	}
	return cleaned, inferred, nil
}

func (s *Store) resolveDiskPath(rel string) (string, error) {
	full := filepath.Join(s.root, filepath.FromSlash(rel))
	relative, err := filepath.Rel(s.root, full)
	if err != nil || strings.HasPrefix(relative, "..") || filepath.IsAbs(relative) {
		return "", fmt.Errorf("resolved path escapes recall store: %q", rel)
	}
	return full, nil
}

// Read 读取单条记忆文档或卡片。
func (s *Store) Read(rawPath string, includeRaw bool) (Entry, error) {
	rel, kind, err := s.resolveExistingPath(rawPath)
	if err != nil {
		return Entry{}, err
	}
	diskPath, err := s.resolveDiskPath(rel)
	if err != nil {
		return Entry{}, err
	}
	info, err := os.Lstat(diskPath)
	if err != nil {
		return Entry{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return Entry{}, errors.New("recall entry must be a regular file")
	}
	if info.Size() > MaxEntryBytes {
		return Entry{}, fmt.Errorf("recall entry exceeds %d bytes", MaxEntryBytes)
	}
	data, err := os.ReadFile(diskPath)
	if err != nil {
		return Entry{}, err
	}
	return parseEntry(rel, kind, data, info.ModTime().UTC(), includeRaw), nil
}

func (s *Store) resolveExistingPath(rawPath string) (string, Kind, error) {
	p := strings.TrimSpace(strings.ReplaceAll(rawPath, "\\", "/"))
	p = strings.TrimLeft(p, "/")
	if strings.HasPrefix(p, "cards/") || strings.HasPrefix(p, "docs/") {
		rel, kind, err := NormalizePath(p, "")
		if err != nil {
			return "", "", err
		}
		return rel, kind, nil
	}
	// 未显式带前缀时，先查 cards/ 再查 docs/，提高 AI 读取命中率。
	for _, candidateKind := range []Kind{KindCard, KindMarkdown} {
		rel, kind, err := NormalizePath(p, candidateKind)
		if err != nil {
			return "", "", err
		}
		diskPath, err := s.resolveDiskPath(rel)
		if err == nil {
			if _, statErr := os.Lstat(diskPath); statErr == nil {
				return rel, kind, nil
			}
		}
	}
	return NormalizePath(p, KindMarkdown)
}

// Search 执行纯本地多词分词与加权打分检索。
func (s *Store) Search(query string, kind Kind, maxResults int) ([]SearchHit, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, errors.New("search query is required")
	}
	if kind == "" {
		kind = KindAll
	}
	if maxResults <= 0 {
		maxResults = DefaultMaxResult
	}
	if maxResults > MaxSearchResult {
		maxResults = MaxSearchResult
	}
	tokens := tokenizeQuery(q)
	lowerQuery := strings.ToLower(q)

	entries, err := s.walkEntries(kind, "")
	if err != nil {
		return nil, err
	}

	hits := make([]SearchHit, 0)
	for _, entry := range entries {
		score, snippet := scoreEntry(entry, lowerQuery, tokens)
		if score <= 0 {
			continue
		}
		var tags []string
		if entry.Meta != nil {
			tags = append([]string(nil), entry.Meta.Tags...)
		}
		hits = append(hits, SearchHit{
			Path:      entry.Path,
			Kind:      entry.Kind,
			Title:     entry.Title,
			Summary:   entry.Summary,
			Tags:      tags,
			Score:     score,
			Snippet:   snippet,
			UpdatedAt: entry.UpdatedAt,
		})
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score != hits[j].Score {
			return hits[i].Score > hits[j].Score
		}
		return hits[i].UpdatedAt > hits[j].UpdatedAt
	})
	if len(hits) > maxResults {
		hits = hits[:maxResults]
	}
	return hits, nil
}

// List 按前缀列出本地记忆条目。
func (s *Store) List(prefix string, maxEntries int) ([]ListItem, error) {
	if maxEntries <= 0 {
		maxEntries = 100
	}
	entries, err := s.walkEntries(KindAll, prefix)
	if err != nil {
		return nil, err
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].UpdatedAt != entries[j].UpdatedAt {
			return entries[i].UpdatedAt > entries[j].UpdatedAt
		}
		return entries[i].Path < entries[j].Path
	})
	if len(entries) > maxEntries {
		entries = entries[:maxEntries]
	}
	items := make([]ListItem, 0, len(entries))
	for _, e := range entries {
		var tags []string
		if e.Meta != nil {
			tags = append([]string(nil), e.Meta.Tags...)
		}
		items = append(items, ListItem{
			Path:      e.Path,
			Kind:      e.Kind,
			Title:     e.Title,
			Tags:      tags,
			SizeBytes: e.SizeBytes,
			UpdatedAt: e.UpdatedAt,
		})
	}
	return items, nil
}

// Lint 检查记忆库文件是否合法、Frontmatter 是否可解析、是否超过体积上限。
func (s *Store) Lint(maxFindings int) ([]LintFinding, int, error) {
	if maxFindings <= 0 {
		maxFindings = 50
	}
	findings := []LintFinding{}
	checked := 0
	for _, sub := range []string{"docs", "cards"} {
		base := filepath.Join(s.root, sub)
		err := filepath.WalkDir(base, func(diskPath string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			if d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
				return nil
			}
			checked++
			rel, _ := filepath.Rel(s.root, diskPath)
			rel = filepath.ToSlash(rel)
			info, err := d.Info()
			if err != nil {
				findings = append(findings, LintFinding{Path: rel, Severity: "error", Message: err.Error()})
				return nil
			}
			if info.Size() == 0 {
				findings = append(findings, LintFinding{Path: rel, Severity: "warning", Message: "entry is empty"})
				return nil
			}
			if info.Size() > MaxEntryBytes {
				findings = append(findings, LintFinding{Path: rel, Severity: "error", Message: "entry exceeds max size limit"})
				return nil
			}
			if sub == "cards" {
				data, readErr := os.ReadFile(diskPath)
				if readErr != nil {
					findings = append(findings, LintFinding{Path: rel, Severity: "error", Message: readErr.Error()})
					return nil
				}
				if _, _, parseErr := splitFrontmatter(string(data)); parseErr != nil {
					findings = append(findings, LintFinding{Path: rel, Severity: "error", Message: "invalid YAML frontmatter: " + parseErr.Error()})
				}
			}
			return nil
		})
		if err != nil {
			return nil, checked, err
		}
	}
	if len(findings) > maxFindings {
		findings = findings[:maxFindings]
	}
	return findings, checked, nil
}

// Stats 返回本地 Recall 记忆库的统计信息。
func (s *Store) Stats() (map[string]any, error) {
	docs, err := s.walkEntries(KindMarkdown, "")
	if err != nil {
		return nil, err
	}
	cards, err := s.walkEntries(KindCard, "")
	if err != nil {
		return nil, err
	}
	totalBytes := 0
	for _, e := range docs {
		totalBytes += e.SizeBytes
	}
	for _, e := range cards {
		totalBytes += e.SizeBytes
	}
	return map[string]any{
		"store_dir":      s.root,
		"markdown_count": len(docs),
		"card_count":     len(cards),
		"total_count":    len(docs) + len(cards),
		"total_bytes":    totalBytes,
	}, nil
}

// WriteInput 封装本地记忆写入操作。
type WriteInput struct {
	Target          Kind
	Action          string // create | replace | append | patch | update_fact | delete
	Path            string
	Content         string
	Old             string
	New             string
	Meta            CardMeta
	Facts           map[string]string
	Overwrite       bool
	DryRun          bool
	AppendIfMissing bool
}

// WriteResult 返回写入或预览结果。
type WriteResult struct {
	Action    string `json:"action"`
	Path      string `json:"path"`
	Kind      Kind   `json:"kind"`
	Changed   bool   `json:"changed"`
	DryRun    bool   `json:"dry_run"`
	SizeBytes int    `json:"size_bytes"`
	Preview   string `json:"preview,omitempty"`
}

// Write 执行原子本地写入、修改或删除。
func (s *Store) Write(in WriteInput) (WriteResult, error) {
	action := strings.ToLower(strings.TrimSpace(in.Action))
	if action == "" {
		return WriteResult{}, errors.New("write action is required")
	}
	rel, kind, err := NormalizePath(in.Path, in.Target)
	if err != nil {
		return WriteResult{}, err
	}
	diskPath, err := s.resolveDiskPath(rel)
	if err != nil {
		return WriteResult{}, err
	}

	existingData, statErr := os.ReadFile(diskPath)
	exists := statErr == nil
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return WriteResult{}, statErr
	}

	if action == "delete" {
		if !exists {
			return WriteResult{Action: action, Path: rel, Kind: kind, Changed: false, DryRun: in.DryRun}, nil
		}
		if !in.DryRun {
			if err := os.Remove(diskPath); err != nil {
				return WriteResult{}, err
			}
		}
		return WriteResult{Action: action, Path: rel, Kind: kind, Changed: true, DryRun: in.DryRun}, nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	var nextText string

	switch action {
	case "create":
		if exists && !in.Overwrite {
			return WriteResult{}, fmt.Errorf("recall entry already exists: %s (set overwrite=true or use replace)", rel)
		}
		nextText, err = renderNewEntry(kind, in.Meta, in.Content, in.Facts, now)
		if err != nil {
			return WriteResult{}, err
		}
	case "replace":
		nextText, err = renderNewEntry(kind, in.Meta, in.Content, in.Facts, now)
		if err != nil {
			return WriteResult{}, err
		}
	case "append":
		if !exists {
			if !in.AppendIfMissing {
				return WriteResult{}, fmt.Errorf("recall entry not found for append: %s", rel)
			}
			nextText, err = renderNewEntry(kind, in.Meta, in.Content, in.Facts, now)
			if err != nil {
				return WriteResult{}, err
			}
		} else {
			base := strings.TrimRight(string(existingData), "\n")
			nextText = base + "\n\n" + strings.TrimSpace(in.Content) + "\n"
		}
	case "patch":
		if !exists {
			return WriteResult{}, fmt.Errorf("recall entry not found for patch: %s", rel)
		}
		if in.Old == "" {
			return WriteResult{}, errors.New("patch requires non-empty old text")
		}
		current := string(existingData)
		if !strings.Contains(current, in.Old) {
			return WriteResult{}, errors.New("old text not found in recall entry")
		}
		nextText = strings.Replace(current, in.Old, in.New, 1)
	case "update_fact":
		if kind != KindCard {
			return WriteResult{}, errors.New("update_fact is only supported for card entries")
		}
		var meta CardMeta
		body := ""
		if exists {
			parsedMeta, parsedBody, parseErr := splitFrontmatter(string(existingData))
			if parseErr == nil && parsedMeta != nil {
				meta = *parsedMeta
			}
			body = parsedBody
		}
		mergeCardMeta(&meta, in.Meta)
		if meta.Facts == nil {
			meta.Facts = map[string]string{}
		}
		for k, v := range in.Facts {
			key := strings.TrimSpace(k)
			if key == "" {
				continue
			}
			meta.Facts[key] = v
		}
		meta.UpdatedAt = now
		if strings.TrimSpace(in.Content) != "" {
			body = in.Content
		}
		nextText, err = encodeCard(meta, body)
		if err != nil {
			return WriteResult{}, err
		}
	default:
		return WriteResult{}, fmt.Errorf("unsupported recall write action: %q", action)
	}

	if len(nextText) > MaxEntryBytes {
		return WriteResult{}, fmt.Errorf("recall entry exceeds %d bytes", MaxEntryBytes)
	}
	changed := !exists || string(existingData) != nextText
	if !in.DryRun && changed {
		if err := os.MkdirAll(filepath.Dir(diskPath), 0o700); err != nil {
			return WriteResult{}, err
		}
		if err := atomicfile.Write(diskPath, []byte(nextText), 0o600); err != nil {
			return WriteResult{}, err
		}
	}
	preview := nextText
	if len(preview) > 800 {
		preview = preview[:800] + "\n... (truncated)"
	}
	return WriteResult{
		Action:    action,
		Path:      rel,
		Kind:      kind,
		Changed:   changed,
		DryRun:    in.DryRun,
		SizeBytes: len(nextText),
		Preview:   preview,
	}, nil
}

func (s *Store) walkEntries(kind Kind, prefix string) ([]Entry, error) {
	normalizedPrefix := strings.TrimLeft(strings.TrimSpace(strings.ReplaceAll(prefix, "\\", "/")), "/")
	subDirs := []struct {
		dir  string
		kind Kind
	}{
		{dir: "docs", kind: KindMarkdown},
		{dir: "cards", kind: KindCard},
	}
	entries := []Entry{}
	for _, item := range subDirs {
		if kind != KindAll && kind != "" && item.kind != kind {
			continue
		}
		base := filepath.Join(s.root, item.dir)
		_ = filepath.WalkDir(base, func(diskPath string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(strings.ToLower(d.Name()), ".md") {
				return nil
			}
			rel, relErr := filepath.Rel(s.root, diskPath)
			if relErr != nil {
				return nil
			}
			rel = filepath.ToSlash(rel)
			if normalizedPrefix != "" && !strings.HasPrefix(rel, normalizedPrefix) {
				return nil
			}
			info, statErr := d.Info()
			if statErr != nil || info.Mode()&os.ModeSymlink != 0 || info.Size() > MaxEntryBytes {
				return nil
			}
			data, readErr := os.ReadFile(diskPath)
			if readErr != nil {
				return nil
			}
			entries = append(entries, parseEntry(rel, item.kind, data, info.ModTime().UTC(), false))
			return nil
		})
	}
	return entries, nil
}

func renderNewEntry(kind Kind, meta CardMeta, content string, facts map[string]string, now string) (string, error) {
	if kind == KindCard {
		if len(facts) > 0 {
			if meta.Facts == nil {
				meta.Facts = map[string]string{}
			}
			for k, v := range facts {
				meta.Facts[k] = v
			}
		}
		meta.UpdatedAt = now
		if meta.Status == "" {
			meta.Status = "active"
		}
		return encodeCard(meta, content)
	}
	text := strings.TrimSpace(content)
	if meta.Title != "" && !strings.HasPrefix(text, "# ") {
		text = "# " + meta.Title + "\n\n" + text
	}
	return text + "\n", nil
}

func mergeCardMeta(dst *CardMeta, src CardMeta) {
	if src.Title != "" {
		dst.Title = src.Title
	}
	if src.Summary != "" {
		dst.Summary = src.Summary
	}
	if src.Type != "" {
		dst.Type = src.Type
	}
	if src.Scope != "" {
		dst.Scope = src.Scope
	}
	if src.Project != "" {
		dst.Project = src.Project
	}
	if src.Source != "" {
		dst.Source = src.Source
	}
	if src.Confidence != "" {
		dst.Confidence = src.Confidence
	}
	if src.Status != "" {
		dst.Status = src.Status
	}
	if len(src.Tags) > 0 {
		dst.Tags = append([]string(nil), src.Tags...)
	}
}

func encodeCard(meta CardMeta, body string) (string, error) {
	var buf bytes.Buffer
	buf.WriteString("---\n")
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(meta); err != nil {
		return "", err
	}
	_ = enc.Close()
	buf.WriteString("---\n")
	trimmed := strings.TrimSpace(body)
	if trimmed != "" {
		buf.WriteString("\n")
		buf.WriteString(trimmed)
		buf.WriteString("\n")
	}
	return buf.String(), nil
}

func splitFrontmatter(raw string) (*CardMeta, string, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return nil, raw, nil
	}
	rest := normalized[4:]
	idx := strings.Index(rest, "\n---\n")
	if idx < 0 {
		if strings.HasSuffix(rest, "\n---") {
			idx = len(rest) - 4
		} else {
			return nil, raw, errors.New("unterminated frontmatter block")
		}
	}
	yamlPart := rest[:idx]
	body := ""
	if idx+5 <= len(rest) {
		body = strings.TrimLeft(rest[idx+5:], "\n")
	}
	var meta CardMeta
	if err := yaml.Unmarshal([]byte(yamlPart), &meta); err != nil {
		return nil, raw, err
	}
	return &meta, body, nil
}

func parseEntry(rel string, kind Kind, data []byte, modTime time.Time, includeRaw bool) Entry {
	raw := string(data)
	entry := Entry{
		Path:      rel,
		Kind:      kind,
		Content:   raw,
		SizeBytes: len(data),
		UpdatedAt: modTime.Format(time.RFC3339),
	}
	if includeRaw {
		entry.Raw = raw
	}
	if meta, body, err := splitFrontmatter(raw); err == nil && meta != nil {
		entry.Meta = meta
		entry.Title = meta.Title
		entry.Summary = meta.Summary
		entry.Content = body
		if meta.UpdatedAt != "" {
			entry.UpdatedAt = meta.UpdatedAt
		}
	}
	if entry.Title == "" {
		entry.Title = extractMarkdownHeading(entry.Content)
	}
	return entry
}

func extractMarkdownHeading(content string) string {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
		}
	}
	return ""
}

func tokenizeQuery(query string) []string {
	fields := strings.Fields(strings.ToLower(query))
	seen := make(map[string]struct{}, len(fields))
	tokens := make([]string, 0, len(fields))
	for _, f := range fields {
		cleaned := strings.Trim(f, ",.;:!?\"'()[]{}")
		if cleaned == "" {
			continue
		}
		if _, ok := seen[cleaned]; !ok {
			seen[cleaned] = struct{}{}
			tokens = append(tokens, cleaned)
		}
	}
	return tokens
}

func scoreEntry(entry Entry, lowerQuery string, tokens []string) (int, string) {
	lowerTitle := strings.ToLower(entry.Title)
	lowerSummary := strings.ToLower(entry.Summary)
	lowerPath := strings.ToLower(entry.Path)
	lowerContent := strings.ToLower(entry.Content)
	var factsText strings.Builder
	var tagsText strings.Builder
	if entry.Meta != nil {
		for _, tag := range entry.Meta.Tags {
			tagsText.WriteString(strings.ToLower(tag))
			tagsText.WriteByte(' ')
		}
		for k, v := range entry.Meta.Facts {
			factsText.WriteString(strings.ToLower(k))
			factsText.WriteByte(' ')
			factsText.WriteString(strings.ToLower(v))
			factsText.WriteByte(' ')
		}
	}
	lowerTags := tagsText.String()
	lowerFacts := factsText.String()

	score := 0
	if strings.Contains(lowerTitle, lowerQuery) {
		score += 40
	}
	if strings.Contains(lowerPath, lowerQuery) {
		score += 20
	}
	if strings.Contains(lowerContent, lowerQuery) {
		score += 25
	}
	for _, tok := range tokens {
		if strings.Contains(lowerTitle, tok) {
			score += 15
		}
		if strings.Contains(lowerTags, tok) {
			score += 12
		}
		if strings.Contains(lowerSummary, tok) {
			score += 10
		}
		if strings.Contains(lowerFacts, tok) {
			score += 10
		}
		if strings.Contains(lowerPath, tok) {
			score += 8
		}
		if count := strings.Count(lowerContent, tok); count > 0 {
			if count > 5 {
				count = 5
			}
			score += count * 4
		}
	}
	if score == 0 {
		return 0, ""
	}
	return score, buildSnippet(entry.Content, tokens, lowerQuery)
}

func buildSnippet(content string, tokens []string, lowerQuery string) string {
	clean := strings.TrimSpace(strings.ReplaceAll(content, "\r\n", "\n"))
	if clean == "" {
		return ""
	}
	lower := strings.ToLower(clean)
	pos := strings.Index(lower, lowerQuery)
	if pos < 0 {
		for _, tok := range tokens {
			if idx := strings.Index(lower, tok); idx >= 0 {
				pos = idx
				break
			}
		}
	}
	if pos < 0 {
		pos = 0
	}
	runes := []rune(clean)
	byteOffset := 0
	runePos := 0
	for i, r := range runes {
		if byteOffset >= pos {
			runePos = i
			break
		}
		byteOffset += len(string(r))
	}
	start := runePos - 40
	if start < 0 {
		start = 0
	}
	end := start + 180
	if end > len(runes) {
		end = len(runes)
	}
	snippet := strings.ReplaceAll(string(runes[start:end]), "\n", " ")
	if start > 0 {
		snippet = "..." + snippet
	}
	if end < len(runes) {
		snippet = snippet + "..."
	}
	return snippet
}
