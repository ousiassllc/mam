// Package liveness tells whether a running model call is still moving (Issue #1301): the registry the tools read
// (get_job, the Shot's progress message) and the watch that replaces the fixed time limit of a cloud call. A call is
// not cut off for taking long, only for a vendor that stops answering (SilentError) or stays in the same state for
// abnormally long (StuckError). The local ComfyUI backend records its jobs here too; its own stall rule cuts them off.
package liveness

import (
	"fmt"
	"strings"
	"sync"
	"time"
)

// The sources of an Activity.
const (
	SourceCloud   = "cloud"
	SourceComfyUI = "local_comfyui"
)

// Activity is how a running call is doing, as get_job shows it.
type Activity struct {
	Source string `json:"source" jsonschema:"cloud（外部 API）か local_comfyui"`
	State  string `json:"state,omitempty" jsonschema:"プロバイダーの状態（queued・processing など）、ComfyUI では動いているノードか queued"`
	// ElapsedSeconds is the time since the call started; SinceChangeSeconds since the step or the state last moved.
	ElapsedSeconds     int  `json:"elapsed_seconds" jsonschema:"呼び出しを始めてからの経過秒"`
	SinceChangeSeconds int  `json:"since_change_seconds" jsonschema:"最後に進んだ（ステップ・状態が変わった）時刻からの秒数"`
	CheckedSecondsAgo  *int `json:"checked_seconds_ago,omitempty" jsonschema:"最後に状態を確かめられた時刻からの秒数。まだ一度も確かめていなければ省略"`
	StallInSeconds     *int `json:"stall_in_seconds,omitempty" jsonschema:"このまま変化が無い場合に、進みが止まったとして打ち切るまでの残り秒数"`
}

// Text is the Activity as the progress message of a Shot says it.
func (a Activity) Text() string {
	parts := []string{"経過 " + span(a.ElapsedSeconds)}
	if a.Source == SourceCloud {
		if a.State != "" {
			parts = append([]string{"外部 API: " + a.State}, parts...)
		}
		if a.CheckedSecondsAgo != nil {
			parts = append(parts, "状態の確認 "+span(*a.CheckedSecondsAgo)+"前")
		}
	} else {
		parts = append(parts, "最後の進み "+span(a.SinceChangeSeconds)+"前")
	}
	return strings.Join(parts, "・")
}

func span(seconds int) string {
	if seconds < 60 {
		return fmt.Sprintf("%d秒", seconds)
	}
	return fmt.Sprintf("%d分%d秒", seconds/60, seconds%60)
}

// Entry is one running call. A nil Entry ignores its methods.
type Entry struct {
	owner, source             string
	limit                     time.Duration // without a change for this long the call is cut off; 0: never
	now                       func() time.Time
	mu                        sync.Mutex
	state                     string
	started, changed, checked time.Time
}

var (
	regMu   sync.Mutex
	running = map[*Entry]struct{}{}
)

// Start records a call of owner (see live.WithOwner; "" is not listed). limit is how long it may stay unchanged and
// now the clock (nil: time.Now). End removes it.
func Start(owner, source string, limit time.Duration, now func() time.Time) *Entry {
	if now == nil {
		now = time.Now
	}
	at := now()
	e := &Entry{owner: owner, source: source, limit: limit, now: now, started: at, changed: at}
	if owner != "" {
		regMu.Lock()
		running[e] = struct{}{}
		regMu.Unlock()
	}
	return e
}

// End removes the call.
func (e *Entry) End() {
	if e == nil {
		return
	}
	regMu.Lock()
	delete(running, e)
	regMu.Unlock()
}

// Moved records progress: a sign of a step, whatever the state says.
func (e *Entry) Moved(state string) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if state != "" {
		e.state = state
	}
	e.changed = e.now()
}

// Seen records the state the server reported; only a different one counts as a change.
func (e *Entry) Seen(state string) {
	if e == nil {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if state != e.state {
		e.state, e.changed = state, e.now()
	}
}

// Checked records that the server answered about the call.
func (e *Entry) Checked() {
	if e == nil {
		return
	}
	e.mu.Lock()
	e.checked = e.now()
	e.mu.Unlock()
}

// Activity is how the call is doing now.
func (e *Entry) Activity() Activity {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.now()
	secs := func(d time.Duration) int { return int(max(0, d) / time.Second) }
	a := Activity{Source: e.source, State: e.state, ElapsedSeconds: secs(now.Sub(e.started)), SinceChangeSeconds: secs(now.Sub(e.changed))}
	if !e.checked.IsZero() {
		a.CheckedSecondsAgo = new(secs(now.Sub(e.checked)))
	}
	if e.limit > 0 {
		a.StallInSeconds = new(secs(e.limit - now.Sub(e.changed)))
	}
	return a
}

// ByOwner is the Activity of the running call of owner, nil when there is none; of several the one that moved last.
func ByOwner(owner string) *Activity {
	if owner == "" {
		return nil
	}
	regMu.Lock()
	defer regMu.Unlock()
	var best *Entry
	var bestAt time.Time
	for e := range running {
		if e.owner != owner {
			continue
		}
		e.mu.Lock()
		at := e.changed
		e.mu.Unlock()
		if best == nil || at.After(bestAt) {
			best, bestAt = e, at
		}
	}
	if best == nil {
		return nil
	}
	return new(best.Activity())
}
