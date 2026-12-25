package llmlocal_test

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/comfyui/live"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/progress"
	"github.com/ousiassllc/mam/backend/internal/gpugate"
	"github.com/ousiassllc/mam/backend/internal/service/llmlocal"
)

// A call that waits for a generation shows its owner (the Shot) as waiting for the GPU, and tells the progress of the call.
func TestLease_ShowsTheOwnerAsWaitingForTheGPU(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc := llmlocal.New(settingsPath(t), false, nil, nil)
		svc.SetManaged(&stubManaged{})
		on := true
		require.NoError(t, svc.Save(llmlocal.SaveInput{UseManaged: &on}))
		gate := gpugate.New(1)
		svc.SetGate(gate)
		ticket := gate.Enter("other")
		var updates []progress.Update
		ctx := progress.With(live.WithOwner(t.Context(), "shot"), func(u progress.Update) { updates = append(updates, u) })

		go func() {
			if release, err := svc.Lease(ctx); err == nil {
				release()
			}
		}()
		synctest.Wait()
		assert.True(t, gate.Waiting("shot"))
		require.Len(t, updates, 1)
		assert.True(t, updates[0].Waiting)

		ticket.Leave()
		synctest.Wait()
		assert.False(t, gate.Waiting("shot"))
		require.Len(t, updates, 2)
		assert.False(t, updates[1].Waiting)
	})
}
