package endcard_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/editor/endcard"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

func timeline() domain.EditTimeline {
	texts := []textel.Element{
		{Role: textel.RoleCTA, Text: "商品詳細はこちら", Position: textel.PositionBottom},
		{Role: textel.RolePrice, Text: "1,280円", Position: textel.PositionMiddle, Duration: 1},
		{Role: textel.RoleProductName, Text: "ネムーバ", Position: textel.PositionBottom},
	}
	return domain.EditTimeline{Clips: []domain.EditClip{
		{ShotID: "a", Out: 3, Texts: append([]textel.Element(nil), texts...)},
		{ShotID: "b", Out: 3, Texts: texts},
	}}
}

func never(int) bool { return false }

func TestApply_ShowsThePriceThenTheCTAOnTheLastClip(t *testing.T) {
	for _, template := range []domain.ProductionTemplate{domain.TemplateProductCM, domain.TemplateSNSShort} {
		tl := timeline()
		first := tl.Clips[0]

		notes := endcard.Apply(&tl, template, true, never)

		require.Len(t, notes, 1)
		assert.Equal(t, first, tl.Clips[0], "no other clip changes")
		last := tl.Clips[1]
		assert.True(t, last.EndCard)
		require.Len(t, last.Texts, 3, "nothing is added")
		name, price, cta := last.Texts[0], last.Texts[1], last.Texts[2]
		assert.Equal(t, textel.RoleProductName, name.Role)
		assert.Equal(t, textel.PositionTop, name.Position)
		assert.Equal(t, textel.RolePrice, price.Role)
		assert.Equal(t, textel.RoleCTA, cta.Role)
		for _, e := range []textel.Element{price, cta} {
			assert.Equal(t, textel.PositionBottom, e.Position)
			assert.Zero(t, e.Duration)
			assert.NotEmpty(t, e.Animation)
		}
		assert.Greater(t, price.Start, 0.0)
		assert.Greater(t, cta.Start, price.Start)
		assert.Less(t, cta.Start, last.Length())
		_, _, err := textel.Normalize("", last.Texts, last.Length())
		assert.NoError(t, err)
	}
}

func TestApply_StaggersWithinAShortClip(t *testing.T) {
	tl := timeline()
	tl.Clips[1].Out = domain.MinClipSeconds

	endcard.Apply(&tl, domain.TemplateProductCM, true, never)

	price, cta := tl.Clips[1].Texts[1], tl.Clips[1].Texts[2]
	assert.Less(t, price.Start, cta.Start)
	assert.Less(t, cta.Start, domain.MinClipSeconds)
}

func TestApply_LeavesAloneWhatItMay(t *testing.T) {
	for name, c := range map[string]struct {
		template domain.ProductionTemplate
		skip     bool
		manual   editfx.ClipManual
	}{
		"drama":                  {template: domain.TemplateDrama},
		"skipped":                {template: domain.TemplateProductCM, skip: true},
		"card taken off by hand": {template: domain.TemplateProductCM, manual: editfx.ClipManual{Layout: true, EndCard: true}},
	} {
		tl := timeline()
		tl.Clips[1].Manual = c.manual
		before := tl.Clips[1]

		assert.Empty(t, endcard.Apply(&tl, c.template, true, func(int) bool { return c.skip }), name)
		assert.Equal(t, before, tl.Clips[1], name)
	}
}

func TestApply_KeepsTextsSetByHand(t *testing.T) {
	tl := timeline()
	tl.Clips[1].Manual.Texts = true
	want := timeline().Clips[1].Texts

	endcard.Apply(&tl, domain.TemplateProductCM, true, never)

	assert.True(t, tl.Clips[1].EndCard)
	assert.Equal(t, want, tl.Clips[1].Texts)
}

func TestApply_WithoutAnimationThePriceAndTheCallToActionStillFollowEachOther(t *testing.T) {
	tl := domain.EditTimeline{Clips: []domain.EditClip{{Out: 3, Texts: []textel.Element{
		{Role: textel.RolePrice, Text: "1,280円", Animation: textel.AnimationPop}, {Role: textel.RoleCTA, Text: "こちら"},
	}}}}

	endcard.Apply(&tl, domain.TemplateProductCM, false, never)

	texts := tl.Clips[0].Texts
	require.Len(t, texts, 2)
	assert.Less(t, texts[0].Start, texts[1].Start)
	assert.Empty(t, texts[0].Animation)
	assert.Empty(t, texts[1].Animation)
}

// A call to action laid on an end card that already has a price follows it, and the texts that were there stay.
func TestAdded_ACallToActionLaidOnAnEndCardFollowsThePriceThere(t *testing.T) {
	price := textel.Element{Role: textel.RolePrice, Text: "1,280円", Position: textel.PositionBottom, Start: 0.3}
	tl := domain.EditTimeline{Clips: []domain.EditClip{{ShotID: "a", Out: 3, EndCard: true, Texts: []textel.Element{price}}}}
	had := endcard.TextCounts(tl.Clips)
	tl.Clips[0].Texts = append(tl.Clips[0].Texts, textel.Element{Role: textel.RoleCTA, Text: "詳しくはこちら", Position: textel.PositionTop})

	endcard.Added(tl, had)

	require.Len(t, tl.Clips[0].Texts, 2)
	assert.Equal(t, price, tl.Clips[0].Texts[0])
	cta := tl.Clips[0].Texts[1]
	assert.Equal(t, textel.PositionBottom, cta.Position)
	assert.Greater(t, cta.Start, price.Start)
}
