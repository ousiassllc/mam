package overlay

import (
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/media/overlay/rich"
)

// The fonts of the system draw Japanese without a missing character, in both weights. It does not skip on Windows and
// macOS, where mam is delivered: CI requires it to pass there.
func TestSystemFonts_DrawJapanese(t *testing.T) {
	const sample = "商品詳細はこちら 1,280円（税込）／7枚入り【PR】ネムーバ！"
	for _, bold := range []bool{false, true} {
		label := rich.Label{Size: 48, X: 0, Align: textel.AlignLeft, Lines: []rich.Line{{Text: sample, Baseline: 48}},
			Style: rich.Style{Text: white, Bold: bold}}

		img, _, err := systemFonts().Draw(label)

		if err != nil && runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
			t.Skipf("no Japanese font on this system: %v", err)
		}
		require.NoError(t, err, "bold=%v", bold)
		require.Greater(t, img.Bounds().Dx(), 48*20, "bold=%v: every character takes its width", bold)
	}
}
