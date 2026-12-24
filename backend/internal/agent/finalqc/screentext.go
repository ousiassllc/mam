package finalqc

import (
	"fmt"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/media/overlay"
)

// screenFindings check the text drawn over the clips: every required text of the Brief is shown (the PR mark on every
// clip), and the text elements stay inside the safe area of the delivery picture.
func screenFindings(in Input) []domain.QCFinding {
	var out []domain.QCFinding
	add := func(check, format string, args ...any) {
		out = append(out, domain.QCFinding{Check: check, Stage: domain.StateEditing, Message: fmt.Sprintf(format, args...)})
	}
	clips := in.Edit.Timeline.Clips
	for _, r := range in.Required {
		var without []string
		for i, c := range clips {
			if !textel.Shown(r, c.Caption, c.Texts) {
				without = append(without, fmt.Sprint(i+1))
			}
		}
		switch {
		case len(without) == len(clips):
			add("required_text", "必須テキスト（%s）「%s」が画面に入っていません。Rough Cut を作り直すか、クリップのテキストに追加してください", r.Label(), r.Text)
		case r.Role == textel.RolePR && len(without) > 0:
			add("required_text", "PR表記「%s」がクリップ %s にありません", r.Text, strings.Join(without, "・"))
		}
	}
	for i, c := range clips {
		if len(c.Texts) > 0 && in.Width > 0 && !overlay.Fits(c.Caption, c.Texts, in.Width, in.Height) {
			add("safe_area", "クリップ %d のテキストが安全領域に収まりません。テキストを短くするか減らしてください", i+1)
		}
	}
	return out
}

// screenTexts are the captions and text elements of the clips, for the Brand checks. A text with line breaks is given twice: as it
// is (a break separates words, as in English) and with its lines joined (a break splits a word, as in Japanese).
func screenTexts(tl domain.EditTimeline) []string {
	var out []string
	add := func(text string) {
		out = append(out, text)
		if strings.Contains(text, "\n") {
			lines := strings.Split(text, "\n")
			for i := range lines {
				lines[i] = strings.TrimSpace(lines[i])
			}
			out = append(out, strings.Join(lines, ""))
		}
	}
	for _, c := range tl.Clips {
		if c.Caption != "" {
			add(c.Caption)
		}
		for _, e := range c.Texts {
			add(e.Text)
		}
	}
	return out
}
