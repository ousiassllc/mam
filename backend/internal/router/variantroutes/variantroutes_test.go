package variantroutes_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/credential/credentialtest"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository/testdb"
	"github.com/ousiassllc/mam/backend/internal/repository/variantrepo"
	"github.com/ousiassllc/mam/backend/internal/router"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/service/servicetest"
)

func TestVariantsPage_ShowsThePatternsSideBySide(t *testing.T) {
	db := testdb.Open(t)
	svc := servicetest.New(t, service.Deps{DB: db, Credentials: credentialtest.New(), AssetsDir: t.TempDir()})
	p, err := svc.Projects.Create(context.Background(), service.CreateProjectInput{Content: "美容液のCMを作りたい"})
	require.NoError(t, err)
	_, err = variantrepo.New(db).CreateSet(context.Background(), p.ID, []variantrepo.Pattern{
		{Angle: "朝の習慣", Hook: "光", Intent: "意図A", Doc: domain.ScriptDoc{Concept: domain.Concept{Title: "朝"}}},
		{Angle: "夜の対比", Hook: "鏡", Intent: "意図B", Doc: domain.ScriptDoc{Concept: domain.Concept{Title: "夜"}}},
	})
	require.NoError(t, err)
	engine := router.New(svc, router.Options{})
	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host, req.RemoteAddr = "127.0.0.1:8787", "127.0.0.1:54321"
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		return rec
	}

	page := get("/projects/" + p.ID + "/variants")

	require.Equal(t, http.StatusOK, page.Code)
	for _, want := range []string{"案 A", "案 B", "朝の習慣", "夜の対比", "意図A", "選んだ案だけ生成", "提出セット"} {
		assert.Contains(t, page.Body.String(), want)
	}
	assert.NotContains(t, page.Body.String(), "title=")
	assert.Equal(t, http.StatusConflict, get("/projects/"+p.ID+"/variants/export.zip").Code, "nothing is exported yet")
	assert.Equal(t, http.StatusNotFound, get("/projects/nope/variants").Code)

	form := url.Values{"mode": {"selected"}}
	req := httptest.NewRequest(http.MethodPost, "/projects/"+p.ID+"/variants/generate", strings.NewReader(form.Encode()))
	req.Host, req.RemoteAddr = "127.0.0.1:8787", "127.0.0.1:54321"
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code, "the operations are behind the CSRF guard")
}
