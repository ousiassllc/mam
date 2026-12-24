package textel_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

var required = []textel.Required{
	{Role: textel.RolePR, Text: "PR"},
	{Role: textel.RoleProductName, Text: "ネムーバ"},
	{Role: textel.RolePrice, Text: "1,980円（税込）"},
	{Role: textel.RoleCTA, Text: "今すぐ購入"},
}

func TestParseRequired_ReadsTheBriefLinesAndWritesThemBack(t *testing.T) {
	got, err := textel.ParseRequired("PR: PR\n\n商品名：ネムーバ\r\n価格: 1,980円（税込）\ncta: 今すぐ購入\n")

	require.NoError(t, err)
	assert.Equal(t, required, got)
	assert.Equal(t, "PR表記: PR\n商品名: ネムーバ\n価格: 1,980円（税込）\nCTA: 今すぐ購入", textel.FormatRequired(got))
	for _, bad := range []string{"今すぐ購入", "値段: 100円", "価格:"} {
		_, err := textel.ParseRequired(bad)
		assert.Error(t, err, bad)
	}
}

func TestStatedRequired_ReadsOnlyLabelledLinesAndTheNewestOfARoleWins(t *testing.T) {
	stated := textel.StatedRequired("15秒の商品CMを作って\n価格: 2,480円\nテロップ: 朝まで快眠\n時間は10:30です")

	got := textel.MergeRequired(required, stated)

	assert.Len(t, stated, 2)
	assert.Contains(t, got, textel.Required{Role: textel.RolePrice, Text: "2,480円"})
	assert.NotContains(t, got, required[2])
	assert.Contains(t, got, textel.Required{Role: textel.RoleBody, Text: "朝まで快眠"})
}

func TestShown(t *testing.T) {
	price := required[2]
	assert.True(t, textel.Shown(price, "", []textel.Element{{Role: textel.RoleCTA, Text: "今なら\n1,980円（税込）"}}))
	assert.True(t, textel.Shown(price, "価格は 1,980円（税込） です", nil))
	assert.False(t, textel.Shown(price, "", []textel.Element{{Role: textel.RolePrice, Text: "980円"}}))
	// A short mark is not found inside an unrelated word.
	assert.False(t, textel.Shown(required[0], "SPRING SALE", nil))
}

func TestStripRequired(t *testing.T) {
	cases := map[string]string{
		`A price sign reading "1,980円（税込）" appears`: "A price sign reading appears",
		"She points at 今すぐ購入":                       "She points at",
		"A bottle of ネムーバ on the desk":              "A bottle of the product on the desk",
		"A neon sign 「朝まで快眠」 glows":                 "A neon sign glows",
		`A PRODUCT spray labelled "NEMUVA"`:         `A PRODUCT spray labelled "NEMUVA"`,
		"the character's bottle, the brand's  logo": "the character's bottle, the brand's  logo",
	}
	for in, want := range cases {
		assert.Equal(t, want, textel.StripRequired(in, required), in)
	}
}
