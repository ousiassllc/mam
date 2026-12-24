// Package relaytest tests the relay voices over the settings tools (a directory of its own: the settings package is at its line limit).
package relaytest_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector/localvoice"
	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector/relayvoice"
	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit"
	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit/mcptest"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/settings"
	"github.com/ousiassllc/mam/backend/internal/service/audiosettings"
)

type keys map[string]bool

func (k keys) Configured(provider string) (bool, error) { return k[provider], nil }

// The relay is chosen over MCP; without its key the answer names the key in the sentence the screen and a run use.
func TestSetAudioProviders_ARelayVoiceNamesTheKeyItNeeds(t *testing.T) {
	svc := audiosettings.New(filepath.Join(t.TempDir(), audiosettings.FileName), nil, keys{"replicate": true})
	env := mcptest.New(t, func(env *mcptest.Env, r *mcpkit.Registrar) {
		r.Settings = mcpkit.Settings{Audio: svc}
		settings.Register(r, env.Services)
	})

	var got settings.AudioProvidersSection
	env.CallOK("set_audio_providers", map[string]any{"voice_provider": "fal"}, &got)

	assert.Equal(t, "fal", got.VoiceProvider)
	route, ok := relayvoice.RouteOf(localvoice.Fal)
	require.True(t, ok)
	assert.Equal(t, route.MissingKey(), got.VoiceKeyProblem)
	require.Len(t, got.VoiceRelays, 3)
	set := map[localvoice.Provider]bool{}
	for _, r := range got.VoiceRelays {
		set[r.Provider] = r.KeySet
	}
	assert.Equal(t, map[localvoice.Provider]bool{"fal": false, "replicate": true, "openrouter": false}, set)

	var chosen settings.AudioProvidersSection
	env.CallOK("set_audio_providers", map[string]any{"voice_provider": "replicate"}, &chosen)
	assert.Empty(t, chosen.VoiceKeyProblem)
}
