// Package promptqueue reads the queue of a ComfyUI server and takes one prompt of ours out of it.
package promptqueue

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/ousiassllc/mam/backend/internal/agent/jobqueue"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localhttp"
	"github.com/ousiassllc/mam/backend/internal/gpugate"
)

// Queue is what GET /queue lists: the entries ([number, prompt_id, ...]) the server runs and holds back.
type Queue struct {
	Running [][]json.RawMessage `json:"queue_running"`
	Pending [][]json.RawMessage `json:"queue_pending"`
}

// Read reads GET /queue.
func Read(ctx context.Context, client *localhttp.Client) (Queue, error) {
	data, err := client.Request(ctx, http.MethodGet, "/queue", nil, nil, localhttp.MaxJSONBytes)
	if err != nil {
		return Queue{}, err
	}
	var q Queue
	if err := json.Unmarshal(data, &q); err != nil {
		return Queue{}, err
	}
	return q, nil
}

// Has reports whether a queue entry ([number, prompt_id, ...]) is the prompt.
func Has(entries [][]json.RawMessage, promptID string) bool {
	for _, e := range entries {
		var id string
		if len(e) > 1 && json.Unmarshal(e[1], &id) == nil && id == promptID {
			return true
		}
	}
	return false
}

// cancelTries bounds one cancellation: all of it takes at most cancelTries times the time of one request.
const cancelTries = 6

// shutdownCancel bounds the cancellation while mam shuts down.
const shutdownCancel = 3 * time.Second

// defaultPatience is how long a held prompt may stay for a client without an unresponsive limit.
const defaultPatience = 5 * time.Minute

// Stop cancels the prompt of an ended call, and keeps this PC's GPU (client.Hold) from the next job for as long as the server
// may still run it. With silent, the server is known not to answer: the caller is not held up by the cancellation.
func Stop(ctx context.Context, client *localhttp.Client, promptID string, silent bool) {
	shutdown := errors.Is(context.Cause(ctx), jobqueue.ErrStopped)
	if (!silent || shutdown) && Cancel(ctx, client, promptID) {
		return
	}
	switch {
	case shutdown: // the app ends: nothing starts after this
	case client.Hold != nil:
		go await(ctx, client, promptID, client.Hold(), silent)
	case silent:
		go Cancel(ctx, client, promptID)
	}
}

// await repeats the cancellation until the prompt is gone. After the patience of the client it asks for the restart of the
// server (client.OnUnresponsive: the bundled ComfyUI) and, a patience later (at once for a silent server, which was asked
// for already), lets the jobs that wait for the GPU fail instead of waiting for ever.
func await(ctx context.Context, client *localhttp.Client, promptID string, hold *gpugate.Hold, silent bool) {
	defer hold.Release()
	patience := client.Unresponsive
	if patience <= 0 {
		patience = defaultPatience
	}
	fail := 2 * patience
	if silent {
		fail = patience
	}
	start, asked, failed := time.Now(), silent, false
	for !Cancel(ctx, client, promptID) {
		age := time.Since(start)
		if !asked && age >= patience {
			asked = true
			if client.OnUnresponsive != nil {
				client.OnUnresponsive()
			}
		}
		if !failed && age >= fail {
			failed = true
			slog.Warn("ComfyUI did not confirm that the job was cancelled; generations on this GPU fail until it is gone",
				"endpoint", client.Name, "prompt_id", promptID)
			hold.Fail(&gpugate.StuckError{Endpoint: client.Name})
		}
		time.Sleep(client.Poll())
	}
}

// gone says nothing listens at the address of the server: a server that does not run holds no job.
func gone(err error) bool {
	var op *net.OpError
	return errors.As(err, &op) && op.Op == "dial" && !op.Timeout()
}

// Cancel stops the prompt, if it is still queued or running, without touching the jobs of other clients, and returns true
// once the queue no longer lists it (or the server is gone), false when that was not seen. POST /api/jobs/<id>/cancel where the
// server has it; while the queue still lists the prompt (or the server has no such route: 404, or 405 where the static
// files of its web UI own the path) it is interrupted (only when it is the running one) or deleted from the queue by its
// ID. It never sends an unscoped interrupt or a clear. ComfyUI honours an interrupt only between two steps and may
// answer slowly while a step runs, so every request has a deadline of its own and the whole thing is repeated: one
// shared deadline let a slow first request take the fallback with it, and the job kept running (#1301). It runs after
// the call's own context (ctx) ended; when a shutdown ended it (jobqueue.ErrStopped), the requests are sent once, within
// shutdownCancel, without waiting for the queue to drop the prompt.
func Cancel(ctx context.Context, client *localhttp.Client, promptID string) bool {
	one := 10 * time.Second
	if u := client.Unresponsive; u > 0 {
		one = min(one, u)
	}
	total, once := cancelTries*one, errors.Is(context.Cause(ctx), jobqueue.ErrStopped)
	if once {
		total = min(one, shutdownCancel)
	}
	base, done := context.WithTimeout(context.WithoutCancel(ctx), total)
	defer done()
	end, _ := base.Deadline()
	send := func(path string, body []byte) error {
		ctx, stop := context.WithTimeout(base, one)
		defer stop()
		_, err := client.Request(ctx, http.MethodPost, path, map[string]string{"Content-Type": "application/json"}, body, localhttp.MaxJSONBytes)
		return err
	}
	for try := 0; ; try++ {
		err := send("/api/jobs/"+url.PathEscape(promptID)+"/cancel", []byte("{}"))
		ctx, stop := context.WithTimeout(base, one)
		q, qerr := Read(ctx, client)
		stop()
		if gone(qerr) {
			return true
		}
		if qerr == nil {
			running, pending := Has(q.Running, promptID), Has(q.Pending, promptID)
			if !running && !pending {
				return true
			}
			switch {
			case err == nil && try == 0: // the server took it: give it the time to act
			case running:
				body, _ := json.Marshal(map[string]string{"prompt_id": promptID})
				err = send("/interrupt", body)
			default:
				body, _ := json.Marshal(map[string][]string{"delete": {promptID}})
				err = send("/queue", body)
			}
		}
		if once {
			return false
		}
		if !time.Now().Add(client.Poll()).Before(end) {
			slog.Warn("ComfyUI did not confirm that the job was cancelled; it may still be using the GPU",
				"endpoint", client.Name, "prompt_id", promptID, "err", err, "queue_err", qerr)
			return false
		}
		time.Sleep(client.Poll())
	}
}
