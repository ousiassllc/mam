package editor_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

func TestAdvance_LaysTheRequiredTextsOverTheCut(t *testing.T) {
	pr := textel.Required{Role: textel.RolePR, Text: "PR"}
	name := textel.Required{Role: textel.RoleProductName, Text: "ネムーバ"}
	price := textel.Required{Role: textel.RolePrice, Text: "1,980円"}
	cta := textel.Required{Role: textel.RoleCTA, Text: "今すぐ購入"}
	clip := func(shot string) domain.EditClip { return domain.EditClip{ShotID: shot, Out: 2} }
	in := editor.JudgeInput{
		Brief:    domain.Brief{RequiredTexts: []textel.Required{pr, name, price, cta}},
		Timeline: domain.EditTimeline{Clips: []domain.EditClip{clip("a"), clip("b"), clip("fixed")}},
		Shots:    map[string]editor.ShotFacts{"a": {Texts: []textel.Required{name}}, "b": {}, "fixed": {EditingFixed: true}},
	}

	tl, notes := editor.Advance(in)

	texts := func(c domain.EditClip) (out []string) {
		for _, e := range c.Texts {
			out = append(out, e.Text)
		}
		return out
	}
	require.Len(t, tl.Clips, 3)
	assert.Equal(t, []string{"PR", "ネムーバ"}, texts(tl.Clips[0]), "the storyboard chose the Shot of the product name")
	assert.Equal(t, []string{"PR", "1,980円", "今すぐ購入"}, texts(tl.Clips[1]), "the rest closes the cut")
	assert.Empty(t, tl.Clips[2].Texts, "a clip the user fixed is left alone")
	assert.NotEmpty(t, notes)

	in.Timeline = tl
	again, _ := editor.Advance(in)
	assert.Equal(t, tl, again, "texts already shown are not added twice")
}

func TestMarkInserted_OnlyTheAddedClipsGetThePRMark(t *testing.T) {
	clips := []domain.EditClip{{ShotID: "old"}, {ShotID: "new"}}

	editor.MarkInserted(clips, []domain.ReshootRequest{{ShotID: "new"}}, []textel.Required{{Role: textel.RolePR, Text: "PR"}, {Role: textel.RolePrice, Text: "1,980円"}})

	assert.Empty(t, clips[0].Texts)
	assert.Equal(t, []textel.Element{{Role: textel.RolePR, Text: "PR", Align: textel.AlignLeft}}, clips[1].Texts)
}

// Regression test of Issue #1324: the PR mark lay over the logo at the top centre, the price and the
// call to action over the product package at the bottom.
func TestAdvance_KeepsTheRequiredTextsOffTheLogoAndTheProduct(t *testing.T) {
	in := editor.JudgeInput{
		Brief: domain.Brief{RequiredTexts: []textel.Required{
			{Role: textel.RolePrice, Text: "1,280円（税込）／7枚入り"}, {Role: textel.RoleCTA, Text: "商品詳細はこちら"}, {Role: textel.RolePR, Text: "PR"},
		}},
		Timeline: domain.EditTimeline{Clips: []domain.EditClip{{ShotID: "a", Out: 5}}},
		Shots:    map[string]editor.ShotFacts{"a": {HasProduct: true}},
	}

	tl, _ := editor.Advance(in)

	require.Len(t, tl.Clips[0].Texts, 3)
	assert.Equal(t, textel.Element{Role: textel.RolePR, Text: "PR", Align: textel.AlignLeft}, tl.Clips[0].Texts[0], "the corner of the first row")
	assert.Equal(t, textel.PositionTop, tl.Clips[0].Texts[1].Position)
	assert.Equal(t, textel.PositionTop, tl.Clips[0].Texts[2].Position)
}

// Regression test of Issue #1324: the telops of the script were missing under PRODUCT / CM, which does not rank Caption.
// Telops sharing a Shot are matched with the required texts one by one, so that the price and the call to action are
// laid at the top and not run together into a caption over the product; a required telop does not take the
// subtitle of the spoken line away.
func TestAdvance_MatchesEachTelopOfAShotWithTheRequiredTexts(t *testing.T) {
	in := input(domain.TemplateSNSShort, "", clip("a", 3), clip("b", 3))
	in.Brief.RequiredTexts = []textel.Required{
		{Role: textel.RolePrice, Text: "1,280円（税込）／7枚入り"},
		{Role: textel.RoleCTA, Text: "商品詳細はこちら"},
	}
	in.Shots = map[string]editor.ShotFacts{
		"a": {Dialogue: "ナレーション: ぐっすり眠れる", Telop: "商品詳細はこちら"},
		"b": {Telop: "1,280円（税込）\n商品詳細はこちら\n今夜から"},
	}

	got, _ := editor.Advance(in)

	assert.Equal(t, "ぐっすり眠れる", got.Clips[0].Caption)
	assert.Equal(t, "今夜から", got.Clips[1].Caption, "a part of the price and the call to action are left to the elements")
	placed := map[string]textel.Position{}
	for _, c := range got.Clips {
		for _, e := range c.Texts {
			placed[e.Text] = e.Position
		}
	}
	assert.Equal(t, map[string]textel.Position{"1,280円（税込）／7枚入り": textel.PositionTop, "商品詳細はこちら": textel.PositionTop}, placed)
}

