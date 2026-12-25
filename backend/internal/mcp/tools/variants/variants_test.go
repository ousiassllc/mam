package variants_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit"
	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit/mcptest"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/variants"
	"github.com/ousiassllc/mam/backend/internal/service"
)

type fakeLLM struct{}

func (fakeLLM) Complete(_ context.Context, agent llm.Agent, _ llm.Request) (llm.Response, error) {
	if agent == llm.AgentWriter {
		return llm.Response{Text: `{"title":"脚本","scenes":[{"title":"朝","description":"光"}]}`}, nil
	}
	pattern := func(angle string) string {
		return `{"angle":"` + angle + `","hook":"` + angle + `のフック","intent":"i","concept":{"title":"t","logline":"l","concept":"c","structure":[{"name":"n","description":"d"}]}}`
	}
	return llm.Response{Text: `{"patterns":[` + pattern("朝") + `,` + pattern("夜") + `]}`}, nil
}

func TestVariantTools_ProposeListAndRefuse(t *testing.T) {
	env := mcptest.New(t, func(env *mcptest.Env, r *mcpkit.Registrar) { variants.Register(r, env.Services) },
		func(d *service.Deps) { d.LLM = fakeLLM{} })
	p, err := env.Services.Projects.Create(context.Background(), service.CreateProjectInput{Content: "美容液を主人公にした15秒のCM"})
	require.NoError(t, err)

	out := env.Call("propose_variants", map[string]any{"project_id": p.ID, "count": 2})
	require.False(t, out.IsError, mcptest.Text(out))
	listed := env.Call("list_variants", map[string]any{"project_id": p.ID})
	require.False(t, listed.IsError)
	assert.Contains(t, mcptest.Text(listed), "夜のフック")
	assert.Contains(t, mcptest.Text(listed), `"phase":"proposed"`)

	for name, args := range map[string]map[string]any{
		"validation": {"project_id": p.ID, "count": 9},
		"not_found":  {"project_id": "nope", "count": 2},
	} {
		res := env.Call("propose_variants", args)
		require.True(t, res.IsError)
		assert.True(t, strings.HasPrefix(mcptest.Text(res), name+":"), mcptest.Text(res))
	}
	res := env.Call("export_variant_submission", map[string]any{"project_id": p.ID})
	require.True(t, res.IsError)
	assert.True(t, strings.HasPrefix(mcptest.Text(res), "conflict:"), mcptest.Text(res))
}
