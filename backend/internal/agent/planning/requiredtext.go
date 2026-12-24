package planning

import (
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// requiredSection tells the Storyboard Agent which texts are laid over the video in editing ("" when the Brief has none).
func requiredSection(required []textel.Required) string {
	if len(required) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("\n## 編集で重ねる必須テキスト（映像には描かない）\n")
	for _, r := range required {
		b.WriteString("- role=" + string(r.Role) + " text=" + r.Text + "\n")
	}
	b.WriteString("description・composition・action などの絵の説明に、これらの文字やテロップを描く指示を書かないでください。" +
		`その文字を見せる Shot には "texts": [{"role": "...", "text": "..."}] を上の role と text のまま付けてください。` + "\n")
	return b.String()
}

// placedTexts keeps the texts of a frame that the Brief requires: the model chooses the Shot, never the words.
func placedTexts(frame, required []textel.Required) []textel.Required {
	var out []textel.Required
	for _, t := range frame {
		if slices.Contains(required, t) && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}
