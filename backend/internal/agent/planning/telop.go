package planning

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// quotedTelop finds a telop a script writes into its prose: テロップ「朝まで快眠」.
// Only particles and separators may stand between the word and the quote: 字幕なしで「…」 is no telop.
var quotedTelop = regexp.MustCompile(`(?:テロップ|字幕)(?:として|には|では|表示|に|は|も|で|が|を|の|[:：、\s　])*「([^「」\n]+)」`)

// scriptTelops are the texts a scene of the script puts on the screen, in order and without repeats.
func scriptTelops(sc domain.ScriptScene) []string {
	var out []string
	add := func(text string) {
		if text = strings.TrimSpace(text); text != "" && !slices.Contains(out, text) {
			out = append(out, text)
		}
	}
	for _, line := range append([]string{sc.Objective, sc.Description}, sc.Dialogue...) {
		if text, ok := textel.ParseTelop(line); ok {
			add(text)
			continue
		}
		for _, m := range quotedTelop.FindAllStringSubmatch(line, -1) {
			add(m[1])
		}
	}
	return out
}

// sentenceMarks are the marks a model adds or drops when it copies a telop. Those that change a figure ("1.5", "1,980",
// "-5") are not among them.
const sentenceMarks = "！!？?。、…「」『』"

// unmarked is s without its sentence marks and spaces.
func unmarked(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || strings.ContainsRune(sentenceMarks, r) {
			return -1
		}
		return r
	}, s)
}

// respell gives the telop line of a frame that differs from text only in sentence marks and spacing the spelling of the
// script, so that it matches the required texts as the script's would. A line that is one of telops, the telops of the
// script for the scene, is left as it is. It reports whether there was a line to respell.
func respell(shots []domain.ShotStoryboard, telops []string, text string) bool {
	want := unmarked(text)
	if want == "" { // marks only, like "！？"
		return false
	}
	for i := range shots {
		lines := strings.Split(shots[i].Telop, "\n")
		if j := slices.IndexFunc(lines, func(line string) bool { return unmarked(line) == want && !slices.Contains(telops, line) }); j >= 0 {
			lines[j] = text
			shots[i].Telop = strings.Join(lines, "\n")
			return true
		}
	}
	return false
}

// placeTelops makes sure every telop of the script is on a frame of its scene, whatever the model
// left out: a missing one goes to the first frame without a telop, else it joins the last frame's.
// The scenes of the plan follow those of the script; with another number of scenes they cannot be
// matched and the frames stay as the model drew them.
func placeTelops(script domain.Script, board domain.Storyboard) {
	if len(script.Scenes) != len(board.Shots) {
		return
	}
	for i, sc := range script.Scenes {
		shots := board.Shots[i]
		telops := scriptTelops(sc)
		for _, text := range telops {
			if len(shots) == 0 || slices.ContainsFunc(shots, func(s domain.ShotStoryboard) bool { return strings.Contains(s.Telop, text) }) || respell(shots, telops, text) {
				continue
			}
			at := slices.IndexFunc(shots, func(s domain.ShotStoryboard) bool { return s.Telop == "" })
			if at < 0 {
				at = len(shots) - 1
			}
			shots[at].Telop = strings.TrimSpace(shots[at].Telop + "\n" + text) // one telop a line: each is matched with the required texts on its own
		}
	}
}
