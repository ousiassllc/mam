package variantsvc_test

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/gpugate"
	"github.com/ousiassllc/mam/backend/internal/service/variantsvc"
)

func TestPropose_PatternsShareTheBriefAndBrandAndDropForbiddenOnes(t *testing.T) {
	r := newRig(t, false)
	id := r.source()
	r.llm.angles = [][]string{
		{pattern("朝の習慣", "光"), pattern("これで"+forbidden, "驚き"), pattern("朝の習慣", "別のフック")},
		{pattern("成分の物語", "一滴"), pattern("夜の対比", "鏡")},
	}

	got := r.propose(id)

	require.Len(t, got.Items, 3)
	assert.Equal(t, 2, got.Rejected, "the forbidden one and the repeated angle")
	assert.Equal(t, []string{"朝の習慣", "成分の物語", "夜の対比"}, []string{got.Items[0].Angle, got.Items[1].Angle, got.Items[2].Angle})
	for _, prompt := range r.llm.prompts {
		assert.Contains(t, prompt, "美容液", "every request carries the same Brief")
		assert.Contains(t, prompt, forbidden, "and the same Brand constraints")
		assert.Contains(t, prompt, "添付画像: 1 点", "and the same assets")
	}
	assert.Equal(t, variantsvc.PhaseProposed, got.Items[0].Phase)
	assert.Equal(t, 1, r.count(`SELECT COUNT(*) FROM project`), "comparing creates no Project")

	// The source's AUTO pipeline waits for the choice instead of making its own video.
	require.NoError(t, r.orch.Kick(r.ctx, id))
	r.run()
	assert.Zero(t, r.count(`SELECT COUNT(*) FROM script_version`))
	assert.Empty(t, r.gen.started())
}

func TestPropose_TooFewUsablePatternsIsRefused(t *testing.T) {
	r := newRig(t, false)
	id := r.source()
	r.llm.angles = [][]string{{pattern(forbidden, "a"), pattern("朝", "b")}, {pattern("夜", forbidden)}}

	_, err := r.svc.Propose(r.ctx, id, 2)

	var refusal *variantsvc.Refusal
	require.ErrorAs(t, err, &refusal)
	assert.Empty(t, r.view(id).Items)
}

func TestGenerate_PaidSelectedPatternStartsOnlyAfterTheEstimateIsConfirmed(t *testing.T) {
	r := newRig(t, false)
	id := r.source()
	chosen := r.propose(id).Items[1]

	_, err := r.svc.Generate(r.ctx, id, []string{chosen.VariantID}, false)
	require.NoError(t, err)
	r.run()

	view := r.view(id)
	assert.Equal(t, []variantsvc.Phase{variantsvc.PhaseProposed, variantsvc.PhaseEstimate, variantsvc.PhaseProposed},
		[]variantsvc.Phase{view.Items[0].Phase, view.Items[1].Phase, view.Items[2].Phase})
	assert.Equal(t, 2, r.count(`SELECT COUNT(*) FROM project`), "only the chosen pattern got a Project")
	assert.Empty(t, r.gen.started(), "nothing is generated before the estimate is confirmed")

	child := view.Items[1].ProjectID
	assert.Equal(t, 1, r.count(`SELECT COUNT(*) FROM brand_constraint WHERE project_id = ?`, child))
	assert.Equal(t, 1, r.count(`SELECT COUNT(*) FROM product p JOIN asset a ON a.id = p.geometry_reference_asset_id WHERE p.project_id = ?1 AND a.project_id = ?1`, child))
	assert.Equal(t, 1, r.count(`SELECT COUNT(*) FROM brief WHERE project_id = ? AND json_extract(content, '$.subject') = '美容液'`, child))

	e, err := r.svc.Estimate(r.ctx, id, nil)
	require.NoError(t, err)
	require.True(t, e.Ready)
	assert.Positive(t, e.TotalUSD)
	require.Len(t, e.Lines, 1)

	_, err = r.svc.Confirm(r.ctx, id, nil, "stale")
	var refusal *variantsvc.Refusal
	require.ErrorAs(t, err, &refusal)
	r.run()
	assert.Empty(t, r.gen.started())

	_, err = r.svc.Confirm(r.ctx, id, nil, e.Token)
	require.NoError(t, err)
	r.run()
	require.Len(t, r.gen.started(), 2)
	assert.Equal(t, 2, r.count(`SELECT COUNT(*) FROM shot s JOIN scene c ON c.id = s.scene_id WHERE c.project_id = ? AND s.state = 'GENERATING'`, child))
}

