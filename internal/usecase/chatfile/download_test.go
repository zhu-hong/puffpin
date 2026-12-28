package chatfile

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeRemoteCall struct {
	status  int
	start   int64
	total   int64
	body    string
	bodyErr error
	err     error
}

type failAfterReader struct {
	data string
	err  error
	done bool
}

func (r *failAfterReader) Read(p []byte) (int, error) {
	if r.done {
		return 0, r.err
	}
	r.done = true
	n := copy(p, r.data)
	return n, nil
}

func (r *failAfterReader) Close() error { return nil }

type fakeDownloadSource struct {
	mu        sync.Mutex
	calls     []fakeRemoteCall
	offsets   []int64
	block     bool
	started   chan struct{}
	startOnce sync.Once
}

func (f *fakeDownloadSource) Get(ctx context.Context, rawURL string, offset int64) (RemoteFile, error) {
	if f.block {
		f.startOnce.Do(func() { close(f.started) })
		<-ctx.Done()
		return RemoteFile{}, ctx.Err()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.offsets = append(f.offsets, offset)
	if len(f.calls) == 0 {
		return RemoteFile{}, errors.New("no scripted response")
	}
	call := f.calls[0]
	f.calls = f.calls[1:]
	if call.err != nil {
		return RemoteFile{}, call.err
	}
	var body io.ReadCloser
	if call.bodyErr != nil {
		body = &failAfterReader{data: call.body, err: call.bodyErr}
	} else {
		body = io.NopCloser(strings.NewReader(call.body))
	}
	return RemoteFile{Status: call.status, Start: call.start, Total: call.total, Body: body}, nil
}

type fakeSink struct {
	mu            sync.Mutex
	parts         map[string][]byte
	finals        map[string][]byte
	opened        []bool
	sources       map[string]string
	commitStarted chan struct{}
	commitRelease chan struct{}
}

func newFakeSink() *fakeSink {
	return &fakeSink{
		parts:   make(map[string][]byte),
		finals:  make(map[string][]byte),
		sources: make(map[string]string),
	}
}

// seed 预置一份属于 rawURL 的 .part 内容。
func (s *fakeSink) seed(savePath, rawURL, content string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.parts[savePath] = []byte(content)
	s.sources[savePath] = rawURL
}

func (s *fakeSink) PartSize(savePath, rawURL string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sources[savePath] != rawURL {
		return 0, nil
	}
	return int64(len(s.parts[savePath])), nil
}

func (s *fakeSink) OpenPart(savePath, rawURL string, appendMode bool) (PartFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if appendMode && s.sources[savePath] != rawURL {
		return nil, errors.New("part belongs to another source")
	}
	s.opened = append(s.opened, appendMode)
	if !appendMode {
		s.parts[savePath] = nil
	}
	s.sources[savePath] = rawURL
	return &fakePart{sink: s, path: savePath}, nil
}

func (s *fakeSink) DiscardPart(savePath, rawURL string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sources[savePath] != rawURL {
		return nil
	}
	delete(s.parts, savePath)
	delete(s.sources, savePath)
	return nil
}

type fakePart struct {
	sink *fakeSink
	path string
}

func (p *fakePart) Write(data []byte) (int, error) {
	p.sink.mu.Lock()
	defer p.sink.mu.Unlock()
	p.sink.parts[p.path] = append(p.sink.parts[p.path], data...)
	return len(data), nil
}

func (p *fakePart) Close() error { return nil }

func (p *fakePart) Commit() error {
	if p.sink.commitStarted != nil {
		p.sink.commitStarted <- struct{}{}
		if p.sink.commitRelease != nil {
			<-p.sink.commitRelease
		}
	}
	p.sink.mu.Lock()
	defer p.sink.mu.Unlock()
	p.sink.finals[p.path] = append([]byte(nil), p.sink.parts[p.path]...)
	delete(p.sink.parts, p.path)
	return nil
}

type downloadEvents struct {
	mu     sync.Mutex
	events []Download
	done   chan Download
}

func newDownloadEvents() *downloadEvents {
	return &downloadEvents{done: make(chan Download, 4)}
}

func (e *downloadEvents) listen(download Download) {
	e.mu.Lock()
	e.events = append(e.events, download)
	e.mu.Unlock()
	if download.State != DownloadStateDownloading {
		select {
		case e.done <- download:
		default:
		}
	}
}

func (e *downloadEvents) all() []Download {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]Download, len(e.events))
	copy(out, e.events)
	return out
}

