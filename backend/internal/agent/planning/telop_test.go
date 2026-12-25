package planning_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/planning"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

func TestStoryboarder_MatchesTheScriptsTelopsWithTheModels(t *testing.T) {
	for name, tc := range map[string]struct {
		model, script, first, second string
	}{
		"other marks and spacing: written once, as the script spells it": {model: "今だけ", script: "今 だけ！", first: "今 だけ！"},
		"one of the lines of a frame":                                    {model: `朝\n今だけ`, script: "今だけ！", first: "朝\n今だけ！"},
		"a part of another telop is a telop of its own":                  {model: "本当に眠れた", script: "本当？", first: "本当に眠れた", second: "本当？"},
	} {
		f := &fakeLLM{answers: []string{`{"scenes":[{"shots":[{"description":"a","telop":"` + tc.model + `"},{"description":"b"}]}]}`}}
		script := domain.Script{Scenes: []domain.ScriptScene{{Title: "夜", Dialogue: []string{"テロップ: " + tc.script}}}}
		plan := domain.ScenePlan{Scenes: []domain.PlannedScene{{Shots: make([]domain.PlannedShot, 2)}}}

		board, err := planning.NewStoryboarder(f).Draw(context.Background(), planning.BoardInput{Brief: brief(), Script: script, Plan: plan})

		require.NoError(t, err, name)
		assert.Equal(t, tc.first, board.Shots[0][0].Telop, name)
		assert.Equal(t, tc.second, board.Shots[0][1].Telop, name)
	}
}
