package workflowstest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/gpugate"
	"github.com/ousiassllc/mam/backend/internal/service/workflows"
)

// A run has the local LLM give the GPU back before it starts, and does not start when it cannot.
func TestRunDoesNotStartWhenTheLocalLLMKeepsTheGPU(t *testing.T) {
	r := newRig(t)
	ctx := context.Background()
	graph, spec := template(t, "txt2img-sdxl")
	w, err := r.svc.Create(ctx, workflows.CreateInput{Name: "Stills", Kind: localcfg.MediaImage, API: graph, Spec: &spec})
	require.NoError(t, err)
	r.svc.Prepare = func(context.Context, string) error {
		return &gpugate.ReleaseError{Label: "llama.cpp", Err: errors.New("still running")}
	}

	rec, err := r.svc.StartRun(ctx, workflows.RunInput{WorkflowID: w.ID, Prompt: "x"})
	require.NoError(t, err)
	done := wait(t, r, rec.ID)

	assert.Equal(t, workflows.RunFailed, done.Status)
	assert.Contains(t, done.Error, "llama.cpp")
	assert.Zero(t, r.comfy.Count("POST /prompt"), "nothing was submitted")
}
