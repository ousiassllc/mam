package visual

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/ousiassllc/mam/backend/internal/agent/editor/endcard"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// A telop written as a caption or a body text although it is a price, a call to action or the product name has no look
// of its own. Giving it its role is the fix.

var (
	priceText = regexp.MustCompile(`^[¥￥]?[0-9０-９][0-9０-９,，]*円([（(][^（）()]*[）)])?([／/][^／/]{1,12})?$`)
	ctaText   = regexp.MustCompile(`(こちら|今すぐ(購入|チェック)|購入する|詳しく見る)[!！。]?$`)
)

// maxCTARunes bounds the text taken for a call to action by its words: a longer one is a sentence.
const maxCTARunes = 20

func fold(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), "")) }

// roleOf is the role text plays and its plain look does not show: the role of the required text it is, else a price, or
// on the closing clip a call to action. "" when it is plain text.
func (in Clips) roleOf(text string, closing bool) textel.Role {
	s := fold(text)
	for _, r := range in.Required {
		if r.Role != textel.RolePR && r.Role != textel.RoleBody && fold(r.Text) == s {
			return r.Role
		}
	}
	switch {
	case priceText.MatchString(s):
		return textel.RolePrice
	case closing && utf8.RuneCountInString(s) <= maxCTARunes && ctaText.MatchString(s):
		return textel.RoleCTA
	}
	return ""
}

// plain tells whether clip i has a telop in the plain look that plays a role, when that is for the Judge to tell.
func (in Clips) plain(i int) bool {
	c := in.Timeline.Clips[i]
	if in.Preset == minimalPreset || in.Fixed(c.ShotID) || c.Manual.Texts {
		return false
	}
	closing := i == len(in.Timeline.Clips)-1
	if c.Caption != "" && len(c.Texts) < textel.MaxElements && !textel.Written(c.Caption, c.Texts) && in.roleOf(c.Caption, closing) != "" {
		return true
	}
	for _, e := range c.Texts {
		if (e.Role == textel.RoleBody || e.Role == "") && in.roleOf(e.Text, closing) != "" {
			return true
		}
	}
	return false
}

// dressRoles gives the telops of clip i that play a role the look of that role; a caption becomes a text element.
func (in Clips) dressRoles(i int) (caption string, texts []textel.Element) {
	c := in.Timeline.Clips[i]
	closing := i == len(in.Timeline.Clips)-1
	caption, texts = c.Caption, append([]textel.Element(nil), c.Texts...)
	for k, e := range texts {
		if role := in.roleOf(e.Text, closing); (e.Role == textel.RoleBody || e.Role == "") && role != "" {
			texts[k].Role = role
		}
	}
	// A caption an element already shows stays a caption: moved, it would be written twice.
	if role := in.roleOf(caption, closing); caption != "" && role != "" && len(texts) < textel.MaxElements && !textel.Written(caption, texts) {
		texts = append(texts, textel.Element{Role: role, Text: caption, Position: textel.PositionTop, Align: textel.AlignCenter, Animation: textel.AnimationFade})
		caption = ""
	}
	if c.EndCard {
		texts = endcard.Arrange(texts, c.Length(), true)
	}
	return caption, texts
}
