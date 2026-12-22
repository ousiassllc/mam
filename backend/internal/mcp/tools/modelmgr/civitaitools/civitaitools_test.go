package civitaitools_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit"
	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit/mcptest"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/modelmgr"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/modelmgr/civitaitools"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/mmtest"
)

func TestMain(m *testing.M) { mmtest.Main(m) }

func TestCivitaiToken_IsStoredReplacedAndRemovedAndNeverReturned(t *testing.T) {
	var rig *mmtest.Rig
	env := mcptest.New(t, func(env *mcptest.Env, r *mcpkit.Registrar) {
		rig = mmtest.New(t, mmtest.WithDB(env.DB), mmtest.WithLogger(env.Logger))
		env.Services.ModelManager = rig.Svc
		civitaitools.Register(r, env.Services)
	})
	const first, second = "civitaisecretabcdefgh1234", "civitaisecretijklmnop9876"
	var st modelmgr.TokenStatus
	env.CallOK("get_civitai_token_status", map[string]any{}, &st)
	assert.False(t, st.Configured)

	for _, call := range []struct {
		tool, token, last string
	}{
		{"set_civitai_token", first, "1234"},
		{"set_civitai_token", second, "9876"},
		{"get_civitai_token_status", "", "9876"},
	} {
		args := map[string]any{}
		if call.token != "" {
			args["token"] = call.token
		}
		raw, err := json.Marshal(env.Call(call.tool, args))
		require.NoError(t, err)
		assert.NotContains(t, string(raw), first, call.tool)
		assert.NotContains(t, string(raw), second, call.tool)
		env.CallOK("get_civitai_token_status", map[string]any{}, &st)
		assert.True(t, st.Configured, call.tool)
		assert.Equal(t, call.last, st.LastChars, call.tool)
	}
	stored, err := rig.Keys.Get("civitai")
	require.NoError(t, err)
	assert.Equal(t, second, stored)

	assert.Contains(t, env.CallError("set_civitai_token", map[string]any{"token": "two words"}), "validation")
	env.CallOK("clear_civitai_token", map[string]any{}, &st)
	assert.False(t, st.Configured)
	env.CallOK("clear_civitai_token", map[string]any{}, &st)
}
