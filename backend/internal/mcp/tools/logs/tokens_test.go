package logs_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The download tokens of the model manager are not API keys of a provider, and have no shape to match: the log tool hides them
// because it reads them from the key store (Issue #1282).
func TestGetAppLogs_HidesTheDownloadTokensOfTheModelManager(t *testing.T) {
	env := newEnv(t)
	tokens := map[string]string{"huggingface": "plain-words-hf-0002", "civitai": "plain-words-civitai-0003"}
	for provider, token := range tokens {
		require.NoError(t, env.Keys.Set(provider, token))
		env.Logger.Error("download answered 401 for "+token, "err", "bad "+token)
	}

	out := get(t, env, map[string]any{"level": "error"})

	require.Len(t, out.Entries, len(tokens))
	raw, err := json.Marshal(out)
	require.NoError(t, err)
	for _, token := range tokens {
		assert.NotContains(t, string(raw), token)
	}
}
