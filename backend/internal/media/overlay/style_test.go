package overlay_test

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/media/overlay"
)

// filters is the filter of one text element on a 1080x1920 picture.
func filters(t *testing.T, e textel.Element) string {
	t.Helper()
	_, texts, err := textel.Normalize("", []textel.Element{e}, 5)
	require.NoError(t, err)
	got, err := overlay.Filters(t.TempDir(), 0, "", texts, 1080, 1920)
	require.NoError(t, err)
	// The directory of the text files differs from call to call.
	_, options, found := strings.Cut(got, ":expansion=none")
	require.True(t, found, got)
	return options
}

func TestFilters_Animations(t *testing.T) {
	base := textel.Element{Text: "PR", Start: 1, Duration: 2}
	with := func(a textel.Animation, seconds float64) string {
		e := base
		e.Animation, e.AnimationSeconds = a, seconds
		return filters(t, e)
	}
	const window = ":enable='gte(t,1.000)*lt(t,3.000)'"
	static := filters(t, base)

	assert.Equal(t, static, with(textel.AnimationNone, 0))
	assert.NotContains(t, static, "alpha=")
	assert.Regexp(t, `:fontsize=\d+:`, static)
	assert.Regexp(t, `:y=\d+-ascent:enable=`, static)

	fade := with(textel.AnimationFade, 0)
	assert.Contains(t, fade, ":alpha='min(1,max(0,(t-1.000)/0.300))'"+window)
	assert.Regexp(t, `:y=\d+-ascent:`, fade)

	slide := with(textel.AnimationSlideUp, 0.4)
	assert.Regexp(t, `:y='\d+\+30\*pow\(1-min\(1,max\(0,\(t-1\.000\)/0\.400\)\),2\)-ascent'`, slide)
	assert.Contains(t, slide, ":alpha='min(1,max(0,(t-1.000)/0.400))'"+window)

	pop := with(textel.AnimationPop, 0)
	assert.Regexp(t, `:fontsize='60\*if\(lt\(.+,0\.6\),0\.90\+0\.250\*.+,1\.05-0\.125\*\(.+-0\.6\)\)':`, pop)
	assert.NotContains(t, pop, "alpha=")
	assert.Contains(t, pop, window)
}

func TestFilters_EveryRoleLooksDifferent(t *testing.T) {
	looks := map[string]textel.Role{}
	for _, role := range textel.Roles() {
		got := filters(t, textel.Element{Role: role, Text: "A", Position: textel.PositionMiddle})
		_, look, _ := strings.Cut(got, ":fontcolor=")
		look, _, _ = strings.Cut(look, ":boxborderw=")
		assert.Empty(t, looks[look], "%s looks like another role", role)
		looks[look] = role
	}
}

func TestFilters_TheCaptionKeepsItsLook(t *testing.T) {
	dir := t.TempDir()
	got, err := overlay.Filters(dir, 0, "朝が来た", nil, 1080, 1920)

	require.NoError(t, err)
	assert.Contains(t, got, ":fontsize=72:fontcolor=white:borderw=2:bordercolor=black@0.8:box=1:boxcolor=black@0.4:boxborderw=18:")
	assert.NotContains(t, got, "alpha=")
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Len(t, entries, 1)
}

func TestFilters_AnEntranceLongerThanTheTextIsShownEndsWhenItDoes(t *testing.T) {
	got := filters(t, textel.Element{Text: "PR", Start: 1, Duration: 0.2, Animation: textel.AnimationFade})

	assert.Contains(t, got, ":alpha='min(1,max(0,(t-1.000)/0.200))'", "it is fully there before it goes")
}
