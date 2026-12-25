package judgefeatures_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/judgefeature"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/testdb"
	"github.com/ousiassllc/mam/backend/internal/service/judgefeatures"
)

type model struct {
	answer string
	calls  int
	prompt string
}

func (m *model) Complete(_ context.Context, _ llm.Agent, req llm.Request) (llm.Response, error) {
	m.calls++
	m.prompt = req.User
	return llm.Response{Text: m.answer}, nil
}

type rig struct {
	t         *testing.T
	db        *repository.DB
	svc       *judgefeatures.Service
	replanner *judgefeatures.Replanner
	model     *model
	cards     []domain.ChatMessage
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{t: t, db: testdb.Open(t), model: &model{answer: `{"summary":"コップが青","edits":[
		{"shot":1,"field":"objective","value":"青いコップを持つ"},{"shot":1,"field":"duration","value":5}]}`}}
	r.svc = judgefeatures.New(r.db, func(context.Context, string, string) {}, nil)
	r.replanner = r.svc.Replanner(judgefeatures.ReplanDeps{
		DB: r.db, LLM: r.model,
		Announce: func(context.Context, string, domain.ChatMessage) error { return nil },
		Posted:   func(_ string, card domain.ChatMessage) { r.cards = append(r.cards, card) },
		Updated:  func(string, string) {},
	})
	for _, q := range []string{
		`INSERT INTO project (id, state, mode, confirmation_level, production_template, quality_policy) VALUES ('p', 'DRAFT', 'auto', 'full_auto', 'product_cm', 'balanced')`,
		`INSERT INTO scene (id, project_id, order_index) VALUES ('sc', 'p', 0)`,
		`INSERT INTO shot (id, scene_id, order_index, objective, duration_seconds) VALUES ('s1', 'sc', 0, 'コップを取る', 3), ('s2', 'sc', 1, '赤いコップを持つ', 3)`,
	} {
		r.exec(q)
	}
	r.take("t1", "s1", `[]`)
	return r
}

func (r *rig) exec(q string, args ...any) {
	r.t.Helper()
	require.NoError(r.t, r.db.Write(context.Background(), func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, q, args...)
		return err
	}))
}

// take adds a judged Take of the Shot.
func (r *rig) take(id, shotID, issues string) {
	r.t.Helper()
	r.exec(`INSERT INTO prompt_version (id, shot_id, version_number, shot_spec_snapshot) VALUES (?, ?, (SELECT COUNT(*) + 1 FROM prompt_version WHERE shot_id = ?), '{}')`, "pv-"+id, shotID, shotID)
	r.exec(`INSERT INTO take (id, prompt_version_id, model_name) VALUES (?, ?, 'm')`, id, "pv-"+id)
	r.exec(`INSERT INTO judge_result (id, take_id, result, issues) VALUES (?, ?, 'fail', ?)`, "jr-"+id, id, issues)
}

func (r *rig) set(f judgefeature.Features) {
	r.t.Helper()
	_, err := r.svc.Set(context.Background(), "p", f)
	require.NoError(r.t, err)
}

func (r *rig) shot(id string) (objective string, seconds float64) {
	r.t.Helper()
	require.NoError(r.t, r.db.Reader().QueryRow(`SELECT objective, duration_seconds FROM shot WHERE id = ?`, id).Scan(&objective, &seconds))
	return objective, seconds
}

func TestFeatures_AreAllOffUntilSwitchedOn(t *testing.T) {
	r := newRig(t)

	f, err := r.svc.Get(context.Background(), "p")
	require.NoError(t, err)
	assert.Equal(t, judgefeature.Features{}, f)
	r.exec(`UPDATE shot SET selected_take_id = 't1' WHERE id = 's1'`)
	r.replanner.Scan(context.Background())
	assert.Zero(t, r.model.calls)
	assert.Empty(t, r.svc.Memory(context.Background(), "p"))

	_, err = r.svc.Get(context.Background(), "nope")
	require.ErrorIs(t, err, repository.ErrNotFound)
}

