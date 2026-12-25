package jobs_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/jobqueue"
	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/jobs"
)

// A generation the user cancelled is told apart from one that failed.
func TestGetJob_ACancelledGenerationIsCancelledNotFailed(t *testing.T) {
	env := newEnv(t)
	seedShot(t, env)
	exec(t, env, `INSERT INTO job (id, kind, payload, status, error, created_at) VALUES ('j1', 'generate', '{}', 'failed', '`+jobqueue.CancelledReason+`', '2026-12-24T00:00:00.000Z')`)

	ref, err := env.Registrar.Jobs.Run(context.Background(), jobs.KindGenerateShot, "sh1", func(context.Context) (string, error) { return "j1", nil })
	require.NoError(t, err)

	st := getJob(t, env, ref.JobID)
	assert.Equal(t, mcpkit.JobCancelled, st.State)
	assert.Equal(t, jobqueue.CancelledReason, st.Error)
}
