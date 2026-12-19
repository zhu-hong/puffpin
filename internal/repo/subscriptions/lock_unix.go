//go:build !windows

package subscriptions

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// acquireFileLock takes an exclusive flock on lockPath. The lock belongs to
// the open file description, so the kernel releases it when the process exits
// or crashes; there is no stale-owner timeout to guess at.
func acquireFileLock(lockPath string) (func(), error) {
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open subscriptions lock: %w", err)
	}
	deadline := time.Now().Add(subscriptionLockWait)
	for {
		err = unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			break
		}
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if !errors.Is(err, unix.EWOULDBLOCK) && !errors.Is(err, unix.EAGAIN) {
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
		if err := unix.Flock(int(file.Fd()), unix.LOCK_UN); err != nil {
			slog.Warn("unlock subscriptions failed", "err", err)
		}
		if err := file.Close(); err != nil {
			slog.Warn("close subscriptions lock failed", "err", err)
		}
	}, nil
}
