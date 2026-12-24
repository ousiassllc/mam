package overlay

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Regression test of Issue #1311: without fontfile drawtext asks Fontconfig, which crashes ffmpeg
// on Windows.
func TestFontOption_NamesAFontFileOnWindows(t *testing.T) {
	installed := func(files ...string) func(string) bool {
		return func(p string) bool {
			for _, f := range files {
				if p == f {
					return true
				}
			}
			return false
		}
	}

	for _, text := range []string{"PR", "朝が来た"} {
		got, err := fontOption("windows", `D:\Win`, text, installed("D:/Win/Fonts/YuGothM.ttc", "D:/Win/Fonts/msgothic.ttc"))

		require.NoError(t, err)
		assert.Equal(t, `:fontfile='D\:/Win/Fonts/YuGothM.ttc'`, got)
	}
	got, err := fontOption("windows", "", "PR", installed("C:/Windows/Fonts/meiryo.ttc"))
	require.NoError(t, err)
	assert.Equal(t, `:fontfile='C\:/Windows/Fonts/meiryo.ttc'`, got)

	_, err = fontOption("windows", "", "PR", installed())
	assert.ErrorIs(t, err, ErrNoFont)
}

func TestFontOption_NamesAJapaneseFontElsewhereOnlyForCJKTexts(t *testing.T) {
	all := func(string) bool { return true }

	got, err := fontOption("linux", "", "PR ¥100", all)
	require.NoError(t, err)
	assert.Empty(t, got, "a Latin text is drawn with the same font as before")

	got, err = fontOption("linux", "", "PR（広告）", all)
	require.NoError(t, err)
	assert.Equal(t, ":fontfile='/usr/share/fonts/opentype/noto/NotoSansCJK-Regular.ttc'", got)

	got, err = fontOption("darwin", "", "広告", func(string) bool { return false })
	require.NoError(t, err)
	assert.Empty(t, got, "without a known font Fontconfig chooses")
}
