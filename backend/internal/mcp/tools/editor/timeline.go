package editor

import (
	"context"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/service/editplace"
)

// TimelineOutput is an Edit Timeline version with its clips (GET /api/v1/projects/{id}/edit-timeline).
type TimelineOutput struct {
	TimelineHead
	Clips  []ClipOut `json:"clips"`
	Style  StyleOut  `json:"style" jsonschema:"タイムライン全体の演出"`
	Limits Limits    `json:"limits"`
}

// ClipOut is a clip of the Edit Timeline with what the editor shows of its Shot.
type ClipOut struct {
	Index         int               `json:"index" jsonschema:"1 始まりの位置（Editor Judge の clip_index と同じ）"`
	ShotID        string            `json:"shot_id"`
	TakeID        string            `json:"take_id"`
	Label         string            `json:"label" jsonschema:"Scene 1 · Shot 2 のような名前"`
	Objective     string            `json:"objective,omitempty"`
	Kind          string            `json:"kind" jsonschema:"main（本編）, insert, reaction（編集で足したカットアウェイ）"`
	Caption       string            `json:"caption,omitempty"`
	Texts         []textel.Element  `json:"texts,omitempty" jsonschema:"画面に重ねるテキスト要素"`
	InPoint       float64           `json:"in_point" jsonschema:"Take の何秒目から使うか"`
	OutPoint      float64           `json:"out_point" jsonschema:"Take の何秒目まで使うか"`
	SourceSeconds float64           `json:"source_seconds,omitempty" jsonschema:"Take ファイルの長さ"`
	StartSeconds  float64           `json:"start_seconds" jsonschema:"仕上がりの動画でクリップが始まる秒"`
	Transition    TransitionOut     `json:"transition"`
	Motion        editfx.Motion     `json:"motion,omitzero" jsonschema:"映像に掛けるカメラモーション（無しなら省略）"`
	Crop          editfx.Crop       `json:"crop,omitzero" jsonschema:"Take の映像の使う範囲（割合。全体なら省略）"`
	EndCard       bool              `json:"end_card,omitempty" jsonschema:"締めのエンドカードとして組む"`
	Highlight     bool              `json:"highlight,omitempty" jsonschema:"商品の見せ場（オーバーレイを全体に掛ける）"`
	Manual        editfx.ClipManual `json:"manual,omitzero" jsonschema:"手動で指定した演出（Rough Cut を作り直しても残る）"`
}

// TransitionOut is the transition into a clip.
type TransitionOut struct {
	Type    string  `json:"type" jsonschema:"cut, fade, fade_black, dissolve, slide_left, slide_right, slide_up, smooth_left, smooth_right, fade_white, zoom_in, hblur, cover_left"`
	Seconds float64 `json:"seconds"`
}

// Limits are the bounds the save checks.
type Limits struct {
	MinClipSeconds       float64 `json:"min_clip_seconds"`
	MaxTransitionSeconds float64 `json:"max_transition_seconds"`
	MaxCaptionRunes      int     `json:"max_caption_runes"`
	MaxTexts             int     `json:"max_texts"`
	MaxTextRunes         int     `json:"max_text_runes"`
	MaxClips             int     `json:"max_clips"`
}

// NewTimelineOutput turns an Edit Timeline version of the service into the output of the tools.
func NewTimelineOutput(t service.TimelineView) TimelineOutput {
	out := TimelineOutput{
		TimelineHead: newTimelineHead(t),
		Style:        styleOut(t.Timeline.Style),
		Clips:        make([]ClipOut, 0, len(t.Clips)),
		Limits: Limits{
			MinClipSeconds: domain.MinClipSeconds, MaxTransitionSeconds: domain.MaxTransitionSeconds,
			MaxCaptionRunes: textel.MaxCaptionRunes, MaxClips: domain.MaxClips,
			MaxTexts: textel.MaxElements, MaxTextRunes: textel.MaxTextRunes,
		},
	}
	for i, c := range t.Clips {
		out.Clips = append(out.Clips, ClipOut{
			Index: i + 1, ShotID: c.ShotID, TakeID: c.TakeID, Label: c.Label, Objective: c.Objective, Kind: string(clipKind(c.Kind)),
			Caption: c.Caption, Texts: c.Texts, InPoint: c.In, OutPoint: c.Out, SourceSeconds: c.SourceSeconds, StartSeconds: c.Start,
			Transition: TransitionOut{Type: string(c.Transition.Type), Seconds: c.Transition.Seconds}, Motion: c.Motion,
			Crop: c.Crop, EndCard: c.EndCard, Highlight: c.Highlight, Manual: c.Manual,
		})
	}
	return out
}

// clipKind is the kind of a clip; a timeline saved before clips had kinds is all story.
func clipKind(k domain.ClipKind) domain.ClipKind {
	if k == "" {
		return domain.ClipMain
	}
	return k
}

