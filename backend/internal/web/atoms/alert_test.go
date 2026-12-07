package atoms_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/web/atoms"
)

// The four alerts of the UI guide each say their state with an icon, a heading and a colour, never with the colour alone (O3, C4).
func TestAlert_EachKindHasItsIconHeadingAndRole(t *testing.T) {
	for kind, want := range map[atoms.AlertKind]struct{ role, tone string }{
		atoms.AlertInfo:    {"status", "info"},
		atoms.AlertSuccess: {"status", "success"},
		atoms.AlertWarning: {"alert", "warning"},
		atoms.AlertError:   {"alert", "danger"},
	} {
		var sb strings.Builder
		require.NoError(t, atoms.Alert(kind, "見出し", "本文です").Render(context.Background(), &sb))
		html := sb.String()

		assert.Contains(t, html, `role="`+want.role+`" data-alert data-kind="`+string(kind)+`"`, kind)
		assert.Contains(t, html, "border-"+want.tone+"/40 bg-"+want.tone+"/10", kind)
		assert.Contains(t, html, "<svg", "%s: an icon", kind)
		assert.Contains(t, html, "見出し", kind)
		assert.Contains(t, html, `data-alert-message>本文です`, kind)
		assert.Contains(t, html, `data-alert-close`, "%s: it stays until it is closed", kind)
	}
}

func TestAlert_EscapesItsText(t *testing.T) {
	var sb strings.Builder
	require.NoError(t, atoms.Alert(atoms.AlertError, "x", `<img src=x onerror=alert(1)>`).Render(context.Background(), &sb))

	assert.NotContains(t, sb.String(), "<img")
}

// What went wrong is an alert at the top of the page, appended (a second failure does not wipe the first), with the same markup as the one the
// client raises from #alert-template.
func TestErrorAlertOOB_AppendsTheErrorAlertToTheRegion(t *testing.T) {
	var alert, oob strings.Builder
	require.NoError(t, atoms.Alert(atoms.AlertError, atoms.ErrorAlertTitle, "予算を超えています").Render(context.Background(), &alert))
	require.NoError(t, atoms.ErrorAlertOOB("予算を超えています").Render(context.Background(), &oob))

	assert.Contains(t, oob.String(), `id="alert-region" hx-swap-oob="beforeend"`)
	assert.Contains(t, oob.String(), alert.String())
	assert.Contains(t, oob.String(), `role="alert"`)
}

// An alert lies over the page (#alert-region is sticky) and its state colour is a 10% tint, so in Dark the text under it would show through: the element the
// scripts fade and close (data-alert) is the opaque face of Dark (bg-panel; transparent in Light), and the tinted box is inside it.
func TestAlert_TheOuterElementIsTheOpaqueFaceOfDark(t *testing.T) {
	for _, kind := range []atoms.AlertKind{atoms.AlertInfo, atoms.AlertSuccess, atoms.AlertWarning, atoms.AlertError} {
		var sb strings.Builder
		require.NoError(t, atoms.Alert(kind, "見出し", "本文です").Render(context.Background(), &sb))
		html := sb.String()

		outer, inner, found := strings.Cut(html, "><div ")
		require.True(t, found, kind)
		assert.True(t, strings.HasPrefix(outer, `<div class="pointer-events-auto rounded-md bg-panel"`), "%s: the outer element is bg-panel", kind)
		assert.Contains(t, outer, "data-alert", kind)
		assert.NotContains(t, outer, "/10", "%s: the tint is not on the outer element", kind)
		assert.Contains(t, strings.SplitN(inner, ">", 2)[0], "bg-"+map[atoms.AlertKind]string{
			atoms.AlertInfo: "info", atoms.AlertSuccess: "success", atoms.AlertWarning: "warning", atoms.AlertError: "danger",
		}[kind]+"/10", "%s: the tinted box is inside", kind)
		assert.Equal(t, 1, strings.Count(html, "data-alert-close"), kind)
	}
}
