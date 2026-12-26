package visual_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/agent/editor/visual"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// Telops that play a role but are written as plain text are told apart from subtitles, and one Re-edit gives them
// their role.
func TestJudge_TelopsWithoutTheLookOfTheirRole(t *testing.T) {
	in := slideshow()
	in.Direction.Measures = nil
	in.Brief.RequiredTexts = []textel.Required{{Role: textel.RoleProductName, Text: "NEMUVA"}}
	in.Timeline.Style.CaptionAnimation = "fade"
	in.Timeline.Clips[0].Caption = "1,280円（税込）／7枚入り"
	in.Timeline.Clips[1].Texts = []textel.Element{
		{Role: textel.RoleBody, Text: "NEMUVA", Animation: textel.AnimationFade},
		{Role: textel.RoleBody, Text: "商品詳細はこちら"},
		{Role: textel.RoleBody, Text: "朝までうるおう"},
	}
	before, err := in.Timeline.Normalize()
	require.NoError(t, err)
	in.Timeline = before
	judge := editor.NewJudge(nil)
	verdict, findings, err := judge.Judge(context.Background(), in)
	require.NoError(t, err)
	require.Equal(t, domain.EditorReEdit, verdict)

	tl, _, changed, err := judge.Reedit(context.Background(), in, findings)

	require.NoError(t, err)
	assert.True(t, changed)
	assert.Empty(t, tl.Clips[0].Caption)
	require.Len(t, tl.Clips[0].Texts, 1)
	assert.Equal(t, textel.RolePrice, tl.Clips[0].Texts[0].Role)
	got := []textel.Role{}
	for _, e := range tl.Clips[1].Texts {
		got = append(got, e.Role)
	}
	assert.Equal(t, []textel.Role{textel.RoleProductName, textel.RoleCTA, textel.RoleBody}, got)
	in.Timeline = tl
	assert.Empty(t, visual.Findings(clipsOf(in)))
}

func TestFindings_PlainSubtitlesNeedNoRole(t *testing.T) {
	in := slideshow()
	in.Direction.Measures = nil
	in.Timeline.Style.CaptionAnimation = "fade"
	in.Timeline.Clips[0].Caption = "お探しのものはこちら" // not the closing clip
	in.Timeline.Clips[1].Caption = "100円玉を握りしめて歩いた"

	assert.Empty(t, visual.Findings(clipsOf(in)))
}
