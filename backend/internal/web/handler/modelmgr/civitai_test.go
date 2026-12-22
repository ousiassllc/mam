package modelmgr_test

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/civitai"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/civitaitest"
	"github.com/ousiassllc/mam/backend/internal/web/paths"
)

// Issue #1282: the Civitai token is set, replaced and removed on the page of the Hugging Face token, and a model that needs it has
// the badge, the guidance in its detail and a refusal with the same words before any job.
func TestCivitaiToken_TheCardTheGuidanceAndTheRefusal(t *testing.T) {
	fake := civitaitest.New(t)
	fake.LoginRequired.Store(true)
	s := newScreen(t, civitaitest.WithModel(fake, true))
	s.rig.InstallEngine()
	detail := func() string {
		return s.get(paths.ModelManagerPart("models", civitaitest.ModelID, "detail")).Body.String()
	}
	install := func() (int, string) {
		rec := s.do(http.MethodPost, installURL(civitaitest.ModelID), url.Values{
			"license_id": {civitaitest.License.ID}, "license_version": {civitaitest.License.Version}, "agree": {"1"}})
		return rec.Code, rec.Body.String()
	}

	page := s.pageOf(paths.MMHFExternal)
	assert.Contains(t, page, `id="mm-civitai"`)
	assert.Contains(t, page, `id="mm-hf"`, "beside the Hugging Face token")
	assert.Contains(t, page, `hx-put="`+paths.ModelManagerPart("civitai-token")+`"`)
	assert.Contains(t, card(t, s.get(paths.ModelManagerPart("models")).Body.String(), civitaitest.ModelID), "Civitai トークンが必要")
	assert.Contains(t, detail(), civitai.NoToken)
	assert.Contains(t, detail(), `href="/model-manager/hf-external#mm-civitai"`)
	code, body := install()
	assert.Equal(t, http.StatusUnprocessableEntity, code)
	assert.Contains(t, body, civitai.NoToken)
	assert.Empty(t, fake.Requests())

	rec := s.do(http.MethodPut, paths.ModelManagerPart("civitai-token"), url.Values{"token": {civitaitest.Token}})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "末尾 cdef")
	assert.NotContains(t, rec.Body.String(), civitaitest.Token)
	assert.NotContains(t, detail(), "mm-token-guide")
	assert.NotContains(t, s.pageOf(paths.MMHFExternal), civitaitest.Token)
	overview := s.pageAt(paths.ModelManager())
	assert.Contains(t, overview, "Civitai トークン: 設定済み（末尾 cdef）")
	assert.NotContains(t, overview, civitaitest.Token)

	code, body = install()
	require.Equal(t, http.StatusAccepted, code, body)
	assert.NotContains(t, body, civitaitest.Token)
	s.waitJob(jobID(t, body))
	assert.FileExists(t, s.rig.ModelFile(civitaitest.File))

	rec = s.do(http.MethodPut, paths.ModelManagerPart("civitai-token"), url.Values{"token": {"two words"}})
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.NotContains(t, rec.Body.String(), "two words")
	rec = s.do(http.MethodDelete, paths.ModelManagerPart("civitai-token"), nil)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "トークンは設定されていません")
	ok, err := s.rig.Svc.Civitai.Has()
	require.NoError(t, err)
	assert.False(t, ok)
}
