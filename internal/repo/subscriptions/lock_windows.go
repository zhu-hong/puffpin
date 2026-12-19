//go:build windows

package subscriptions

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// acquireFileLock takes an exclusive LockFileEx range on lockPath. Windows
// releases it when the handle is closed, including when the process crashes.
func acquireFileLock(lockPath string) (func(), error) {
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open subscriptions lock: %w", err)
	}
	handle := windows.Handle(file.Fd())
	deadline := time.Now().Add(subscriptionLockWait)
	for {
		var overlapped windows.Overlapped
		err = windows.LockFileEx(
			handle,
			windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY,
			0, 1, 0, &overlapped,
		)
		if err == nil {
			break
		}
		if !errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
			_ = file.Close()
			return nil, fmt.Errorf("lock subscriptions: %w", err)
		}
		if time.Now().After(deadline) {
			_ = file.Close()
			return nil, errors.New("subscriptions file is busy")
		}
		time.Sleep(subscriptionLockPoll)
	}
	return func() {
		var overlapped windows.Overlapped
		if err := windows.UnlockFileEx(handle, 0, 1, 0, &overlapped); err != nil {
			slog.Warn("unlock subscriptions failed", "err", err)
		}
		if err := file.Close(); err != nil {
			slog.Warn("close subscriptions lock failed", "err", err)
		}
	}, nil
}
