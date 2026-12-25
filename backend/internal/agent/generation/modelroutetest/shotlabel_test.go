package modelroutetest_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/judge"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

type judgeReasoner struct{}

func (judgeReasoner) Complete(context.Context, llm.Agent, llm.Request) (llm.Response, error) {
	return llm.Response{Text: `{"result":"pass","overall_confidence":0.93,"issues":[],"preserve":["character"]}`, Provider: llm.ProviderAnthropic, Model: "fake"}, nil
}

type judgeFrames struct{}

func (judgeFrames) Sample(context.Context, string, judge.SampleSpec) (judge.Clip, error) {
	return judge.Clip{Duration: 4, FPS: 24, Interval: 1, Frames: []judge.Frame{{JPEG: fakePNG}}}, nil
}

// In a Project of 3 Scenes with one Shot each, every Shot is the first of its Scene: the thread still tells the Shots of Scene 2 and Scene 3 apart, in the progress
// cards, the Reference Pack cards, the Take cards and the Judge results (#1314).
func TestThread_TheShotsOfDifferentScenesAreNamedByTheirScene(t *testing.T) {
	r := newRig(t, nil)
	ctx := context.Background()
	plans := repository.NewPlanRepository(r.db)
	var shots []string
	for _, title := range []string{"Roof", "Station"} {
		sh, err := plans.AppendContinuation(ctx, r.projectID, &domain.Scene{Title: title}, domain.Shot{Objective: "走り出す", Duration: 4})
		require.NoError(t, err)
		shots = append(shots, sh.ID)
	}
	runner := judge.NewRunner(judge.Deps{
		Generations: r.gens, Judges: repository.NewJudgeRepository(r.db), Takes: repository.NewTakeRepository(r.db), Projects: repository.NewProjectRepository(r.db), Assets: repository.NewAssetRepository(r.db),
		Chat: r.chat, Judge: judge.New(judgeReasoner{}, judgeFrames{}, nil, judge.DefaultConfig(), nil), AssetsDir: r.assets,
	})

	for i, id := range shots {
		label := []string{"Scene 2 · Shot 1", "Scene 3 · Shot 1"}[i]
		r.shotID = id
		before := len(r.chat.all())
		require.NoError(t, r.runPack(t))
		require.NoError(t, r.runGenerate(t))
		var takes int
		for _, m := range r.chat.all()[before:] {
			if m.Kind == domain.KindTake {
				takes++
				assert.Contains(t, domain.DecodeTakeCardBody(m.Content).Title, label+" · Take ")
				_, err := runner.Evaluate(ctx, m.RefID)
				require.NoError(t, err)
			}
		}
		require.Positive(t, takes)

		var thread string
		for _, m := range r.chat.all()[before:] {
			assert.Contains(t, m.Content, label, "a %s message names another Shot or none", m.Kind)
			thread += m.Content + "\n"
		}
		for _, want := range []string{label + " の Reference Pack", label + " を生成しています", label + ": ", "の Judge 結果"} {
			assert.Contains(t, thread, want)
		}
	}
}
