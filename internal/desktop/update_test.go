package desktop

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestParseSHA256Sums(t *testing.T) {
	sumWin := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	sumMac := "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
	raw := fmt.Sprintf("# comment\n%s  AgentHand-v1.0.1-windows-amd64.zip\n%s *dist/AgentHand-v1.0.1-macos-universal.zip\ninvalid line\n", sumWin, sumMac)

	got := parseSHA256Sums(raw)
	if got["AgentHand-v1.0.1-windows-amd64.zip"] != sumWin {
		t.Fatalf("unexpected windows sum: %q", got["AgentHand-v1.0.1-windows-amd64.zip"])
	}
	if got["AgentHand-v1.0.1-macos-universal.zip"] != "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" {
		t.Fatalf("unexpected macos sum: %q", got["AgentHand-v1.0.1-macos-universal.zip"])
	}
}

func TestDownloadVerifyAndExtractZipSafe(t *testing.T) {
	tmpDir := t.TempDir()
	zipPath := filepath.Join(tmpDir, "source.zip")
	createTestZip(t, zipPath, map[string]string{
		"AgentHand.exe":     "fake-binary-content",
		"sub/readme.txt":    "hello",
	})
	zipBytes, err := os.ReadFile(zipPath)
	if err != nil {
		t.Fatalf("read zip: %v", err)
	}
	sum := sha256.Sum256(zipBytes)
	sumHex := hex.EncodeToString(sum[:])

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/pkg.zip":
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(zipBytes)))
			_, _ = w.Write(zipBytes)
		case "/SHA256SUMS.txt":
			_, _ = fmt.Fprintf(w, "%s  pkg.zip\n", sumHex)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	downloadedPath := filepath.Join(tmpDir, "downloaded.zip")
	var lastBytes int64
	if err := downloadFileWithProgress(context.Background(), srv.URL+"/pkg.zip", downloadedPath, func(downloaded, _ int64) {
		lastBytes = downloaded
	}); err != nil {
		t.Fatalf("download failed: %v", err)
	}
	if lastBytes != int64(len(zipBytes)) {
		t.Fatalf("expected %d downloaded bytes, got %d", len(zipBytes), lastBytes)
	}

	if err := verifyArchiveWithReleaseChecksums(context.Background(), srv.URL+"/SHA256SUMS.txt", "pkg.zip", downloadedPath); err != nil {
		t.Fatalf("checksum verify failed: %v", err)
	}

	if err := verifyFileSHA256(downloadedPath, "0000000000000000000000000000000000000000000000000000000000000000"); err == nil {
		t.Fatalf("expected mismatched checksum to fail")
	}

	extractDir := filepath.Join(tmpDir, "extract")
	if err := extractZipSafe(downloadedPath, extractDir); err != nil {
		t.Fatalf("extract failed: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(extractDir, "AgentHand.exe"))
	if err != nil || string(data) != "fake-binary-content" {
		t.Fatalf("unexpected extracted content: %q, err=%v", string(data), err)
	}
}

func TestExtractZipSafeRejectsZipSlip(t *testing.T) {
	tmpDir := t.TempDir()
	zipPath := filepath.Join(tmpDir, "evil.zip")
	createTestZip(t, zipPath, map[string]string{
		"../escape.txt": "bad",
	})
	if err := extractZipSafe(zipPath, filepath.Join(tmpDir, "out")); err == nil {
		t.Fatalf("expected ZipSlip archive to be rejected")
	}
}

func createTestZip(t *testing.T, dest string, files map[string]string) {
	t.Helper()
	f, err := os.Create(dest)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create entry %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("write entry %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
}
