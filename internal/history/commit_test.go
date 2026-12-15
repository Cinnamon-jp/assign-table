package history

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestClassifyLockErrno(t *testing.T) {
	if classifyLockErrno(32) != lockCategorySharingLock {
		t.Fatal("errno 32 must classify as sharing/lock")
	}
	if classifyLockErrno(33) != lockCategorySharingLock {
		t.Fatal("errno 33 must classify as sharing/lock")
	}
	if classifyLockErrno(5) != lockCategoryAccessDenied {
		t.Fatal("errno 5 must classify as access denied")
	}
	if classifyLockErrno(2) != lockCategoryOther {
		t.Fatal("errno 2 must classify as other")
	}
}

func TestCommitWritePDFFirstAndBackupRotation(t *testing.T) {
	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "output.pdf")
	histPath := filepath.Join(dir, "history.json")
	now := func() time.Time { return time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC) }

	h1 := (&History{SchemaVersion: 1, WindowSize: 4, NextRound: 1}).Append("round1", 1, map[int]string{101: "フロア"}, now)
	if err := Commit(pdfPath, histPath, []byte("%PDF-1.4\n1\n"), h1); err != nil {
		t.Fatalf("round1 Commit failed: %v", err)
	}
	if _, err := os.Stat(histPath + ".bak"); !os.IsNotExist(err) {
		t.Fatal(".bak should not exist on first run when history.json did not previously exist")
	}

	h1Bytes, err := os.ReadFile(histPath)
	if err != nil {
		t.Fatal(err)
	}

	h2 := h1.Append("round2", 2, map[int]string{101: "洗濯室"}, now)
	if err := Commit(pdfPath, histPath, []byte("%PDF-1.4\n2\n"), h2); err != nil {
		t.Fatalf("round2 Commit failed: %v", err)
	}

	bakBytes, err := os.ReadFile(histPath + ".bak")
	if err != nil {
		t.Fatal(err)
	}
	if string(bakBytes) != string(h1Bytes) {
		t.Fatal(".bak does not match previous history.json bytes")
	}

	// Simulate write failure on pdfPath (e.g. directory at pdfPath) -> history.json and .bak remain untouched.
	badDir := t.TempDir()
	badPDF := filepath.Join(badDir, "output.pdf")
	if err := os.Mkdir(badPDF, 0o755); err != nil {
		t.Fatal(err)
	}
	badHist := filepath.Join(badDir, "history.json")
	origHist := []byte(`{"schema_version":1,"window_size":4,"next_round":1,"rounds":[]}`)
	if err := os.WriteFile(badHist, origHist, 0o644); err != nil {
		t.Fatal(err)
	}

	err = Commit(badPDF, badHist, []byte("%PDF"), h2)
	if err == nil || !strings.Contains(err.Error(), "output.pdf") {
		t.Fatalf("expected Japanese output.pdf write error, got: %v", err)
	}
	afterHist, _ := os.ReadFile(badHist)
	if string(afterHist) != string(origHist) {
		t.Fatal("history.json was modified despite pdf write error")
	}
	if _, err := os.Stat(badHist + ".bak"); !os.IsNotExist(err) {
		t.Fatal(".bak created despite pdf write error")
	}
}

