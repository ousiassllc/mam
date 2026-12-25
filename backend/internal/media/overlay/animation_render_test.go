package overlay_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/media"
)

// ffmpeg takes the filters of every role with every animation, and an entrance starts at Start.
func TestRender_AnimatedTextsOfEveryRole(t *testing.T) {
	tools := look(t)
	const w, h = 360, 640
	src := makeVideo(t, tools, w, h, 3)
	opt := media.RenderOptions{Draft: true}
	render := func(texts []textel.Element) string {
		dst := filepath.Join(t.TempDir(), "out.mp4")
		_, err := tools.Render(context.Background(), []media.Cut{{Path: src, End: 3, Texts: texts}}, opt, dst)
		require.NoError(t, err)
		return dst
	}
	plain := render(nil)
	// drawn is how much the block of the element differs from the plain picture.
	drawn := func(path string, e textel.Element, at string) float64 {
		blocks, _ := textel.Layout([]textel.Element{e}, w, h, h)
		a, b := grayFrame(t, tools, plain, at), grayFrame(t, tools, path, at)
		return meanAbsDiff(a[blocks[0].Top*w:blocks[0].Bottom*w], b[blocks[0].Top*w:blocks[0].Bottom*w])
	}

	for _, animation := range textel.Animations() {
		var texts []textel.Element
		for _, role := range textel.Roles() {
			texts = append(texts, textel.Element{Role: role, Text: "SALE 100%", Position: textel.PositionMiddle, Animation: animation})
		}
		_, texts, err := textel.Normalize("", texts, 3)
		require.NoError(t, err)
		render(texts)
	}
	for _, animation := range []textel.Animation{textel.AnimationFade, textel.AnimationSlideUp, textel.AnimationPop} {
		e := textel.Element{
			Role: textel.RolePrice, Text: "SALE 100%", Position: textel.PositionMiddle, Align: textel.AlignCenter,
			Start: 1, Animation: animation, AnimationSeconds: 1,
		}
		out := render([]textel.Element{e})

		assert.Less(t, drawn(out, e, "0.5"), 1.0, "%s: nothing before Start", animation)
		assert.Greater(t, drawn(out, e, "2.5"), 5.0, "%s: drawn after the entrance", animation)
		if animation == textel.AnimationPop {
			assert.Greater(t, drawn(out, e, "1"), 5.0, "pop shows at Start")
		} else {
			assert.Less(t, drawn(out, e, "1"), 1.0, "%s: invisible at Start", animation)
		}
	}
}
