package character

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	rosterOne = `[{"id":"zundamon","name":"Zundamon","visual_cues":["green hair"],"is_default":true}]`
	rosterTwo = `[{"id":"zundamon","name":"Zundamon","visual_cues":["green hair"],"is_default":true},` +
		`{"id":"metan","name":"Metan","visual_cues":["purple hair"]}]`
)

// fakeSource is a Source whose answer the test changes between reads.
type fakeSource struct {
	mu    sync.Mutex
	data  string
	err   error
	reads int
}

func (s *fakeSource) set(data string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data, s.err = data, err
}

func (s *fakeSource) read(context.Context) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reads++
	if s.err != nil {
		return nil, s.err
	}
	return []byte(s.data), nil
}

func (s *fakeSource) readCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reads
}

func mustLoadLive(t *testing.T, src *fakeSource) *Live {
	t.Helper()
	live, err := LoadLive(context.Background(), src.read)
	if err != nil {
		t.Fatalf("LoadLive() error = %v", err)
	}
	return live
}

func TestLoadLiveIsStrict(t *testing.T) {
	for name, src := range map[string]*fakeSource{
		"read failure":  {err: errors.New("bucket unreachable")},
		"parse failure": {data: `[{"id":"zundamon","name":"Zundamon","sead":1}]`},
	} {
		t.Run(name, func(t *testing.T) {
			if live, err := LoadLive(context.Background(), src.read); err == nil {
				t.Fatalf("LoadLive() = %v, want an error", live)
			}
		})
	}
	if _, err := LoadLive(context.Background(), nil); err == nil {
		t.Fatal("LoadLive(nil source) error = nil, want an error")
	}
}

func TestLiveReloadSwapsOnChange(t *testing.T) {
	src := &fakeSource{data: rosterOne}
	live := mustLoadLive(t, src)
	before := live.Current()
	if before.Len() != 1 {
		t.Fatalf("initial Len() = %d, want 1", before.Len())
	}

	src.set(rosterTwo, nil)
	changed, err := live.Reload(context.Background())
	if err != nil || !changed {
		t.Fatalf("Reload() = (%v, %v), want (true, nil)", changed, err)
	}
	if got := live.Current().Len(); got != 2 {
		t.Errorf("Len() after reload = %d, want 2", got)
	}
	// A snapshot taken before the reload is not touched by it.
	if before.Len() != 1 || before.GetCharacter("metan") != nil {
		t.Error("a snapshot taken before Reload changed")
	}
}

func TestLiveReloadKeepsLastGoodRosterOnFailure(t *testing.T) {
	src := &fakeSource{data: rosterOne}
	live := mustLoadLive(t, src)
	good := live.Current()

	for name, set := range map[string]func(){
		"read failure":  func() { src.set("", errors.New("bucket unreachable")) },
		"parse failure": func() { src.set(`[{"id":"zundamon"}]`, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			set()
			changed, err := live.Reload(context.Background())
			if err == nil || changed {
				t.Fatalf("Reload() = (%v, %v), want (false, error)", changed, err)
			}
			if live.Current() != good {
				t.Error("Current() changed after a failed reload, want the last good roster")
			}
		})
	}

	// Once the definition is fixed, the next reload picks it up.
	src.set(rosterTwo, nil)
	if changed, err := live.Reload(context.Background()); err != nil || !changed {
		t.Fatalf("Reload() after the fix = (%v, %v), want (true, nil)", changed, err)
	}
}

func TestLiveReloadSkipsIdenticalBytes(t *testing.T) {
	src := &fakeSource{data: rosterOne}
	live := mustLoadLive(t, src)
	before := live.Current()

	changed, err := live.Reload(context.Background())
	if err != nil || changed {
		t.Fatalf("Reload() = (%v, %v), want (false, nil)", changed, err)
	}
	if live.Current() != before {
		t.Error("Current() was replaced although the bytes did not change")
	}
	if got := src.readCount(); got != 2 {
		t.Errorf("source reads = %d, want 2 (the check still reads)", got)
	}
}

func TestLiveWithoutSourceNeverReloads(t *testing.T) {
	chars := mustNewCharacters(t, validList())
	live := NewLive(chars)
	if live.Current() != chars {
		t.Fatal("NewLive().Current() is not the given roster")
	}
	if changed, err := live.Reload(context.Background()); changed || err != nil {
		t.Errorf("Reload() = (%v, %v), want (false, nil)", changed, err)
	}
	done := make(chan struct{})
	go func() {
		live.Watch(context.Background(), time.Millisecond)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Watch on a Live without a source did not return")
	}
}

func TestLiveNilReceiverSafety(t *testing.T) {
	var live *Live
	if live.Current() != nil {
		t.Error("Current() on nil != nil")
	}
	if changed, err := live.Reload(context.Background()); changed || err != nil {
		t.Errorf("Reload() on nil = (%v, %v), want (false, nil)", changed, err)
	}
	live.Watch(context.Background(), time.Millisecond) // must return, not block or panic
	if NewLive(nil).Current() != nil {
		t.Error("NewLive(nil).Current() != nil")
	}
}

func TestLiveWatchReloadsReportsAndStops(t *testing.T) {
	src := &fakeSource{data: rosterOne}
	live := mustLoadLive(t, src)

	reloaded := make(chan *Characters, 16)
	failed := make(chan error, 16)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		live.Watch(ctx, time.Millisecond,
			OnReload(func(c *Characters) { reloaded <- c }),
			OnReloadError(func(err error) { failed <- err }),
		)
		close(done)
	}()

	src.set(rosterTwo, nil)
	select {
	case c := <-reloaded:
		if c.Len() != 2 {
			t.Errorf("OnReload got Len() = %d, want 2", c.Len())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Watch did not reload a changed roster")
	}

	good := live.Current()
	src.set("not json", nil)
	select {
	case err := <-failed:
		if !strings.Contains(err.Error(), "parse") {
			t.Errorf("OnReloadError got %v, want a parse error", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Watch did not report a broken roster")
	}
	if live.Current() != good {
		t.Error("Watch replaced the roster with a broken one")
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Watch did not stop when its context was cancelled")
	}
	reads := src.readCount()
	time.Sleep(20 * time.Millisecond)
	if got := src.readCount(); got != reads {
		t.Errorf("source read %d more times after Watch returned", got-reads)
	}
}
