package overlay

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/media/graphfile"
	"github.com/ousiassllc/mam/backend/internal/media/overlay/rich"
)

func requireFonts(t *testing.T) {
	t.Helper()
	_, _, err := systemFonts().Draw(rich.Label{Size: 20, Lines: []rich.Line{{Text: "価格あ"}}, Style: rich.Style{Text: white}})
	if err != nil {
		t.Skipf("no Japanese font on this system: %v", err)
	}
}

func readPNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	require.NoError(t, err)
	return img
}

func rgba(img image.Image, x, y int) color.NRGBA {
	return color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
}

var overlayAt = regexp.MustCompile(`overlay=x=(-?\d+):y='?(-?\d+)`)

func TestCut_RichPriceIsARoundedRedBadgeWithAShadow(t *testing.T) {
	requireFonts(t)
	dir := t.TempDir()
	texts := []textel.Element{{Role: textel.RolePrice, Text: "1,280円", Position: textel.PositionBottom, Align: textel.AlignCenter}}

	got, err := Cut(dir, 2, Text{Elements: texts, Rich: true}, 1080, 1920, 24, 3)

	require.NoError(t, err)
	assert.NotContains(t, got, "drawtext")
	assert.True(t, strings.HasPrefix(got, "[rb2_0];movie=filename='"), got)
	assert.Contains(t, got, "[rb2_0][rl2_0]overlay=")
	img := readPNG(t, filepath.Join(dir, "rich-2-0.png"))
	blocks, _ := textel.Layout(texts, 1080, 1920, 1920)
	b := blocks[0]
	at := overlayAt.FindStringSubmatch(got)
	require.NotNil(t, at)
	left, _ := strconv.Atoi(at[1])
	top, _ := strconv.Atoi(at[2])
	// The badge lies where textel.Layout puts the line: around its baseline, centred in the safe area.
	red := color.NRGBA{R: 0xd7, G: 0x26, B: 0x3d, A: 0xff}
	y := b.Lines[0].Baseline - b.Size*4/10 - top
	first, last := -1, -1
	for x := range img.Bounds().Dx() {
		if rgba(img, x, y) == red {
			if first < 0 {
				first = x
			}
			last = x
		}
	}
	require.GreaterOrEqual(t, first, 0, "a red badge at the height of the text")
	safe := textel.SafeArea(1080, 1920)
	assert.InDelta(t, (safe.Left+safe.Right)/2, left+(first+last)/2, 2)
	boxTop := 0
	for rgba(img, img.Bounds().Dx()/2, boxTop) != red {
		boxTop++
	}
	assert.InDelta(t, b.Lines[0].Baseline-b.Size*88/100-b.Pad, top+boxTop, 2)
	assert.Zero(t, rgba(img, first, boxTop).A, "the corner is round")
	below := boxTop
	for rgba(img, img.Bounds().Dx()/2, below) == red || rgba(img, img.Bounds().Dx()/2, below).R > 0x80 {
		below++
	}
	s := rgba(img, img.Bounds().Dx()/2, below)
	assert.True(t, s.A > 0 && s.R < 0x40, "a shadow under the badge: %v", s)
}

func TestCut_RichTextsKeepTheSizesPlacesAndTimesOfDrawtext(t *testing.T) {
	requireFonts(t)
	texts := []textel.Element{
		{Role: textel.RolePR, Text: "PR", Position: textel.PositionTop, Align: textel.AlignLeft},
		{Role: textel.RoleCTA, Text: "商品詳細はこちら", Position: textel.PositionBottom, Align: textel.AlignRight, Start: 1, Duration: 1.5, Animation: textel.AnimationFade},
	}
	in := Text{Caption: "朝までぐっすり", Elements: texts, Rich: true}
	blocks, _ := textel.Layout(texts, 1080, 1920, captionTop(72, "朝までぐっすり", 1920))

	made := stickers(in, 1080, 1920)
	got, err := Cut(t.TempDir(), 0, in, 1080, 1920, 24, 3)

	require.NoError(t, err)
	require.Len(t, made, 3)
	for n, b := range blocks {
		s := made[n+1]
		assert.Equal(t, b.Size, s.label.Size)
		assert.Equal(t, b.Lines[0].Baseline, s.label.Lines[0].Baseline)
		assert.Equal(t, b.Lines[0].Text, s.label.Lines[0].Text)
	}
	assert.Contains(t, got, "enable='gte(t,1.000)*lt(t,2.500)'")
	assert.Contains(t, got, "fade=t=in:st=1.000:d=0.300:alpha=1")
	assert.Equal(t, 1, strings.Count(got, "loop=loop=33:"), "only the fading text needs a frame per frame, up to the end of its fade")
}

