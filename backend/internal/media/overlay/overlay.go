// Package overlay writes the drawtext filters of the texts drawn over a cut: the caption and the
// text elements (domain/textel).
package overlay

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// Caption layout (F-18 Advanced: Caption). The text is drawn white with a dark box at the bottom
// of the picture; its size follows the shorter side, so a vertical and a horizontal video read
// the same. A caption that would take more than captionMaxLines lines at that size is drawn smaller
// instead of being cut: every caption the editor accepts is drawn whole. The text elements of a cut
// are drawn where textel.Layout places them, with the look of their role and their entrance.
const (
	captionSizeDivisor = 15  // font size = shorter side / 15
	captionWidthShare  = 0.9 // a line takes at most this much of the width
	captionMaxLines    = 3
	captionMinSize     = 12
)

// Filters are the drawtext filters that write the caption and the text elements of cut i, or ""
// when it has none. The texts go through files in dir and are not expanded (expansion=none), so
// that no character of them (a % or a quote) needs escaping or is taken for markup.
func Filters(dir string, i int, caption string, texts []textel.Element, w, h int) (string, error) {
	return filters(dir, i, Text{Caption: caption, Elements: texts}, w, h)
}

// filters is Filters with the entrance of the caption and the layout of an end card of t.
func filters(dir string, i int, t Text, w, h int) (string, error) {
	var out strings.Builder
	size, wrapped, floor := captionLayout(t.Caption, w, h)
	if wrapped != "" {
		filter, err := drawtext(filepath.Join(dir, fmt.Sprintf("caption-%d.txt", i)), wrapped, wrapped)
		if err != nil {
			return "", err
		}
		slide := captionSlide(t.CaptionAnimation, w, h)
		for _, m := range animate(captionElement(t.CaptionAnimation), size) {
			y := fmt.Sprintf("h-text_h-%d", h/12)
			if drop := m.drop(slide); drop != "" {
				y = "'" + y + drop + "'"
			}
			fmt.Fprintf(&out, "%s:fontsize=%d:%s:boxborderw=%d:line_spacing=%d:x=(w-text_w)/2:y=%s%s",
				filter, m.size, textStyle, size/4, size/6, y, m.options())
		}
	}
	safe := textel.SafeArea(w, h)
	for n, b := range blocks(t, w, h, floor) {
		for l, line := range b.Lines {
			filter, err := drawtext(filepath.Join(dir, fmt.Sprintf("text-%d-%d-%d.txt", i, n, l)), line.Text, b.Element.Text)
			if err != nil {
				return "", err
			}
			var x string
			switch b.Element.Align {
			case textel.AlignLeft:
				x = fmt.Sprint(safe.Left + b.Pad)
			case textel.AlignRight:
				x = fmt.Sprintf("%d-text_w", safe.Right-b.Pad)
			default:
				x = fmt.Sprintf("(%d-text_w)/2", safe.Left+safe.Right)
			}
			// y is measured from the baseline, so that lines of different glyphs sit alike.
			for _, m := range animate(b.Element, b.Size) {
				y := fmt.Sprintf("%d-ascent", line.Baseline)
				if drop := m.drop(b.Slide); drop != "" {
					y = fmt.Sprintf("'%d%s-ascent'", line.Baseline, drop)
				}
				fmt.Fprintf(&out, "%s:fontsize=%d:%s:boxborderw=%d:x=%s:y=%s%s",
					filter, m.size, roleStyle(b.Element.Role, b.Size), b.Pad, x, y, m.options())
			}
		}
	}
	return out.String(), nil
}

// drawtext writes text to file and starts the drawtext filter that draws it with a font that has
// the characters of whole, the text the line is part of (its lines share a font).
func drawtext(file, text, whole string) (string, error) {
	font, err := FontOption(runtime.GOOS, os.Getenv("WINDIR"), whole)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		return "", fmt.Errorf("write caption: %w", err)
	}
	return fmt.Sprintf(",drawtext=textfile='%s':expansion=none%s", filterPath(file), font), nil
}

// FontOption is the font option of the drawtext filter of text on this system ("" leaves the choice
// to Fontconfig).
func FontOption(goos, windir, text string) (string, error) {
	return fontOption(goos, windir, text, fileExists)
}