func TestCommitSymlinkRefusalAndStep3Failure(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	if err := os.WriteFile(target, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	symPDF := filepath.Join(dir, "output.pdf")
	if err := os.Symlink(target, symPDF); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	histPath := filepath.Join(dir, "history.json")
	h := &History{SchemaVersion: 1, WindowSize: 4, NextRound: 1}
	err := Commit(symPDF, histPath, []byte("%PDF"), h)
	if err == nil || !strings.Contains(err.Error(), "シンボリックリンク") {
		t.Fatalf("expected symlink refusal error, got: %v", err)
	}
	gotTarget, _ := os.ReadFile(target)
	if string(gotTarget) != "keep" {
		t.Fatal("symlink target was modified")
	}

	// Simulate Step 3 failure: pdfPath succeeds, histPath is an existing directory so Rename/ReadFile fails.
	dir2 := t.TempDir()
	pdf2 := filepath.Join(dir2, "output.pdf")
	histDir := filepath.Join(dir2, "history.json")
	if err := os.Mkdir(histDir, 0o755); err != nil {
		t.Fatal(err)
	}
	err = Commit(pdf2, histDir, []byte("%PDF-ok"), h)
	if err == nil || !strings.Contains(err.Error(), "output.pdf は更新されましたが") {
		t.Fatalf("expected partial commit error, got: %v", err)
	}
	entries, _ := filepath.Glob(filepath.Join(dir2, "history.json.tmp-*"))
	if len(entries) != 0 {
		t.Fatalf("leftover temp files found: %v", entries)
	}

	// Simulate .bak creation failure in Step 3: histPath exists as a file, but histPath+".bak" is an existing directory.
	dir3 := t.TempDir()
	pdf3 := filepath.Join(dir3, "output.pdf")
	hist3 := filepath.Join(dir3, "history.json")
	if err := os.WriteFile(hist3, []byte(`{"schema_version":1,"window_size":4,"next_round":1,"rounds":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(hist3+".bak", 0o755); err != nil {
		t.Fatal(err)
	}
	err = Commit(pdf3, hist3, []byte("%PDF-ok"), h)
	if err == nil || !strings.Contains(err.Error(), "バックアップ作成失敗") {
		t.Fatalf("expected backup creation failure, got: %v", err)
	}

	// Simulate CreateTemp failure: histPath is in a read-only directory while pdfPath is writable.
	dir4 := t.TempDir()
	roDir := filepath.Join(dir4, "ro")
	if err := os.Mkdir(roDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(roDir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(roDir, 0o755)
	pdf4 := filepath.Join(dir4, "output.pdf")
	hist4 := filepath.Join(roDir, "history.json")
	if err := Commit(pdf4, hist4, []byte("%PDF-ok"), h); err == nil {
		// Note: if running as root, chmod 0555 may still allow writes; don't fail if uid==0.
		if os.Geteuid() != 0 {
			t.Fatal("expected Commit failure when history dir is read-only")
		}
	}

	// Simulate Lstat failure when parent of pdfPath has no search permission (non-root).
	if os.Geteuid() != 0 {
		dir5 := t.TempDir()
		lockedDir := filepath.Join(dir5, "locked")
		if err := os.Mkdir(lockedDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(lockedDir, 0o000); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(lockedDir, 0o755)
		if err := Commit(filepath.Join(lockedDir, "output.pdf"), filepath.Join(dir5, "history.json"), []byte("%PDF"), h); err == nil {
			t.Fatal("expected Commit failure when pdf parent dir is inaccessible")
		}
	}

	// Simulate read-only existing .bak file failure.
	if os.Geteuid() != 0 {
		dir6 := t.TempDir()
		pdf6 := filepath.Join(dir6, "output.pdf")
		hist6 := filepath.Join(dir6, "history.json")
		if err := os.WriteFile(hist6, []byte(`{"schema_version":1,"window_size":4,"next_round":1,"rounds":[]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(hist6+".bak", []byte("ro"), 0o444); err != nil {
			t.Fatal(err)
		}
		if err := Commit(pdf6, hist6, []byte("%PDF-ok"), h); err == nil {
			t.Fatal("expected Commit failure when .bak is read-only")
		}
	}

	// Simulate Load permission error (non-ErrNotExist) and Commit on read-only pdfPath.
	if os.Geteuid() != 0 {
		dir7 := t.TempDir()
		unreadableHist := filepath.Join(dir7, "history.json")
		if err := os.WriteFile(unreadableHist, []byte(`{}`), 0o000); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(unreadableHist); err == nil {
			t.Fatal("expected Load error for unreadable history.json")
		}
		roPDF := filepath.Join(dir7, "output.pdf")
		if err := os.WriteFile(roPDF, []byte("ro"), 0o444); err != nil {
			t.Fatal(err)
		}
		if err := Commit(roPDF, unreadableHist, []byte("%PDF"), h); err == nil {
			t.Fatal("expected Commit error for read-only output.pdf")
		}
	}
}
