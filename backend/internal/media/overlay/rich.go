package overlay

import (
	"bytes"
	"fmt"
	"image/color"
	"image/png"
	"math"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/media/graphfile"
	"github.com/ousiassllc/mam/backend/internal/media/overlay/rich"
)

// systemFonts are the fonts of this system the rich texts are drawn with.
func systemFonts() rich.Fonts { return fontsOf(runtime.GOOS, os.Getenv("WINDIR")) }

// fontsOf are the fonts of drawtext plus their bold weights. macOS gets a TrueType fallback too: its Hiragino fonts
// are CFF collections that may not be readable.
func fontsOf(goos, windir string) rich.Fonts {
	switch goos {
	case "windows":
		dir := windowsFontDir(windir)
		in := func(names ...string) []string {
			out := make([]string, len(names))
			for i, n := range names {
				out[i] = path.Join(dir, n)
			}
			return out
		}
		return rich.Fonts{Regular: in(windowsFonts...), Bold: in("meiryob.ttc", "YuGothB.ttc")}
	case "darwin":
		return rich.Fonts{
			Regular: append(append([]string{}, darwinFonts...), "/System/Library/Fonts/Supplemental/Arial Unicode.ttf"),
			Bold:    []string{"/System/Library/Fonts/ヒラギノ角ゴシック W6.ttc"},
		}
	}
	return rich.Fonts{Regular: unixFonts, Bold: []string{
		"/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc",
		"/usr/share/fonts/noto-cjk/NotoSansCJK-Bold.ttc",
		"/usr/share/fonts/google-noto-cjk/NotoSansCJK-Bold.ttc",
	}}
}

var (
	white  = color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	shadow = color.NRGBA{A: 0x99}
)

// black is black of the given opacity.
func black(opacity float64) color.NRGBA { return color.NRGBA{A: uint8(math.Round(opacity * 255))} }

// richStyle is the look of a role with the colours of roleStyle, on rounded badges with shadows. RoleBody is also the
// look of the caption.
func richStyle(role textel.Role, size int) rich.Style {
	drop := max(size/20, 1)
	switch role {
	case textel.RolePR:
		return rich.Style{Text: color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xd9}, Box: black(0.35), Shadow: shadow, Radius: 0.25}
	case textel.RoleProductName:
		return rich.Style{Text: white, Outline: black(0.85), OutlineWidth: max(size/24, 2), Shadow: shadow, ShadowOffset: drop, Bold: true}
	case textel.RolePrice:
		return rich.Style{Text: white, Box: color.NRGBA{R: 0xd7, G: 0x26, B: 0x3d, A: 0xff}, Shadow: shadow, Radius: 0.25, Bold: true}
	case textel.RoleCTA:
		return rich.Style{Text: color.NRGBA{R: 0x11, G: 0x11, B: 0x11, A: 0xff}, Box: color.NRGBA{R: 0xff, G: 0xc4, A: 0xff}, Shadow: shadow, Radius: 0.5, Bold: true}
	}
	return rich.Style{Text: white, Box: black(0.4), Outline: black(0.8), OutlineWidth: 2, Shadow: shadow, ShadowOffset: drop, Radius: 0.25}
}

// sticker is a label with the time, entrance and slide it is shown with.
type sticker struct {
	label   rich.Label
	element textel.Element
	slide   int
}

// stickers are the caption and the elements of t as drawn by Filters: the same places, sizes and lines.
func stickers(t Text, w, h int) []sticker {
	var out []sticker
	size, wrapped, floor := captionLayout(t.Caption, w, h)
	if wrapped != "" {
		lines := strings.Split(wrapped, "\n")
		label := rich.Label{Size: size, Pad: size / 4, Align: textel.AlignCenter, X: w, OneBox: true, Style: richStyle(textel.RoleBody, size)}
		// The last line ends where drawtext puts it: h/12 above the bottom.
		last := h - h/12 - int(math.Round(float64(size)*0.12))
		for n, line := range lines {
			label.Lines = append(label.Lines, rich.Line{Text: line, Baseline: last - (len(lines)-1-n)*(size*4/3)})
		}
		out = append(out, sticker{label: label, element: captionElement(t.CaptionAnimation), slide: captionSlide(t.CaptionAnimation, w, h)})
	}
	safe := textel.SafeArea(w, h)
	for _, b := range blocks(t, w, h, floor) {
		label := rich.Label{Size: b.Size, Pad: b.Pad, Align: b.Element.Align, Style: richStyle(b.Element.Role, b.Size)}
		switch b.Element.Align {
		case textel.AlignLeft:
			label.X = safe.Left + b.Pad
		case textel.AlignRight:
			label.X = safe.Right - b.Pad
		default:
			label.X = safe.Left + safe.Right
		}
		for _, line := range b.Lines {
			label.Lines = append(label.Lines, rich.Line{Text: line.Text, Baseline: line.Baseline})
		}
		out = append(out, sticker{label: label, element: b.Element, slide: b.Slide})
	}
	return out
}

// fadeLoops is how often the picture of a fading text is repeated: a frame for every frame up to the end of the fade
// (overlay then holds the last one), and never past the last frame of the cut, which would make the cut longer.
func fadeLoops(fadeEnd, seconds, fps float64) int {
	return max(min(int(math.Ceil(fadeEnd*fps))+1, int(seconds*fps)-1), 0)
}

// richFilters draws the texts into PNG files in dir and returns the filters that lay them over the chain of cut i:
// each is read by a movie source and put on with overlay.
func richFilters(dir string, i int, t Text, w, h int, fps, seconds float64, fonts rich.Fonts) (string, error) {
	var out strings.Builder
	n := 0
	for _, s := range stickers(t, w, h) {
		for _, m := range animate(s.element, s.label.Size) {
			label := s.label
			label.Size = m.size
			img, at, err := fonts.Draw(label)
			if err != nil {
				return "", err
			}
			var data bytes.Buffer
			if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&data, img); err != nil {
				return "", fmt.Errorf("draw text: %w", err)
			}
			file := filepath.Join(dir, fmt.Sprintf("rich-%d-%d.png", i, n))
			if err := os.WriteFile(file, data.Bytes(), 0o600); err != nil {
				return "", fmt.Errorf("draw text: %w", err)
			}
			// Limited range before the overlay: ffmpeg 8.0 turns the whole video into full range for an RGBA input.
			source := fmt.Sprintf("movie=%s,format=rgba,scale=out_range=tv,format=yuva420p", graphfile.QuotedPath(file))
			if m.done != "" {
				source += fmt.Sprintf(",loop=loop=%d:size=1,settb=AVTB,setpts=N/(%.6f*TB),fade=t=in:st=%.3f:d=%.3f:alpha=1",
					fadeLoops(m.start+m.seconds, seconds, fps), fps, m.start, m.seconds)
			}
			y := fmt.Sprint(at.Y)
			if drop := m.drop(s.slide); drop != "" {
				y = "'" + y + drop + "'"
			}
			fmt.Fprintf(&out, "[rb%d_%d];%s[rl%d_%d];[rb%d_%d][rl%d_%d]overlay=x=%d:y=%s%s", i, n, source, i, n, i, n, i, n, at.X, y, m.window)
			n++
		}
	}
	return out.String(), nil
}