func TestReplan_ChangesNothingUntilApprovedAndKeepsLocks(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	r.set(judgefeature.Features{Replan: true})
	r.exec(`UPDATE shot SET selected_take_id = 't1' WHERE id = 's1'`)

	r.replanner.Scan(ctx)
	r.replanner.Scan(ctx)

	require.Len(t, r.cards, 1, "one proposal per adopted Take")
	assert.Equal(t, 1, r.model.calls)
	assert.False(t, r.cards[0].IsBlockingApproval())
	objective, seconds := r.shot("s2")
	assert.Equal(t, "赤いコップを持つ", objective)
	assert.InDelta(t, 3, seconds, 0)

	// The length is LOCKed after the proposal was made.
	r.exec(`INSERT INTO lock (id, project_id, target_type, target_id, parameter_name, mode) VALUES ('l', 'p', 'shot', 's2', 'editing', 'lock')`)
	answer, err := r.replanner.Settle(ctx, r.cards[0].RefID, true)

	require.NoError(t, err)
	assert.Contains(t, answer, "未反映")
	objective, seconds = r.shot("s2")
	assert.Equal(t, "青いコップを持つ", objective)
	assert.InDelta(t, 3, seconds, 0)
	_, err = r.replanner.Settle(ctx, r.cards[0].RefID, true)
	require.ErrorIs(t, err, repository.ErrConflict)
}

func TestReplan_RejectedProposalLeavesTheShots(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	r.set(judgefeature.Features{Replan: true})
	r.exec(`UPDATE shot SET selected_take_id = 't1' WHERE id = 's1'`)
	r.replanner.Scan(ctx)

	_, err := r.replanner.Settle(ctx, r.cards[0].RefID, false)

	require.NoError(t, err)
	objective, _ := r.shot("s2")
	assert.Equal(t, "赤いコップを持つ", objective)
}

func TestReplan_SwitchingOnLeavesEarlierAdoptionsAlone(t *testing.T) {
	r := newRig(t)
	r.exec(`UPDATE shot SET selected_take_id = 't1' WHERE id = 's1'`)
	r.set(judgefeature.Features{Replan: true})

	r.replanner.Scan(context.Background())

	assert.Zero(t, r.model.calls)
}

func TestReplan_WaitsForAFollowingShotThatIsBeingGenerated(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	r.set(judgefeature.Features{Replan: true})
	r.exec(`UPDATE shot SET selected_take_id = 't1' WHERE id = 's1'`)
	r.exec(`UPDATE shot SET state = ? WHERE id = 's2'`, domain.ShotGenerating)

	r.replanner.Scan(ctx)
	assert.Zero(t, r.model.calls)

	r.exec(`UPDATE shot SET state = ? WHERE id = 's2'`, domain.ShotPlanning)
	r.replanner.Scan(ctx)
	require.Len(t, r.cards, 1, "the following Shot is not left out for good")
}

func TestMemory_CarriesARetryOfOneShotToTheWholeProject(t *testing.T) {
	ctx := context.Background()
	r := newRig(t)
	issue, err := json.Marshal([]domain.JudgeIssue{{Type: "camera_speed", Severity: domain.SeverityHigh}})
	require.NoError(t, err)
	r.take("bad", "s1", string(issue))
	r.take("fixed", "s1", `[]`)
	r.exec(`INSERT INTO repair_action (id, judge_result_id, action_type, instructions, resulting_take_id) VALUES ('ra', 'jr-bad', 'prompt_repair', '{"instructions":["slow_camera"]}', 'fixed')`)
	// A repair whose Take was never judged, and one of an old row without instructions, count for nothing.
	r.exec(`INSERT INTO repair_action (id, judge_result_id, action_type) VALUES ('old', 'jr-bad', 'full_retake')`)

	assert.Empty(t, r.svc.Memory(ctx, "p"), "off")
	r.set(judgefeature.Features{RepairMemory: true})

	assert.Equal(t, "- camera_speed: prompt_repair fixed it 1 time(s), failed 0 time(s); worked with: slow_camera\n", r.svc.Memory(ctx, "p"))
}
