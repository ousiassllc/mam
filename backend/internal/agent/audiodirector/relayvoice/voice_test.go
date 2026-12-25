package relayvoice_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector"
	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector/localvoice"
	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector/relayvoice"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/credential/credentialtest"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

type call struct {
	Method, Path, Auth string
	Body               map[string]any
}

type server struct {
	*httptest.Server

	mu    sync.Mutex
	calls []call
}

// newServer is an aggregator: handle answers each request; the requests are recorded.
func newServer(t *testing.T, handle func(s *server, w http.ResponseWriter, r *http.Request)) *server {
	t.Helper()
	s := &server{}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := call{Method: r.Method, Path: r.URL.Path, Auth: r.Header.Get("Authorization")}
		if raw, _ := io.ReadAll(r.Body); len(raw) > 0 {
			assert.NoError(t, json.Unmarshal(raw, &c.Body))
		}
		s.mu.Lock()
		s.calls = append(s.calls, c)
		s.mu.Unlock()
		handle(s, w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

func voice(t *testing.T, p localvoice.Provider, srv *server, stored bool) audiodirector.RelayVoice {
	t.Helper()
	route, ok := relayvoice.RouteOf(p)
	require.True(t, ok)
	keys := credentialtest.New()
	if stored {
		require.NoError(t, keys.Set(string(route.Vendor), "secret"))
	}
	cfg := modeladapter.DefaultConfig()
	cfg.Vendors[route.Vendor] = modeladapter.VendorConfig{BaseURL: srv.URL}
	return relayvoice.Voices(modeladapter.APIs(cfg, keys, srv.Client(), time.Millisecond, modeladapter.WithLocalDownloads()))[p]
}

func line(kind domain.VoiceKind, text string) domain.VoiceLine {
	return domain.VoiceLine{Kind: kind, Text: text, VoiceID: "cloned"}
}

func TestSynthesize_FalQueuesPollsAndDownloadsWithoutSendingTheKeyToTheFile(t *testing.T) {
	polls := 0
	srv := newServer(t, func(s *server, w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/fal-ai/elevenlabs/tts/turbo-v2.5":
			_, _ = w.Write([]byte(`{"request_id":"r1"}`))
		case "/fal-ai/elevenlabs/requests/r1/status":
			polls++
			_, _ = w.Write([]byte(map[bool]string{true: `{"status":"IN_QUEUE"}`, false: `{"status":"COMPLETED"}`}[polls == 1]))
		case "/fal-ai/elevenlabs/requests/r1":
			_, _ = w.Write([]byte(`{"audio":{"url":"` + s.URL + `/file.mp3"}}`))
		case "/file.mp3":
			_, _ = w.Write([]byte("mp3-bytes"))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})

	got, err := voice(t, localvoice.Fal, srv, true).Synthesize(context.Background(), line(domain.VoiceNarration, "こんにちは"))

	require.NoError(t, err)
	assert.Equal(t, audiodirector.Speech{Data: []byte("mp3-bytes"), Ext: "mp3"}, got)
	assert.Equal(t, call{http.MethodPost, "/fal-ai/elevenlabs/tts/turbo-v2.5", "Key secret", map[string]any{"text": "こんにちは", "voice": "Rachel", "language_code": "ja"}}, srv.calls[0])
	last := srv.calls[len(srv.calls)-1]
	assert.Equal(t, "/file.mp3", last.Path)
	assert.Empty(t, last.Auth, "the key does not go to the file")
}

// fal.ai's Multilingual v2 cannot be told the language and reads Japanese as Chinese: a line with kana goes to Turbo v2.5 with
// language_code "ja" at its own price, any other line stays on Multilingual v2 with no language (Issue #1322).
func TestSynthesize_FalChoosesTheModelByTheLanguageOfTheLine(t *testing.T) {
	for name, tc := range map[string]struct {
		text, path string
		body       map[string]any
		usdPer1000 float64
	}{
		"hiragana":          {"新しい朝です。", "/fal-ai/elevenlabs/tts/turbo-v2.5", map[string]any{"text": "新しい朝です。", "voice": "Adam", "language_code": "ja"}, 0.05},
		"katakana":          {"NEMUVA、デビュー。ヨル用。", "/fal-ai/elevenlabs/tts/turbo-v2.5", map[string]any{"text": "NEMUVA、デビュー。ヨル用。", "voice": "Adam", "language_code": "ja"}, 0.05},
		"not Japanese text": {"Good night.", "/fal-ai/elevenlabs/tts/multilingual-v2", map[string]any{"text": "Good night.", "voice": "Adam"}, 0.10},
	} {
		t.Run(name, func(t *testing.T) {
			srv := newServer(t, func(s *server, w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case tc.path:
					_, _ = w.Write([]byte(`{"request_id":"r1"}`))
				case "/fal-ai/elevenlabs/requests/r1/status":
					_, _ = w.Write([]byte(`{"status":"COMPLETED"}`))
				case "/fal-ai/elevenlabs/requests/r1":
					_, _ = w.Write([]byte(`{"audio":{"url":"` + s.URL + `/file.mp3"}}`))
				case "/file.mp3":
					_, _ = w.Write([]byte("mp3-bytes"))
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			})
			v := voice(t, localvoice.Fal, srv, true)

			_, err := v.Synthesize(context.Background(), line(domain.VoiceDialogue, tc.text))

			require.NoError(t, err)
			assert.Equal(t, call{http.MethodPost, tc.path, "Key secret", tc.body}, srv.calls[0])
			assert.InDelta(t, float64(len([]rune(tc.text)))/1000*tc.usdPer1000, v.Price(tc.text), 1e-12)
		})
	}
}

// The result of a COMPLETED job is paid: a passing failure of its GET is asked again, but a job that keeps answering 5xx has failed.
func TestSynthesize_FalAsksForThePaidResultAgain(t *testing.T) {
	for name, tc := range map[string]struct {
		failures []int // the answers of the result GET before it succeeds
		asked    int
		status   int // of the error, 0 for success
	}{
		"a gateway blip and a rate limit":  {[]int{http.StatusBadGateway, http.StatusTooManyRequests}, 3, 0},
		"a failed job":                     {[]int{500, 500, 500}, 3, http.StatusUnprocessableEntity},
		"a refused job is not asked again": {[]int{http.StatusBadRequest}, 1, http.StatusBadRequest},
	} {
		t.Run(name, func(t *testing.T) {
			asked := 0
			srv := newServer(t, func(s *server, w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/fal-ai/elevenlabs/tts/turbo-v2.5":
					_, _ = w.Write([]byte(`{"request_id":"r1"}`))
				case "/fal-ai/elevenlabs/requests/r1/status":
					_, _ = w.Write([]byte(`{"status":"COMPLETED"}`))
				case "/fal-ai/elevenlabs/requests/r1":
					asked++
					if asked <= len(tc.failures) {
						w.WriteHeader(tc.failures[asked-1])
						return
					}
					_, _ = w.Write([]byte(`{"audio":{"url":"` + s.URL + `/file.mp3"}}`))
				default:
					_, _ = w.Write([]byte("mp3-bytes"))
				}
			})

			got, err := voice(t, localvoice.Fal, srv, true).Synthesize(context.Background(), line(domain.VoiceDialogue, "やあ"))

			assert.Equal(t, tc.asked, asked)
			if tc.status == 0 {
				require.NoError(t, err)
				assert.Equal(t, "mp3-bytes", string(got.Data))
				return
			}
			var pe *modeladapter.ProviderError
			require.ErrorAs(t, err, &pe)
			assert.Equal(t, tc.status, pe.Status)
		})
	}
}

func TestSynthesize_ReplicateSaysAKanaLineIsJapaneseAndReportsAFailedJob(t *testing.T) {
	status := "succeeded"
	srv := newServer(t, func(s *server, w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models/elevenlabs/v2-multilingual/predictions":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"p1","status":"starting"}`))
		case "/predictions/p1":
			_, _ = w.Write([]byte(`{"id":"p1","status":"` + status + `","error":"content policy","output":"` + s.URL + `/out.mp3"}`))
		default:
			_, _ = w.Write([]byte("mp3-bytes"))
		}
	})
	v := voice(t, localvoice.Replicate, srv, true)

	got, err := v.Synthesize(context.Background(), line(domain.VoiceDialogue, "行こう"))

	require.NoError(t, err)
	assert.Equal(t, "mp3-bytes", string(got.Data))
	assert.Equal(t, "Bearer secret", srv.calls[0].Auth)
	assert.Equal(t, map[string]any{"input": map[string]any{"prompt": "行こう", "voice": "Roger", "language_code": "ja"}}, srv.calls[0].Body)

	status = "failed"
	_, err = v.Synthesize(context.Background(), line(domain.VoiceDialogue, "Go."))
	var pe *modeladapter.ProviderError
	require.ErrorAs(t, err, &pe)
	assert.Contains(t, pe.Message, "content policy")
}

