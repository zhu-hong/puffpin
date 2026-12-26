package trackpad

import (
	"errors"
	"sync"
	"testing"
	"time"

	domaintrackpad "local/puffpin/internal/domain/trackpad"
)

type blockingClickInput struct {
	*fakeInput
	clickStarted chan struct{}
	clickRelease chan struct{}
	clickOnce    sync.Once
}

func (b *blockingClickInput) Click(button string) error {
	b.clickOnce.Do(func() { close(b.clickStarted) })
	<-b.clickRelease
	return b.fakeInput.Click(button)
}

func TestClickHoldDoesNotBlockStatus(t *testing.T) {
	input := &blockingClickInput{
		fakeInput:    &fakeInput{supported: true, trusted: true},
		clickStarted: make(chan struct{}),
		clickRelease: make(chan struct{}),
	}
	svc := New(input)
	if _, err := svc.Refresh(); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	id := joinSession(t, svc, &fakeConn{})

	clickDone := make(chan error, 1)
	go func() {
		_, err := svc.Handle(id, domaintrackpad.Command{Type: domaintrackpad.CommandClick, Button: domaintrackpad.ButtonLeft})
		clickDone <- err
	}()
	select {
	case <-input.clickStarted:
	case <-time.After(time.Second):
		t.Fatal("Click never started")
	}

	statusDone := make(chan struct{})
	go func() {
		_ = svc.Status()
		close(statusDone)
	}()
	select {
	case <-statusDone:
	case <-time.After(300 * time.Millisecond):
		close(input.clickRelease)
		<-clickDone
		t.Fatal("Status blocked while Click was holding the button")
	}

	close(input.clickRelease)
	if err := <-clickDone; err != nil {
		t.Fatalf("Click: %v", err)
	}
}

func TestReleaseAllKeepsPressedWhenMouseUpFails(t *testing.T) {
	input := &fakeInput{supported: true, trusted: true}
	svc := startService(t, input)
	id := joinSession(t, svc, &fakeConn{})

	if _, err := svc.Handle(id, domaintrackpad.Command{Type: domaintrackpad.CommandDown, Button: domaintrackpad.ButtonLeft}); err != nil {
		t.Fatalf("down: %v", err)
	}
	input.upErr = errors.New("up failed")
	if err := svc.Leave(id); err == nil {
		t.Fatal("Leave succeeded although MouseUp failed")
	}
	if !svc.pressed[domaintrackpad.ButtonLeft] {
		t.Fatal("failed MouseUp cleared the pressed record")
	}

	input.upErr = nil
	if err := svc.Close(); err != nil {
		t.Fatalf("Close retry: %v", err)
	}
	if len(input.ups) != 1 {
		t.Fatalf("MouseUp calls = %v, want one successful retry", input.ups)
	}
}
