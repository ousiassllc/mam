package llmlocal_test

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/credential"
	"github.com/ousiassllc/mam/backend/internal/credential/credentialtest"
	"github.com/ousiassllc/mam/backend/internal/gpugate"
	"github.com/ousiassllc/mam/backend/internal/service/llmlocal"
)

func settingsPath(t *testing.T) string { return filepath.Join(t.TempDir(), "data", "llm.json") }

func newService(t *testing.T, path string, pinned bool) (*llmlocal.Service, credential.Store) {
	t.Helper()
	keys := credentialtest.New()
	return llmlocal.New(path, pinned, keys, nil), keys
}

func closedAddr(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := "http://" + l.Addr().String()
	require.NoError(t, l.Close())
	return addr
}

func TestView_WithoutAFileIsTheDefaultAddress(t *testing.T) {
	svc, _ := newService(t, settingsPath(t), false)

	v := svc.View()

	assert.Equal(t, llm.LocalDefaultBaseURL, v.BaseURL)
	assert.False(t, v.KeyConfigured)
	assert.False(t, v.UnloadBeforeGeneration)
	assert.Empty(t, v.Problem)
}

func TestSave_StoresTheAddressInLLMJSONKeepingTheRestAndAppliesItAtOnce(t *testing.T) {
	path := settingsPath(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(`{"timeout_seconds":300,"providers":{"openai":{"base_url":"http://gateway.internal:8080"}},"routes":{"writer":{"primary":{"provider":"local","model":"m"},"fallback":{"provider":"openai","model":"gpt-x"}}}}`), 0o600))
	svc, _ := newService(t, path, false)
	var applied llm.Config
	svc.SetApplier(func(c llm.Config) []string { applied = c; return nil })

	require.NoError(t, svc.Save(llmlocal.SaveInput{BaseURL: " http://192.168.1.20:1234/v1/ "}))

	assert.Equal(t, "http://192.168.1.20:1234", svc.View().BaseURL, "stored without /v1 and the slash")
	assert.Equal(t, "http://192.168.1.20:1234", applied.Providers[llm.ProviderLocal].BaseURL, "handed to the running client")
	var saved map[string]any
	raw, _ := os.ReadFile(path)
	require.NoError(t, json.Unmarshal(raw, &saved))
	assert.EqualValues(t, 300, saved["timeout_seconds"], "the rest of the file is kept")
	assert.Contains(t, saved["providers"], "openai")
	assert.Contains(t, saved, "routes")
	cfg, err := llm.LoadConfig(path)
	require.NoError(t, err)
	assert.Equal(t, "http://gateway.internal:8080", cfg.Providers[llm.ProviderOpenAI].BaseURL)
}

func TestSave_TheDefaultAddressIsNotWrittenAndAnEmptyFileIsRemoved(t *testing.T) {
	path := settingsPath(t)
	svc, _ := newService(t, path, false)
	require.NoError(t, svc.Save(llmlocal.SaveInput{BaseURL: "http://192.168.1.20:1234"}))
	_, err := os.Stat(path)
	require.NoError(t, err)

	require.NoError(t, svc.Save(llmlocal.SaveInput{BaseURL: llm.LocalDefaultBaseURL + "/"}))

	_, err = os.Stat(path)
	assert.ErrorIs(t, err, os.ErrNotExist, "back to the default: nothing left to say")
	assert.Equal(t, llm.LocalDefaultBaseURL, svc.View().BaseURL)
}

func TestSave_RefusesAnAddressThatTheLocalRulesRefuse(t *testing.T) {
	path := settingsPath(t)
	svc, _ := newService(t, path, false)
	for in, want := range map[string]string{
		"localhost:11434":             "http://localhost:11434 のような形",
		"ftp://localhost":             "http:// か https://",
		"http://user:pw@localhost:80": "ユーザー名",
		"http://169.254.169.254/":     "リンクローカル",
		"http://[fe80::1]:1234":       "リンクローカル",
	} {
		err := svc.Save(llmlocal.SaveInput{BaseURL: in})
		var invalid *llmlocal.InvalidError
		require.ErrorAs(t, err, &invalid, in)
		assert.Equal(t, "base_url", invalid.Field, in)
		assert.Contains(t, invalid.Message, want, in)
	}
	_, err := os.Stat(path)
	assert.ErrorIs(t, err, os.ErrNotExist, "nothing was written")
}

