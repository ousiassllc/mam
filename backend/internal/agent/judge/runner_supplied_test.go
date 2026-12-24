package judge_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/judge"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/testdb"
)

// The Judge compares the product with the photo the client supplied; a Project without one is judged as before (#1308).
func TestHandle_TheJudgeIsShownTheSuppliedPhotos(t *testing.T) {
	for name, supplied := range map[string]bool{"with a supplied photo": true, "without one": false} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			db := testdb.Open(t)
			assets := t.TempDir()
			require.NoError(t, os.MkdirAll(filepath.Join(assets, "p1"), 0o750))
			require.NoError(t, os.WriteFile(filepath.Join(assets, "p1", "a.mp4"), []byte("video"), 0o600))
			require.NoError(t, os.WriteFile(filepath.Join(assets, "p1", "pouch.png"), []byte("pouch"), 0o600))
			projects := repository.NewProjectRepository(db)
			np := repository.NewProject{Project: domain.Project{ID: "p1", State: domain.StatePlanning, Mode: domain.ModeAuto,
				ConfirmationLevel: domain.ConfirmFullAuto, ProductionTemplate: domain.TemplateProductCM, QualityPolicy: domain.QualityBalanced}}
			if supplied {
				np.Brief.Assets = []string{"photo"}
				np.Assets = []domain.Asset{{ID: "photo", ProjectID: "p1", Type: domain.AssetImage, FilePath: "p1/pouch.png", MimeType: "image/png"}}
			}
			require.NoError(t, projects.Create(ctx, np))
			require.NoError(t, db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
				for _, q := range []string{
					`INSERT INTO scene (id, project_id, title, order_index) VALUES ('sc1', 'p1', 'S', 0)`,
					`INSERT INTO shot (id, scene_id, objective, duration_seconds, order_index) VALUES ('sh1', 'sc1', 'run', 4, 0)`,
					`INSERT INTO prompt_version (id, shot_id, version_number, shot_spec_snapshot) VALUES ('pv1', 'sh1', 1, '{"shot_objective":"A pouch","camera":{"framing":"medium"}}')`,
					`INSERT INTO take (id, prompt_version_id, model_name, file_path) VALUES ('t1', 'pv1', 'kling-3.0', 'p1/a.mp4')`,
				} {
					if _, err := tx.ExecContext(ctx, q); err != nil {
						return err
					}
				}
				return nil
			}))

			rig := newRig(t, passAnswer, false, steady()...)
			judges := repository.NewJudgeRepository(db)
			runner := judge.NewRunner(judge.Deps{
				Generations: repository.NewGenerationRepository(db), Judges: judges, Projects: projects,
				Assets: repository.NewAssetRepository(db), Chat: silentChat{}, Judge: rig.judge, AssetsDir: assets,
			})
			require.NoError(t, judges.BeginJudging(ctx, "sh1"))
			raw, err := json.Marshal(map[string]string{"take_id": "t1", "shot_id": "sh1"})
			require.NoError(t, err)
			require.NoError(t, runner.Handle(ctx, domain.Job{ID: "j1", Kind: domain.JobJudge, Payload: raw}))

			require.Len(t, rig.llm.requests, 1)
			req := rig.llm.requests[0]
			var photos []string
			for _, img := range req.Images {
				if string(img.Data) == "pouch" {
					photos = append(photos, img.Caption)
				}
			}
			if supplied {
				assert.Equal(t, []string{"Supplied photo 1 (original material of the client)"}, photos)
				assert.Contains(t, req.User, "SUPPLIED PHOTOS")
			} else {
				assert.Empty(t, photos)
				assert.NotContains(t, req.User, "SUPPLIED PHOTOS")
			}
		})
	}
}
