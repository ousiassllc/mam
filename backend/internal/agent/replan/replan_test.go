package replan_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/agent/replan"
	"github.com/ousiassllc/mam/backend/internal/agent/replan/rules"
	"github.com/ousiassllc/mam/backend/internal/domain"
	domainreplan "github.com/ousiassllc/mam/backend/internal/domain/replan"
)

type model struct {
	answer string
	calls  int
}

func (m *model) Complete(context.Context, llm.Agent, llm.Request) (llm.Response, error) {
	m.calls++
	return llm.Response{Text: m.answer}, nil
}

func following(mode domain.LockMode) []replan.Following {
	t := rules.Target{Shot: domain.Shot{ID: "s2", Objective: "A holds the red cup", Duration: 3}}
	if mode != "" {
		t.ProjectLocks = domain.ParameterLocks{domain.ParamStory: {Mode: mode}}
		t.Locks = domain.ParameterLocks{domain.ParamEditing: {Mode: mode}}
	}
	return []replan.Following{{Target: t, Label: "Scene 1 / Shot 2"}}
}

const answer = `{"summary":"cup is blue","edits":[
{"shot":1,"field":"objective","value":"A holds the blue cup"},
{"shot":1,"field":"duration","value":3},
{"shot":1,"field":"spec.camera","value":{"framing":"wide"}},
{"shot":9,"field":"objective","value":"x"}]}`

func TestPropose_KeepsOnlyEditsThatChangeAnExistingUnlockedField(t *testing.T) {
	_, edits, err := replan.Propose(context.Background(), &model{answer: answer}, replan.Input{Following: following("")})

	require.NoError(t, err)
	require.Len(t, edits, 1)
	assert.Equal(t, domainreplan.FieldObjective, edits[0].Field)
	assert.JSONEq(t, `"A holds the red cup"`, string(edits[0].From))
}

func TestPropose_EverythingLockedAsksNoModel(t *testing.T) {
	m := &model{answer: answer}
	f := following(domain.LockLocked)

	_, edits, err := replan.Propose(context.Background(), m, replan.Input{Following: f})

	require.NoError(t, err)
	assert.Empty(t, edits)
	// Story and Editing cover objective, duration and the Scene objective: this Shot has nothing else.
	assert.Zero(t, m.calls)
}
