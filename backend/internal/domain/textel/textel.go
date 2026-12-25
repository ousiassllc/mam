// Package textel is the text drawn over a clip of the Edit Timeline: the legacy Caption and the
// text elements (PR, product name, price, call to action, body), with the safe area they are placed
// in. It depends on nothing, so that the editor, the renderer and Final QC share one definition.
package textel

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

// Role is what a text element says.
type Role string

// Roles of a text element. The role chooses the size and the look the text is drawn with.
const (
	RolePR          Role = "pr"
	RoleProductName Role = "product_name"
	RolePrice       Role = "price"
	RoleCTA         Role = "cta"
	RoleBody        Role = "body"
)

// Roles lists every valid Role.
func Roles() []Role { return []Role{RolePR, RoleProductName, RolePrice, RoleCTA, RoleBody} }

// Position is the band of the safe area an element is placed in.
type Position string

// Positions.
const (
	PositionTop    Position = "top"
	PositionMiddle Position = "middle"
	PositionBottom Position = "bottom"
)

// Positions lists every valid Position.
func Positions() []Position { return []Position{PositionTop, PositionMiddle, PositionBottom} }

// Align is the horizontal alignment of an element inside the safe area.
type Align string

// Alignments.
const (
	AlignLeft   Align = "left"
	AlignCenter Align = "center"
	AlignRight  Align = "right"
)

// Aligns lists every valid Align.
func Aligns() []Align { return []Align{AlignLeft, AlignCenter, AlignRight} }

// Limits of the texts of a clip.
const (
	// MaxCaptionRunes bounds a caption: it is written over the picture in up to three lines, drawn
	// smaller when it needs to fit.
	MaxCaptionRunes = 60
	// MaxElements is the most text elements one clip takes.
	MaxElements = 8
	// MaxTextRunes bounds the text of an element, line breaks not counted.
	MaxTextRunes = 60
	// MaxTextLines is the most lines the writer of an element can give it.
	MaxTextLines = 4
)

// Element is one text drawn over a clip.
type Element struct {
	Role Role `json:"role,omitempty" enum:"pr,product_name,price,cta,body" jsonschema:"pr, product_name, price, cta, body（既定）"`
	// Text keeps the line breaks of its writer.
	Text     string   `json:"text" doc:"Text drawn over the clip; line breaks are kept" jsonschema:"表示する文字（改行可。改行を除き 60 文字・4 行まで）"`
	Position Position `json:"position,omitempty" enum:"top,middle,bottom" jsonschema:"安全領域内の top, middle, bottom（省略時 pr は top、他は bottom）"`
	Align    Align    `json:"align,omitempty" enum:"left,center,right" jsonschema:"left, center（既定）, right"`
	// Start is when the element appears, in seconds from the start of the clip.
	Start float64 `json:"start_seconds,omitempty" jsonschema:"クリップの先頭から何秒後に表示するか（既定 0）"`
	// Duration is how long it stays; 0 keeps it to the end of the clip.
	Duration float64 `json:"duration_seconds,omitempty" jsonschema:"表示する秒数（0 または省略でクリップの終わりまで）"`
	// Animation is how the element enters at Start; empty shows it at once.
	Animation Animation `json:"animation,omitempty" enum:"none,fade,slide_up,pop" jsonschema:"登場アニメーション: none（既定）, fade, slide_up, pop"`
	// AnimationSeconds is how long the entrance takes; 0 is DefaultAnimationSeconds.
	AnimationSeconds float64 `json:"animation_seconds,omitempty" jsonschema:"登場にかける秒数（0 または省略で 0.3、最大 1）"`
}

// CleanCaption trims a caption and turns its line breaks into spaces.
func CleanCaption(s string) string { return strings.Join(strings.Fields(s), " ") }

// cleanText tidies every line of an element and drops the empty ones; the line breaks stay.
func cleanText(s string) string {
	var lines []string
	for line := range strings.Lines(strings.ReplaceAll(s, "\r", "\n")) {
		if line = CleanCaption(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// Normalize tidies the caption and the text elements of a clip of length seconds, fills the
// defaults of the elements, drops the ones without text and validates the rest. It returns a copy.
// The message of the error follows the name of the clip ("クリップ 1 の…").
func Normalize(caption string, elements []Element, length float64) (string, []Element, error) {
	caption = CleanCaption(caption)
	if utf8.RuneCountInString(caption) > MaxCaptionRunes {
		return "", nil, fmt.Errorf("字幕は %d 文字以内にしてください", MaxCaptionRunes)
	}
	var out []Element
	for _, e := range elements {
		if e.Text = cleanText(e.Text); e.Text == "" {
			continue
		}
		e = e.withDefaults()
		if err := e.validate(length); err != nil {
			return "", nil, fmt.Errorf("テキスト %d: %w", len(out)+1, err)
		}
		out = append(out, e)
	}
	if len(out) > MaxElements {
		return "", nil, fmt.Errorf("テキストは %d 個までです", MaxElements)
	}
	return caption, out, nil
}

func (e Element) withDefaults() Element {
	if e.Role == "" {
		e.Role = RoleBody
	}
	if e.Position == "" {
		e.Position = PositionBottom
		if e.Role == RolePR {
			e.Position = PositionTop
		}
	}
	if e.Align == "" {
		e.Align = AlignCenter
	}
	if e.Animation == AnimationNone {
		e.Animation = ""
	}
	return e
}

func (e Element) validate(length float64) error {
	lines := strings.Count(e.Text, "\n") + 1
	switch {
	case utf8.RuneCountInString(e.Text)-(lines-1) > MaxTextRunes:
		return fmt.Errorf("%d 文字以内にしてください", MaxTextRunes)
	case lines > MaxTextLines:
		return fmt.Errorf("%d 行以内にしてください", MaxTextLines)
	case !slices.Contains(Roles(), e.Role):
		return fmt.Errorf("役割が正しくありません: %s", e.Role)
	case !slices.Contains(Positions(), e.Position):
		return fmt.Errorf("位置が正しくありません: %s", e.Position)
	case !slices.Contains(Aligns(), e.Align):
		return fmt.Errorf("揃えが正しくありません: %s", e.Align)
	case !seconds(e.Start) || !seconds(e.Duration):
		return errors.New("表示の開始と長さは 0 以上の秒数にしてください")
	case e.Animation != "" && !slices.Contains(Animations(), e.Animation):
		return fmt.Errorf("アニメーションが正しくありません: %s", e.Animation)
	case !seconds(e.AnimationSeconds) || e.AnimationSeconds > MaxAnimationSeconds:
		return fmt.Errorf("登場の時間は 0〜%.0f 秒にしてください", MaxAnimationSeconds)
	case e.Start > 0 && e.Start >= length-1e-9:
		return fmt.Errorf("表示の開始はクリップの長さ（%.1f 秒）より前にしてください", length)
	}
	return nil
}

// seconds reports whether v is a finite number of seconds, zero or more.
func seconds(v float64) bool { return v >= 0 && !math.IsInf(v, 1) }

// Fit is the elements on a clip that was shortened to length seconds: one that would start after
// the end appears at the start instead. It returns a copy.
func Fit(elements []Element, length float64) []Element {
	out := slices.Clone(elements)
	for i := range out {
		if out[i].Start >= length-1e-9 {
			out[i].Start = 0
		}
	}
	return out
}