func TestSave_AnUnreadableFileIsNotOverwritten(t *testing.T) {
	path := settingsPath(t)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(`{not json`), 0o600))
	svc, _ := newService(t, path, false)

	err := svc.Save(llmlocal.SaveInput{BaseURL: "http://localhost:1234"})

	var invalid *llmlocal.InvalidError
	require.ErrorAs(t, err, &invalid)
	raw, _ := os.ReadFile(path)
	assert.Equal(t, `{not json`, string(raw))
	assert.NotEmpty(t, svc.View().Problem)
}

func TestSave_ThePinnedFileIsNotWrittenButTheKeyCanStillBeKept(t *testing.T) {
	path := settingsPath(t)
	svc, keys := newService(t, path, true)

	assert.ErrorIs(t, svc.Save(llmlocal.SaveInput{BaseURL: "http://localhost:1234"}), llmlocal.ErrPinned)
	on := true
	assert.ErrorIs(t, svc.Save(llmlocal.SaveInput{Unload: &on}), llmlocal.ErrPinned)

	require.NoError(t, svc.Save(llmlocal.SaveInput{APIKey: "pinned-key"}))
	got, err := keys.Get("local")
	require.NoError(t, err)
	assert.Equal(t, "pinned-key", got)
	_, err = os.Stat(path)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestSave_TheKeyIsStoredUnderLocalAndNeverShown(t *testing.T) {
	svc, keys := newService(t, settingsPath(t), false)

	require.NoError(t, svc.Save(llmlocal.SaveInput{APIKey: "sk-local-secret-1234"}))

	got, err := keys.Get("local")
	require.NoError(t, err)
	assert.Equal(t, "sk-local-secret-1234", got)
	v := svc.View()
	assert.True(t, v.KeyConfigured)
	assert.Equal(t, "1234", v.KeyHint, "only the last characters")
	assert.NotContains(t, v.BaseURL+v.KeyHint+v.Problem, "sk-local")

	require.NoError(t, svc.Save(llmlocal.SaveInput{BaseURL: "http://localhost:1234"}))
	got, _ = keys.Get("local")
	assert.Equal(t, "sk-local-secret-1234", got, "a save without a key keeps the stored one")

	require.NoError(t, svc.Save(llmlocal.SaveInput{ClearKey: true}))
	assert.False(t, svc.View().KeyConfigured)
	require.NoError(t, svc.Save(llmlocal.SaveInput{ClearKey: true}), "clearing a key that is not set is not an error")
}

func TestSave_ABadKeyIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	path := settingsPath(t)
	svc, _ := newService(t, path, false)

	err := svc.Save(llmlocal.SaveInput{BaseURL: "http://localhost:1234", APIKey: "has space"})

	var invalid *llmlocal.InvalidError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, "api_key", invalid.Field)
	_, statErr := os.Stat(path)
	assert.ErrorIs(t, statErr, os.ErrNotExist, "the address was not written either")
}

func TestSave_TheUnloadSwitch(t *testing.T) {
	path := settingsPath(t)
	svc, _ := newService(t, path, false)
	on := true

	require.NoError(t, svc.Save(llmlocal.SaveInput{Unload: &on}))
	assert.True(t, svc.View().UnloadBeforeGeneration)
	cfg, err := llm.LoadConfig(path)
	require.NoError(t, err)
	assert.True(t, cfg.Providers[llm.ProviderLocal].UnloadBeforeGeneration)
	assert.Equal(t, llm.LocalDefaultBaseURL, cfg.Providers[llm.ProviderLocal].BaseURL, "the address stays the default")

	off := false
	require.NoError(t, svc.Save(llmlocal.SaveInput{Unload: &off}))
	assert.False(t, svc.View().UnloadBeforeGeneration)
}

type stubManaged struct{ stopped int }

func (m *stubManaged) Endpoint(context.Context) (string, string, error) {
	return "http://127.0.0.1:9", "k", nil
}
func (m *stubManaged) Stop(context.Context) error { m.stopped++; return nil }
func (m *stubManaged) Info(context.Context) llmlocal.ManagedInfo {
	return llmlocal.ManagedInfo{State: llmlocal.ManagedStopped, Model: "gemma-4-12b-it", ModelName: "Gemma"}
}