func waitFinal(t *testing.T, events *downloadEvents) Download {
	t.Helper()
	select {
	case download := <-events.done:
		return download
	case <-time.After(3 * time.Second):
		t.Fatal("download did not finish")
		return Download{}
	}
}

func TestDownloaderFreshDownload(t *testing.T) {
	source := &fakeDownloadSource{calls: []fakeRemoteCall{{status: 200, start: 0, total: 5, body: "hello"}}}
	sink := newFakeSink()
	downloader := NewDownloader(source, sink)
	events := newDownloadEvents()
	downloader.SetListener(events.listen)
	defer downloader.Close()

	id, err := downloader.Start("http://192.168.1.10:12138/api/chat/files/abc/content", "/tmp/out.bin")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !ValidID(id) {
		t.Fatalf("task id = %q", id)
	}
	final := waitFinal(t, events)
	if final.State != DownloadStateDone || final.TaskID != id || final.Path != "/tmp/out.bin" {
		t.Fatalf("final = %+v", final)
	}
	if final.Received != 5 || final.Total != 5 {
		t.Fatalf("progress = %d/%d", final.Received, final.Total)
	}
	if string(sink.finals["/tmp/out.bin"]) != "hello" {
		t.Fatalf("final content = %q", sink.finals["/tmp/out.bin"])
	}
	if len(sink.parts) != 0 {
		t.Fatalf("part files left behind: %v", sink.parts)
	}
	if len(source.offsets) != 1 || source.offsets[0] != 0 {
		t.Fatalf("offsets = %v", source.offsets)
	}
	states := map[DownloadState]bool{}
	for _, event := range events.all() {
		states[event.State] = true
	}
	if !states[DownloadStateDownloading] || !states[DownloadStateDone] {
		t.Fatalf("events = %+v", events.all())
	}
}

