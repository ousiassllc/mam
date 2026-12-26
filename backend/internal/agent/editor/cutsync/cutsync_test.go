package cutsync_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/editor/cutsync"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

func clip(id string, in, out, source float64, texts ...textel.Element) domain.EditClip {
	return domain.EditClip{ShotID: id, TakeID: "t" + id, In: in, Out: out, SourceSeconds: source, Texts: texts, Transition: domain.Transition{Type: editfx.TransitionCut}}
}

func faded(c domain.EditClip, seconds float64) domain.EditClip {
	c.Transition = domain.Transition{Type: editfx.TransitionFade, Seconds: seconds}
	return c
}

// threeClips are 15 s cut at 3 s and 9 s, each Take with material to spare.
func threeClips() domain.EditTimeline {
	return domain.EditTimeline{Clips: []domain.EditClip{clip("a", 0, 3, 8), clip("b", 0, 6, 8), clip("c", 0, 6, 8)}}
}

func lines(starts ...float64) []cutsync.Span {
	out := make([]cutsync.Span, len(starts))
	for i, s := range starts {
		out[i] = cutsync.Span{Start: s, End: s + 1.5}
	}
	return out
}

func keepsLengths(t *testing.T, before, after domain.EditTimeline) {
	t.Helper()
	assert.InDelta(t, before.Duration(), after.Duration(), 1e-6, "the video keeps its length")
	for i, c := range after.Clips {
		assert.GreaterOrEqual(t, c.Length(), domain.MinClipSeconds-1e-9, "clip %d", i+1)
		assert.GreaterOrEqual(t, c.In, 0.0, "clip %d", i+1)
		assert.LessOrEqual(t, c.Out, c.SourceSeconds+1e-9, "clip %d stays within its Take", i+1)
	}
	_, err := after.Normalize()
	require.NoError(t, err)
}

func TestNarration_MovesTheCutPointsToTheLinesAndKeepsTheLength(t *testing.T) {
	tl := threeClips()

	got, res := cutsync.Narration(tl, nil, lines(0, 3.25, 8.7), nil)

	assert.Equal(t, 2, res.Cuts)
	assert.InDelta(t, 3.25, got.Starts()[1], 1e-6)
	assert.InDelta(t, 8.7, got.Starts()[2], 1e-6)
	keepsLengths(t, tl, got)
	assert.Equal(t, threeClips(), tl, "the input is not changed")
}

func TestNarration_WithoutNarrationOrBeatsNothingChanges(t *testing.T) {
	tl := threeClips()

	got, res := cutsync.Narration(tl, nil, nil, lines(3.25))
	beaten, moved := cutsync.Beats(got, nil, nil, nil, nil)

	assert.Zero(t, res)
	assert.Zero(t, moved)
	assert.Equal(t, threeClips(), beaten)
}

func TestNarration_LeavesTheClipsTheUserFixed(t *testing.T) {
	got, res := cutsync.Narration(threeClips(), []bool{false, true, false}, lines(0, 3.3, 8.7), nil)

	assert.Zero(t, res.Cuts, "both cut points touch the fixed clip")
	assert.Equal(t, threeClips().Clips[1], got.Clips[1])
}

func TestNarration_AShortClipStaysAtTheMinimum(t *testing.T) {
	tl := domain.EditTimeline{Clips: []domain.EditClip{clip("a", 0, 3, 8), clip("b", 0, 0.7, 8), clip("c", 0, 3, 8)}}

	got, _ := cutsync.Narration(tl, nil, lines(3.5), nil)

	assert.InDelta(t, domain.MinClipSeconds, got.Clips[1].Length(), 1e-6)
	keepsLengths(t, tl, got)
}

func TestNarration_KeepsTheTransitionsAndTheLength(t *testing.T) {
	tl := domain.EditTimeline{Clips: []domain.EditClip{clip("a", 0, 3, 8), faded(clip("b", 0, 3, 8), 0.5), faded(clip("c", 0, 0.8, 8), 0.5)}}

	got, _ := cutsync.Narration(tl, nil, lines(2.9, 5.4), nil)

	keepsLengths(t, tl, got)
}

func TestNarration_DoesNotCutIntoADialogueLine(t *testing.T) {
	_, res := cutsync.Narration(threeClips(), nil, lines(3.4), []cutsync.Span{{Start: 3.2, End: 4}})

	assert.Zero(t, res.Cuts)
}

func TestNarration_ATelopThatWritesALineEntersWithIt(t *testing.T) {
	price := textel.Element{Role: textel.RolePrice, Text: "1,280円"}
	pr := textel.Element{Role: textel.RolePR, Text: "PR"}
	tl := domain.EditTimeline{Clips: []domain.EditClip{clip("a", 0, 6, 8, price, pr)}}

	got, res := cutsync.Narration(tl, nil, []cutsync.Span{{Start: 2.4, End: 3.5, Text: "いまなら 1,280円！"}}, nil)

	assert.Equal(t, 1, res.Telops)
	assert.InDelta(t, 2.4, got.Clips[0].Texts[0].Start, 1e-6)
	assert.Empty(t, got.Clips[0].Texts[0].Animation, "how it enters stays as the edit has it")
	assert.Zero(t, got.Clips[0].Texts[1].Start, "the disclosure is there from the start")
	assert.Zero(t, tl.Clips[0].Texts[0].Start, "the input is not changed")
}

