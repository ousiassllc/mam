package editor_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
)

// The automatic re-edit leaves what the user set by hand: a caption taken off stays off, and a transition stays.
func TestReedit_KeepsTheCaptionAndTheTransitionSetByHand(t *testing.T) {
	clip := func(shot string) domain.EditClip {
		return domain.EditClip{ShotID: shot, TakeID: "t" + shot, Out: 2, SourceSeconds: 2, Transition: domain.Transition{Type: editfx.TransitionCut}}
	}
	a, b := clip("1"), clip("2")
	a.Manual.Texts = true
	b.Transition, b.Manual.Transition = domain.Transition{Type: editfx.TransitionFadeBlack, Seconds: 0.8}, true
	in := editor.JudgeInput{
		Brief: domain.Brief{Duration: "4秒"}, Template: domain.TemplateSNSShort,
		Timeline: domain.EditTimeline{Clips: []domain.EditClip{a, b}},
		Shots: map[string]editor.ShotFacts{
			"1": {SelectedTakeID: "t1", TakeReady: true, Telop: "朝までうるおう"},
			"2": {SelectedTakeID: "t2", TakeReady: true},
		},
	}

	tl, _, _, err := editor.NewJudge(nil).Reedit(context.Background(), in, nil)

	require.NoError(t, err)
	assert.Empty(t, tl.Clips[0].Caption)
	assert.Equal(t, b.Transition, tl.Clips[1].Transition)
}
