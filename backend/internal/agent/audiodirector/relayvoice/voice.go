package relayvoice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector"
	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector/localvoice"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

const (
	// lineTimeout bounds the generation of one line, the wait in the aggregator's queue (a cold start) included.
	lineTimeout = 3 * time.Minute
	// maxAudioBytes bounds one generated audio file.
	maxAudioBytes = 32 << 20
	// resultTries is how many times the result of a COMPLETED fal job is asked while it answers 5xx (as for the video models).
	resultTries = 3
)

// NoKeyError is a run whose aggregator has no API key stored: nothing is called and nothing is paid.
type NoKeyError struct{ Route Route }

func (e *NoKeyError) Error() string {
	return fmt.Sprintf("relayvoice: no %s API key is configured", e.Route.Vendor)
}

// UserMessage is the sentence for the user (localspeech.Reason finds it wherever the error ends up).
func (e *NoKeyError) UserMessage() string { return e.Route.MissingKey() }

// Voice speaks through one aggregator. It implements audiodirector.RelayVoice.
type Voice struct {
	route Route
	api   modeladapter.API
}

// Voices are the voices of every route, by the voice_provider value that chooses it. mk is modeladapter.APIs.
func Voices(mk func(modeladapter.Vendor) modeladapter.API) map[localvoice.Provider]audiodirector.RelayVoice {
	out := make(map[localvoice.Provider]audiodirector.RelayVoice, len(routes))
	for _, r := range routes {
		out[r.Provider] = Voice{route: r, api: mk(r.Vendor)}
	}
	return out
}

// Price implements audiodirector.RelayVoice.
func (v Voice) Price(text string) float64 {
	_, usd := v.route.speaking(text)
	return float64(len([]rune(text))) / 1000 * usd
}

// CheckKey implements audiodirector.KeyChecker.
func (v Voice) CheckKey() error {
	_, err := v.key()
	return err
}

func (v Voice) key() (string, error) {
	key, err := v.api.Key()
	if errors.Is(err, modeladapter.ErrNoAPIKey) {
		return "", &NoKeyError{Route: v.route}
	}
	return key, err
}

// Synthesize implements audiodirector.Synthesizer. A cloned voice of the line is not sent: it belongs to the user's ElevenLabs
// account, which the aggregator does not use.
func (v Voice) Synthesize(ctx context.Context, line domain.VoiceLine) (audiodirector.Speech, error) {
	key, err := v.key()
	if err != nil {
		return audiodirector.Speech{}, err
	}
	voice := v.route.DialogueVoice
	if line.Kind == domain.VoiceNarration {
		voice = v.route.NarrationVoice
	}
	ctx, cancel := context.WithTimeout(ctx, lineTimeout)
	defer cancel()
	var data []byte
	switch v.route.Provider {
	case localvoice.Fal:
		data, err = v.fal(ctx, key, line.Text, voice)
	case localvoice.Replicate:
		data, err = v.replicate(ctx, key, line.Text, voice)
	default:
		data, err = v.openRouter(ctx, key, line.Text, voice)
	}
	if err != nil {
		return audiodirector.Speech{}, err
	}
	if len(data) == 0 || len(data) > maxAudioBytes {
		return audiodirector.Speech{}, v.api.Empty("audio of a usable size")
	}
	return audiodirector.Speech{Data: data, Ext: "mp3"}, nil
}

// openRouter posts to /audio/speech, which answers with the audio itself.
func (v Voice) openRouter(ctx context.Context, key, text, voice string) ([]byte, error) {
	return v.post(ctx, "/audio/speech", "Bearer "+key, map[string]any{
		"model": v.route.Model, "input": text, "voice": voice, "response_format": "mp3",
	})
}

