package rules_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/replan/rules"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/replan"
)

const spec = `{"shot_objective":"A picks up the bottle","duration":"4.0s","camera":{"framing":"medium"},"lighting":{"mood":"warm"},
"acting":[{"time":"0.0-4.0","action":"reach"}],"storyboard":{"description":"A reaches","action":"reach"}}`

func target(locks, project domain.ParameterLocks) rules.Target {
	return rules.Target{
		Shot:           domain.Shot{ID: "s", Objective: "pick up", Duration: 4, ShotSpec: json.RawMessage(spec)},
		SceneObjective: "morning", Locks: locks, ProjectLocks: project,
	}
}

func edit(t *testing.T, tg rules.Target, f replan.Field, to string) replan.Edit {
	t.Helper()
	from, ok := tg.Current(f)
	require.True(t, ok, f)
	return replan.Edit{ShotID: "s", Field: f, From: from, To: json.RawMessage(to)}
}

func locked(mode domain.LockMode, p ...domain.LockParameter) domain.ParameterLocks {
	l := domain.ParameterLocks{}
	for _, name := range p {
		l[name] = domain.LockSetting{Mode: mode}
	}
	return l
}

func TestTarget_LocksKeepTheirFieldsOut(t *testing.T) {
	for name, tc := range map[string]struct {
		locks, project domain.ParameterLocks
		out            []replan.Field
	}{
		"prompt": {locks: locked(domain.LockLocked, domain.ParamPrompt), out: []replan.Field{"objective", "duration", "spec.camera", "storyboard.action"}},
		"camera and editing (manual)": {locks: locked(domain.LockManual, domain.ParamCamera, domain.ParamEditing),
			out: []replan.Field{"spec.camera", "duration", "storyboard.framing"}},
		"story": {project: locked(domain.LockLocked, domain.ParamStory), out: []replan.Field{"objective", "scene.objective", "storyboard.description"}},
	} {
		t.Run(name, func(t *testing.T) {
			tg := target(tc.locks, tc.project)
			for _, f := range tc.out {
				assert.False(t, tg.Allowed(f), f)
			}
			assert.True(t, tg.Allowed("spec.lighting") || tg.Locks.Locked(domain.ParamPrompt))
		})
	}
}

func TestTarget_ApplyWritesTheAllowedEditsAndKeepsTheRest(t *testing.T) {
	tg := target(locked(domain.LockLocked, domain.ParamLighting), nil)

	res := tg.Apply([]replan.Edit{
		edit(t, tg, "spec.lighting", `{"mood":"cold"}`),
		edit(t, tg, "storyboard.action", `"drink"`),
		edit(t, tg, replan.FieldSceneObjective, `"noon"`),
		{ShotID: "s", Field: replan.FieldObjective, From: json.RawMessage(`"something else"`), To: json.RawMessage(`"new"`)},
	}, nil)

	assert.Len(t, res.Applied, 2)
	assert.Len(t, res.Skipped, 2, "the LOCKed field and the field that changed meanwhile")
	assert.Equal(t, "noon", res.SceneObjective)
	assert.Equal(t, "pick up", res.Objective)
	assert.Contains(t, string(res.ShotSpec), `"mood":"warm"`)
	assert.Contains(t, string(res.ShotSpec), `"action":"drink"`)
}

func TestTarget_ApplyLeavesTheShotAloneWhenTheSpecWouldBreak(t *testing.T) {
	tg := target(nil, nil)

	// The acting beat ends at 4.0s: a 2 second Shot cannot hold it.
	res := tg.Apply([]replan.Edit{edit(t, tg, replan.FieldDuration, `2`), edit(t, tg, replan.FieldObjective, `"new"`)}, nil)

	assert.Empty(t, res.Applied)
	assert.Equal(t, 4.0, res.Duration)
	assert.Equal(t, "pick up", res.Objective)
	assert.JSONEq(t, spec, string(res.ShotSpec))
}
