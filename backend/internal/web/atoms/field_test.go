package atoms_test

import (
	"testing"

	"github.com/a-h/templ"
	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/web/a11y/uisrc"
	"github.com/ousiassllc/mam/backend/internal/web/atoms"
)

// A switch is read as a switch and still posts like the checkbox it replaces (#1220): the name, the value and the state are the caller's.
func TestSwitch_IsACheckboxReadAsASwitch(t *testing.T) {
	on := uisrc.Render(t, atoms.Switch("", templ.Attributes{"name": "unload", "value": "1", "checked": true, "disabled": true}))

	for _, want := range []string{`type="checkbox"`, `role="switch"`, `name="unload"`, `value="1"`, " checked", " disabled"} {
		assert.Contains(t, on, want)
	}
	assert.NotContains(t, uisrc.Render(t, atoms.Switch("", templ.Attributes{"name": "unload", "value": "1", "checked": false})), "checked")
}
