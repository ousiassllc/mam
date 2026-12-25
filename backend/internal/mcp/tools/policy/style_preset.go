package policy

import (
	"context"
	"errors"

	"github.com/ousiassllc/mam/backend/internal/domain/stylepreset"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/service/stylesvc"
)

// StylePreset is the Style Preset of a Project.
type StylePreset struct {
	Setting  string `json:"style_preset" jsonschema:"指定: 空（指定なし。従来どおり）, auto, clean, luxury, pop, minimal"`
	Resolved string `json:"resolved_style_preset" jsonschema:"次の Rough Cut に適用するプリセット（auto は Production Template と Mood から選んだもの。指定なしは空）"`
	// SoundEffects is data only: editing does not add sound effects from it.
	SoundEffects string `json:"sound_effects_direction" jsonschema:"プリセットの効果音の方向: none, light, rich（指定なしは空。情報のみで、まだ音声には反映しない）"`
}

func stylePresetOf(v stylesvc.View) StylePreset {
	out := StylePreset{Setting: string(v.Setting)}
	if p := v.Preset; p != nil {
		out.Resolved, out.SoundEffects = string(p.Name), string(p.SoundEffects)
	}
	return out
}

// SetStylePresetInput is the setting to switch to.
type SetStylePresetInput struct {
	ProjectID   string `json:"project_id"`
	StylePreset string `json:"style_preset" jsonschema:"空（指定なし）, auto, clean, luxury, pop, minimal"`
}

// SetStylePresetOutput is the saved setting.
type SetStylePresetOutput struct {
	ProjectID string `json:"project_id"`
	StylePreset
}

func (h handlers) setStylePreset(ctx context.Context, in SetStylePresetInput) (SetStylePresetOutput, error) {
	v, err := h.styles.Set(ctx, in.ProjectID, stylepreset.Setting(in.StylePreset))
	if err != nil {
		return SetStylePresetOutput{}, styleError(err)
	}
	return SetStylePresetOutput{ProjectID: in.ProjectID, StylePreset: stylePresetOf(v)}, nil
}

// styleError turns a refusal of stylesvc into the error of package service the tools report.
func styleError(err error) error {
	switch {
	case errors.Is(err, stylesvc.ErrNotFound):
		return service.ErrNotFound
	case errors.Is(err, stylesvc.ErrInvalidPreset):
		return &service.ValidationError{Field: "style_preset", Message: err.Error()}
	}
	return err
}