func TestSynthesize_OpenRouterAnswersWithTheAudioItself(t *testing.T) {
	srv := newServer(t, func(_ *server, w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("mp3-bytes")) })

	got, err := voice(t, localvoice.OpenRouter, srv, true).Synthesize(context.Background(), line(domain.VoiceDialogue, "やあ"))

	require.NoError(t, err)
	assert.Equal(t, "mp3-bytes", string(got.Data))
	assert.Equal(t, []call{{http.MethodPost, "/audio/speech", "Bearer secret", map[string]any{
		"model": "elevenlabs/eleven-multilingual-v2", "input": "やあ", "voice": "adam", "response_format": "mp3",
	}}}, srv.calls)
}

func TestSynthesize_AnUpstreamRefusalCarriesItsStatus(t *testing.T) {
	srv := newServer(t, func(_ *server, w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusPaymentRequired) })

	_, err := voice(t, localvoice.OpenRouter, srv, true).Synthesize(context.Background(), line(domain.VoiceDialogue, "やあ"))

	var pe *modeladapter.ProviderError
	require.ErrorAs(t, err, &pe)
	assert.Equal(t, http.StatusPaymentRequired, pe.Status)
	assert.False(t, strings.Contains(err.Error(), "secret"))
}

func TestVoice_WithoutTheKeyNothingIsCalled(t *testing.T) {
	srv := newServer(t, func(_ *server, _ http.ResponseWriter, _ *http.Request) {})
	v := voice(t, localvoice.Fal, srv, false)

	var nk *relayvoice.NoKeyError
	require.ErrorAs(t, v.CheckKey(), &nk)
	_, err := v.Synthesize(context.Background(), line(domain.VoiceDialogue, "やあ"))
	require.ErrorAs(t, err, &nk)
	assert.Contains(t, nk.UserMessage(), "provider: fal")
	assert.Empty(t, srv.calls)
}