func getTimeline(svc *service.EditorService) mcpkit.Handler[ViewInput, TimelineOutput] {
	return func(ctx context.Context, in ViewInput) (TimelineOutput, error) {
		t, err := svc.Timeline(ctx, in.ProjectID, in.BranchID)
		if err != nil {
			return TimelineOutput{}, err
		}
		return NewTimelineOutput(t), nil
	}
}

// SaveInput is the clips to save as the next version of the Edit Timeline.
type SaveInput struct {
	TimelineID string   `json:"timeline_id" jsonschema:"編集の土台にした版の ID（get_edit_timeline の id）。これより新しい版があると conflict"`
	Clips      []ClipIn `json:"clips" jsonschema:"保存するクリップを再生順に。全クリップを渡す（差分ではない）"`
	Style      StyleIn  `json:"style,omitempty" jsonschema:"タイムライン全体の演出。省略した項目は土台の版のまま"`
}

// ClipIn is a clip to save.
type ClipIn struct {
	ShotID     string           `json:"shot_id"`
	TakeID     string           `json:"take_id" jsonschema:"その Shot の Take"`
	Kind       string           `json:"kind,omitempty" jsonschema:"main（既定）, insert, reaction"`
	Caption    string           `json:"caption,omitempty" jsonschema:"字幕（60 文字以内）"`
	Texts      []textel.Element `json:"texts,omitempty" jsonschema:"テキスト要素（PR・商品名・価格・CTA・本文。最大 8 個）。省略すると無しになる"`
	InPoint    float64          `json:"in_point" jsonschema:"Take の何秒目から使うか"`
	OutPoint   float64          `json:"out_point" jsonschema:"Take の何秒目まで使うか。区間は 0.5 秒以上で Take の長さ以内"`
	Transition TransitionIn     `json:"transition,omitempty" jsonschema:"このクリップへ入る Transition（先頭クリップは cut）"`
	Motion     MotionIn         `json:"motion,omitempty" jsonschema:"映像に掛けるゆっくりしたカメラモーション。テキストは動かない。省略すると無しになる"`
	Crop       *editfx.Crop     `json:"crop,omitempty" jsonschema:"Take の映像の使う範囲（x, y, w, h は割合。w, h は 0.3 以上。{} で全体）。省略すると土台の版のまま"`
	EndCard    *bool            `json:"end_card,omitempty" jsonschema:"エンドカード。省略すると土台の版のまま"`
	Highlight  *bool            `json:"highlight,omitempty" jsonschema:"商品の見せ場。省略すると土台の版のまま"`
}

// MotionIn is the camera move of a clip; an empty type is none.
type MotionIn struct {
	Type   string  `json:"type,omitempty" jsonschema:"none（既定）, push_in, pull_out, pan_left, pan_right"`
	Amount float64 `json:"amount,omitempty" jsonschema:"拡大する割合。0.1 が 10%（既定 0.1、最大 0.3）"`
	Easing string  `json:"easing,omitempty" jsonschema:"smooth（既定。始まりと終わりがゆっくり）, linear"`
}

// TransitionIn is the transition into a clip; an empty type is a cut.
type TransitionIn struct {
	Type    string  `json:"type,omitempty" jsonschema:"cut（既定）, fade, fade_black, dissolve（穏やかな重ね）, slide_left, slide_right, slide_up, smooth_left, smooth_right, cover_left（場面転換・テンポアップ、0.25〜0.4 秒）, zoom_in, fade_white（商品への寄り・決め）, hblur（高級・しっとり。fade / fade_black と同じく 0.3〜0.5 秒）。基本は 0.5 秒未満"`
	Seconds float64 `json:"seconds,omitempty" jsonschema:"cut 以外では 0 より長く 2 秒以下"`
}

func saveTimeline(svc *service.EditorService) mcpkit.Handler[SaveInput, TimelineOutput] {
	return func(ctx context.Context, in SaveInput) (TimelineOutput, error) {
		req := editplace.SaveRequest{Clips: make([]editplace.SaveClip, len(in.Clips)), Style: in.Style.save()}
		for i, c := range in.Clips {
			req.Clips[i] = editplace.SaveClip{
				EditClip: domain.EditClip{
					ShotID: c.ShotID, TakeID: c.TakeID, Kind: domain.ClipKind(c.Kind), Caption: c.Caption, Texts: c.Texts, In: c.InPoint, Out: c.OutPoint,
					Transition: domain.Transition{Type: editfx.TransitionType(c.Transition.Type), Seconds: c.Transition.Seconds},
					Motion:     editfx.Motion{Type: editfx.MotionType(c.Motion.Type), Amount: c.Motion.Amount, Easing: editfx.MotionEasing(c.Motion.Easing)},
				},
				Crop: c.Crop, EndCard: c.EndCard, Highlight: c.Highlight,
			}
		}
		saved, err := svc.SaveTimeline(ctx, in.TimelineID, req)
		if err != nil {
			return TimelineOutput{}, err
		}
		return NewTimelineOutput(saved), nil
	}
}
