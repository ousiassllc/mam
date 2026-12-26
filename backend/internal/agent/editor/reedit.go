package editor

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/editor/endcard"
	"github.com/ousiassllc/mam/backend/internal/agent/editor/visual"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

const reeditSystem = `あなたは AI 動画制作チームの Editor Agent です。Editor Judge の指摘に従って、Rough Cut のクリップを直します。
直せるのはクリップごとの使用区間（in_point / out_point）、そのクリップへ入る Transition、字幕（caption）だけです。素材尺を超える区間は指定できません。
Transition の type は cut / fade / fade_black / dissolve / slide_left / slide_right / slide_up / smooth_left / smooth_right / fade_white / zoom_in / hblur / cover_left のどれかです。
次の JSON オブジェクトだけを返してください。直すクリップだけを入れ、変えない項目は省きます（clip_index は 1 始まり）:
{"clips": [{"clip_index": 2, "in_point": 0, "out_point": 4.5, "transition": {"type": "fade", "seconds": 0.25}, "caption": "字幕"}]}`

// revision is what the model changes on one clip; a nil field stays as it is.
type revision struct {
	ClipIndex  int                `json:"clip_index"`
	In         *float64           `json:"in_point"`
	Out        *float64           `json:"out_point"`
	Transition *domain.Transition `json:"transition"`
	Caption    *string            `json:"caption"`
}

// Reedit is the Editor Agent acting on the findings of a Re-edit: the edits it can settle by rule
// (Advance), the changes the model answers to the findings (when there is a model), the direction of
// the picture (visual.Apply), and the length the transitions took from the Brief Duration, made up as a Rough Cut does (CoverTransitions)
// without undoing a range or a transition the model changed. A required text the model's captions
// took off the screen is laid again. Clips the user fixed stay as they are. changed is false when
// nothing came of it, so that judging again would be pointless. The notes say which transitions making up the length
// shortened or removed.
func (j *Judge) Reedit(ctx context.Context, in JudgeInput, findings []domain.EditorFinding) (tl domain.EditTimeline, notes []string, changed bool, err error) {
	// The cut already runs on under its transitions: the pace is judged as the Editor Judge does.
	had := endcard.TextCounts(in.Timeline.Clips)
	tl, _ = advance(in, in)
	ruled := slices.Clone(tl.Clips) // the cut before the model's changes
	if j.llm != nil {
		if err := j.revise(ctx, in, tl, findings); err != nil {
			return domain.EditTimeline{}, nil, false, fmt.Errorf("editor re-edit: %w", err)
		}
		PlaceRequired(tl, in.Brief.RequiredTexts, in.Shots)
	}
	endcard.Added(tl, had)
	if want, ok := briefSeconds(in); ok {
		planned := 0.0
		for _, c := range tl.Clips {
			planned += c.Length()
		}
		asked := slices.Clone(tl.Clips) // the cut with the model's changes, before its length is made up
		fixed := func(i int) bool { return in.Shots[asked[i].ShotID].EditingFixed }
		changedRange := func(i int) bool { return fixed(i) || asked[i].In != ruled[i].In || asked[i].Out != ruled[i].Out }
		tl, _ = cover(tl, min(want, planned)-tl.Duration(), changedRange, func(i int) bool {
			return fixed(i) || asked[i].Manual.Transition || asked[i].Transition != ruled[i].Transition
		})
		// The model's transitions give way only when keeping them leaves the cut too short for the Brief.
		if tl.Duration() < want*(1-DurationTolerance) {
			tl, _ = cover(tl, min(want, planned)-tl.Duration(), changedRange, func(i int) bool { return fixed(i) || asked[i].Manual.Transition })
		}
		notes = shortened(domain.EditTimeline{Clips: asked}, tl)
	}
	endcard.Refit(tl, in.Timeline.Clips)
	tl, fixes := visual.Apply(visual.Of(tl, in.Direction, in.Shots, in.Brief.RequiredTexts))
	if tl, err = tl.Normalize(); err != nil {
		return domain.EditTimeline{}, nil, false, fmt.Errorf("editor re-edit: %w: %w", llm.ErrInvalidOutput, err)
	}
	before, err := in.Timeline.Normalize()
	if err != nil {
		return domain.EditTimeline{}, nil, false, fmt.Errorf("editor re-edit: %w", err)
	}
	was, _ := json.Marshal(before)
	now, _ := json.Marshal(tl)
	return tl, append(notes, fixes...), string(was) != string(now), nil
}

// shortened are the notes on the transitions of asked that overlap less in got.
func shortened(asked, got domain.EditTimeline) []string {
	var notes []string
	for i := range got.Clips {
		if o := got.OverlapSeconds(i); o < asked.OverlapSeconds(i)-0.001 {
			notes = append(notes, transitionNote(i, o))
		}
	}
	return notes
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
	if t := r.Transition; t != nil && !c.Manual.Transition && t.Type.Valid() && (t.Type == editfx.TransitionCut || t.Seconds > 0 && t.Seconds <= domain.MaxTransitionSeconds) {
		c.Transition = *t
	}
	if r.Caption != nil && !c.Manual.Texts {
		c.Caption = captionOf(*r.Caption)
	}
	return c
}
