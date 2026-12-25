// Package editorapi is the Huma operation of the Edit Timeline (GET /api/v1/projects/{id}/edit-timeline) for mam-timeline-editor. It lives outside router so that
// router stays inside its line limit; router registers it with the other operations of the JSON API.
package editorapi

import (
	"context"
	"errors"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/web/paths"
)

type transitionBody struct {
	Type    string  `json:"type" enum:"cut,fade,fade_black,dissolve,slide_left,slide_right,slide_up,smooth_left,smooth_right,fade_white,zoom_in,hblur,cover_left"`
	Seconds float64 `json:"seconds"`
}

type motionBody struct {
	Type   string  `json:"type" enum:"push_in,pull_out,pan_left,pan_right"`
	Amount float64 `json:"amount" doc:"Share the picture is enlarged by (0.1 is 10 %)"`
	Easing string  `json:"easing" enum:"smooth,linear"`
}

type editClipBody struct {
	ShotID        string           `json:"shot_id"`
	TakeID        string           `json:"take_id"`
	Label         string           `json:"label" doc:"Scene / Shot position, e.g. Scene 1 · Shot 2"`
	Kind          string           `json:"kind" enum:"main,insert,reaction" doc:"main is the story; insert / reaction are cutaways added in editing"`
	Caption       string           `json:"caption,omitempty" doc:"Text drawn over the clip"`
	Texts         []textel.Element `json:"texts,omitempty" doc:"Text elements placed on the clip"`
	Objective     string           `json:"objective,omitempty"`
	SourceSeconds float64          `json:"source_seconds,omitempty" doc:"Length of the Take file"`
	InPoint       float64          `json:"in_point"`
	OutPoint      float64          `json:"out_point"`
	Start         float64          `json:"start" doc:"Second the clip begins at in the video"`
	Transition    transitionBody   `json:"transition" doc:"How the clip follows the one before it"`
	Motion        *motionBody      `json:"motion,omitempty" doc:"Slow camera move of the picture; absent for none"`
	Crop          *editfx.Crop     `json:"crop,omitempty" doc:"Part of the Take picture used, in shares; absent for the whole"`
	EndCard       bool             `json:"end_card" doc:"Laid out as the closing card"`
	Highlight     bool             `json:"highlight" doc:"Product showcase the overlay covers"`
	VideoURL      string           `json:"video_url,omitempty"`
	ThumbnailURL  string           `json:"thumbnail_url,omitempty"`
}

type editTimelineBody struct {
	ID            string           `json:"id" doc:"The version shown; the editor saves against it"`
	VersionNumber int              `json:"version_number"`
	CreatedAt     time.Time        `json:"created_at"`
	Duration      float64          `json:"duration_seconds"`
	Clips         []editClipBody   `json:"clips"`
	Style         styleBody        `json:"style" doc:"Effects of the whole timeline"`
	BranchID      string           `json:"branch_id,omitempty" doc:"The Branch this timeline belongs to; empty for the trunk"`
	SaveURL       string           `json:"save_url" doc:"PUT the clips here (action route)"`
	PreviewURL    string           `json:"preview_url" doc:"The rendered Rough Cut (video/mp4)"`
	Transitions   []string         `json:"transitions"`
	Limits        editorLimitsBody `json:"limits"`
	Readonly      bool             `json:"readonly" doc:"true once the Project has moved past editing"`
}

// styleBody is editfx.TimelineStyle with every field present, so that the editor can show and send it back.
type styleBody struct {
	Preset           string      `json:"preset" doc:"Style Preset the Rough Cut applied; empty for none"`
	Look             lookBody    `json:"look"`
	Overlay          overlayBody `json:"overlay"`
	RichText         bool        `json:"rich_text"`
	CaptionAnimation string      `json:"caption_animation" enum:",fade,slide_up,pop"`
}

type lookBody struct {
	Color    float64 `json:"color"`
	Vignette float64 `json:"vignette"`
	Glow     float64 `json:"glow"`
	Tone     string  `json:"tone" enum:",warm,cool"`
}

type overlayBody struct {
	Kind      string  `json:"kind" enum:"none,light_leak,bokeh,sparkle"`
	Intensity float64 `json:"intensity"`
}

