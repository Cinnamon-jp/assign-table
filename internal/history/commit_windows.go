//go:build windows

package history

import (
	"errors"
	"fmt"
	"syscall"
)

const (
	errAccessDenied     syscall.Errno = 5
	errSharingViolation syscall.Errno = 32
	errLockViolation    syscall.Errno = 33
)

func translatePDFWriteError(err error) error {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		switch classifyLockErrno(uintptr(errno)) {
		case lockCategorySharingLock:
			return errors.New("output.pdf が他のアプリで開かれています。閉じてから再実行してください。")
		case lockCategoryAccessDenied:
			return errors.New("output.pdf に書き込めません。他のアプリで開いている場合は閉じ、読み取り専用やフォルダ権限も確認してから再実行してください。")
		}
	}
	return fmt.Errorf("output.pdf に書き込めません。他のアプリで開いていないか、フォルダ権限を確認してから再実行してください。（詳細: %v）", err)
}