// fal submits to the queue, waits until the request is COMPLETED and downloads the file of the result. The status and the result
// are under the first two segments of the endpoint ("fal-ai/elevenlabs"), as for the video models. A Japanese line goes to
// Route.JapaneseModel and says its language.
func (v Voice) fal(ctx context.Context, key, text, voice string) ([]byte, error) {
	auth := "Key " + key
	var queued struct {
		RequestID string `json:"request_id"`
	}
	model, _ := v.route.speaking(text)
	body := map[string]any{"text": text, "voice": voice}
	if model == v.route.JapaneseModel {
		body["language_code"] = "ja"
	}
	if err := v.submit(ctx, "/"+model, auth, body, &queued); err != nil {
		return nil, err
	}
	if queued.RequestID == "" {
		return nil, v.api.Empty("request id")
	}
	parts := strings.SplitN(model, "/", 3)
	request := v.api.BaseURL() + "/" + strings.Join(parts[:2], "/") + "/requests/" + url.PathEscape(queued.RequestID)
	err := v.api.Poll(ctx, func(ctx context.Context) (bool, error) {
		var st struct {
			Status string `json:"status"`
		}
		err := v.get(ctx, request+"/status", auth, &st)
		return st.Status == "COMPLETED", err
	})
	if err != nil {
		return nil, err
	}
	// A failed job is COMPLETED too: asking for its result answers with the error. The result is paid, so a passing failure is
	// asked again; a 4xx ends the call at once, and resultTries answers of 5xx are a failed job.
	var out struct {
		Audio struct {
			URL string `json:"url"`
		} `json:"audio"`
	}
	answered5xx := 0
	err = v.api.Poll(ctx, func(ctx context.Context) (bool, error) {
		err := v.get(ctx, request, auth, &out)
		var pe *modeladapter.ProviderError
		if errors.As(err, &pe) && pe.Status >= http.StatusInternalServerError {
			if answered5xx++; answered5xx >= resultTries && ctx.Err() == nil {
				reason := strings.TrimSpace(pe.Message)
				if reason == "" {
					reason = "status " + strconv.Itoa(pe.Status)
				}
				return true, v.api.Failed("the speech job failed: " + reason)
			}
		}
		return true, err
	})
	if err != nil {
		return nil, err
	}
	return v.download(ctx, out.Audio.URL)
}

type prediction struct {
	ID     string          `json:"id"`
	Status string          `json:"status"`
	Error  string          `json:"error"`
	Output json.RawMessage `json:"output"`
}

// replicate creates a prediction, waits until it has succeeded and downloads the file of its output. The wrapper's language_code
// defaults to "en", so a line with kana says it is Japanese.
func (v Voice) replicate(ctx context.Context, key, text, voice string) ([]byte, error) {
	auth := "Bearer " + key
	input := map[string]any{"prompt": text, "voice": voice}
	if japanese(text) {
		input["language_code"] = "ja"
	}
	var created prediction
	if err := v.submit(ctx, "/models/"+v.route.Model+"/predictions", auth, map[string]any{"input": input}, &created); err != nil {
		return nil, err
	}
	if created.ID == "" {
		return nil, v.api.Empty("prediction id")
	}
	var done prediction
	err := v.api.Poll(ctx, func(ctx context.Context) (bool, error) {
		var st prediction
		if err := v.get(ctx, v.api.BaseURL()+"/predictions/"+url.PathEscape(created.ID), auth, &st); err != nil {
			return false, err
		}
		switch st.Status {
		case "succeeded":
			done = st
			return true, nil
		case "failed", "canceled", "aborted":
			return false, v.api.Failed("the speech job failed: " + strings.TrimSpace(st.Status+" "+st.Error))
		}
		return false, nil // starting, processing
	})
	if err != nil {
		return nil, err
	}
	var fileURL string
	if err := json.Unmarshal(done.Output, &fileURL); err != nil {
		return nil, v.api.Empty("audio")
	}
	return v.download(ctx, fileURL)
}

func (v Voice) post(ctx context.Context, path, auth string, body map[string]any) ([]byte, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}
	return v.api.Request(ctx, http.MethodPost, v.api.BaseURL()+path, modeladapter.JSONHeader(map[string]string{"Authorization": auth}), raw)
}

func (v Voice) submit(ctx context.Context, path, auth string, body map[string]any, out any) error {
	data, err := v.post(ctx, path, auth, body)
	if err != nil {
		return err
	}
	return v.api.Decode(data, out)
}

func (v Voice) get(ctx context.Context, target, auth string, out any) error {
	data, err := v.api.Request(ctx, http.MethodGet, target, map[string]string{"Authorization": auth}, nil)
	if err != nil {
		return err
	}
	return v.api.Decode(data, out)
}

// download reads the result file (a public URL of the aggregator's storage: the key is not sent to it).
func (v Voice) download(ctx context.Context, fileURL string) ([]byte, error) {
	if fileURL == "" {
		return nil, v.api.Empty("audio")
	}
	blob, _, err := v.api.Download(ctx, fileURL, nil)
	if err != nil {
		return nil, err
	}
	defer blob.Discard()
	if blob.Size() > maxAudioBytes {
		return nil, v.api.Empty("audio of a usable size")
	}
	return blob.Bytes()
}