func TestDownloaderResumesFromPart(t *testing.T) {
	source := &fakeDownloadSource{calls: []fakeRemoteCall{{status: 206, start: 3, total: 5, body: "lo"}}}
	sink := newFakeSink()
	sink.seed("/tmp/out.bin", "http://example.test/file", "hel")
	downloader := NewDownloader(source, sink)
	events := newDownloadEvents()
	downloader.SetListener(events.listen)
	defer downloader.Close()

	if _, err := downloader.Start("http://example.test/file", "/tmp/out.bin"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	final := waitFinal(t, events)
	if final.State != DownloadStateDone || final.Received != 5 {
		t.Fatalf("final = %+v", final)
	}
	if string(sink.finals["/tmp/out.bin"]) != "hello" {
		t.Fatalf("final content = %q", sink.finals["/tmp/out.bin"])
	}
	if len(source.offsets) != 1 || source.offsets[0] != 3 {
		t.Fatalf("offsets = %v", source.offsets)
	}
	if len(sink.opened) != 1 || !sink.opened[0] {
		t.Fatalf("opened append flags = %v", sink.opened)
	}
}

func TestDownloaderRewritesWhenRangeIgnored(t *testing.T) {
	source := &fakeDownloadSource{calls: []fakeRemoteCall{{status: 200, start: 0, total: 5, body: "hello"}}}
	sink := newFakeSink()
	sink.seed("/tmp/out.bin", "http://example.test/file", "hel")
	downloader := NewDownloader(source, sink)
	events := newDownloadEvents()
	downloader.SetListener(events.listen)
	defer downloader.Close()

	if _, err := downloader.Start("http://example.test/file", "/tmp/out.bin"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitFinal(t, events)
	if string(sink.finals["/tmp/out.bin"]) != "hello" {
		t.Fatalf("final content = %q", sink.finals["/tmp/out.bin"])
	}
	if len(sink.opened) != 1 || sink.opened[0] {
		t.Fatalf("opened append flags = %v", sink.opened)
	}
}

func TestDownloaderFinishesWhenPartAlreadyComplete(t *testing.T) {
	source := &fakeDownloadSource{calls: []fakeRemoteCall{{status: 416, start: -1, total: 3, body: "{}"}}}
	sink := newFakeSink()
	sink.seed("/tmp/out.bin", "http://example.test/file", "hel")
	downloader := NewDownloader(source, sink)
	events := newDownloadEvents()
	downloader.SetListener(events.listen)
	defer downloader.Close()

	if _, err := downloader.Start("http://example.test/file", "/tmp/out.bin"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	final := waitFinal(t, events)
	if final.State != DownloadStateDone || final.Received != 3 {
		t.Fatalf("final = %+v", final)
	}
	if string(sink.finals["/tmp/out.bin"]) != "hel" {
		t.Fatalf("final content = %q", sink.finals["/tmp/out.bin"])
	}
	if len(source.offsets) != 1 || source.offsets[0] != 3 {
		t.Fatalf("offsets = %v", source.offsets)
	}
}

func TestDownloaderRestartsWhenPartIsLongerThanRemote(t *testing.T) {
	source := &fakeDownloadSource{calls: []fakeRemoteCall{
		{status: 416, start: -1, total: 5, body: "{}"},
		{status: 200, start: 0, total: 5, body: "hello"},
	}}
	sink := newFakeSink()
	sink.seed("/tmp/out.bin", "http://example.test/file", "hello!!")
	downloader := NewDownloader(source, sink)
	events := newDownloadEvents()
	downloader.SetListener(events.listen)
	defer downloader.Close()

	if _, err := downloader.Start("http://example.test/file", "/tmp/out.bin"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	final := waitFinal(t, events)
	if final.State != DownloadStateDone {
		t.Fatalf("final = %+v", final)
	}
	if string(sink.finals["/tmp/out.bin"]) != "hello" {
		t.Fatalf("final content = %q", sink.finals["/tmp/out.bin"])
	}
	if len(source.offsets) != 2 || source.offsets[0] != 7 || source.offsets[1] != 0 {
		t.Fatalf("offsets = %v", source.offsets)
	}
}

func TestDownloaderFailureKeepsPart(t *testing.T) {
	source := &fakeDownloadSource{calls: []fakeRemoteCall{{status: 200, start: 0, total: 5, body: "he", bodyErr: errors.New("boom")}}}
	sink := newFakeSink()
	downloader := NewDownloader(source, sink)
	events := newDownloadEvents()
	downloader.SetListener(events.listen)
	defer downloader.Close()

	if _, err := downloader.Start("http://example.test/file", "/tmp/out.bin"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	final := waitFinal(t, events)
	if final.State != DownloadStateFailed || final.Path != "" {
		t.Fatalf("final = %+v", final)
	}
	if !strings.Contains(final.Message, "下载中断") {
		t.Fatalf("message = %q", final.Message)
	}
	if string(sink.parts["/tmp/out.bin"]) != "he" {
		t.Fatalf("part content = %q", sink.parts["/tmp/out.bin"])
	}
	if len(sink.finals) != 0 {
		t.Fatalf("failed download wrote final files: %v", sink.finals)
	}
}

type blockingAfterDataBody struct {
	data      []byte
	ctx       context.Context
	blocked   chan struct{}
	closed    chan struct{}
	sent      bool
	once      sync.Once
	closeOnce sync.Once
}

func (b *blockingAfterDataBody) Read(p []byte) (int, error) {
	if !b.sent {
		b.sent = true
		return copy(p, b.data), nil
	}
	b.once.Do(func() { close(b.blocked) })
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}

func (b *blockingAfterDataBody) Close() error {
	b.closeOnce.Do(func() { close(b.closed) })
	return nil
}

type blockingAfterDataSource struct {
	data    string
	blocked chan struct{}
	closed  chan struct{}
}

func (s *blockingAfterDataSource) Get(ctx context.Context, _ string, _ int64) (RemoteFile, error) {
	return RemoteFile{
		Status: 200,
		Start:  0,
		Total:  int64(len(s.data)),
		Body: &blockingAfterDataBody{
			data:    []byte(s.data),
			ctx:     ctx,
			blocked: s.blocked,
			closed:  s.closed,
		},
	}, nil
}

func TestDownloaderCancelMidStreamDiscardsPart(t *testing.T) {
	source := &blockingAfterDataSource{
		data:    "hello",
		blocked: make(chan struct{}),
		closed:  make(chan struct{}),
	}
	sink := newFakeSink()
	downloader := NewDownloader(source, sink)
	events := newDownloadEvents()
	downloader.SetListener(events.listen)
	defer downloader.Close()

	id, err := downloader.Start("http://example.test/file", "/tmp/cancel.bin")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	select {
	case <-source.blocked:
	case <-time.After(3 * time.Second):
		t.Fatal("download never wrote the first chunk")
	}
	if !downloader.Cancel(id) {
		t.Fatal("Cancel returned false for an active task")
	}
	final := waitFinal(t, events)
	if final.State != DownloadStateCancelled || final.Message != "" || final.Path != "" {
		t.Fatalf("final = %+v, want cancelled without message or path", final)
	}
	select {
	case <-source.closed:
	case <-time.After(3 * time.Second):
		t.Fatal("response body was not closed")
	}
	sink.mu.Lock()
	_, hasPart := sink.parts["/tmp/cancel.bin"]
	_, hasFinal := sink.finals["/tmp/cancel.bin"]
	sink.mu.Unlock()
	if hasPart || hasFinal {
		t.Fatalf("cancelled download left part=%v final=%v", hasPart, hasFinal)
	}
	for _, event := range events.all() {
		if event.State == DownloadStateFailed {
			t.Fatalf("cancelled download emitted failed event: %+v", event)
		}
	}
}

func TestDownloaderCancelDuringCommitKeepsFinal(t *testing.T) {
	source := &fakeDownloadSource{calls: []fakeRemoteCall{{status: 200, start: 0, total: 5, body: "hello"}}}
	sink := newFakeSink()
	sink.commitStarted = make(chan struct{})
	sink.commitRelease = make(chan struct{})
	downloader := NewDownloader(source, sink)
	events := newDownloadEvents()
	downloader.SetListener(events.listen)
	defer downloader.Close()
	released := false
	defer func() {
		if !released {
			close(sink.commitRelease)
		}
	}()

	id, err := downloader.Start("http://example.test/file", "/tmp/out.bin")
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	select {
	case <-sink.commitStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("download never reached Commit")
	}
	if downloader.Cancel(id) {
		close(sink.commitRelease)
		released = true
		t.Fatal("Cancel accepted a task that already started committing")
	}
	close(sink.commitRelease)
	released = true
	final := waitFinal(t, events)
	if final.State != DownloadStateDone || final.Path != "/tmp/out.bin" {
		t.Fatalf("final = %+v, want done", final)
	}
	if string(sink.finals["/tmp/out.bin"]) != "hello" {
		t.Fatalf("final content = %q", sink.finals["/tmp/out.bin"])
	}
	for _, event := range events.all() {
		if event.State == DownloadStateCancelled {
			t.Fatalf("completed download emitted cancelled event: %+v", event)
		}
	}
}

func TestDownloaderStatusErrors(t *testing.T) {
	cases := []struct {
		status int
		want   string
	}{
		{404, "文件已不存在"},
		{410, "发送方文件已失效"},
		{500, "HTTP 500"},
	}
	for _, tc := range cases {
		source := &fakeDownloadSource{calls: []fakeRemoteCall{{status: tc.status}}}
		sink := newFakeSink()
		downloader := NewDownloader(source, sink)
		events := newDownloadEvents()
		downloader.SetListener(events.listen)
		if _, err := downloader.Start("http://example.test/file", "/tmp/out.bin"); err != nil {
			t.Fatalf("Start: %v", err)
		}
		final := waitFinal(t, events)
		downloader.Close()
		if final.State != DownloadStateFailed || !strings.Contains(final.Message, tc.want) {
			t.Errorf("status %d final = %+v, want message containing %q", tc.status, final, tc.want)
		}
	}
}

func TestDownloaderValidatesInput(t *testing.T) {
	downloader := NewDownloader(&fakeDownloadSource{}, newFakeSink())
	defer downloader.Close()
	if _, err := downloader.Start("ftp://example.test/file", "/tmp/out.bin"); !errors.Is(err, ErrBadURL) {
		t.Fatalf("ftp url = %v, want ErrBadURL", err)
	}
	if _, err := downloader.Start("/relative", "/tmp/out.bin"); !errors.Is(err, ErrBadURL) {
		t.Fatalf("relative url = %v, want ErrBadURL", err)
	}
	if _, err := downloader.Start("http://example.test/file", "  "); !errors.Is(err, ErrBadRequest) {
		t.Fatalf("empty path = %v, want ErrBadRequest", err)
	}
}

func TestSnapshotBeforeResponseAndAfterCancel(t *testing.T) {
	source := &fakeDownloadSource{block: true, started: make(chan struct{})}
	d := NewDownloader(source, newFakeSink())
	defer d.Close()
	events := newDownloadEvents()
	d.SetListener(events.listen)
	id, err := d.Start("http://example.test/file", "/tmp/test.zip")
	if err != nil {
		t.Fatal(err)
	}
	<-source.started
	items := d.Snapshot()
	if len(items) != 1 || items[0].TaskID != id || items[0].Name != "test.zip" || items[0].State != DownloadStateDownloading {
		t.Fatalf("等待响应时无法恢复：%+v", items)
	}
	if !d.Cancel(id) {
		t.Fatal("恢复后的任务无法取消")
	}
	final := waitFinal(t, events)
	if final.State != DownloadStateCancelled || final.Sequence <= items[0].Sequence || len(d.Snapshot()) != 0 {
		t.Fatalf("取消后仍有残留：%+v %+v", final, d.Snapshot())
	}
}

func TestSnapshotRecentDownloads(t *testing.T) {
	source := &fakeDownloadSource{calls: []fakeRemoteCall{{status: 200, total: 2, body: "ok"}}}
	d := NewDownloader(source, newFakeSink())
	defer d.Close()
	events := newDownloadEvents()
	d.SetListener(events.listen)
	for i := 0; i <= recentDownloadLimit; i++ {
		url := fmt.Sprintf("http://example.test/%d", i)
		if _, err := d.Start(url, "/tmp/file"); err != nil {
			t.Fatal(err)
		}
		final := waitFinal(t, events)
		if i == 0 {
			items := d.Snapshot()
			if len(items) != 1 || items[0] != final || final.State != DownloadStateDone || final.Path != "/tmp/file" {
				t.Fatalf("完成记录未保留：%+v", items)
			}
		}
	}
	items := d.Snapshot()
	if len(items) != recentDownloadLimit || items[0].URL != "http://example.test/1" || items[0].State != DownloadStateFailed {
		t.Fatalf("最近记录没有按完成顺序淘汰：%+v", items)
	}
	if _, err := d.Start(items[0].URL, "/tmp/retry"); err != nil {
		t.Fatal(err)
	}
	retry := waitFinal(t, events)
	items = d.Snapshot()
	if len(items) != recentDownloadLimit || items[0].URL != "http://example.test/2" || items[len(items)-1] != retry {
		t.Fatalf("重试记录未替换：%+v", items)
	}
}

func TestDownloaderRejectsStartAfterStop(t *testing.T) {
	sink := newFakeSink()
	const url = "http://example.test/file"
	const path = "/tmp/out.bin"
	sink.seed(path, url, "partial")
	downloader := NewDownloader(&fakeDownloadSource{}, sink)
	downloader.Stop()
	defer downloader.Close()
	if id, err := downloader.Start(url, path); id != "" || !errors.Is(err, context.Canceled) {
		t.Fatalf("退出期间不应接受下载：id=%s err=%v", id, err)
	}
	if size, err := sink.PartSize(path, url); err != nil || size != 7 {
		t.Fatalf("未保留断点：size=%d err=%v", size, err)
	}
}

func TestDownloaderCloseCancels(t *testing.T) {
	source := &fakeDownloadSource{block: true, started: make(chan struct{})}
	sink := newFakeSink()
	downloader := NewDownloader(source, sink)
	events := newDownloadEvents()
	downloader.SetListener(events.listen)
	if _, err := downloader.Start("http://example.test/file", "/tmp/out.bin"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	select {
	case <-source.started:
	case <-time.After(3 * time.Second):
		t.Fatal("source Get was not called")
	}
	closed := make(chan struct{})
	go func() {
		downloader.Close()
		close(closed)
	}()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("Close did not wait for the task")
	}
	all := events.all()
	found := false
	for _, event := range all {
		if event.State == DownloadStateFailed && strings.Contains(event.Message, "取消") {
			found = true
		}
	}
	if !found {
		t.Fatalf("events = %+v, want a cancelled failure", all)
	}
}

func TestDownloaderIgnoresPartFromAnotherSource(t *testing.T) {
	source := &fakeDownloadSource{calls: []fakeRemoteCall{{status: 200, start: 0, total: 4, body: "BBBB"}}}
	sink := newFakeSink()
	sink.seed("/tmp/out.bin", "http://example.test/old", "AAAA")
	downloader := NewDownloader(source, sink)
	events := newDownloadEvents()
	downloader.SetListener(events.listen)
	defer downloader.Close()

	if _, err := downloader.Start("http://example.test/new", "/tmp/out.bin"); err != nil {
		t.Fatalf("Start: %v", err)
	}
	final := waitFinal(t, events)
	if final.State != DownloadStateDone {
		t.Fatalf("final = %+v", final)
	}
	if string(sink.finals["/tmp/out.bin"]) != "BBBB" {
		t.Fatalf("final content = %q", sink.finals["/tmp/out.bin"])
	}
	if len(source.offsets) != 1 || source.offsets[0] != 0 {
		t.Fatalf("offsets = %v, want a fresh request from 0", source.offsets)
	}
}

func TestDownloaderRejectsBusyPath(t *testing.T) {
	source := &fakeDownloadSource{block: true, started: make(chan struct{})}
	downloader := NewDownloader(source, newFakeSink())
	if _, err := downloader.Start("http://example.test/a", "/tmp/out.bin"); err != nil {
		t.Fatalf("first Start: %v", err)
	}
	select {
	case <-source.started:
	case <-time.After(3 * time.Second):
		t.Fatal("first download did not reach the source")
	}
	if _, err := downloader.Start("http://example.test/b", "/tmp/out.bin"); !errors.Is(err, ErrPathBusy) {
		t.Fatalf("second Start on same path = %v, want ErrPathBusy", err)
	}
	if _, err := downloader.Start("http://example.test/a", "/tmp/other.bin"); !errors.Is(err, ErrDownloadBusy) {
		t.Fatalf("同一来源不能同时下载到两个位置：%v", err)
	}
	downloader.Close()
}

func TestDownloaderReleasesPathAfterFinish(t *testing.T) {
	source := &fakeDownloadSource{calls: []fakeRemoteCall{
		{status: 200, start: 0, total: 2, body: "aa"},
		{status: 200, start: 0, total: 2, body: "bb"},
	}}
	sink := newFakeSink()
	downloader := NewDownloader(source, sink)
	events := newDownloadEvents()
	downloader.SetListener(events.listen)
	defer downloader.Close()

	if _, err := downloader.Start("http://example.test/a", "/tmp/out.bin"); err != nil {
		t.Fatalf("first Start: %v", err)
	}
	waitFinal(t, events)

	var secondErr error
	deadline := time.Now().Add(2 * time.Second)
	for {
		_, secondErr = downloader.Start("http://example.test/a", "/tmp/out.bin")
		if !errors.Is(secondErr, ErrPathBusy) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("save path was never released")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if secondErr != nil {
		t.Fatalf("second Start: %v", secondErr)
	}
	final := waitFinal(t, events)
	if final.State != DownloadStateDone || string(sink.finals["/tmp/out.bin"]) != "bb" {
		t.Fatalf("second final = %+v, content %q", final, sink.finals["/tmp/out.bin"])
	}
}