func TestNarration_ALongStretchWithoutNarrationGetsAChange(t *testing.T) {
	// The line ends at 1.5 s and the next starts at 6 s: nothing changes on screen between them.
	narration := lines(0, 6)

	cta := textel.Element{Role: textel.RoleCTA, Text: "今すぐ"}
	withText := domain.EditTimeline{Clips: []domain.EditClip{clip("a", 0, 8, 10, cta)}}
	got, res := cutsync.Narration(withText, nil, narration, nil)
	assert.Equal(t, 1, res.Telops)
	assert.InDelta(t, 3.75, got.Clips[0].Texts[0].Start, 1e-6, "in the middle of the stretch")

	// Without a telop to delay, the cut point at the end of the first line moves into the stretch (1.5 to 4 s).
	cuts := domain.EditTimeline{Clips: []domain.EditClip{clip("a", 0, 1.5, 8), clip("b", 0, 6, 8)}}
	got, res = cutsync.Narration(cuts, nil, lines(0, 4), nil)
	assert.Equal(t, 1, res.Cuts)
	assert.InDelta(t, 2.75, got.Starts()[1], 1e-6, "the cut point moves into the stretch")
	keepsLengths(t, cuts, got)
}

func TestBeats_MovesTheCutPointsToTheNearestBeatUnderTheMusic(t *testing.T) {
	beats := []float64{}
	for at := 0.2; at < 15; at += 0.5 {
		beats = append(beats, at)
	}
	tl := threeClips()

	got, moved := cutsync.Beats(tl, nil, []cutsync.Music{{Start: 0, End: 15, Beats: beats}}, nil, nil)

	assert.Equal(t, 2, moved)
	assert.InDelta(t, 3.2, got.Starts()[1], 1e-6)
	assert.InDelta(t, 9.2, got.Starts()[2], 1e-6)
	keepsLengths(t, tl, got)

	_, moved = cutsync.Beats(tl, []bool{false, true, false}, []cutsync.Music{{Start: 0, End: 15, Beats: beats}}, nil, nil)
	assert.Zero(t, moved, "the fixed clip keeps its cut")
}

func TestBeats_TheNarrationComesBeforeTheBeat(t *testing.T) {
	music := []cutsync.Music{{Start: 0, End: 15, Beats: []float64{3.2, 9.2}}}

	got, moved := cutsync.Beats(threeClips(), nil, music, []cutsync.Span{{Start: 3, End: 4}}, nil)

	assert.Equal(t, 1, moved)
	assert.InDelta(t, 3.0, got.Starts()[1], 1e-6, "the cut point at the start of a line stays")
	assert.InDelta(t, 9.2, got.Starts()[2], 1e-6)
}

func TestNarration_ACutPointItMovedStaysOnTheNextRun(t *testing.T) {
	first, res := cutsync.Narration(threeClips(), nil, lines(3.3), nil)
	require.Equal(t, 1, res.Cuts)
	require.InDelta(t, 3.3, first.Clips[1].SyncedAt, 1e-6)

	// The next run places the line at the moved cut point, so that its speech starts a little later again.
	again, res := cutsync.Narration(first, nil, lines(3.6), nil)
	beaten, moved := cutsync.Beats(again, nil, []cutsync.Music{{Start: 0, End: 15, Beats: []float64{3.5}}}, nil, nil)

	assert.Zero(t, res.Cuts)
	assert.Zero(t, moved)
	assert.Equal(t, first, beaten)
}

func TestBeats_ACutPointOnABeatStaysWhenTheMusicIsMadeAnew(t *testing.T) {
	music := func(beats ...float64) []cutsync.Music { return []cutsync.Music{{Start: 0, End: 15, Beats: beats}} }
	first, moved := cutsync.Beats(threeClips(), nil, music(3.2, 9), nil, nil)
	require.Equal(t, 1, moved)

	_, moved = cutsync.Beats(first, nil, music(3.45, 9.25), nil, nil)

	assert.Zero(t, moved, "neither the moved cut point nor the one that was on a beat")
}

func TestNarration_DoesNotShortenTheClosingClipUnderTheTimeToReadIt(t *testing.T) {
	tl := domain.EditTimeline{Clips: []domain.EditClip{clip("a", 0, 3, 8), clip("b", 0, 1.8, 8)}}

	got, _ := cutsync.Narration(tl, nil, lines(3.6), nil)

	assert.InDelta(t, 1.5, got.Clips[1].Length(), 1e-6)
	keepsLengths(t, tl, got)
}

