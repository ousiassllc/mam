package localhttp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/agent/resilience"
	"github.com/ousiassllc/mam/backend/internal/httpclient"
)

// maxPollWait bounds one status request of a job, so that a server that holds a connection open is asked again.
const maxPollWait = 30 * time.Second

// pollWait is the deadline of one status request.
func (c *Client) pollWait() time.Duration { return min(c.Unresponsive/3, maxPollWait) }

func (c *Client) unresponsive(err error) error {
	return &localcfg.UnresponsiveError{Endpoint: c.Name, After: c.Unresponsive, Err: err}
}

// Bounded runs one request that is not repeated (the upload and the submission of a job) under the unresponsive limit: a
// request the server did not answer within it is a *localcfg.UnresponsiveError.
func (c *Client) Bounded(ctx context.Context, fn func(context.Context) error) error {
	if c.Unresponsive <= 0 {
		return fn(ctx)
	}
	rctx, cancel := context.WithTimeout(ctx, c.Unresponsive)
	defer cancel()
	err := fn(rctx)
	if err != nil && ctx.Err() == nil && errors.Is(rctx.Err(), context.DeadlineExceeded) {
		return c.unresponsive(err)
	}
	return err
}

// Repeat runs fn again while it fails with an unavailable answer, until ctx ends: the job is running at the
// endpoint already, so the deadline of the call, not a number of tries, bounds it. fn must be repeatable.
// With an Unresponsive limit, requests that fail for that long in a row end it with a *localcfg.UnresponsiveError; each
// try gets a deadline of its own through the context fn is given, and alive (may be nil) says when the server last showed
// a sign of life by other means (the job's messages on the socket).
func (c *Client) Repeat(ctx context.Context, alive func() time.Time, fn func(context.Context) error) error {
	retryAfter := func(err error) time.Duration {
		var pe *modeladapter.ProviderError
		if errors.As(err, &pe) {
			return pe.RetryAfter
		}
		return 0
	}
	backoff := resilience.Backoff{Base: c.Poll(), Max: resilience.JobRetryMaxDelay}
	if c.Unresponsive > 0 {
		backoff.Max = min(backoff.Max, c.Unresponsive/4)
		backoff.Base = min(backoff.Base, backoff.Max)
	}
	since := c.Clock()
	// left is what remains of the limit, counted from the last sign of life.
	left := func() time.Duration {
		last := since
		if alive != nil {
			if t := alive(); t.After(last) {
				last = t
			}
		}
		return c.Unresponsive - c.Clock().Sub(last)
	}
	hooks := resilience.Hooks{Unavailable: modeladapter.IsUnavailable, RetryAfter: retryAfter}
	if c.Unresponsive > 0 { // the waits and the requests end with the limit, not after it
		hooks.Sleep = func(ctx context.Context, d time.Duration) error {
			return resilience.SleepContext(ctx, min(d, max(left()-c.pollWait(), min(c.Poll(), left()))))
		}
	}
	return resilience.Repeat(ctx, backoff, hooks, func() error {
		rctx, cancel := ctx, context.CancelFunc(func() {})
		if c.Unresponsive > 0 {
			rctx, cancel = context.WithTimeout(ctx, max(min(c.pollWait(), left()), time.Millisecond))
		}
		defer cancel()
		err := fn(rctx)
		if err == nil || ctx.Err() != nil || c.Unresponsive <= 0 || !modeladapter.IsUnavailable(err) {
			return err
		}
		if left() <= 0 {
			return resilience.Final(c.unresponsive(err))
		}
		return err
	})
}

// doBounded sends a download, giving up when nothing arrives (the headers, then each part of the body) within the
// unresponsive limit; a body that keeps arriving may take as long as it needs. received is told how much of the body has arrived.
func (c *Client) doBounded(doer httpclient.Doer, req *http.Request, received func(int64)) (*http.Response, error) {
	if c.Unresponsive <= 0 {
		return doer.Do(req)
	}
	ctx, cancel := context.WithCancel(req.Context())
	timer := time.AfterFunc(c.Unresponsive, cancel)
	res, err := doer.Do(req.WithContext(ctx))
	if err != nil {
		timer.Stop()
		cancel()
		return nil, err
	}
	timer.Reset(c.Unresponsive)
	res.Body = &idleBody{ReadCloser: res.Body, timer: timer, limit: c.Unresponsive, cancel: cancel, received: received}
	return res, nil
}

// idleBody is a response body whose request is cancelled when nothing arrives for limit.
type idleBody struct {
	io.ReadCloser
	timer    *time.Timer
	limit    time.Duration
	cancel   context.CancelFunc
	received func(int64)
	got      int64
}

func (b *idleBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.timer.Reset(b.limit)
		b.got += int64(n)
		b.received(b.got)
	}
	return n, err
}

func (b *idleBody) Close() error {
	b.timer.Stop()
	err := b.ReadCloser.Close()
	b.cancel()
	return err
}
