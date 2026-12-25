package judgefeatures_test

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/repository/testdb"
	service "github.com/ousiassllc/mam/backend/internal/service/judgefeatures"
	"github.com/ousiassllc/mam/backend/internal/web/handler/judgefeatures"
)

func TestSection_StartsOffSavesTheCheckedSwitchesAndRejectsAnUnknownProject(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testdb.Open(t)
	require.NoError(t, db.Write(context.Background(), func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO project (id, state, mode, confirmation_level, production_template, quality_policy) VALUES ('p', 'DRAFT', 'auto', 'full_auto', 'product_cm', 'balanced')`)
		return err
	}))
	engine := gin.New()
	judgefeatures.Register(engine, service.New(db, func(context.Context, string, string) {}, nil))
	do := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}

	assert.NotContains(t, do(http.MethodGet, "/projects/p/judge-features", "").Body.String(), "checked")

	require.Equal(t, http.StatusOK, do(http.MethodPut, "/projects/p/judge-features", "replan=on").Code)
	body := do(http.MethodGet, "/projects/p/judge-features", "").Body.String()
	assert.Equal(t, 1, strings.Count(body, " checked"))
	assert.Contains(t, body, `role="switch" checked name="replan" value="on"`)

	assert.Equal(t, http.StatusNotFound, do(http.MethodPut, "/projects/none/judge-features", "replan=on").Code)
}