// Every Scene has its own piece of music: a cut of one clip per Scene changes the music at each cut point.
func TestBeats_MovesTheCutPointWhereOnePieceOfMusicTakesOverFromAnother(t *testing.T) {
	music := []cutsync.Music{
		{Start: 0, End: 3, Beats: []float64{2.2, 2.7}},
		{Start: 3, End: 9, Beats: []float64{3.15, 3.65, 8.85}},
		{Start: 9, End: 15, Beats: []float64{9.5}},
	}
	tl := threeClips()

	got, moved := cutsync.Beats(tl, nil, music, nil, nil)

	assert.Equal(t, 2, moved)
	assert.InDelta(t, 3.15, got.Starts()[1], 1e-6, "the first beat of the music that takes over")
	assert.InDelta(t, 8.85, got.Starts()[2], 1e-6, "the last beat of the music that ends there")
	keepsLengths(t, tl, got)
}

func TestNarration_ACutPointAnEditShiftedIsFreeAgain(t *testing.T) {
	first, _ := cutsync.Narration(threeClips(), nil, lines(3.3), nil)
	first.Clips[0].Out -= 0.3 // the user trimmed the clip in front: the cut point is back at 3.0 s

	got, res := cutsync.Narration(first, nil, lines(3.4), nil)

	assert.Equal(t, 1, res.Cuts)
	assert.InDelta(t, 3.4, got.Starts()[1], 1e-6)
}

func TestNarration_AShortenedClipKeepsTheTelopThatEntersLateReadable(t *testing.T) {
	price := textel.Element{Role: textel.RolePrice, Text: "1,280円", Start: 1.8}
	tl := domain.EditTimeline{Clips: []domain.EditClip{clip("a", 0, 3, 8, price), clip("b", 0, 3, 8)}}

	got, _ := cutsync.Narration(tl, nil, lines(2.4), nil)

	assert.InDelta(t, 2.8, got.Clips[0].Length(), 1e-6, "not to 2.4 s: the price would be on screen for 0.6 s")
	assert.InDelta(t, 1.8, got.Clips[0].Texts[0].Start, 1e-6)
	keepsLengths(t, tl, got)
}

func TestNarration_DoesNotMoveACutPointOverADialogueLine(t *testing.T) {
	// The dialogue sounds from 3.0 s: a later cut point would give it to the clip before.
	_, res := cutsync.Narration(threeClips(), nil, lines(3.4), []cutsync.Span{{Start: 3, End: 3.3}})

	assert.Zero(t, res.Cuts)
}

func TestBeats_DoesNotTakeBackAMoveTowardsANarrationLineThatFellShort(t *testing.T) {
	// The Take of the first clip has 0.2 s to spare: the cut point gets to 3.2 s on its way to the line at 3.5 s.
	tl := domain.EditTimeline{Clips: []domain.EditClip{clip("a", 0, 3, 3.2), clip("b", 0, 6, 8)}}
	narration := lines(3.5)
	got, res := cutsync.Narration(tl, nil, narration, nil)

	got, moved := cutsync.Beats(got, nil, []cutsync.Music{{Start: 0, End: 9, Beats: []float64{2.95}}}, narration, nil, res.Held...)

	assert.Zero(t, moved)
	assert.InDelta(t, 3.2, got.Starts()[1], 1e-6)
}

func TestNarration_KeepsTheLinesOfATransitionInTheirClips(t *testing.T) {
	// A 0.3 s fade: the second clip starts at 3.0 s and the first one is on screen until 3.3 s.
	tl := domain.EditTimeline{Clips: []domain.EditClip{clip("a", 0, 3.3, 8), faded(clip("b", 0, 6, 8), 0.3)}}

	_, earlier := cutsync.Narration(tl, nil, lines(2.7), []cutsync.Span{{Start: 2, End: 3.2}})
	_, later := cutsync.Narration(tl, nil, lines(3.3), []cutsync.Span{{Start: 3.5, End: 4.5}})

	assert.Zero(t, earlier.Cuts, "the first clip would end before its line does")
	assert.Zero(t, later.Cuts, "the line of the second clip would fall to the first one")
}

func TestNarration_ATelopStillEntersWithItsLineWhenTheCutPointCannotMove(t *testing.T) {
	// The Take of the first clip has nothing to spare: the cut point stays at 3 s, the line starts at 3.4 s.
	price := textel.Element{Role: textel.RolePrice, Text: "1,280円"}
	tl := domain.EditTimeline{Clips: []domain.EditClip{clip("a", 0, 3, 3), clip("b", 0, 6, 8, price)}}

	got, res := cutsync.Narration(tl, nil, []cutsync.Span{{Start: 3.4, End: 5, Text: "いまなら 1,280円"}}, nil)

	assert.Zero(t, res.Cuts)
	assert.Equal(t, []int{1}, res.Held)
	assert.InDelta(t, 0.4, got.Clips[1].Texts[0].Start, 1e-6)
}
