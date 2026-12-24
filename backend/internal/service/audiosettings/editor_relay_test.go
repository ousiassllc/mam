package audiosettings_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector/localvoice"
	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector/relayvoice"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/credential/credentialtest"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/service/audiosettings"
	"github.com/ousiassllc/mam/backend/internal/testenv"
)

// relayRig is the editor rig whose OpenRouter voice talks to a fake server, with only the keys of stored.
func relayRig(t *testing.T, stored ...string) (*editorRig, *int) {
	t.Helper()
	audio := testenv.FFmpegFile(t, ".mp3", "-f", "lavfi", "-i", "sine=frequency=300:duration=1")
	calls := new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		*calls++
		_, _ = w.Write(audio)
	}))
	t.Cleanup(srv.Close)
	store := credentialtest.New()
	for _, p := range stored {
		require.NoError(t, store.Set(p, "key-"+p))
	}
	cfg := modeladapter.DefaultConfig()
	cfg.Vendors[modeladapter.VendorOpenRouter] = modeladapter.VendorConfig{BaseURL: srv.URL}
	mk := modeladapter.APIs(cfg, store, srv.Client(), 0, modeladapter.WithLocalDownloads())
	e := newEditorRig(t, nil, false, func(d *service.Deps) { d.Audio.Relays = relayvoice.Voices(mk) })
	return e, calls
}

// With only the aggregator's key the run is spoken through it, priced at its rate, and the cloned voice of a speaker is told about.
func TestGenerateAudio_ARelayVoiceSpeaksWithTheAggregatorsKeyOnly(t *testing.T) {
	e, calls := relayRig(t, "openrouter")
	e.Exec(`INSERT INTO voice_clone (id, project_id, speaker, name, voice_id, created_at) VALUES ('v1', ?, 'ユイ', 'ユイ', 'cloned', '2026-12-24T00:00:00.000Z')`, e.ProjectID)
	e.save(audiosettings.Update{VoiceProvider: new(localvoice.OpenRouter)})

	view, err := e.Services.Editor.GenerateAudio(context.Background(), e.ProjectID, "")

	require.NoError(t, err)
	assert.Equal(t, 2, *calls, "one call for each line")
	assert.Equal(t, map[domain.ModelName]int{domain.ModelElevenLabsTTS: 2}, e.speechModels())
	assert.Equal(t, []string{localvoice.NoRelayClone}, view.ProviderNotes)
	assert.Contains(t, e.lastChat(), localvoice.NoRelayClone)
	route, ok := relayvoice.RouteOf(localvoice.OpenRouter)
	require.True(t, ok)
	v, err := e.Editors().LatestAudioTimeline(context.Background(), e.ProjectID, "")
	require.NoError(t, err)
	want, chars := 0.0, 0
	for _, c := range v.Timeline.Clips {
		if c.LayerOf() == domain.LayerDialogue || c.LayerOf() == domain.LayerNarration {
			chars += len([]rune(c.Text))
			assert.Empty(t, c.VoiceID, "no clone is claimed for the line")
		}
	}
	want = float64(chars) / 1000 * route.USDPer1000Chars
	var got float64
	require.NoError(t, e.DB.Reader().QueryRow(`SELECT SUM(estimated_cost) FROM cost_ledger_entry WHERE project_id = ? AND provider = ?`,
		e.ProjectID, string(domain.ModelElevenLabsTTS)).Scan(&got))
	assert.InDelta(t, want, got, 1e-9, "the aggregator's price, not the official one")
}

func TestGenerateAudio_ARelayVoiceWithoutItsKeyStopsWithTheKeyToRegister(t *testing.T) {
	e, calls := relayRig(t, "fal")
	e.save(audiosettings.Update{VoiceProvider: new(localvoice.OpenRouter)})

	_, err := e.Services.Editor.GenerateAudio(context.Background(), e.ProjectID, "")

	var ai *service.AIError
	require.ErrorAs(t, err, &ai)
	route, ok := relayvoice.RouteOf(localvoice.OpenRouter)
	require.True(t, ok)
	assert.Equal(t, route.MissingKey(), ai.Reason)
	assert.Zero(t, *calls)
	assert.Empty(t, e.ledger(), "nothing is paid")
}
