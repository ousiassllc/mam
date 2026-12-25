package autoedit_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/service/autoedit"
)

// trimmer answers every re-edit by cutting the clip a little shorter.
type trimmer struct{ calls int }

func (m *trimmer) Complete(context.Context, llm.Agent, llm.Request) (llm.Response, error) {
	m.calls++
	return llm.Response{Text: fmt.Sprintf(`{"clips":[{"clip_index":1,"out_point":%d}]}`, 5-m.calls)}, nil
}

type store struct{ saved []domain.EditTimeline }

func (s *store) SaveEditTimeline(_ context.Context, _, _, _ string, tl domain.EditTimeline) (domain.EditTimelineVersion, error) {
	s.saved = append(s.saved, tl)
	return domain.EditTimelineVersion{ID: fmt.Sprintf("v%d", len(s.saved)), Timeline: tl}, nil
}

// run drives the loop with a Judge that asks for a Re-edit until it has judged pass times.
func run(t *testing.T, pass int) (judged []string, saved *store, said []string) {
	t.Helper()
	saved = &store{}
	latest := domain.EditTimeline{Clips: []domain.EditClip{{ShotID: "s", TakeID: "t", Out: 5, SourceSeconds: 5}}}
	err := autoedit.Run(context.Background(), "v0", autoedit.Steps{
		Judge: func(_ context.Context, id string) (domain.EditTimelineVersion, []domain.EditorFinding, error) {
			judged = append(judged, id)
			if len(saved.saved) > 0 {
				latest = saved.saved[len(saved.saved)-1]
			}
			ver := domain.EditTimelineVersion{ID: id, Timeline: latest}
			if len(judged) == pass {
				return ver, nil, nil
			}
			return ver, []domain.EditorFinding{{ClipIndex: 1, Issue: "長い", Action: "短くする"}}, nil
		},
		Claim: func(_ context.Context, ver domain.EditTimelineVersion) (editor.JudgeInput, func(), error) {
			return editor.JudgeInput{Timeline: ver.Timeline}, func() {}, nil
		},
		Agent: editor.NewJudge(&trimmer{}),
		Store: saved,
		Say:   func(text string) { said = append(said, text) },
	})
	require.NoError(t, err)
	return judged, saved, said
}

func TestRun_ReeditsAndJudgesAgainUntilTheCutPasses(t *testing.T) {
	judged, saved, _ := run(t, 2)

	assert.Equal(t, []string{"v0", "v1"}, judged)
	require.Len(t, saved.saved, 1)
	assert.Equal(t, 4.0, saved.saved[0].Clips[0].Out)
}

func TestRun_StopsAndSaysSoAtTheLimit(t *testing.T) {
	judged, saved, said := run(t, 0)

	assert.Len(t, judged, autoedit.MaxRounds+1)
	assert.Len(t, saved.saved, autoedit.MaxRounds)
	require.NotEmpty(t, said)
	assert.Contains(t, said[len(said)-1], "止めます")
}
