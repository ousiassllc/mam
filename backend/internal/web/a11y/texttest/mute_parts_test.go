package texttest_test

import (
	"context"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/web/a11y/uisrc"
	"github.com/ousiassllc/mam/backend/internal/web/atoms"
	"github.com/ousiassllc/mam/backend/internal/web/molecules"
)

// The parts that are shared (the buttons, the badges, the Take row, the Shot card) take their colours from their own class, so a part that says text-mute reads --mute
// on whatever face it is put on: on the selected face (#2a2a2a), the hovered row (#262624) and the pale ground of a state colour it is below AA in Dark (C6). A part that
// is put on such a face (the Take row of the selected Shot card has the buttons 選択 / 除外) says text-mute-on-soft. These checks put the shared parts on every face.

// faces are the classes of a box that makes a face behind its children: the selected face, the hovered row, and the pale ground of each state colour.
var faces = []string{
	"bg-accent-soft", "border-accent bg-accent-soft", "hover:bg-row-hover", "bg-row-hover",
	"bg-success/10", "bg-warning/10", "bg-danger/10", "bg-info/10",
}

// onFace renders c inside a box of the face class.
func onFace(t *testing.T, face string, c templ.Component) string {
	t.Helper()
	return uisrc.Render(t, templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
		if _, err := io.WriteString(w, `<div class="`+face+`">`); err != nil {
			return err
		}
		if err := c.Render(ctx, w); err != nil {
			return err
		}
		_, err := io.WriteString(w, `</div>`)
		return err
	}))
}

// sharedParts are the parts that may stand on a face; each has to read on it. (atoms.LinkButton, atoms.BackLink are the --mute ones for a plain ground:
// TestSources_PlainMutePartsAreNotPutOnAFace holds them off a face in the sources.)
func sharedParts() map[string]templ.Component {
	attrs := templ.Attributes{"type": "button"}
	parts := map[string]templ.Component{
		"LinkButtonOnSoftFor": atoms.LinkButtonOnSoftFor("選択", "Take A", attrs),
		"Spinner":             atoms.Spinner("読み込み中"),
		"IconButton":          atoms.IconButton(templ.Attributes{"type": "button", "aria-label": "閉じる"}),
		"Alert":               atoms.Alert(atoms.AlertInfo, "お知らせ", "内容"),
	}
	for _, tone := range []atoms.ButtonTone{atoms.ToneNeutral, atoms.TonePrimary, atoms.ToneDanger, atoms.ToneGhost} {
		parts["Button/"+string(tone)] = atoms.Button(tone, "実行", attrs)
		parts["SmallButtonFor/"+string(tone)] = atoms.SmallButtonFor(tone, "実行", "Take A", attrs)
		parts["ButtonLink/"+string(tone)] = atoms.ButtonLink(tone, "開く", "/x", nil)
	}
	for _, tone := range []atoms.BadgeTone{atoms.BadgeNeutral, atoms.BadgeInfo, atoms.BadgeWarn, atoms.BadgeOK, atoms.BadgeError} {
		parts["Badge/"+string(tone)] = atoms.Badge(tone, "状態")
	}
	// A Take row: its buttons say 選択 / 除外 / Judge / Repair, whatever the face of the card is.
	for name, take := range map[string]domain.Take{
		"candidate": {ID: "t1", ShotID: "s1", ModelName: "wan", FilePath: "a.mp4", Status: domain.TakeCandidate},
		"selected":  {ID: "t2", ShotID: "s1", ModelName: "wan", FilePath: "a.mp4", Status: domain.TakeSelected},
	} {
		parts["TakeRow/"+name] = molecules.TakeRow(take, 0, true, true, true)
	}
	return parts
}

func TestRendered_SharedPartsOnAFaceAreMuteOnSoft(t *testing.T) {
	for name, part := range sharedParts() {
		for _, face := range faces {
			root, err := parseRendered(onFace(t, face, part))
			require.NoError(t, err)
			for _, found := range muteOnSoft(root, true) {
				t.Errorf("%s on %q: %s is text-mute on a face: it is text-mute-on-soft there (C6)", name, face, found)
			}
		}
	}
}

