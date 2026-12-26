package stylehandler_test

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/repository/testdb"
	"github.com/ousiassllc/mam/backend/internal/service/stylesvc"
	"github.com/ousiassllc/mam/backend/internal/web/handler/stylehandler"
)

func TestStylePresetSection_SavesAndShowsWhatAutoResolvesTo(t *testing.T) {
	db := testdb.Open(t)
	require.NoError(t, db.Write(context.Background(), func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO project (id, mode, confirmation_level, production_template, quality_policy) VALUES ('p', 'auto', 'key_check', 'sns_short', 'balanced')`)
		return err
	}))
	var announced []string
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	stylehandler.Register(engine, stylesvc.New(db, func(_ context.Context, _, content string) { announced = append(announced, content) }))
	serve := func(method, path, value string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(url.Values{"style_preset": {value}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}

	before := serve(http.MethodGet, "/projects/p/style-preset", "")
	require.Equal(t, http.StatusOK, before.Code)
	assert.NotContains(t, before.Body.String(), "data-resolved-preset", "an existing Project is unspecified")

	saved := serve(http.MethodPut, "/projects/p/style-preset", "auto")
	require.Equal(t, http.StatusOK, saved.Code)
	assert.Contains(t, saved.Body.String(), `data-resolved-preset="pop"`)
	require.Len(t, announced, 1)
	assert.Contains(t, announced[0], "次に作る Rough Cut")

	assert.Equal(t, http.StatusUnprocessableEntity, serve(http.MethodPut, "/projects/p/style-preset", "noir").Code)
	assert.Equal(t, http.StatusNotFound, serve(http.MethodGet, "/projects/missing/style-preset", "").Code)
}
