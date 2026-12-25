package decision_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/service/decisionsettings"
	"github.com/ousiassllc/mam/backend/internal/web/handler/settings/decision"
	"github.com/ousiassllc/mam/backend/internal/web/paths"
)

func TestSave_StoresTheRolesAndRefusesAnUnusableAssignment(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := decisionsettings.New(filepath.Join(t.TempDir(), decisionsettings.FileName))
	engine := gin.New()
	decision.Register(engine, svc)
	put := func(form url.Values) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPut, paths.DecisionModels(), strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		return w
	}
	form := url.Values{
		"reference_gate.primary.provider": {"typesafe"}, "reference_gate.primary.model": {" jev-1.14.0 "},
		"reference_gate.fallback.provider": {"google"}, "reference_gate.fallback.model": {"gemini-3.5-flash-lite"},
		"repair_router.primary.provider": {""}, "repair_router.primary.model": {"left over"},
	}

	require.Equal(t, http.StatusOK, put(form).Code)
	cfg, err := svc.Config()
	require.NoError(t, err)
	require.Len(t, cfg.Roles, 1, "a role without a provider is off")
	assert.Equal(t, decisionsettings.Target{Provider: "typesafe", Model: "jev-1.14.0"}, cfg.Roles["reference_gate"].Primary)
	assert.Equal(t, "google", cfg.Roles["reference_gate"].Fallback.Provider)

	form.Set("reference_gate.primary.model", "jev-latest")
	w := put(form)
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code)
	assert.Contains(t, w.Body.String(), "jev-latest", "what was typed is kept, with why")
	after, err := svc.Config()
	require.NoError(t, err)
	assert.Equal(t, cfg, after)
}
