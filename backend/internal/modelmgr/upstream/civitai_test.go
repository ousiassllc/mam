package upstream

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/modelmgr/catalog"
)

// A catalog file on Civitai (Issue #1282) is checked against Civitai's hosts, and a model that needs the Civitai token is not asked.
func TestCivitaiPinsUseCivitaisHostsAndALoginOnlyOneIsSkipped(t *testing.T) {
	file := func(id string) catalog.File {
		return catalog.File{Name: id + ".safetensors", Folder: "checkpoints", URL: "https://civitai.com/api/download/models/1?fileId=" + id, SHA256: "a", Size: 1}
	}
	pins := Pins(&catalog.Catalog{Models: []catalog.Model{
		{ID: "open", Files: []catalog.File{file("1")}},
		{ID: "login", RequiresCivitaiToken: true, Files: []catalog.File{file("2")}},
	}})

	require.Len(t, pins, 2)
	for _, p := range pins {
		assert.Equal(t, CivitaiHosts, p.Hosts, p.Label)
		u, err := url.Parse(p.URL)
		require.NoError(t, err)
		assert.NoError(t, defaultAllow(p.Hosts, u), p.Label)
		assert.Error(t, defaultAllow(WeightHosts, u), "the other downloads never reach civitai.com")
	}
	assert.False(t, pins[0].Gated)
	assert.True(t, pins[1].Gated)
	assert.Equal(t, LevelSkipped, Checker{HFToken: "hf_x"}.Check(t.Context(), pins[1]).Level, "no request is made")
}
