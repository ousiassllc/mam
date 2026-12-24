package planning_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/planning"
)

func TestDirector_KeepsEveryShotWithinTheLongestClipOfTheModel(t *testing.T) {
	f := &fakeLLM{answers: []string{`{"scenes":[{"title":"朝","shots":[{"objective":"洗顔","duration_seconds":3},{"objective":"美容液","duration_seconds":12}]}]}`}}
	plan, err := planning.NewDirector(f).Plan(context.Background(), planning.PlanInput{Brief: brief(), MaxClipSeconds: 5})
	require.NoError(t, err)

	shots := plan.Scenes[0].Shots
	require.Len(t, shots, 4, "the 12 s Shot is split into three")
	total := 0.0
	for _, sh := range shots {
		assert.LessOrEqual(t, sh.DurationSeconds, 5.0)
		total += sh.DurationSeconds
	}
	assert.InDelta(t, 15, total, 0.1, "the split keeps the Brief Duration")
	assert.Equal(t, "美容液（1/3）", shots[1].Objective)
	assert.Contains(t, f.users[0], "最長 5 秒")
}
