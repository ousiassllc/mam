package llmlocal

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ousiassllc/mam/backend/internal/gpugate"

	"github.com/ousiassllc/mam/backend/internal/httpclient"
)

// unloadTimeout bounds the unload as a whole: it runs before a generation and must never hold it up for long.
const unloadTimeout = 10 * time.Second

// unloadPoll is the wait between two looks at what the Ollama of mam still holds.
const unloadPoll = 200 * time.Millisecond

// maxUnloadBytes bounds an answer of the server to the unload.
const maxUnloadBytes = 1 << 20

// BeforeGeneration is what runs before a local image or video generation (spec/architecture/local-llm.md §10.3, §11): every LLM
// server of mam gives the GPU back, whichever server the calls go to. The llama.cpp of mam is stopped and seen to be gone (the next
// call of an Agent starts it again); the Ollama of mam unloads its models when the switch "生成の前に Ollama のモデルを降ろす" is on
// (the server keeps running). Either failing is a *gpugate.ReleaseError: the generation must not start. With the calls going to an address
// ("custom") and the switch on, the server there is asked to unload too, best effort: any other error is only for the log.
func (s *Service) BeforeGeneration(ctx context.Context) error {
	if m := s.managedFor(UseLlamaCpp); m != nil {
		if err := stopManaged(ctx, m); err != nil {
			return &gpugate.ReleaseError{Label: "llama.cpp", Err: err}
		}
	}
	if m := s.managedFor(UseOllama); m != nil {
		if err := s.unloadManagedOllama(ctx, m); err != nil {
			return &gpugate.ReleaseError{Label: "Ollama", Err: err}
		}
	}
	v := s.settingsView()
	if v.Use != UseCustom || !v.UnloadBeforeGeneration {
		return nil
	}
	_, err := s.UnloadModels(ctx, v.BaseURL)
	return err
}

// stopManaged stops the server and checks that its process is gone (a stopped one is a no-op).
func stopManaged(ctx context.Context, m Managed) error {
	err := m.Stop(ctx)
	if info := m.Info(ctx); info.Alive || info.State == ManagedRunning || info.State == ManagedStarting {
		if err == nil {
			err = errors.New("停止を指示しましたが、プロセスが動き続けています")
		}
		return err
	}
	return nil // a refusal to stop a server that is not running is of no consequence
}

// unloadManagedOllama unloads the models the Ollama of mam holds when the switch is on and the server runs (a stopped one holds
// none, and is never started for this), and waits until it holds none. The address is the one of the server, and no API key is
// sent: the stored key belongs to the server at the address of the settings.
func (s *Service) unloadManagedOllama(ctx context.Context, m Managed) error {
	if _, unload := s.Settings(); !unload {
		return nil
	}
	info := m.Info(ctx)
	if info.State != ManagedRunning || info.URL == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, unloadTimeout)
	defer cancel()
	if _, err := s.unload(ctx, info.URL, false); err != nil {
		return err
	}
	// Ollama answers the unload before the memory is free.
	for {
		held, err := s.held(ctx, info.URL, false)
		if err != nil || len(held) == 0 {
			return err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("モデル %s がメモリに残っています", strings.Join(held, "、"))
		case <-time.After(unloadPoll):
		}
	}
}

// UnloadModels unloads the models an Ollama server holds in memory: GET /api/ps lists them and POST /api/generate with keep_alive 0 drops each
// (the documented way, docs.ollama.com/faq: "keep_alive set to 0"). A server that is not Ollama has no /api/ps (404), which is not an
// error: there is nothing mam knows how to unload (LM Studio and llama.cpp server need their own settings, see the spec). It returns how many
// models were unloaded. It was written to the documented API; it has not been tried against a real Ollama (device_only).
func (s *Service) UnloadModels(ctx context.Context, baseURL string) (int, error) {
	return s.unload(ctx, baseURL, true)
}

// held is the models the Ollama at baseURL holds in memory (GET /api/ps); none for a server that is not Ollama.
func (s *Service) held(ctx context.Context, baseURL string, withKey bool) ([]string, error) {
	data, status, err := s.call(ctx, http.MethodGet, baseURL+"/api/ps", nil, withKey)
	switch {
	case err != nil:
		return nil, fmt.Errorf("list the models the local server holds: %w", err)
	case status == http.StatusNotFound || status == http.StatusMethodNotAllowed:
		return nil, nil
	case status/100 != 2:
		return nil, fmt.Errorf("list the models the local server holds: HTTP %d", status)
	}
	var loaded struct {
		Models []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
		} `json:"models"`
	}
	if json.Unmarshal(data, &loaded) != nil {
		return nil, nil // an answer that is not Ollama's
	}
	var names []string
	for _, m := range loaded.Models {
		if name := cmp.Or(m.Model, m.Name); name != "" {
			names = append(names, name)
		}
	}
	return names, nil
}

// unload is UnloadModels; withKey says whether the stored API key goes with the calls (not to the Ollama that mam manages).
func (s *Service) unload(ctx context.Context, baseURL string, withKey bool) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, unloadTimeout)
	defer cancel()
	names, err := s.held(ctx, baseURL, withKey)
	if err != nil {
		return 0, err
	}
	var unloaded int
	for _, name := range names {
		body, err := json.Marshal(map[string]any{"model": name, "keep_alive": 0})
		if err != nil {
			return unloaded, err
		}
		if _, status, err := s.call(ctx, http.MethodPost, baseURL+"/api/generate", body, withKey); err != nil || status/100 != 2 {
			if err == nil {
				err = fmt.Errorf("HTTP %d", status)
			}
			return unloaded, fmt.Errorf("unload %s: %w", name, err)
		}
		unloaded++
	}
	return unloaded, nil
}

// call sends one request to the server with the stored key (if any and withKey) and returns the body and the status.
func (s *Service) call(ctx context.Context, method, url string, body []byte, withKey bool) ([]byte, int, error) {
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rd)
	if err != nil {
		return nil, 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if withKey && s.keys != nil {
		if key, err := s.keys.Get(provider); err == nil && key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
	}
	res, err := s.client.Do(req)
	if err != nil {
		return nil, 0, httpclient.RedactURL(err)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxUnloadBytes))
	return data, res.StatusCode, err
}
