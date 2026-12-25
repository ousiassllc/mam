// Package gpucall takes the turn on this PC's GPU for the calls of the Model Adapter and the runs of saved workflows
// (spec/architecture/local-models.md §4.12).
package gpucall

import (
	"context"
	"errors"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/comfyui/live"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/progress"
	"github.com/ousiassllc/mam/backend/internal/agent/resilience"
	"github.com/ousiassllc/mam/backend/internal/gpugate"
)

// Messages of the progress of a call that waits for the GPU and gets it.
const (
	WaitingMessage = "GPU の順番待ちです（前の生成が終わると始まります）"
	startedMessage = "ComfyUI で生成を始めます"
)

// Acquire takes the concurrency slot of the vendor (lim) and, when the vendor is a registered endpoint of this PC
// (localcfg.OnThisGPU), the GPU's: the GPU's limit wins over max_concurrency, across endpoints. The generation counts as in
// progress from the start, also while it waits, and the returned release gives both back. A nil gate limits nothing.
func Acquire(ctx context.Context, lim *resilience.Limiter, gate *gpugate.Gate, vendor, baseURL string) (release func(ok bool), err error) {
	t := enter(ctx, gate, vendor, baseURL)
	free, err := lim.Acquire(ctx)
	if err != nil {
		if t != nil {
			t.Leave()
		}
		return nil, err
	}
	if t == nil {
		return free, nil
	}
	done := func(ok bool) {
		free(ok)
		t.Leave()
	}
	if err := acquire(ctx, gate, t); err != nil {
		done(false)
		return nil, err
	}
	return done, nil
}

// Slot waits for the GPU for a call to the endpoint that does not go through the Adapter (a run of a saved workflow) and
// returns what gives it back. An endpoint of another PC needs no slot.
func Slot(ctx context.Context, gate *gpugate.Gate, endpoint, baseURL string) (release func(), err error) {
	t := enter(ctx, gate, localcfg.VendorKey(endpoint), baseURL)
	if t == nil {
		return func() {}, nil
	}
	if err := acquire(ctx, gate, t); err != nil {
		t.Leave()
		return nil, err
	}
	return t.Leave, nil
}

// Silent says a failure of failures is the server of vendor not answering: an alternative model of the same server is not tried.
func Silent(failures []error, vendor string) bool {
	return slices.ContainsFunc(failures, func(err error) bool {
		var u *localcfg.UnresponsiveError
		return errors.As(err, &u) && localcfg.VendorKey(u.Endpoint) == vendor
	})
}

// enter records a call as wanting the GPU; nil when it does not use it.
func enter(ctx context.Context, gate *gpugate.Gate, vendor, baseURL string) *gpugate.Ticket {
	if gate == nil || !localcfg.IsVendorKey(vendor) || !localcfg.OnThisGPU(baseURL) {
		return nil
	}
	occupied, owner := gate.Occupied(), live.OwnerOf(ctx)
	t := gate.Enter(owner)
	if occupied && !gate.Running(owner) {
		progress.Report(ctx, progress.Update{Waiting: true, Message: WaitingMessage})
	}
	return t
}

// acquire waits for the slot of t, saying so in the progress of the call.
func acquire(ctx context.Context, gate *gpugate.Gate, t *gpugate.Ticket) error {
	waited := false
	err := t.Acquire(ctx, func() {
		waited = true
		if !gate.Running(live.OwnerOf(ctx)) {
			progress.Report(ctx, progress.Update{Waiting: true, Message: WaitingMessage})
		}
	})
	if err == nil && waited {
		progress.Report(ctx, progress.Update{Message: startedMessage})
	}
	return err
}
