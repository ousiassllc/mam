package texttest_test

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/web/a11y/uisrc"
	"github.com/ousiassllc/mam/backend/internal/web/molecules"
)

// A supporting text on a hovered or a selected face is --mute-on-soft, not --mute (C6; spec/components/color-rules.md §3): in Dark --mute is 4.46:1 on the hovered
// row (#262624) and 4.22:1 on the selected face (#2a2a2a), below AA. --mute-on-soft is the mix of --mute and --ink in both themes (Light #5c5c5e: 5.39:1 on #e7e7e5, where --mute is 4.29:1).
// The pale ground of a state colour (bg-success|warning|danger|info/10) is such a face too: it is color-mix(state 10%, the face behind), and on --surface (#1c1c1a)
// it is #282b27 .. #2d2c24, where --mute is 4.13:1 .. 4.24:1.
//
// softClass is a class that makes the face of an element the selected face (bg-accent-soft, also behind a peer or a :has) or the hovered row (bg-row-hover); with "hover:"
// among the variants the face lies there only while the pointer is over it.
var softClass = regexp.MustCompile(`^(?:[\w\[\]:-]*:)?bg-(?:accent-soft|row-hover|(?:success|warning|danger|info)/10)$`)

// tintOnPlainGround are the boxes (their data-testid) of a state colour's pale ground that stand on the page itself (--bone: --mute is 4.94:1 there) or on a glass
// of a modal, not on a face (--surface or --panel): --mute is AA in them.
var tintOnPlainGround = map[string]bool{"onboarding-ffmpeg-found": true, "chatgpt-risks": true}

// dynamicSoft are the parts (a part that Lit or the script gives the selected face later has no such class in its source, so its data attribute says it) whose face turns --accent-soft while the app runs: the drop zone of a LoRA while a file is dragged over it (lib/ui/dropzone.ts), and the card of
// the model that is in the field (model-pick.ts; modelcard.chooseState does the same on the server).
var dynamicSoft = []string{"data-lora-zone", "data-mp-choose"}

// softFace is the face an element makes behind its text.
type softFace int

const (
	noFace softFace = iota
	hoverFace
	selectedFace
)

func faceOf(n *muteNode) softFace {
	if tintOnPlainGround[n.attr["data-testid"]] {
		return noFace
	}
	for _, name := range dynamicSoft {
		if _, ok := n.attr[name]; ok {
			return selectedFace
		}
	}
	face := noFace
	for c := range n.classes {
		if !softClass.MatchString(c) {
			continue
		}
		if strings.Contains(c, "hover:") {
			face = max(face, hoverFace)
		} else {
			face = selectedFace
		}
	}
	return face
}

// muteOnSoft lists the elements whose own class is text-mute where the face behind is soft: inside (or on) a selected face; inside a hovered row; on a hovered row's own
// element unless it turns --ink on the hover too (hover:text-ink) or says no letters (an icon is not text: 3:1 is enough and --mute has it). A source has the values
// of its interpolations out of sight, so there only the hovered row's own element is excused for no letters; on a rendered screen (rendered) every element is.
func muteOnSoft(root *muteNode, rendered bool) []string {
	var found []string
	var walk func(n *muteNode, inherited softFace)
	walk = func(n *muteNode, inherited softFace) {
		own := faceOf(n)
		if n.tag != "" && n.classes["text-mute"] && (!rendered || n.hasLetters()) {
			switch {
			case max(own, inherited) == selectedFace, inherited == hoverFace:
				found = append(found, shortLine(n))
			case own == hoverFace && !n.classes["hover:text-ink"] && n.hasLetters():
				found = append(found, shortLine(n))
			}
		}
		for _, k := range n.kids {
			walk(k, max(own, inherited))
		}
	}
	walk(root, noFace)
	return found
}

func shortLine(n *muteNode) string {
	where := ""
	for p := n; p != nil; p = p.parent {
		if id := p.attr["data-testid"]; id != "" {
			where = " in " + id
			break
		}
	}
	return fmt.Sprintf("line %d <%s> %q%s", n.line, n.tag, short(n.ownText()), where)
}

func TestSources_MuteTextOnAHoveredOrSelectedFaceIsMuteOnSoft(t *testing.T) {
	for _, path := range uisrc.ColorSources(t) {
		if strings.HasSuffix(path, ".css") || strings.HasSuffix(path, ".go") {
			continue // Go returns class strings without the markup around them (the dynamic ones are checked on the rendered HTML below)
		}
		src, err := os.ReadFile(path)
		require.NoError(t, err)
		for _, found := range muteOnSoft(parseSource(string(src)), false) {
			t.Errorf("%s: %s is text-mute on a hovered / selected face: it is text-mute-on-soft there (C6; --mute is below AA on #262624 and #2a2a2a in Dark)", path, found)
		}
	}
}

// The user's bubble is --accent-soft (molecules.frameClass); the quoted reply above it is --mute-on-soft there, and its left rule --rule-on-soft (--border is that
// fill in Dark, Issue #1256). The assistant's bubble is --surface: --mute and --border.
func TestRendered_TheQuotedReplyReadsOnItsBubble(t *testing.T) {
	frame := func(role domain.MessageRole) string {
		return uisrc.Render(t, molecules.TextMessage(domain.ThreadMessage{
			ChatMessage: domain.ChatMessage{ID: "m1", ProjectID: "p1", Kind: domain.KindText, Role: role, Content: "こちら"},
			ReplyTo:     &domain.ChatMessage{ID: "q1", Kind: domain.KindText, Content: "どちらにしますか"},
		}))
	}

	user := frame(domain.RoleUser)
	assert.Contains(t, user, "bg-accent-soft")
	assert.Contains(t, user, `pl-2 text-sm border-rule-on-soft text-mute-on-soft">返信: `)
	assistant := frame(domain.RoleAssistant)
	assert.NotContains(t, assistant, "bg-accent-soft")
	assert.Contains(t, assistant, `pl-2 text-sm border-border text-mute">返信: `)
}

// The classes of a face may come from Go (atoms.Alert, commercial.style, a catalog) and not from the markup of a source, so the HTML a screen renders is checked
// with the same rule: no text-mute under a state colour's pale ground, a selected face or a hovered row.
func TestRendered_NoMuteTextOnAFaceOfAScreen(t *testing.T) {
	screens := renderedScreens(t)
	require.Greater(t, len(screens), 40, "the screens and the dialogs they open are rendered")
	for name, page := range screens {
		root, err := parseRendered(page)
		require.NoError(t, err)
		for _, found := range muteOnSoft(root, true) {
			t.Errorf("%s: %s is text-mute on a face: it is text-mute-on-soft there (C6)", name, found)
		}
	}
}