func TestCut_RichEntrances(t *testing.T) {
	requireFonts(t)
	element := func(a textel.Animation) Text {
		return Text{Rich: true, Elements: []textel.Element{{Role: textel.RoleBody, Text: "あ", Position: textel.PositionBottom, Align: textel.AlignCenter, Animation: a}}}
	}
	cut := func(in Text) string {
		got, err := Cut(t.TempDir(), 0, in, 1080, 1920, 24, 2)
		require.NoError(t, err)
		return got
	}

	assert.Regexp(t, `y='\d+\+30\*pow\(1-min\(1,max\(0,\(t-0\.000\)/0\.300\)\),2\)'`, cut(element(textel.AnimationSlideUp)))
	assert.Equal(t, 5, strings.Count(cut(element(textel.AnimationPop)), "]overlay="))
	assert.Equal(t, 5, strings.Count(cut(Text{Rich: true, Caption: "字幕", CaptionAnimation: textel.AnimationPop}), "]overlay="))
}

func TestCut_CaptionAnimationInDrawtext(t *testing.T) {
	cut := func(a textel.Animation) string {
		dir := t.TempDir()
		got, err := Cut(dir, 0, Text{Caption: "caption", CaptionAnimation: a}, 1080, 1920, 24, 2)
		require.NoError(t, err)
		return strings.ReplaceAll(got, strings.Trim(graphfile.QuotedPath(dir), "'"), "DIR")
	}
	plainDir := t.TempDir()
	plain, err := Filters(plainDir, 0, "caption", nil, 1080, 1920)
	require.NoError(t, err)

	assert.Equal(t, strings.ReplaceAll(plain, strings.Trim(graphfile.QuotedPath(plainDir), "'"), "DIR"), cut(""))
	assert.True(t, strings.HasSuffix(cut(""), ":y=h-text_h-160"), "no entrance leaves the filter as it was")
	assert.Contains(t, cut(textel.AnimationFade), ":y=h-text_h-160:alpha='min(1,max(0,(t-0.000)/0.300))'")
	assert.Contains(t, cut(textel.AnimationSlideUp), ":y='h-text_h-160+30*pow(1-min(1,max(0,(t-0.000)/0.300)),2)':alpha=")
	assert.Equal(t, 5, strings.Count(cut(textel.AnimationPop), "drawtext"))
}

func TestRichFilters_FailsWithoutAUsableFont(t *testing.T) {
	broken := filepath.Join(t.TempDir(), "broken.ttf")
	require.NoError(t, os.WriteFile(broken, []byte("not a font"), 0o600))
	in := Text{Caption: "字幕", Rich: true}

	for _, fonts := range []rich.Fonts{{}, {Regular: []string{"/no/such/font.ttf", broken}}} {
		_, err := richFilters(t.TempDir(), 0, in, 1080, 1920, 24, 2, fonts)

		assert.ErrorIs(t, err, rich.ErrNoGlyphs)
	}
}

// A character none of the fonts has leaves the cut to drawtext instead of failing the export.
func TestCut_RichFallsBackToDrawtextForAMissingGlyph(t *testing.T) {
	got, err := Cut(t.TempDir(), 0, Text{Caption: "a\U000E0100\U0010FFFD", Rich: true}, 1080, 1920, 24, 2)

	require.NoError(t, err)
	assert.Contains(t, got, "drawtext")
	assert.NotContains(t, got, "movie=")
}

func TestPictureArea_LiesBetweenTheTextsOfAnEndCard(t *testing.T) {
	texts := []textel.Element{
		{Role: textel.RolePR, Text: "PR", Position: textel.PositionTop},
		{Role: textel.RoleProductName, Text: "ネムーバ", Position: textel.PositionTop},
		{Role: textel.RolePrice, Text: "1,280円（税込）／7枚入り", Position: textel.PositionBottom, Animation: textel.AnimationPop},
		{Role: textel.RoleCTA, Text: "商品詳細はこちら", Position: textel.PositionBottom, Animation: textel.AnimationSlideUp},
	}
	for _, size := range [][2]int{{1080, 1920}, {1920, 1080}} {
		w, h := size[0], size[1]
		in := Text{Caption: "今すぐチェック", Elements: texts, EndCard: true}
		_, _, floor := captionLayout(in.Caption, w, h)

		area := PictureArea(in, w, h)

		assert.GreaterOrEqual(t, area.Dy(), h*28/100, "%v: the picture stays large", size)
		assert.LessOrEqual(t, area.Max.Y, floor, "%v", size)
		for _, b := range blocks(in, w, h, floor) {
			assert.True(t, b.Bottom <= area.Min.Y || b.Top >= area.Max.Y, "%v: %s overlaps the picture", size, b.Element.Role)
		}
	}
	assert.Equal(t, image.Rect(0, 0, 1080, 1920), PictureArea(Text{EndCard: true}, 1080, 1920))
}
