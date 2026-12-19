//go:build !windows

package subscriptions_test

import (
	"os"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestStoreListDoesNotWaitForWriteLock(t *testing.T) {
	store, path := newTestStore(t)
	sub := testSubscription("sub_1", "某剧", time.Now())
	if err := store.Put(sub); err != nil {
		t.Fatalf("Put: %v", err)
	}
	lock, err := os.OpenFile(path+".lock", os.O_RDWR, 0o600)
	if err != nil {
		t.Fatalf("open lock file: %v", err)
	}
	defer func() {
		_ = unix.Flock(int(lock.Fd()), unix.LOCK_UN)
		_ = lock.Close()
	}()
	if err := unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatalf("flock: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := store.List()
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("List while the write lock is held: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("List waited for the subscriptions file lock")
	}
}