// The Shot card of the selected Shot is --accent-soft (shot_card.templ), and so is the box of each of its Takes' buttons: the buttons of the Take rows, the
// links and the notes of the card read on it in Dark.
func TestRendered_TheSelectedShotCardReadsOnItsFace(t *testing.T) {
	takes := []domain.Take{
		{ID: "t1", ShotID: "s1", ModelName: "wan", FilePath: "a.mp4", Status: domain.TakeCandidate},
		{ID: "t2", ShotID: "s1", ModelName: "ltx", FilePath: "b.mp4", Status: domain.TakeSelected},
		{ID: "t3", ShotID: "s1", ModelName: "veo", FilePath: "c.mp4", Status: domain.TakeAIPick},
	}
	for _, selected := range []bool{true, false} {
		for _, withTakes := range [][]domain.Take{nil, takes} {
			card := molecules.ShotCard(molecules.ShotCardData{
				ProjectID: "p", Shot: domain.Shot{ID: "s1", SceneID: "sc", State: domain.ShotEditing}, Takes: withTakes, Selected: selected,
				Repairable: map[string]bool{"t1": true}, Judgeable: map[string]bool{"t3": true},
				Storyboard: &domain.ShotStoryboard{Description: "夕景", Camera: "寄り"},
			})
			root, err := parseRendered(uisrc.Render(t, card))
			require.NoError(t, err)
			for _, found := range muteOnSoft(root, true) {
				t.Errorf("shot card (selected=%v, %d takes): %s is text-mute on its face: text-mute-on-soft (C6)", selected, len(withTakes), found)
			}
		}
	}
}

// plainMuteParts are the parts of the sources that read --mute by their own class: the text-only buttons and the back link. In a source they are a call
// (`@atoms.LinkButtonFor(...)`) or the LINK_BUTTON of a Lit part, so the tree of the source does not see the colour they bring; the check puts a text-mute element in
// their place, where the call stands.
var plainMuteParts = regexp.MustCompile(`(?m)^[ \t]*@(?:atoms\.(?:LinkButton|LinkButtonFor|BackLink|BackLinkWith|ChatBackLink)|ReplyButton)\(`)

var linkButtonConst = regexp.MustCompile(`class=\$\{LINK_BUTTON\}|\$\{LINK_BUTTON\}`)

// withPlainMuteParts replaces each call of a plain --mute part by `<span class="text-mute">x</span>` on the same lines (the lines stay where they were), and a
// LINK_BUTTON by text-mute.
func withPlainMuteParts(src string) string {
	var sb strings.Builder
	for {
		loc := plainMuteParts.FindStringIndex(src)
		if loc == nil {
			break
		}
		sb.WriteString(src[:loc[0]])
		depth, i := 1, loc[1]
		for ; i < len(src) && depth > 0; i++ {
			switch src[i] {
			case '(':
				depth++
			case ')':
				depth--
			case '"':
				for i++; i < len(src) && src[i] != '"'; i++ {
					if src[i] == '\\' {
						i++
					}
				}
			}
		}
		sb.WriteString(`<span class="text-mute">x</span>` + strings.Repeat("\n", strings.Count(src[loc[0]:i], "\n")))
		src = src[i:]
	}
	sb.WriteString(src)
	out := linkButtonConst.ReplaceAllStringFunc(sb.String(), func(m string) string {
		if strings.HasPrefix(m, "class=") {
			return `class="text-mute"`
		}
		return "text-mute"
	})
	return out
}

func TestSources_PlainMutePartsAreNotPutOnAFace(t *testing.T) {
	for _, path := range uisrc.ColorSources(t) {
		if strings.HasSuffix(path, ".css") || strings.HasSuffix(path, ".go") {
			continue
		}
		src, err := os.ReadFile(path)
		require.NoError(t, err)
		if !plainMuteParts.Match(src) && !strings.Contains(string(src), "LINK_BUTTON}") {
			continue
		}
		for _, found := range muteOnSoft(parseSource(withPlainMuteParts(string(src))), false) {
			t.Errorf("%s: %s is a --mute part (atoms.LinkButton, atoms.BackLink, LINK_BUTTON) on a hovered / selected face: use the on-soft one there (atoms.LinkButtonOnSoftFor, C6)", path, found)
		}
	}
}

// The check of the sources sees a call of a plain --mute part, and a LINK_BUTTON, on a face; and does not on a plain ground.
func TestSources_PlainMutePartsCheckSeesACallOnAFace(t *testing.T) {
	templSrc := "templ Row() {\n\t<li class=\"rounded-md bg-accent-soft\">\n\t\t@atoms.LinkButtonFor(\"選択\", \"a)\", templ.Attributes{\n\t\t\t\"type\": \"button\",\n\t\t})\n\t</li>\n\t<li class=\"hover:bg-row-hover\">\n\t\t@atoms.BackLink(\"/x\", \"戻る\")\n\t</li>\n\t<li class=\"bg-surface\">\n\t\t@atoms.LinkButton(atoms.ToneNeutral, \"x\", nil)\n\t</li>\n}\n"
	litSrc := "html`<li class=\"rounded-sm bg-accent-soft\"><button class=${LINK_BUTTON}>外す</button></li><li class=\"bg-surface\"><button class=\"${LINK_BUTTON}\">外す</button></li>`"
	assert.Len(t, muteOnSoft(parseSource(withPlainMuteParts(templSrc)), false), 2)
	assert.Len(t, muteOnSoft(parseSource(withPlainMuteParts(litSrc)), false), 1)
}