// ErrNoFont reports a Windows without any of the fonts the texts are drawn with.
var ErrNoFont = errors.New("字幕・テキストを描く日本語フォントが見つかりません")

// The Japanese fonts looked for, the preferred one first. ffmpeg draws with one font per filter and
// does not fall back, and Fontconfig does not reliably honor a request for a language (ffmpeg 4.4
// keeps its default font), so the file is named.
var (
	windowsFonts = []string{"meiryo.ttc", "YuGothM.ttc", "msgothic.ttc"}
	darwinFonts  = []string{
		"/System/Library/Fonts/ヒラギノ角ゴシック W3.ttc",
		"/System/Library/Fonts/Hiragino Sans GB.ttc",
		"/Library/Fonts/Arial Unicode.ttf",
	}
	unixFonts = []string{
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/google-noto-cjk/NotoSansCJK-Regular.ttc",
		"/usr/share/fonts/opentype/ipafont-gothic/ipagp.ttf",
		"/usr/share/fonts/truetype/fonts-japanese-gothic.ttf",
	}
)

// fontOption is the drawtext option that chooses the font of text. On Windows a font file is always
// named: ffmpeg crashes there when drawtext asks Fontconfig, which has no configuration (#1311).
// Elsewhere a text without CJK characters is left to the default of Fontconfig, and one with them
// takes an installed Japanese font, the default having no Japanese glyphs on every system.
func fontOption(goos, windir, text string, exists func(string) bool) (string, error) {
	var files []string
	switch {
	case goos == "windows":
		dir := windowsFontDir(windir)
		for _, name := range windowsFonts {
			files = append(files, path.Join(dir, name))
		}
	case strings.IndexFunc(text, isCJK) < 0:
		return "", nil
	case goos == "darwin":
		files = darwinFonts
	default:
		files = unixFonts
	}
	if i := slices.IndexFunc(files, exists); i >= 0 {
		return fmt.Sprintf(":fontfile='%s'", filterPath(files[i])), nil
	}
	if goos == "windows" {
		return "", fmt.Errorf("%w（%s のいずれかが必要です）", ErrNoFont, strings.Join(files, " / "))
	}
	return "", nil
}

// windowsFontDir is the folder of the fonts of the Windows in windir.
func windowsFontDir(windir string) string {
	if windir == "" {
		windir = `C:\Windows`
	}
	return path.Join(strings.ReplaceAll(windir, `\`, "/"), "Fonts")
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) ||
		(r >= 0x3000 && r <= 0x30ff) || (r >= 0xff00 && r <= 0xffef)
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

// filterPath escapes a path for a quoted filter option value.
func filterPath(p string) string {
	p = filepath.ToSlash(p)
	p = strings.ReplaceAll(p, `\`, `\\`)
	p = strings.ReplaceAll(p, `'`, `'\''`)
	return strings.ReplaceAll(p, `:`, `\:`)
}

// layoutCaption is the font size and the wrapped text of a caption on a w x h picture: the size
// follows the shorter side, and shrinks (down to captionMinSize) until the text fits in
// captionMaxLines lines. Below that size the text takes more lines rather than being cut.
func layoutCaption(text string, w, h int) (size int, wrapped string) {
	size = max(min(w, h)/captionSizeDivisor, captionMinSize)
	for ; ; size-- {
		wrapped = textel.Wrap(text, max(int(float64(w)*captionWidthShare)/size, 4))
		if size <= captionMinSize || strings.Count(wrapped, "\n") < captionMaxLines {
			return size, wrapped
		}
	}
}

// captionTop is the top of the caption's box: the elements at the bottom go above it.
func captionTop(size int, wrapped string, h int) int {
	return h - h/12 - (strings.Count(wrapped, "\n")+1)*(size*3/2) - size/4
}

// Fits reports whether Filters draws the text elements of a cut with this caption inside the safe area of a w x h
// picture, none over another.
func Fits(caption string, texts []textel.Element, w, h int) bool {
	_, _, floor := captionLayout(caption, w, h)
	_, fits := textel.Layout(texts, w, h, floor)
	return fits
}
