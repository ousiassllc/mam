package stylepreset_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/stylepreset"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

func TestResolve_AutoFollowsTheMoodThenTheTemplate(t *testing.T) {
	for _, tc := range []struct {
		template domain.ProductionTemplate
		mood     string
		want     stylepreset.Setting
	}{
		{domain.TemplateProductCM, "高級・ミニマル", stylepreset.Luxury},
		{domain.TemplateDrama, "上質で静か", stylepreset.Luxury},
		{domain.TemplateProductCM, "ポップ・明るい", stylepreset.Pop},
		{domain.TemplateSNSShort, "ナチュラル・温かい", stylepreset.Clean},
		{domain.TemplateProductCM, "透明感のある朝", stylepreset.Clean},
		{domain.TemplateProductCM, "シンプル", stylepreset.Minimal},
		{domain.TemplateProductCM, "クール・スタイリッシュ", stylepreset.Clean},
		{domain.TemplateProductCM, "", stylepreset.Clean},
		{domain.TemplateSNSShort, "", stylepreset.Pop},
		{domain.TemplateDrama, "", stylepreset.Minimal},
		{domain.TemplateAnime, "", stylepreset.Clean},
	} {
		p, ok := stylepreset.Resolve(stylepreset.Auto, string(tc.template), tc.mood)
		require.True(t, ok)
		assert.Equal(t, tc.want, p.Name, "%s %q", tc.template, tc.mood)
	}
}

func TestResolve_AChosenPresetIgnoresTheMoodAndUnspecifiedIsNone(t *testing.T) {
	p, ok := stylepreset.Resolve(stylepreset.Pop, string(domain.TemplateDrama), "高級")
	require.True(t, ok)
	assert.Equal(t, stylepreset.Pop, p.Name)
	_, ok = stylepreset.Resolve(stylepreset.Unspecified, string(domain.TemplateProductCM), "高級")
	assert.False(t, ok)
}

func TestNamed_EveryPresetGivesValidEffectsAndNeverAnimatesThePRMark(t *testing.T) {
	for _, name := range []stylepreset.Setting{stylepreset.Clean, stylepreset.Luxury, stylepreset.Pop, stylepreset.Minimal} {
		p, ok := stylepreset.Named(name)
		require.True(t, ok)
		style, ok := p.Style().Normalize()
		assert.True(t, ok, "%s", name)
		assert.Equal(t, p.Style(), style, "%s is stored as it is given", name)
		for _, m := range p.Motions {
			got, ok := m.Normalize()
			assert.True(t, ok && got == m, "%s motion %v", name, m)
		}
		assert.Empty(t, p.TextAnimation(textel.RolePR), "%s", name)
		assert.Equal(t, name != stylepreset.Minimal, p.RichText, "%s", name)
		assert.True(t, p.EndCard(string(domain.TemplateProductCM)) && p.EndCard(string(domain.TemplateSNSShort)), "%s", name)
		assert.False(t, p.EndCard(string(domain.TemplateDrama)), "%s", name)
	}
	minimal, _ := stylepreset.Named(stylepreset.Minimal)
	assert.Equal(t, editfx.Motion{}, minimal.MotionFor(0))
	assert.Equal(t, editfx.TimelineStyle{Preset: "minimal"}, minimal.Style())
}
