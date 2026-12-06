package character

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// Source returns the current character definition JSON, for Live to parse.
//
// The kit does no I/O: where the roster lives (a bucket, a file, a config service) and how it
// is read belong to the caller, which wraps that read in a Source. Returning the same bytes as
// the last successful read is how "unchanged" is said; Live then skips the parse.
type Source func(ctx context.Context) ([]byte, error)

// Live holds the current roster for a long-running process and replaces it when its Source
// returns different definitions.
//
// Each roster it hands out is an ordinary *Characters and stays immutable: Reload swaps the
// pointer Live holds, never the contents of a collection already handed out. A caller that
// needs one consistent view for a whole run or request calls Current once at the start and
// keeps using that value, so the first and the last step of a run read the same seed and
// reference URLs even when a reload lands in between.
//
// A failed read or parse keeps the last good roster: a typo in the shared definition file
// must not take characters away from a running service. Only the initial load in LoadLive is
// strict, so a process never starts without a roster.
//
// Every method is safe to call on a nil receiver, and Current and Reload are safe for
// concurrent use.
type Live struct {
	current atomic.Pointer[Characters]
	source  Source

	mu   sync.Mutex // serialises Reload and guards last
	last []byte     // the bytes the current roster was parsed from
}

// NewLive returns a Live that always serves characters and never reloads. It is for a roster
// that cannot change while the process runs, such as the embedded one, so that consumers take
// a *Live either way. Reload and Watch do nothing on it.
func NewLive(characters *Characters) *Live {
	l := &Live{}
	l.current.Store(characters)
	return l
}

// LoadLive reads and parses the roster from source once and returns a Live that reloads from
// the same source on Reload and Watch.
//
// The initial load is strict: a read or parse failure is returned, because a process with no
// roster at all has nothing to fall back to.
func LoadLive(ctx context.Context, source Source) (*Live, error) {
	if source == nil {
		return nil, errors.New("character source is nil")
	}
	l := &Live{source: source}
	if _, err := l.Reload(ctx); err != nil {
		return nil, err
	}
	return l, nil
}

// Current returns the roster as of now. The returned collection never changes; call Current
// again to see a later reload. It returns nil on a nil receiver or for NewLive(nil).
func (l *Live) Current() *Characters {
	if l == nil {
		return nil
	}
	return l.current.Load()
}

// Reload reads the source once and replaces the current roster when the bytes differ from
// the ones it was parsed from. It reports whether the roster was replaced.
//
// On a read or parse failure the current roster is kept and the error is returned. The
// rejected bytes are not remembered, so a broken definition is reported again on every
// Reload until it is fixed. A Live without a source (NewLive, or a nil receiver) returns
// false and no error.
func (l *Live) Reload(ctx context.Context) (bool, error) {
	if l == nil || l.source == nil {
		return false, nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	data, err := l.source(ctx)
	if err != nil {
		return false, fmt.Errorf("failed to read character definitions: %w", err)
	}
	if l.current.Load() != nil && bytes.Equal(data, l.last) {
		return false, nil
	}
	characters, err := ParseCharacters(data)
	if err != nil {
		return false, err
	}
	l.last = bytes.Clone(data)
	l.current.Store(characters)
	return true, nil
}

// WatchOption configures Watch.
type WatchOption func(*watchConfig)

type watchConfig struct {
	onError  func(error)
	onReload func(*Characters)
}

// OnReloadError sets the function Watch calls when a Reload fails. The last good roster is
// still being served when it is called. Without it, failures are dropped silently, so a
// caller that wants to see a broken definition passes its logger here.
func OnReloadError(fn func(error)) WatchOption {
	return func(c *watchConfig) { c.onError = fn }
}

// OnReload sets the function Watch calls with the new roster after it replaced the old one.
func OnReload(fn func(*Characters)) WatchOption {
	return func(c *watchConfig) { c.onReload = fn }
}

// Watch calls Reload every interval until ctx is done, and then returns. It blocks, so run it
// in its own goroutine with the process's root context.
//
// It returns at once when interval is zero or negative, and on a Live that cannot reload
// (NewLive or a nil receiver), so a caller may start it unconditionally. The callbacks run on
// Watch's goroutine.
func (l *Live) Watch(ctx context.Context, interval time.Duration, opts ...WatchOption) {
	if l == nil || l.source == nil || interval <= 0 {
		return
	}
	var cfg watchConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		changed, err := l.Reload(ctx)
		switch {
		case err != nil:
			// A reload cut short by shutdown is not a broken roster.
			if ctx.Err() != nil {
				return
			}
			if cfg.onError != nil {
				cfg.onError(err)
			}
		case changed && cfg.onReload != nil:
			cfg.onReload(l.Current())
		}
	}
}
