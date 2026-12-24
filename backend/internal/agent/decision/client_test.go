package decision_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/decision"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/credential"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

type keys map[string]string

func (k keys) Set(p, v string) error { k[p] = v; return nil }
func (k keys) Get(p string) (string, error) {
	if v, ok := k[p]; ok {
		return v, nil
	}
	return "", credential.ErrNotFound
}
func (k keys) Delete(p string) error      { delete(k, p); return nil }
func (k keys) Has(p string) (bool, error) { _, ok := k[p]; return ok, nil }

type ledger struct{ entries []domain.CostEntry }

func (l *ledger) AddCost(_ context.Context, e domain.CostEntry) error {
	l.entries = append(l.entries, e)
	return nil
}

type call struct {
	path, auth, images string
	body               map[string]any
}

// server answers every request with what respond returns and records it.
func server(t *testing.T, respond func(path string) (int, string)) (*httptest.Server, *[]call) {
	t.Helper()
	calls := &[]call{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		c := call{path: r.URL.Path, auth: r.Header.Get("Authorization"), images: r.Header.Get("TypeSafe-Danger-Zone-Images")}
		assert.NoError(t, json.Unmarshal(raw, &c.body))
		*calls = append(*calls, c)
		status, body := respond(r.URL.Path)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, calls
}

const answer = `{"model":"m","answers":{"v":{"type":"choice","choice":"same","confidence":0.9}},"usage":{"input_tokens":1000,"output_tokens":3}}`

func ask() decision.Request {
	return decision.Request{
		Scope:     decision.Scope{ProjectID: "p", ShotID: "s"},
		Images:    []decision.Image{{MimeType: "image/png", Data: []byte("png")}},
		Questions: map[string]decision.Question{"v": {Type: decision.TypeChoice, Instructions: "?", Criteria: map[string]string{"same": "a", "different": "b"}}},
	}
}

const account = "0123456789abcdef0123456789abcdef"

func client(srv *httptest.Server, cfg decision.Config, k keys, l *ledger) *decision.Client {
	return decision.New(decision.Deps{
		Config: func() (decision.Config, error) { return cfg, nil }, Keys: k, Ledger: l, HTTP: srv.Client(), BaseURL: srv.URL,
	})
}

func roles(primary, fallback decision.Target) decision.Config {
	return decision.Config{
		Roles:               map[decision.Role]decision.Route{decision.RoleReferenceGate: {Primary: primary, Fallback: fallback}},
		CloudflareAccountID: account,
	}
}

func TestDecide_FallsBackFromTypeSafeToClefEachInItsOwnForm(t *testing.T) {
	srv, calls := server(t, func(path string) (int, string) {
		if path == "/v1/systemone" {
			return http.StatusInternalServerError, ""
		}
		return http.StatusOK, `{"success":true,"result":` + answer + `}`
	})
	book := &ledger{}
	c := client(srv, roles(
		decision.Target{Provider: decision.ProviderTypeSafe, Model: "jev-1.14.0"},
		decision.Target{Provider: decision.ProviderCloudflare, Model: "@cf/cloudflare/clef-2"},
	), keys{"typesafe": "ts", "cloudflare": "cf"}, book)

	res, err := c.Decide(context.Background(), decision.RoleReferenceGate, ask())
	require.NoError(t, err)
	assert.Equal(t, "same", res.Answers["v"].Choice)
	assert.Equal(t, decision.ProviderCloudflare, res.Provider)

	require.Len(t, *calls, 2)
	jev, clef := (*calls)[0], (*calls)[1]
	assert.Equal(t, "Bearer ts", jev.auth)
	assert.Equal(t, "true", jev.images, "TypeSafe takes images only with the opt-in header")
	assert.Equal(t, "jev-1.14.0", jev.body["model"])
	assets, ok := jev.body["assets"].(map[string]any)
	require.True(t, ok)
	require.Len(t, assets, 1)
	state := jev.body["state"].(map[string]any)["images"].([]any)
	assert.Contains(t, assets, state[0], "the state refers to the asset")

	assert.Equal(t, "/accounts/"+account+"/ai/run/@cf/cloudflare/clef-2", clef.path)
	assert.Equal(t, "Bearer cf", clef.auth)
	assert.Equal(t, "clef-2", clef.body["model"])
	assert.Equal(t, []any{"data:image/png;base64,cG5n"}, clef.body["images"])
	assert.NotContains(t, clef.body, "assets")

	require.Len(t, book.entries, 1, "the failed call used no tokens")
	assert.Equal(t, domain.ModelName("@cf/cloudflare/clef-2"), book.entries[0].Provider)
	assert.InDelta(t, 0.00024, book.entries[0].EstimatedCost, 1e-12)
	assert.Equal(t, "s", book.entries[0].ShotID)
}

func TestDecide_TheRelayBillsWhatItSaysAndJevThroughCloudflareIsWrapped(t *testing.T) {
	srv, calls := server(t, func(string) (int, string) {
		return http.StatusOK, `{"answers":{"v":{"choice":"same","confidence":1}},"usage":{"input_tokens":10,"cost":0.5}}`
	})
	book := &ledger{}
	c := client(srv, roles(decision.Target{Provider: decision.ProviderOpenRouter, Model: "typesafe/jev-1.16"}, decision.Target{}), keys{"openrouter": "or"}, book)
	_, err := c.Decide(context.Background(), decision.RoleReferenceGate, ask())
	require.NoError(t, err)
	require.Len(t, book.entries, 1)
	require.NotNil(t, book.entries[0].ActualCost)
	assert.InDelta(t, 0.5, *book.entries[0].ActualCost, 1e-9)

	c = client(srv, roles(decision.Target{Provider: decision.ProviderCloudflare, Model: "typesafe/jev-1.14.0"}, decision.Target{}), keys{"cloudflare": "cf"}, book)
	_, err = c.Decide(context.Background(), decision.RoleReferenceGate, ask())
	require.NoError(t, err)
	last := (*calls)[len(*calls)-1]
	assert.Equal(t, "/accounts/"+account+"/ai/run", last.path)
	assert.Equal(t, "typesafe/jev-1.14.0", last.body["model"])
	assert.Contains(t, last.body["input"], "questions")
}

func TestDecide_AnUnassignedRoleAMissingKeyAndAStrayAnswerAreErrors(t *testing.T) {
	srv, calls := server(t, func(string) (int, string) {
		return http.StatusOK, `{"answers":{"v":{"choice":"maybe"}},"usage":{"input_tokens":10}}`
	})
	book := &ledger{}
	target := decision.Target{Provider: decision.ProviderTypeSafe, Model: "jev-1.14.0"}
	c := client(srv, roles(target, decision.Target{}), keys{}, book)

	_, err := c.Decide(context.Background(), decision.RoleRepairRouter, ask())
	assert.ErrorIs(t, err, decision.ErrNotConfigured)
	assert.False(t, c.Configured(decision.RoleRepairRouter))
	var none *decision.Client
	assert.False(t, none.Configured(decision.RoleReferenceGate))

	_, err = c.Decide(context.Background(), decision.RoleReferenceGate, ask())
	assert.ErrorIs(t, err, credential.ErrNotFound)
	assert.Empty(t, *calls)

	c = client(srv, roles(target, decision.Target{}), keys{"typesafe": "k"}, book)
	_, err = c.Decide(context.Background(), decision.RoleReferenceGate, ask())
	assert.ErrorContains(t, err, "not one of the options")
	assert.Len(t, book.entries, 1, "an unusable answer was still paid for")
}

type vlm struct {
	target llm.Target
	images int
}

func (v *vlm) CompleteTarget(_ context.Context, _ llm.Agent, t llm.Target, req llm.Request) (llm.Response, error) {
	v.target, v.images = t, len(req.Images)
	return llm.Response{Text: `{"answers":{"v":{"choice":"different","confidence":0.8}}}`, Provider: t.Provider, Model: t.Model}, nil
}

func TestDecide_AnExistingVLMAnswersWithTheImages(t *testing.T) {
	v := &vlm{}
	cfg := roles(decision.Target{Provider: "google", Model: "gemini-3.5-flash-lite"}, decision.Target{})
	c := decision.New(decision.Deps{Config: func() (decision.Config, error) { return cfg, nil }, Keys: keys{}, VLM: v})

	res, err := c.Decide(context.Background(), decision.RoleReferenceGate, ask())
	require.NoError(t, err)
	assert.Equal(t, "different", res.Answers["v"].Choice)
	assert.Equal(t, llm.Target{Provider: llm.ProviderGoogle, Model: "gemini-3.5-flash-lite"}, v.target)
	assert.Equal(t, 1, v.images)
}

func TestConfigValidate_RefusesWhatCouldNotBeCalled(t *testing.T) {
	for name, cfg := range map[string]decision.Config{
		"alias":              roles(decision.Target{Provider: decision.ProviderTypeSafe, Model: "jev-latest"}, decision.Target{}),
		"no account":         {Roles: map[decision.Role]decision.Route{decision.RoleReferenceGate: {Primary: decision.Target{Provider: decision.ProviderCloudflare, Model: "@cf/cloudflare/clef-2"}}}},
		"no local address":   roles(decision.Target{Provider: decision.ProviderLocalOne, Model: "clef-2"}, decision.Target{}),
		"fallback only":      roles(decision.Target{}, decision.Target{Provider: "openai", Model: "gpt-5"}),
		"unknown provider":   roles(decision.Target{Provider: "x", Model: "y"}, decision.Target{}),
		"path in model name": roles(decision.Target{Provider: decision.ProviderCloudflare, Model: "@cf/cloudflare/clef-2?x"}, decision.Target{}),
	} {
		assert.Error(t, cfg.Validate(), name)
	}
	assert.NoError(t, roles(decision.Target{Provider: "local", Model: "qwen-vl"}, decision.Target{}).Validate())
}