func TestSave_UseManagedIsStoredOnlyWhenOnAndNeedsAManagedServer(t *testing.T) {
	path := settingsPath(t)
	svc, _ := newService(t, path, false)
	on, off := true, false

	require.ErrorIs(t, svc.Save(llmlocal.SaveInput{UseManaged: &on}), llmlocal.ErrManagedUnavailable, "no managed server in the app")
	assert.NoFileExists(t, path)
	require.NoError(t, svc.Save(llmlocal.SaveInput{UseManaged: &off}), "turning it off needs nothing")

	svc.SetManaged(&stubManaged{})
	require.NoError(t, svc.Save(llmlocal.SaveInput{UseManaged: &on}))
	assert.True(t, svc.View().UseManaged)
	assert.True(t, svc.InUse())
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(raw), `"use_managed_runtime": true`)
	assert.Contains(t, string(raw), `"base_url"`, "an entry that says anything has the address too (llm.Config reads it as a whole)")

	require.NoError(t, svc.Save(llmlocal.SaveInput{UseManaged: &off}))
	assert.False(t, svc.InUse())
	assert.NoFileExists(t, path+".tmp")
	raw, _ = os.ReadFile(path)
	assert.NotContains(t, string(raw), "use_managed_runtime")
}

func TestSave_UseManagedIsRefusedWhenTheFileIsPinned(t *testing.T) {
	svc, _ := newService(t, settingsPath(t), true)
	svc.SetManaged(&stubManaged{})
	on := true

	assert.ErrorIs(t, svc.Save(llmlocal.SaveInput{UseManaged: &on}), llmlocal.ErrPinned)
}

// runningManaged is a managed server whose process runs until Stop ends it (stuck: Stop has no effect on the process).
type runningManaged struct {
	stubManaged
	alive, stuck bool
}

func (m *runningManaged) Stop(context.Context) error {
	m.stopped++
	m.alive = m.stuck
	return nil
}

func (m *runningManaged) Info(context.Context) llmlocal.ManagedInfo {
	return llmlocal.ManagedInfo{State: llmlocal.ManagedStopped, Alive: m.alive}
}

// Before a generation the llama.cpp of mam gives the GPU back whichever server the calls go to.
func TestBeforeGeneration_StopsTheLlamaCppOfMamWhateverTheUse(t *testing.T) {
	for _, use := range []llmlocal.Use{llmlocal.UseLlamaCpp, llmlocal.UseOllama, llmlocal.UseCustom} {
		svc, _ := newService(t, settingsPath(t), false)
		m := &runningManaged{alive: true}
		svc.SetManaged(m)
		svc.SetManagedOllama(&stubManaged{})
		require.NoError(t, svc.SetUse(use))

		require.NoError(t, svc.BeforeGeneration(context.Background()), use)

		assert.False(t, m.alive, use)
	}
}

// A server that is told to stop and keeps running holds the generation back, with the reason.
func TestBeforeGeneration_AServerThatDoesNotStopIsAReleaseError(t *testing.T) {
	svc, _ := newService(t, settingsPath(t), false)
	svc.SetManaged(&runningManaged{alive: true, stuck: true})

	err := svc.BeforeGeneration(context.Background())

	var held *gpugate.ReleaseError
	require.ErrorAs(t, err, &held)
	assert.Equal(t, "llama.cpp", held.Label)
}

// While a local generation is wanted, a call of the managed server waits: it is not started (or loaded) under the generation.
func TestLease_HoldsTheManagedServerOffWhileAGenerationIsInProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc := llmlocal.New(settingsPath(t), false, nil, nil)
		svc.SetManaged(&stubManaged{})
		on := true
		require.NoError(t, svc.Save(llmlocal.SaveInput{UseManaged: &on}))
		gate := gpugate.New(1)
		svc.SetGate(gate)
		ticket := gate.Enter("shot")

		var leased bool
		go func() {
			release, err := svc.Lease(t.Context())
			if err == nil {
				leased = true
				release()
			}
		}()
		synctest.Wait()
		assert.False(t, leased, "queued counts as in progress")

		ticket.Leave()
		synctest.Wait()
		assert.True(t, leased)
	})
}

func TestManagedModels_IsTheModelOfTheManagedServerOnlyWhileChosen(t *testing.T) {
	svc, _ := newService(t, settingsPath(t), false)
	svc.SetManaged(&stubManaged{})

	_, managed := svc.ManagedModels(context.Background())
	assert.False(t, managed)

	on := true
	require.NoError(t, svc.Save(llmlocal.SaveInput{UseManaged: &on}))
	models, managed := svc.ManagedModels(context.Background())
	assert.True(t, managed)
	assert.Equal(t, []string{"gemma-4-12b-it"}, models)
}
