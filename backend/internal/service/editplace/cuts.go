package editplace

import (
	"context"
	"fmt"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/media/flare"
	"github.com/ousiassllc/mam/backend/internal/media/picture"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// Selected reads the Selected Take of a Shot and the length of its file; ok is false when the Shot has none or its file
// is gone.
type Selected func(ctx context.Context, sh domain.Shot) (takeID string, seconds float64, ok bool)

// StoryCuts are the cuts of the story Shots (the ones no Reshoot round added) in story order, each with its Selected
// Take. missing names the Shots without a usable one; scene is the place of the Scene of each Shot in the story.
func StoryCuts(ctx context.Context, order []repository.ShotRef, labels map[string]string, scene map[string]int, reshoots []domain.ReshootRequest, selected Selected) (cuts []editor.ShotCut, missing []string) {
	additional := make(map[string]bool, len(reshoots))
	for _, r := range reshoots {
		additional[r.ShotID] = true
	}
	for _, r := range order {
		if additional[r.Shot.ID] {
			continue
		}
		takeID, seconds, ok := selected(ctx, r.Shot)
		if !ok {
			missing = append(missing, labels[r.Shot.ID])
			continue
		}
		cuts = append(cuts, editor.ShotCut{ShotID: r.Shot.ID, TakeID: takeID, SceneIndex: scene[r.Shot.ID], Planned: r.Shot.Duration, TakeSeconds: seconds})
	}
	return cuts, missing
}

// PlaceReshoots puts the additional Shots the Reshoot Loop already applied into the cut, each after the Shot it
// follows. One without a usable Take now is left out.
func PlaceReshoots(ctx context.Context, cuts []editor.ShotCut, shots map[string]repository.ShotRef, reshoots []domain.ReshootRequest, selected Selected) []editor.ShotCut {
	placed := map[string]bool{}
	for _, r := range reshoots {
		ref, known := shots[r.ShotID]
		if !known || r.Status != domain.ReshootApplied {
			continue
		}
		takeID, seconds, ok := selected(ctx, ref.Shot)
		if !ok {
			continue
		}
		at := Insertion(len(cuts), func(i int) string { return cuts[i].ShotID }, r.AfterShotID, placed)
		c := editor.ShotCut{ShotID: r.ShotID, TakeID: takeID, Planned: r.DurationSeconds, TakeSeconds: seconds, Kind: r.Kind}
		if at > 0 {
			c.SceneIndex = cuts[at-1].SceneIndex
		}
		cuts = slices.Insert(cuts, at, c)
		placed[r.ShotID] = true
	}
	return cuts
}

// InsertRound puts the clips of the round into a copy of clips, each after the Shot it follows. A Shot a Rough Cut made
// since already has is skipped. take gives the Take of reqs[i] and the length of its file (0: unknown).
func InsertRound(clips []domain.EditClip, reqs []domain.ReshootRequest, take func(i int) (takeID string, seconds float64)) []domain.EditClip {
	clips = slices.Clone(clips)
	placed := map[string]bool{}
	for i, r := range reqs {
		if slices.ContainsFunc(clips, func(c domain.EditClip) bool { return c.ShotID == r.ShotID }) {
			continue
		}
		takeID, seconds := take(i)
		out := r.DurationSeconds
		if seconds > 0 {
			out = min(out, seconds)
		}
		clip := domain.EditClip{
			ShotID: r.ShotID, TakeID: takeID, Kind: r.Kind, SourceSeconds: seconds, Out: out,
			Transition: domain.Transition{Type: editfx.TransitionCut},
		}
		at := Insertion(len(clips), func(j int) string { return clips[j].ShotID }, r.AfterShotID, placed)
		clips = slices.Insert(clips, at, clip)
		placed[r.ShotID] = true
	}
	return clips
}

// KeepFixed puts the clips prev has of the Shots in fixed back into fresh. One whose Take file is gone (playable is
// false) is not brought back, unless the Shot has another Selected Take now. It also returns the Shots whose clip it
// brought back.
func KeepFixed(fresh, prev domain.EditTimeline, fixed map[string]bool, playable func(takeID string) bool) (domain.EditTimeline, map[string]bool, error) {
	freshTake := make(map[string]string, len(fresh.Clips))
	for _, c := range fresh.Clips {
		freshTake[c.ShotID] = c.TakeID
	}
	usable := make(map[string]bool, len(fixed))
	for _, c := range prev.Clips {
		if fixed[c.ShotID] && (playable(c.TakeID) || freshTake[c.ShotID] != c.TakeID) {
			usable[c.ShotID] = true
		}
	}
	kept, err := editor.KeepFixedClips(fresh, prev, usable).Normalize()
	return kept, usable, err
}

// CheckClips tells why a saved timeline is refused ("" when it is not): every clip has to play a Take of its own Shot
// whose file is there. It takes the length of each Take from take, in place: the client's value is not trusted.
func CheckClips(clips []domain.EditClip, shots map[string]repository.ShotRef, labels map[string]string, take func(takeID string) (shotID string, seconds float64, ok bool)) string {
	for i := range clips {
		c := &clips[i]
		r, known := shots[c.ShotID]
		if !known {
			return fmt.Sprintf("クリップ %d の Shot がこの Project にありません", i+1)
		}
		shotID, seconds, ok := take(c.TakeID)
		if !ok {
			return fmt.Sprintf("クリップ %d（%s）の Take のファイルが見つかりません", i+1, labels[r.Shot.ID])
		}
		if shotID != r.Shot.ID {
			return fmt.Sprintf("クリップ %d の Take は %s の Take ではありません", i+1, labels[r.Shot.ID])
		}
		c.SourceSeconds = seconds
	}
	return ""
}

// MediaCut is what Render takes of clip i of tl, played from the file at path.
func MediaCut(tl domain.EditTimeline, i int, path string) media.Cut {
	c := tl.Clips[i]
	return media.Cut{
		Crop: c.Crop, Look: tl.Style.Look, RichText: tl.Style.RichText, EndCard: c.EndCard,
		CaptionAnimation: textel.Animation(tl.Style.CaptionAnimation),
		// The light covers both sides of a cut point, and the whole of a highlighted clip.
		Overlay: flare.Spec{Overlay: tl.Style.Overlay, Head: i > 0, Tail: i < len(tl.Clips)-1, Whole: c.Highlight},
		Path:    path, Start: c.In, End: c.Out, Transition: c.Transition.Type.XFade(), Overlap: c.Transition.Seconds, Caption: c.Caption, Texts: c.Texts,
		// The picture kinds are the domain's Motion types; the zero Motion is none.
		Motion: picture.Motion{Kind: string(c.Motion.Type), Amount: c.Motion.Amount, Linear: c.Motion.Easing == editfx.EasingLinear},
	}
}

// Finish is the Editor Agent's work on a new Rough Cut: Advance, then CoverTransitions, then DefaultMotion on the
// clips the user did not fix. With a Style Preset its effects replace the default ones (see Style.finish). kept is
// that of CoverTransitions. The notes say what was done.
func Finish(in editor.JudgeInput, kept map[string]bool, style Style) (domain.EditTimeline, []string) {
	if style.Preset != nil {
		return style.finish(in, kept)
	}
	tl, notes := editor.Advance(in)
	tl, covered := editor.CoverTransitions(tl, in.Shots, kept)
	notes = append(notes, covered...)
	if n := editor.DefaultMotion(tl.Clips, in.Template, func(c domain.EditClip) bool { return !in.Shots[c.ShotID].EditingFixed }); n > 0 {
		notes = append(notes, fmt.Sprintf("%d クリップに緩いプッシュイン／プルアウトを付加（Motion）", n))
	}
	return tl, notes
}