func TestConfirm_TheTotalOfThePatternsIsHeldToTheSourceBudget(t *testing.T) {
	r := newRig(t, false)
	id := r.source()
	r.propose(id)
	_, err := r.svc.Generate(r.ctx, id, nil, false)
	require.NoError(t, err)
	r.run()
	e, err := r.svc.Estimate(r.ctx, id, nil)
	require.NoError(t, err)
	require.Len(t, e.Lines, 3)

	// Each pattern fits the ceiling alone; the three together do not.
	r.exec(`UPDATE project SET project_budget_ceiling = ? WHERE id = ?`, e.Lines[0].USD*2, id)
	over, err := r.svc.Estimate(r.ctx, id, nil)
	require.NoError(t, err)
	assert.NotEmpty(t, over.OverBudget)
	_, err = r.svc.Confirm(r.ctx, id, nil, over.Token)
	require.Error(t, err)
	r.run()
	assert.Empty(t, r.gen.started())

	ceiling := e.TotalUSD + 3
	r.exec(`UPDATE project SET project_budget_ceiling = ? WHERE id = ?`, ceiling, id)
	fits, err := r.svc.Estimate(r.ctx, id, nil)
	require.NoError(t, err)
	_, err = r.svc.Confirm(r.ctx, id, nil, fits.Token)
	require.NoError(t, err)
	var given float64
	require.NoError(t, r.db.Reader().QueryRow(`SELECT SUM(project_budget_ceiling) FROM project WHERE id <> ?`, id).Scan(&given))
	assert.InDelta(t, ceiling, given, 1e-6, "together the variant Projects may never spend more than the source's ceiling")
}

func TestGenerate_LocalPatternsStartWithoutConfirmationAndShowTheGPUQueue(t *testing.T) {
	r := newRig(t, true)
	id := r.source()
	r.propose(id)

	_, err := r.svc.Generate(r.ctx, id, nil, true)
	require.NoError(t, err)
	r.run()

	shots := r.gen.started()
	require.Len(t, shots, 6, "every pattern's Shots are queued")
	running, waiting := gpugate.Default.Enter(shots[0]), gpugate.Default.Enter(shots[2])
	defer running.Leave()
	defer waiting.Leave()
	require.NoError(t, running.Acquire(r.ctx, nil))

	view := r.view(id)
	assert.Equal(t, 0, view.Items[0].GPUWaiting)
	assert.Equal(t, 1, view.Items[1].GPUWaiting)
	assert.Equal(t, variantsvc.PhaseGenerating, view.Items[1].Phase)
	assert.True(t, view.Items[1].AutoExport)
}

func TestSubmission_HoldsVideoAndMemoOfEveryExportedPattern(t *testing.T) {
	r := newRig(t, true)
	id := r.source()
	items := r.propose(id).Items
	_, err := r.svc.Generate(r.ctx, id, []string{items[0].VariantID, items[1].VariantID}, true)
	require.NoError(t, err)
	r.run()

	child := r.view(id).Items[0].ProjectID
	r.exec(`UPDATE project SET state = 'READY' WHERE id = ?`, child)
	r.svc.ExportReady(r.ctx, child)
	assert.Equal(t, []string{child}, r.exported)
	r.svc.ExportReady(r.ctx, id)
	assert.Len(t, r.exported, 1, "only a pattern of a submission set exports itself")

	require.NoError(t, os.MkdirAll(filepath.Join(r.assets, child), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(r.assets, child, "out.mp4"), []byte("video"), 0o600))
	r.exec(`INSERT INTO export (id, project_id, file_path, resolution, aspect_ratio, codec) VALUES ('e1', ?, ?, '1080p', '9:16', 'h264')`, child, child+"/out.mp4")

	z, err := r.svc.Submission(r.ctx, id)
	require.NoError(t, err)
	assert.Equal(t, []string{"B"}, z.Skipped, "B has no video yet; C was never chosen")
	var buf bytes.Buffer
	require.NoError(t, z.Write(&buf))
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	require.NoError(t, err)
	files := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		require.NoError(t, err)
		data, err := io.ReadAll(rc)
		require.NoError(t, err)
		require.NoError(t, rc.Close())
		files[f.Name] = string(data)
	}
	assert.Len(t, files, 3)
	assert.Equal(t, "video", files["A/video.mp4"])
	assert.Contains(t, files["A/memo.md"], "## 切り口\n朝の習慣")
	assert.Contains(t, files["A/memo.md"], "## フック\n光")
	assert.Contains(t, files["patterns.csv"], "A,朝の習慣,光,")
}
