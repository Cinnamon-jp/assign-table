//go:build !windows

package history

import (
	"fmt"
)

func translatePDFWriteError(err error) error {
	return fmt.Errorf("output.pdf に書き込めません。ファイル権限や書き込み先を確認してから再実行してください。（詳細: %v）", err)
}
