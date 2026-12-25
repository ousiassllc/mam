package editor

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

const reeditSystem = `あなたは AI 動画制作チームの Editor Agent です。Editor Judge の指摘に従って、Rough Cut のクリップを直します。
直せるのはクリップごとの使用区間（in_point / out_point）、そのクリップへ入る Transition、字幕（caption）だけです。素材尺を超える区間は指定できません。
次の JSON オブジェクトだけを返してください。直すクリップだけを入れ、変えない項目は省きます（clip_index は 1 始まり）:
{"clips": [{"clip_index": 2, "in_point": 0, "out_point": 4.5, "transition": {"type": "cut または fade または fade_black または dissolve", "seconds": 0.25}, "caption": "字幕"}]}`

// revision is what the model changes on one clip; a nil field stays as it is.
type revision struct {
	ClipIndex  int                `json:"clip_index"`
	In         *float64           `json:"in_point"`
	Out        *float64           `json:"out_point"`
	Transition *domain.Transition `json:"transition"`
	Caption    *string            `json:"caption"`
}

// Reedit is the Editor Agent acting on the findings of a Re-edit: the edits it can settle by rule
// (Advance), the changes the model answers to the findings (when there is a model), and the length
// the transitions took from the Brief Duration, made up without undoing a range or a transition the
// model changed. A required text the model's captions took off the screen is laid again. Clips the
// user fixed stay as they are. changed is false when nothing came of it, so that judging again
// would be pointless.
func (j *Judge) Reedit(ctx context.Context, in JudgeInput, findings []domain.EditorFinding) (tl domain.EditTimeline, changed bool, err error) {
	tl, _ = Advance(in)
	ruled := slices.Clone(tl.Clips) // the cut before the model's changes
	if j.llm != nil {
		if err := j.revise(ctx, in, tl, findings); err != nil {
			return domain.EditTimeline{}, false, fmt.Errorf("editor re-edit: %w", err)
		}
		placeRequired(tl, in.Brief.RequiredTexts, in.Shots)
	}
	if want, ok := briefSeconds(in); ok {
		planned := 0.0
		for _, c := range tl.Clips {
			planned += c.Length()
		}
		fixed := func(i int) bool { return in.Shots[tl.Clips[i].ShotID].EditingFixed }
		changedRange := func(i int) bool { return fixed(i) || tl.Clips[i].In != ruled[i].In || tl.Clips[i].Out != ruled[i].Out }
		fill(tl, min(want, planned), changedRange, func(i int) bool { return fixed(i) || tl.Clips[i].Transition != ruled[i].Transition })
		// The model's transitions give way only when keeping them leaves the cut too short for the Brief.
		if tl.Duration() < want*(1-DurationTolerance) {
			fill(tl, min(want, planned), changedRange, fixed)
		}
	}
	if tl, err = tl.Normalize(); err != nil {
		return domain.EditTimeline{}, false, fmt.Errorf("editor re-edit: %w: %w", llm.ErrInvalidOutput, err)
	}
	before, err := in.Timeline.Normalize()
	if err != nil {
		return domain.EditTimeline{}, false, fmt.Errorf("editor re-edit: %w", err)
	}
	was, _ := json.Marshal(before)
	now, _ := json.Marshal(tl)
	return tl, string(was) != string(now), nil
}

// revise asks the model for the changes and puts them into tl.
func (j *Judge) revise(ctx context.Context, in JudgeInput, tl domain.EditTimeline, findings []domain.EditorFinding) error {
	cut, _ := json.Marshal(tl)
	user := fmt.Sprintf("## Brief の Duration\n%s\n\n## Rough Cut（全体 %.1f 秒）\n%s\n\n## Editor Judge の指摘\n%s\n",
		in.Brief.Duration, tl.Duration(), cut, DescribeFindings(findings))
	ans, err := llm.CompleteJSON[struct {
		Clips []revision `json:"clips"`
	}](ctx, j.llm, llm.AgentEditor, llm.Request{System: reeditSystem, User: user})
	if err != nil {
		return err
	}
	for _, r := range ans.Clips {
		if i := r.ClipIndex - 1; i >= 0 && i < len(tl.Clips) && !in.Shots[tl.Clips[i].ShotID].EditingFixed {
			tl.Clips[i] = revised(tl.Clips[i], r)
		}
	}
	return nil
}

// revised is c with the changes of r; a range or a transition the clip cannot take is left out.
func revised(c domain.EditClip, r revision) domain.EditClip {
	ranged := c
	if r.In != nil {
		ranged.In = round3(*r.In)
	}
	if r.Out != nil {
		ranged.Out = round3(*r.Out)
		if ranged.SourceSeconds > 0 {
			ranged.Out = min(ranged.Out, ranged.SourceSeconds)
		}
	}
	if ranged.In >= 0 && !ranged.TooShort() {
		c = ranged
		c.Texts = textel.Fit(c.Texts, c.Length())
	}
	if t := r.Transition; t != nil && t.Type.Valid() && (t.Type == domain.TransitionCut || t.Seconds > 0 && t.Seconds <= domain.MaxTransitionSeconds) {
		c.Transition = *t
	}
	if r.Caption != nil {
		c.Caption = captionOf(*r.Caption)
	}
	return c
}
