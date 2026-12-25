package planning_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/agent/planning"
)

const threeAngles = `{"patterns":[
{"angle":"朝","hook":"光","concept":{"title":"a","concept":"c","protagonist":"美容液","structure":[{"name":"n"}]}},
{"angle":"夜","hook":"鏡","concept":{"title":"b","concept":"c","protagonist":"美容液","structure":[{"name":"n"}]}},
{"angle":"成分","hook":"一滴","concept":{"title":"c","concept":"c","protagonist":"美容液","structure":[{"name":"n"}]}}]}`

// variantLLM offers threeAngles once, then fails; the script of the second pattern has no scene.
type variantLLM struct{ angles, scripts int }

func (f *variantLLM) Complete(_ context.Context, agent llm.Agent, _ llm.Request) (llm.Response, error) {
	if agent == llm.AgentProducer {
		if f.angles++; f.angles > 1 {
			return llm.Response{}, errors.New("rate limited")
		}
		return llm.Response{Text: threeAngles}, nil
	}
	if f.scripts++; f.scripts == 2 {
		return llm.Response{Text: `{"title":"t","scenes":[]}`}, nil
	}
	return llm.Response{Text: `{"title":"t","scenes":[{"title":"s","description":"d"}]}`}, nil
}

func TestVariantPlanner_AnUnusableScriptIsRejectedAlone(t *testing.T) {
	got, rejected, err := planning.NewVariantPlanner(&variantLLM{}).Propose(context.Background(), planning.VariantInput{Brief: brief(), Count: 2})

	require.NoError(t, err)
	assert.Equal(t, 1, rejected)
	require.Len(t, got, 2)
	assert.Equal(t, "成分", got[1].Angle)
}

func TestVariantPlanner_AFailedTopUpKeepsTheUsablePatterns(t *testing.T) {
	f := &variantLLM{}

	got, rejected, err := planning.NewVariantPlanner(f).Propose(context.Background(), planning.VariantInput{Brief: brief(), Count: 3})

	require.NoError(t, err)
	assert.Equal(t, 2, f.angles, "the shortfall was asked for")
	assert.Equal(t, 1, rejected)
	assert.Len(t, got, 2)
}