// A telop with more than the required text (a mark, or two texts in one) is still laid as elements at the top, not as a
// caption over the product; a part of a required text placed elsewhere is not lost; narration reading the call to action
// does not take its element away.
func TestAdvance_LaysTheRequiredTextsWrittenInsideALongerTelop(t *testing.T) {
	price := textel.Required{Role: textel.RolePrice, Text: "1,280円（税込）／7枚入り"}
	cta := textel.Required{Role: textel.RoleCTA, Text: "商品詳細はこちら"}
	in := input(domain.TemplateSNSShort, "", clip("a", 3), clip("b", 3), clip("c", 3))
	in.Brief.RequiredTexts = []textel.Required{price, cta}
	in.Shots = map[string]editor.ShotFacts{
		"a": {Telop: "1,280円（税込）"},
		"b": {Telop: "商品詳細はこちら！", Dialogue: "ナレーション: 商品詳細はこちら"},
		"c": {Telop: "1,280円（税込）／7枚入り 商品詳細はこちら"},
	}

	got, _ := editor.Advance(in)

	assert.Equal(t, "1,280円（税込）", got.Clips[0].Caption)
	assert.Empty(t, got.Clips[0].Texts)
	assert.Equal(t, "商品詳細はこちら", got.Clips[1].Caption, "the subtitle of the narration")
	require.Len(t, got.Clips[1].Texts, 1)
	assert.Equal(t, "商品詳細はこちら", got.Clips[1].Texts[0].Text)
	assert.Empty(t, got.Clips[2].Caption)
	require.Len(t, got.Clips[2].Texts, 2)
	for _, e := range got.Clips[2].Texts {
		assert.Equal(t, textel.PositionTop, e.Position, e.Text)
	}
}

func TestAdvance_DoesNotCutARequiredTextOutOfATelopSentence(t *testing.T) {
	in := input(domain.TemplateProductCM, "", clip("a", 3))
	in.Brief.RequiredTexts = []textel.Required{{Role: textel.RoleProductName, Text: "NEMUVA"}}
	in.Shots = map[string]editor.ShotFacts{"a": {Telop: "NEMUVAで眠りを整える"}}

	got, _ := editor.Advance(in)

	assert.Equal(t, "NEMUVAで眠りを整える", got.Clips[0].Caption)
}

// A pace cut of an edited timeline must not leave a text element starting after the clip ends: Normalize would refuse the re-edit.
func TestAdvance_MovesTheTextsOfACutClipInsideIt(t *testing.T) {
	long := clip("a", 8)
	long.Texts = []textel.Element{{Role: textel.RoleBody, Text: "あとで出る", Start: 7}}
	in := input(domain.TemplateSNSShort, "5秒", long)

	got, _ := editor.Advance(in)

	require.Less(t, got.Clips[0].Length(), 7.0)
	_, err := got.Normalize()
	assert.NoError(t, err)
}

func TestAdvance_WritesTheTelopOfEveryShotWhateverTheTemplate(t *testing.T) {
	in := editor.JudgeInput{
		Brief:    domain.Brief{RequiredTexts: []textel.Required{{Role: textel.RoleBody, Text: "朝まで快眠"}}},
		Template: domain.TemplateProductCM,
		Timeline: domain.EditTimeline{Clips: []domain.EditClip{{ShotID: "a", Out: 2}, {ShotID: "b", Out: 2}, {ShotID: "c", Out: 2}}},
		Shots: map[string]editor.ShotFacts{
			"a": {Telop: "眠れない夜に"}, "b": {Dialogue: "テロップ: ふわり軽い"}, "c": {Telop: "朝まで快眠"},
		},
	}

	tl, _ := editor.Advance(in)

	assert.Equal(t, "眠れない夜に", tl.Clips[0].Caption)
	assert.Equal(t, "ふわり軽い", tl.Clips[1].Caption)
	assert.Empty(t, tl.Clips[2].Caption, "a required text is written once, as a text element")
	require.Len(t, tl.Clips[2].Texts, 1)
}

// A telop that writes a required text does not take it away from the Shot the storyboard chose for it.
func TestAdvance_ATelopDoesNotDropTheStoryboardsChoice(t *testing.T) {
	name := textel.Required{Role: textel.RoleProductName, Text: "NEMUVA"}
	in := editor.JudgeInput{
		Brief:    domain.Brief{RequiredTexts: []textel.Required{name}},
		Timeline: domain.EditTimeline{Clips: []domain.EditClip{{ShotID: "a", Out: 2}, {ShotID: "end", Out: 2}}},
		Shots:    map[string]editor.ShotFacts{"a": {Telop: "NEMUVAで眠りを整える"}, "end": {Texts: []textel.Required{name}}},
	}

	tl, _ := editor.Advance(in)

	require.Len(t, tl.Clips[0].Texts, 1)
	require.Len(t, tl.Clips[1].Texts, 1)
	assert.Equal(t, "NEMUVA", tl.Clips[1].Texts[0].Text)
}
