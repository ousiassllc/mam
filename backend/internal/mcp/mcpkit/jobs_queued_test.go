package mcpkit

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/liveness"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

// A job no worker has taken yet is told as waiting, not with what the Probe says of a running call.
func TestApplyRow_AQueuedJobIsToldAsWaiting(t *testing.T) {
	st := JobStatus{State: JobRunning, Message: "Take を生成しています", Activity: &liveness.Activity{}}

	applyRow(&st, domain.Job{Status: domain.JobQueued}, true)

	assert.Equal(t, JobQueued, st.State)
	assert.Equal(t, queuedMessage, st.Message)
	assert.Nil(t, st.Activity)
}
