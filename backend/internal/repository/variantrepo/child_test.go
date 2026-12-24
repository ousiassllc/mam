package variantrepo_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/testdb"
	"github.com/ousiassllc/mam/backend/internal/repository/variantrepo"
)

func TestRepository_CreateChildCopiesTheWorldStateValuesAndLocks(t *testing.T) {
	db, ctx := testdb.Open(t), context.Background()
	projects, repo := repository.NewProjectRepository(db), variantrepo.New(db)
	source := domain.NewID()
	require.NoError(t, projects.Create(ctx, repository.NewProject{Project: domain.Project{
		ID: source, State: domain.StateDraft, Mode: domain.ModeAuto, ConfirmationLevel: domain.ConfirmKeyCheck,
		ProductionTemplate: domain.TemplateDrama, QualityPolicy: domain.QualityFast,
	}, Brief: domain.Brief{Subject: "猫"}}))
	require.NoError(t, db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		for _, q := range []string{
			`INSERT INTO character (id, project_id, name, emotion, position, current_action) VALUES ('c', ?1, 'Mio', 'calm', 'door', 'waving')`,
			`INSERT INTO product (id, project_id, name, orientation) VALUES ('p', ?1, 'serum', 'front')`,
			`INSERT INTO location (id, project_id, name, time, lighting_state, weather) VALUES ('l', ?1, 'room', 'morning', 'soft', 'rain')`,
			`INSERT INTO lock (id, project_id, target_type, target_id, parameter_name, mode) VALUES ('k1', ?1, 'character', 'c', 'emotion', 'lock')`,
			`INSERT INTO lock (id, project_id, target_type, target_id, parameter_name, mode) VALUES ('k2', ?1, 'story', ?1, 'story', 'manual')`,
			`INSERT INTO lock (id, project_id, target_type, target_id, parameter_name, mode) VALUES ('k3', ?1, 'shot', 'gone', 'prompt', 'lock')`,
		} {
			if _, err := tx.ExecContext(ctx, q, source); err != nil {
				return err
			}
		}
		return nil
	}))
	set, err := repo.CreateSet(ctx, source, []variantrepo.Pattern{{Angle: "a", Hook: "h"}})
	require.NoError(t, err)

	child, err := repo.CreateChild(ctx, set.Variants[0].ID, "notice")
	require.NoError(t, err)

	var values string
	require.NoError(t, db.Reader().QueryRow(`SELECT c.emotion || ',' || c.position || ',' || c.current_action || ',' || p.orientation || ',' || l.time || ',' || l.lighting_state || ',' || l.weather
		FROM character c, product p, location l WHERE c.project_id = ?1 AND p.project_id = ?1 AND l.project_id = ?1`, child).Scan(&values))
	assert.Equal(t, "calm,door,waving,front,morning,soft,rain", values)
	var locks, remapped int
	require.NoError(t, db.Reader().QueryRow(`SELECT COUNT(*) FROM lock WHERE project_id = ?`, child).Scan(&locks))
	require.NoError(t, db.Reader().QueryRow(`SELECT COUNT(*) FROM lock k WHERE k.project_id = ?1 AND (
		(k.parameter_name = 'emotion' AND k.mode = 'lock' AND k.target_id = (SELECT id FROM character WHERE project_id = ?1))
		OR (k.parameter_name = 'story' AND k.mode = 'manual' AND k.target_id = ?1))`, child).Scan(&remapped))
	assert.Equal(t, 2, locks, "the Shot's LOCK has no Shot to go to")
	assert.Equal(t, 2, remapped)
}
