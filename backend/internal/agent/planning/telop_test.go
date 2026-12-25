package planning_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/planning"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

// A telop the model wrote with other punctuation or spacing is not written a second time.
func TestStoryboarder_DoesNotRepeatATelopWrittenWithOtherPunctuation(t *testing.T) {
	f := &fakeLLM{answers: []string{`{"scenes":[{"shots":[{"description":"a","telop":"今だけ"},{"description":"b"}]}]}`}}
	script := domain.Script{Scenes: []domain.ScriptScene{{Title: "夜", Dialogue: []string{"テロップ: 今 だけ！"}}}}
	plan := domain.ScenePlan{Scenes: []domain.PlannedScene{{Shots: make([]domain.PlannedShot, 2)}}}

	board, err := planning.NewStoryboarder(f).Draw(context.Background(), planning.BoardInput{Brief: brief(), Script: script, Plan: plan})

	require.NoError(t, err)
	assert.Equal(t, "今だけ", board.Shots[0][0].Telop)
	assert.Empty(t, board.Shots[0][1].Telop)
}
