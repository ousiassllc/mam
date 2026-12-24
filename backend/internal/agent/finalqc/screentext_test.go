package finalqc_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/finalqc"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

func screenInput(t *testing.T, w, h int, clips ...domain.EditClip) finalqc.Input {
	t.Helper()
	for i := range clips {
		clips[i].Out = 7.5
		var err error
		clips[i].Caption, clips[i].Texts, err = textel.Normalize(clips[i].Caption, clips[i].Texts, 7.5)
		require.NoError(t, err)
	}
	in := input()
	in.Edit.Timeline.Clips = clips
	in.Audio.Timeline.DurationSeconds = in.Edit.Timeline.Duration()
	in.Width, in.Height = w, h
	in.Required = []textel.Required{{Role: textel.RolePR, Text: "PR"}, {Role: textel.RolePrice, Text: "1,980円"}}
	return in
}

var (
	prMark   = textel.Element{Role: textel.RolePR, Text: "PR"}
	endTexts = []textel.Element{prMark, {Role: textel.RoleProductName, Text: "ネムーバ"}, {Role: textel.RolePrice, Text: "1,980円"}, {Role: textel.RoleCTA, Text: "今すぐ購入"}}
)

func TestCheck_AllRequiredTextsInTheSafeAreaPassOnBothOrientations(t *testing.T) {
	for _, size := range [][2]int{{1080, 1920}, {1920, 1080}} {
		in := screenInput(t, size[0], size[1], domain.EditClip{Texts: []textel.Element{prMark}}, domain.EditClip{Caption: "朝が来た", Texts: endTexts})

		assert.Empty(t, finalqc.Check(in), size)
	}
}

func TestCheck_ReportsMissingTextsNGExpressionsAndOverflow(t *testing.T) {
	tall := textel.Element{Text: strings.Repeat("あ\n", 4)}
	in := screenInput(t, 320, 180,
		domain.EditClip{Caption: "必ず眠れる", Texts: []textel.Element{tall, tall, tall, tall, tall, tall, tall, tall}},
		domain.EditClip{Texts: []textel.Element{prMark}})
	in.Brand = domain.BrandConstraints{{Type: domain.BrandForbidden, Level: domain.EnforceLock, Text: "必ず眠れる"}}

	got := finalqc.Check(in)

	assert.ElementsMatch(t, []string{"required_text", "required_text", "safe_area", "brand_forbidden"}, checks(got))
	assert.Equal(t, domain.StateEditing, finalqc.ReturnStage(got))
}

func TestCheck_ATimelineSavedBeforeTextElementsIsCheckedAsBefore(t *testing.T) {
	var tl domain.EditTimeline
	require.NoError(t, json.Unmarshal([]byte(`{"clips":[{"shot_id":"s","take_id":"t","in":0,"out":15,"transition":{"type":"cut"},"caption":"朝が来た"}]}`), &tl))
	in := input()
	in.Edit.Timeline = tl
	in.Width, in.Height = 1080, 1920
	in.Audio.Timeline.DurationSeconds = tl.Duration()

	assert.Empty(t, finalqc.Check(in))
}

func TestCheck_BrandTextsSplitAcrossLinesAreMatched(t *testing.T) {
	in := screenInput(t, 1080, 1920, domain.EditClip{Texts: append([]textel.Element{
		{Text: "絶対 \n痩せる"}, {Text: "no\nrisk"}, {Text: "効果には\n個人差があります"},
	}, endTexts...)})
	in.Brand = domain.BrandConstraints{
		{Type: domain.BrandForbidden, Level: domain.EnforceLock, Text: "絶対痩せる"},
		{Type: domain.BrandForbidden, Level: domain.EnforceLock, Text: "no risk"},
		{Type: domain.BrandDisclaimer, Level: domain.EnforceLock, Text: "効果には個人差があります"},
	}

	assert.Equal(t, []string{"brand_forbidden", "brand_forbidden"}, checks(finalqc.Check(in)))
}
