package atoms_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/web/atoms"
)

// The two buttons of the notice are the atoms' small buttons (the ripple of the UI guide, M4),
// and the scripts find them by data-action.
func TestConnectionNotice_ButtonsAreSmallButtonsWithTheirActions(t *testing.T) {
	var sb strings.Builder
	require.NoError(t, atoms.ConnectionNotice().Render(context.Background(), &sb))
	html := sb.String()

	for _, action := range []string{"reconnect", "reload"} {
		assert.Contains(t, html, `data-action="`+action+`"`, action)
	}
	assert.Equal(t, 2, strings.Count(html, "data-ripple"))
}

// The notice floats over the page (position: fixed) and its warning tint is 10%, so in Dark the text under it would show through: the element the script
// clones and marks (data-connection-lost) is the opaque face of Dark (bg-panel; transparent in Light), and the tinted box is inside it.
func TestConnectionNotice_TheOuterElementIsTheOpaqueFaceOfDark(t *testing.T) {
	var sb strings.Builder
	require.NoError(t, atoms.ConnectionNotice().Render(context.Background(), &sb))
	outer, inner, found := strings.Cut(sb.String(), "><div ")
	require.True(t, found)

	assert.True(t, strings.HasPrefix(outer, `<div class="pointer-events-auto max-w-full rounded-md bg-panel"`))
	assert.Contains(t, outer, `data-connection-lost=""`)
	assert.NotContains(t, outer, "/10")
	assert.Contains(t, strings.SplitN(inner, ">", 2)[0], "border-warning/40 bg-warning/10")
}
