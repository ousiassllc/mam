package editplace_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/service/editplace"
)

// takeClip is a cut of seconds of the Take of a Shot, ten seconds long.
func takeClip(shot string, seconds float64) domain.EditClip {
	return domain.EditClip{ShotID: shot, TakeID: "t-" + shot, Out: seconds, SourceSeconds: 10, Transition: domain.Transition{Type: editfx.TransitionCut}}
}

func TestKeepFixedClips_BringsBackTheUsersClipInPlace(t *testing.T) {
	mine := takeClip("b", 4)
	mine.In, mine.Caption = 1, "my caption"
	previous := domain.EditTimeline{Clips: []domain.EditClip{takeClip("a", 9), mine}}
	fresh := domain.EditTimeline{Clips: []domain.EditClip{takeClip("x", 5), takeClip("b", 7), takeClip("a", 7)}}

	got := editplace.KeepFixedClips(fresh, previous, map[string]bool{"b": true, "x": true})

	require.Len(t, got.Clips, 3)
	assert.Equal(t, fresh.Clips[0], got.Clips[0], "a fixed Shot without a previous clip keeps the fresh one")
	assert.Equal(t, mine, got.Clips[1])
	assert.Equal(t, fresh.Clips[2], got.Clips[2], "a Shot that is not fixed is cut afresh")
	assert.Equal(t, 7.0, fresh.Clips[1].Out, "the fresh timeline is not modified")
}

func TestKeepFixedClips_MovesTheUsersCutToTheShotsNewSelectedTake(t *testing.T) {
	mine := takeClip("b", 9)
	mine.In, mine.Caption = 3, "my caption"
	mine.Transition = domain.Transition{Type: editfx.TransitionFade, Seconds: 0.5}
	previous := domain.EditTimeline{Clips: []domain.EditClip{mine}}
	freshClip := takeClip("b", 4)
	freshClip.TakeID, freshClip.SourceSeconds = "t-new", 4
	fresh := domain.EditTimeline{Clips: []domain.EditClip{freshClip}}

	got := editplace.KeepFixedClips(fresh, previous, map[string]bool{"b": true})

	require.Len(t, got.Clips, 1)
	c := got.Clips[0]
	assert.Equal(t, "t-new", c.TakeID, "the Shot's Selected Take plays")
	assert.Equal(t, 4.0, c.SourceSeconds)
	assert.Equal(t, 4.0, c.Out, "the cut is held within the new Take")
	assert.Equal(t, 3.0, c.In)
	assert.Equal(t, "my caption", c.Caption)
	assert.Equal(t, mine.Transition, c.Transition)

	short := freshClip
	short.SourceSeconds = 3.2
	got = editplace.KeepFixedClips(domain.EditTimeline{Clips: []domain.EditClip{short}}, previous, map[string]bool{"b": true})
	assert.InDelta(t, domain.MinClipSeconds, got.Clips[0].Length(), 1e-9, "a cut that no longer fits starts earlier")
	assert.InDelta(t, 3.2, got.Clips[0].Out, 1e-9)
}

func TestKeepFixedClips_ACutHeldAtTheMinimumStaysSavable(t *testing.T) {
	for i := range 1000 {
		source := 0.5 + float64(i)/1000
		mine := takeClip("b", 9)
		mine.In = 8
		previous := domain.EditTimeline{Clips: []domain.EditClip{mine}}
		freshClip := takeClip("b", source)
		freshClip.TakeID, freshClip.SourceSeconds = "t-new", source

		got := editplace.KeepFixedClips(domain.EditTimeline{Clips: []domain.EditClip{freshClip}}, previous, map[string]bool{"b": true})
		_, err := got.Normalize()

		require.NoError(t, err, "source=%v", source)
	}
}
