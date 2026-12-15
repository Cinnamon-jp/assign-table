package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	lockCategoryOther        = 0
	lockCategorySharingLock  = 1
	lockCategoryAccessDenied = 2
)

// classifyLockErrno maps Windows sharing/lock/access-denied error codes independently of OS.
func classifyLockErrno(code uintptr) int {
	switch code {
	case 32, 33:
		return lockCategorySharingLock
	case 5:
		return lockCategoryAccessDenied
	default:
		return lockCategoryOther
	}
}

// Commit writes pdfBytes to pdfPath first, then backs up existing histPath to .bak
// and atomically replaces histPath with nextHist via a temporary file.
func Commit(pdfPath, histPath string, pdfBytes []byte, nextHist *History) error {
	if info, err := os.Lstat(pdfPath); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s がシンボリックリンクのため書き込みを中止しました。通常のファイルまたは削除してから再実行してください。", filepath.Base(pdfPath))
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return translatePDFWriteError(err)
	}

	pdfFile, err := os.OpenFile(pdfPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return translatePDFWriteError(err)
	}
	if _, err := pdfFile.Write(pdfBytes); err != nil {
		pdfFile.Close()
		return translatePDFWriteError(err)
	}
	if err := pdfFile.Sync(); err != nil {
		pdfFile.Close()
		return translatePDFWriteError(err)
	}
	if err := pdfFile.Close(); err != nil {
		return translatePDFWriteError(err)
	}

	if err := commitHistoryFiles(histPath, nextHist); err != nil {
		return fmt.Errorf("%s は更新されましたが、%s を保存できませんでした（%w）。ディスク空き容量やアクセス権限を確認して再実行するか、必要に応じて %s を削除してください。",
			filepath.Base(pdfPath), filepath.Base(histPath), err, filepath.Base(pdfPath))
	}
	return nil
}

func commitHistoryFiles(histPath string, nextHist *History) error {
	if existing, err := os.ReadFile(histPath); err == nil {
		bakPath := histPath + ".bak"
		if err := writeFileSynced(bakPath, existing); err != nil {
			return fmt.Errorf("バックアップ作成失敗: %w", err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("既存履歴の読み込み失敗: %w", err)
	}

	data, err := json.MarshalIndent(nextHist, "", "  ")
	if err != nil {
		return fmt.Errorf("JSON 変換失敗: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(histPath)
	tmp, err := os.CreateTemp(dir, "history.json.tmp-*")
	if err != nil {
		return fmt.Errorf("一時ファイル作成失敗: %w", err)
	}
	tmpName := tmp.Name()
	cleanupTmp := func() {
		_ = os.Remove(tmpName)
	}

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanupTmp()
		return fmt.Errorf("一時ファイル書き込み失敗: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		cleanupTmp()
		return fmt.Errorf("一時ファイル同期失敗: %w", err)
	}
	if err := tmp.Close(); err != nil {
		cleanupTmp()
		return fmt.Errorf("一時ファイルクローズ失敗: %w", err)
	}
	if err := os.Rename(tmpName, histPath); err != nil {
		cleanupTmp()
		return fmt.Errorf("履歴ファイル置換失敗: %w", err)
	}
	return nil
}

func writeFileSynced(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
