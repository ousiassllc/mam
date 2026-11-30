package uploadroutestest_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/credential/credentialtest"
	"github.com/ousiassllc/mam/backend/internal/router"
	"github.com/ousiassllc/mam/backend/internal/router/settingsroutes"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/service/gentest/gentesttest"
	"github.com/ousiassllc/mam/backend/internal/service/servicetest"
	"github.com/ousiassllc/mam/backend/internal/testenv"
	"github.com/ousiassllc/mam/backend/internal/web/middleware"
)

func init() { gin.SetMode(gin.TestMode) }

var (
	metaRe = regexp.MustCompile(`<meta name="csrf-token" content="([^"]+)"`)
	tagRe  = regexp.MustCompile(`<[^>]*>`)
)

// do serves req as the browser on this machine sends it.
func do(engine *gin.Engine, req *http.Request) *httptest.ResponseRecorder {
	req.Host, req.RemoteAddr = "127.0.0.1:8787", "127.0.0.1:54321"
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}

// gentestEngine is a router that has the generation test (its routes are registered only when the settings carry the
// service) and a browser session: the CSRF cookie and the token of the meta tag.
func gentestEngine(t *testing.T) (engine *gin.Engine, cookie *http.Cookie, token string) {
	t.Helper()
	testenv.Parallel(t)
	rig := gentesttest.New(t)
	svc := servicetest.New(t, service.Deps{DB: rig.DB, Credentials: credentialtest.New()})
	settings := settingsroutes.New(t.TempDir()+"/llm.json", false, t.TempDir()+"/m.json", false)
	settings.Gentest = rig.Svc
	engine = router.New(svc, router.Options{Settings: settings})

	rec := do(engine, httptest.NewRequest(http.MethodGet, "/", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	for _, c := range rec.Result().Cookies() {
		if c.Name == middleware.CSRFCookieName {
			cookie = c
		}
	}
	require.NotNil(t, cookie)
	m := metaRe.FindStringSubmatch(rec.Body.String())
	require.Len(t, m, 2, "page must publish the CSRF token in a meta tag")
	return engine, cookie, m[1]
}

// The inpaint estimate, the face swap and "open in ComfyUI" upload pictures (the compose form carries the input images),
// so a multipart body over MaxBodyBytes must reach their handlers: the picture is no picture (or the form lacks a name or
// the node screen), so each refuses it itself with 422, not with the 413 of MaxBody. The recipe save button posts
// urlencoded, but its handler reads the same bounded form, so a multipart post to it is listed too.
func TestBodyLimit_ImageUploadRoutesOfGenerationTestTakeBodiesOverTheCap(t *testing.T) {
	engine, cookie, token := gentestEngine(t)
	big := bytes.Repeat([]byte("a"), middleware.MaxBodyBytes+1)
	for _, target := range []struct {
		path   string
		fields []string
	}{
		{"/generation-test/inpaint/estimate", []string{"source", "mask"}},
		{"/generation-test/results/missing/face-swap", []string{"face"}},
		{"/generation-test/recipes", []string{"upload"}},
		{"/generation-test/comfy/open", []string{"upload"}},
	} {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		for _, field := range target.fields {
			part, err := w.CreateFormFile(field, field+".png")
			require.NoError(t, err)
			_, err = part.Write(big)
			require.NoError(t, err)
		}
		require.NoError(t, w.Close())

		req := httptest.NewRequest(http.MethodPost, target.path, &buf)
		req.AddCookie(cookie)
		req.Header.Set(middleware.CSRFHeaderName, token)
		req.Header.Set("Content-Type", w.FormDataContentType())
		req.Header.Set("HX-Request", "true")
		rec := do(engine, req)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, "%s: %s", target.path, tagRe.ReplaceAllString(rec.Body.String(), ""))
	}
}
