package editor

import (
	"fmt"
	"math"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/textutil"
)

// sourceText is what the review says of the Take behind a clip: its length and how far the clip can still be lengthened.
func sourceText(c domain.EditClip) string {
	if c.SourceSeconds <= 0 {
		return " / 素材尺 不明"
	}
	return fmt.Sprintf(" / 素材尺 %.1f 秒（延ばせる残り: 前 %.1f 秒・後ろ %.1f 秒）", c.SourceSeconds, c.In, max(0, c.SourceSeconds-c.Out))
}

// spareSeconds is how much longer the cut can get from the Takes it has; false when the length of a Take is unknown.
func spareSeconds(tl domain.EditTimeline) (float64, bool) {
	spare := 0.0
	for _, c := range tl.Clips {
		if c.SourceSeconds <= 0 {
			return 0, false
		}
		spare += max(0, c.SourceSeconds-c.Length())
	}
	return spare, true
}

// durationFinding checks the length of the cut against the Brief Duration. A cut that stays too short even with every Take used whole
// cannot be fixed by editing: its finding asks for an additional Shot (NEED_SHOT) instead of a re-edit.
func durationFinding(in JudgeInput) (domain.EditorFinding, bool) {
	want, ok := briefSeconds(in)
	got := in.Timeline.Duration()
	if !ok || math.Abs(got-want) <= want*DurationTolerance {
		return domain.EditorFinding{}, false
	}
	f := domain.EditorFinding{Issue: fmt.Sprintf("尺が %.1f 秒で、Brief の %.1f 秒から %.0f%% 以上外れています", got, want, DurationTolerance*100)}
	verb := "短く"
	if got < want {
		verb = "長く"
	}
	f.Action = fmt.Sprintf("クリップの長さを調整して全体を %.1f 秒に近づける（%.1f 秒分%sする）", want, math.Abs(want-got), verb)
	n := len(in.Timeline.Clips)
	spare, known := spareSeconds(in.Timeline)
	if got >= want || !known || got+spare >= want*(1-DurationTolerance) || n == 0 || n >= domain.MaxClips {
		return f, true
	}
	f.Issue += fmt.Sprintf("。素材を使い切っても %.1f 秒にしかならず、編集では直せません", got+spare)
	f.Action = "足りない尺を追加 Shot で補う"
	objective := "Brief の尺に足りない分を埋める、直前とは違う画角の追加カット"
	if last := in.Shots[in.Timeline.Clips[n-1].ShotID].Objective; last != "" {
		objective += "（直前: " + last + "）"
	}
	f.Need = &domain.ShotNeed{
		Kind: domain.ClipInsert, AfterClip: n, Objective: textutil.TruncateRunes(objective, domain.MaxObjectiveRunes),
		DurationSeconds: min(domain.MaxNeedSeconds, math.Round((want-got)*10)/10),
	}
	return f, true
}
