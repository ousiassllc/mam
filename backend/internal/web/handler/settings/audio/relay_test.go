package audio_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector/localvoice"
	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector/relayvoice"
)

// A chosen relay without its key is said on the screen with the sentence a run fails with, and its radio is the one that is on.
func TestAudioSave_ARelayWithoutItsKeyShowsWhichKeyIsNeeded(t *testing.T) {
	s := newScreen(t, machine(true), keys{"elevenlabs": true})

	rec := s.save(url.Values{"voice_provider": {"fal"}}, true)

	require.Equal(t, http.StatusOK, rec.Code)
	html := rec.Body.String()
	assert.Contains(t, radio(t, html, "audio-voice_provider-fal"), "checked")
	assert.NotContains(t, radio(t, html, "audio-voice_provider-cloud"), "checked")
	route, ok := relayvoice.RouteOf(localvoice.Fal)
	require.True(t, ok)
	assert.Contains(t, html, route.MissingKey())
	assert.Contains(t, html, "1000 文字あたり約 $0.10")
}

func TestAudioPage_ARelayWithItsKeyHasNoProblem(t *testing.T) {
	s := newScreen(t, machine(true), keys{"replicate": true})

	rec := s.save(url.Values{"voice_provider": {"replicate"}}, true)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, radio(t, rec.Body.String(), "audio-voice_provider-replicate"), "checked")
	assert.NotContains(t, rec.Body.String(), "audio-key-problem-")
}