func newStyleBody(s editfx.TimelineStyle) styleBody {
	l, o := s.Look, s.Overlay
	b := styleBody{
		Preset: s.Preset, RichText: s.RichText, CaptionAnimation: s.CaptionAnimation,
		Look:    lookBody{Color: l.Color, Vignette: l.Vignette, Glow: l.Glow, Tone: string(l.Tone)},
		Overlay: overlayBody{Kind: string(o.Kind), Intensity: o.Intensity},
	}
	if o.Kind == "" {
		b.Overlay.Kind = string(editfx.OverlayNone)
	}
	return b
}

type editorLimitsBody struct {
	MinClipSeconds       float64 `json:"min_clip_seconds"`
	MaxTransitionSeconds float64 `json:"max_transition_seconds"`
	MaxCaptionRunes      int     `json:"max_caption_runes"`
	MaxTexts             int     `json:"max_texts"`
	MaxTextRunes         int     `json:"max_text_runes"`
}

func newEditTimelineBody(v service.TimelineView) editTimelineBody {
	b := editTimelineBody{
		ID: v.ID, VersionNumber: v.VersionNumber, CreatedAt: v.CreatedAt, Duration: v.Duration,
		Clips:      make([]editClipBody, len(v.Clips)),
		BranchID:   v.BranchID,
		SaveURL:    paths.EditTimeline(v.ID),
		PreviewURL: paths.EditTimeline(v.ID, "preview"),
		Limits: editorLimitsBody{MinClipSeconds: domain.MinClipSeconds, MaxTransitionSeconds: domain.MaxTransitionSeconds, MaxCaptionRunes: textel.MaxCaptionRunes,
			MaxTexts: textel.MaxElements, MaxTextRunes: textel.MaxTextRunes},
		Readonly: !v.Editable,
		Style:    newStyleBody(v.Timeline.Style),
	}
	for _, t := range editfx.TransitionTypes() {
		b.Transitions = append(b.Transitions, string(t))
	}
	for i, c := range v.Clips {
		b.Clips[i] = editClipBody{
			ShotID: c.ShotID, TakeID: c.TakeID, Kind: clipKind(c.Kind), Caption: c.Caption, Texts: c.Texts, Label: c.Label, Objective: c.Objective, SourceSeconds: c.SourceSeconds,
			InPoint: c.In, OutPoint: c.Out, Start: c.Start, Transition: transitionBody{Type: string(c.Transition.Type), Seconds: c.Transition.Seconds},
			VideoURL: c.VideoURL, ThumbnailURL: c.ThumbnailURL,
			EndCard: c.EndCard, Highlight: c.Highlight,
		}
		if c.Crop != (editfx.Crop{}) {
			b.Clips[i].Crop = &c.Crop
		}
		if m := c.Motion; m.Type != "" {
			b.Clips[i].Motion = &motionBody{Type: string(m.Type), Amount: m.Amount, Easing: string(m.Easing)}
		}
	}
	return b
}

// Register registers GET /api/v1/projects/{id}/edit-timeline: the latest Edit Timeline
// for mam-timeline-editor. The editor saves through PUT /edit-timelines/:id (an action route).
func Register(api huma.API, services *service.Services) {
	type output struct {
		Body editTimelineBody
	}
	huma.Register(api, huma.Operation{
		OperationID: "get-edit-timeline",
		Method:      "GET",
		Path:        paths.APIPrefix + "/projects/{id}/edit-timeline",
		Summary:     "Latest Edit Timeline of a Project (Shot order, Cut Points, Transitions)",
		Tags:        []string{"editor"},
		Errors:      []int{404},
	}, func(ctx context.Context, in *struct {
		ID       string `path:"id" doc:"Project ID"`
		BranchID string `query:"branch_id" doc:"Branch whose Edit Timeline to read; omitted is the trunk"`
	}) (*output, error) {
		v, err := services.Editor.Timeline(ctx, in.ID, in.BranchID)
		if err != nil {
			if errors.Is(err, service.ErrNotFound) {
				return nil, huma.Error404NotFound("Edit Timeline がありません。Rough Cut を作成してください")
			}
			return nil, err
		}
		return &output{Body: newEditTimelineBody(v)}, nil
	})
}

// clipKind is the kind of a clip; a timeline saved before clips had kinds is all story.
func clipKind(k domain.ClipKind) string {
	if k == "" {
		return string(domain.ClipMain)
	}
	return string(k)
}
