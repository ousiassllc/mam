package textel_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

func TestWrap(t *testing.T) {
	tests := []struct {
		name, text string
		width      int
		want       string
	}{
		{"fits", "朝が来た", 10, "朝が来た"},
		{"breaks a wide text at the width", "あいうえおかきくけこ", 5, "あいうえお\nかきくけこ"},
		{"prefers a space in the last half of the line", "one two three four", 10, "one two\nthree four"},
		{"never cuts the text, whatever the number of lines", "あいうえおかきくけこさしすせそた", 5, "あいうえお\nかきくけこ\nさしすせそ\nた"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, textel.Wrap(tc.text, tc.width))
		})
	}
}

func TestNormalize_KeepsLineBreaksAndFillsDefaults(t *testing.T) {
	caption, got, err := textel.Normalize(" 朝が\n来た ", []textel.Element{
		{Role: textel.RolePR, Text: "PR"},
		{Text: "  一行目 \r\n\n 二行目  "},
		{Text: " \n "},
	}, 2)

	require.NoError(t, err)
	assert.Equal(t, "朝が 来た", caption, "the caption keeps its one-line form")
	assert.Equal(t, []textel.Element{
		{Role: textel.RolePR, Text: "PR", Position: textel.PositionTop, Align: textel.AlignCenter},
		{Role: textel.RoleBody, Text: "一行目\n二行目", Position: textel.PositionBottom, Align: textel.AlignCenter},
	}, got)
}

func TestNormalize_RefusesWhatCannotBeDrawnAsAsked(t *testing.T) {
	long := strings.Repeat("あ", textel.MaxTextRunes+1)
	for name, e := range map[string]textel.Element{
		"too long":          {Text: long},
		"too many lines":    {Text: "a\nb\nc\nd\ne"},
		"unknown role":      {Text: "a", Role: "x"},
		"unknown position":  {Text: "a", Position: "x"},
		"unknown align":     {Text: "a", Align: "x"},
		"negative start":    {Text: "a", Start: -1},
		"starts at the end": {Text: "a", Start: 2},
		"negative duration": {Text: "a", Duration: -1},
	} {
		_, _, err := textel.Normalize("", []textel.Element{e}, 2)
		assert.Error(t, err, name)
	}
	_, _, err := textel.Normalize("", make([]textel.Element, textel.MaxElements+1), 2)
	assert.NoError(t, err, "empty elements do not count")
}

func TestLayout_KeepsElementsApartInsideTheSafeArea(t *testing.T) {
	_, elements, err := textel.Normalize("", []textel.Element{
		{Role: textel.RolePR, Text: "PR", Align: textel.AlignLeft},
		{Role: textel.RoleBody, Text: "ぐっすり眠れる\nまくら", Position: textel.PositionMiddle},
		{Role: textel.RoleProductName, Text: "NEMUVA ピロー"},
		{Role: textel.RolePrice, Text: "¥1,980（税込）"},
		{Role: textel.RoleCTA, Text: "今すぐチェック\n詳しくはプロフィールへ"},
	}, 3)
	require.NoError(t, err)

	for name, size := range map[string][2]int{"9:16": {1080, 1920}, "16:9": {1920, 1080}, "1:1": {1080, 1080}, "4:5": {1080, 1350}, "draft": {320, 180}} {
		w, h := size[0], size[1]
		safe := textel.SafeArea(w, h)

		blocks, fits := textel.Layout(elements, w, h, h)

		require.Len(t, blocks, len(elements), name)
		if name != "draft" {
			assert.True(t, fits, name)
		}
		if !fits {
			continue
		}
		for i, a := range blocks {
			assert.GreaterOrEqual(t, a.Top, safe.Top, name)
			assert.LessOrEqual(t, a.Bottom, safe.Bottom, name)
			for _, b := range blocks[i+1:] {
				assert.True(t, a.Bottom <= b.Top || b.Bottom <= a.Top, "%s: %q and %q overlap", name, a.Element.Text, b.Element.Text)
			}
		}
		assert.Less(t, blocks[2].Top, blocks[3].Top, "%s: the bottom stack reads in the order given", name)
		assert.Less(t, blocks[3].Top, blocks[4].Top, name)
	}
}

func TestLayout_ElementsShownOneAfterAnotherShareAPlace(t *testing.T) {
	blocks, fits := textel.Layout([]textel.Element{
		{Role: textel.RoleBody, Text: "前半", Position: textel.PositionBottom, Duration: 1},
		{Role: textel.RoleBody, Text: "後半", Position: textel.PositionBottom, Start: 1},
	}, 1080, 1920, 1000)

	require.True(t, fits)
	assert.Equal(t, blocks[0].Top, blocks[1].Top)
	assert.Equal(t, 1000, blocks[0].Bottom, "nothing goes below the floor")
}

func TestSafeArea_LeavesTheReelsUIFreeOnTallPictures(t *testing.T) {
	assert.Equal(t, textel.Box{Left: 65, Top: 269, Right: 1015, Bottom: 1248}, textel.SafeArea(1080, 1920))
	assert.Equal(t, textel.Box{Left: 96, Top: 54, Right: 1824, Bottom: 1026}, textel.SafeArea(1920, 1080))
}

func TestFit_MovesAnElementOfAShortenedClipToItsStart(t *testing.T) {
	in := []textel.Element{{Text: "a", Start: 0.5}, {Text: "b", Start: 2}}

	got := textel.Fit(in, 1)

	assert.Equal(t, []textel.Element{{Text: "a", Start: 0.5}, {Text: "b"}}, got)
	assert.Equal(t, 2.0, in[1].Start, "the input is left as it is")
}

// Regression test of Issue #1324: a price broke into a line starting with "／".
func TestWrap_KeepsTheJapaneseLineBreakingRules(t *testing.T) {
	for _, tc := range []struct {
		text  string
		width int
		want  string
	}{
		{"1,280円（税込）／7枚入り", 11, "1,280円（税込）／\n7枚入り"},
		{"1,280円（税込）／7枚入り", 10, "1,280円\n（税込）／7枚入り"},
		{"ぐっすり眠れる。朝も軽い", 7, "ぐっすり眠れ\nる。朝も軽い"},
		{"あいうえお「かき」", 6, "あいうえお\n「かき」"},
		{"ただいま価格1280円", 8, "ただいま価格\n1280円"},
	} {
		assert.Equal(t, tc.want, textel.Wrap(tc.text, tc.width), "%s / %d", tc.text, tc.width)
	}
}
