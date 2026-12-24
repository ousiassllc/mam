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
	assert.Equal(t, []textel.Element{{Role: textel.RolePR, Text: "PR"}}, clips[1].Texts)
}
