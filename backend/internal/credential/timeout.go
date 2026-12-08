package credential

import (
	"errors"
	"fmt"
	"sync/atomic"
	"time"
)

// DefaultTimeout is how long a call to the OS secure storage may take before it is given up. The OS
// store answers in milliseconds; it hangs when the Linux Secret Service waits for an unlock prompt
// nobody can answer (go-keyring cannot cancel that call).
const DefaultTimeout = 5 * time.Second

// DefaultCooldown is how long Get and Has answer ErrUnavailable at once after a call of the OS secure storage ran into its
// timeout. A screen asks for the keys of many models in one render (the settings screens ask once per model): without the
// cooldown each of them waits the full timeout of a store that is stuck, and the page takes minutes instead of one timeout (#1270).
const DefaultCooldown = 30 * time.Second

// ErrUnavailable is returned when the OS secure storage did not answer within the timeout. Callers treat
// it like any other store failure (the settings screen loses only its API key panel).
var ErrUnavailable = errors.New("credential: OS secure storage did not respond in time")

// WithTimeout returns a Store that gives up on a call of inner after timeout with ErrUnavailable.
// The abandoned call keeps running in its goroutine and its result is dropped. After a timeout, Get and Has
// fail with ErrUnavailable at once for DefaultCooldown (see WithCooldown).
func WithTimeout(inner Store, timeout time.Duration) Store {
	return WithCooldown(inner, timeout, DefaultCooldown)
}

// WithCooldown is WithTimeout with the time Get and Has fail at once after a timeout: asking a store that did not answer
// again at once only starts one more call that hangs too (each leaves a goroutine behind), and a page that asks for many
// keys would wait the timeout for each. Set and Delete always ask the store: they are what a person did on purpose, for
// instance after unlocking the store. A call that is answered, whatever its result, ends the cooldown.
func WithCooldown(inner Store, timeout, cooldown time.Duration) Store {
	return &timed{inner: inner, timeout: timeout, cooldown: cooldown}
}

type timed struct {
	inner    Store
	timeout  time.Duration
	cooldown time.Duration
	// downUntil is the time (UnixNano) until which Get and Has fail without asking the store; 0 when it answered last.
	downUntil atomic.Int64
}

// call runs fn like within and keeps the cooldown: a timeout starts it, an answer ends it. When fast is set and the
// cooldown is running, fn is not called at all.
func call[T any](t *timed, fast bool, op string, fn func() (T, error)) (T, error) {
	if fast && time.Now().UnixNano() < t.downUntil.Load() {
		var zero T
		return zero, fmt.Errorf("%s: %w", op, ErrUnavailable)
	}
	v, err := within(t.timeout, op, fn)
	if errors.Is(err, ErrUnavailable) {
		t.downUntil.Store(time.Now().Add(t.cooldown).UnixNano())
	} else {
		t.downUntil.Store(0)
	}
	return v, err
}

// within runs fn and returns its result, or ErrUnavailable (wrapped with op) when it takes longer than timeout.
func within[T any](timeout time.Duration, op string, fn func() (T, error)) (T, error) {
	type result struct {
		value T
		err   error
	}
	done := make(chan result, 1) // buffered: an abandoned call must not block forever on the send
	go func() {
		v, err := fn()
		done <- result{v, err}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case r := <-done:
		return r.value, r.err
	case <-timer.C:
		var zero T
		return zero, fmt.Errorf("%s: %w", op, ErrUnavailable)
	}
}

// Set implements Store.
func (t *timed) Set(provider, apiKey string) error {
	_, err := call(t, false, fmt.Sprintf("store api key for %q", provider), func() (struct{}, error) {
		return struct{}{}, t.inner.Set(provider, apiKey)
	})
	return err
}

// Get implements Store.
func (t *timed) Get(provider string) (string, error) {
	return call(t, true, fmt.Sprintf("load api key for %q", provider), func() (string, error) {
		return t.inner.Get(provider)
	})
}

// Delete implements Store.
func (t *timed) Delete(provider string) error {
	_, err := call(t, false, fmt.Sprintf("delete api key for %q", provider), func() (struct{}, error) {
		return struct{}{}, t.inner.Delete(provider)
	})
	return err
}

// Has implements Store.
func (t *timed) Has(provider string) (bool, error) {
	return call(t, true, fmt.Sprintf("check api key for %q", provider), func() (bool, error) {
		return t.inner.Has(provider)
	})
}
