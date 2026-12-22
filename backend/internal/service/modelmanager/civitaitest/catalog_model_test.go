package civitaitest_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/modelmgr/catalog"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/civitai"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/civitaitest"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/mmtest"
)

// The catalog's HARUKI_MIX entry (Issue #1283) without a Civitai token: the install is refused with the guidance to the token
// section before a job is made or Civitai is asked.
func TestTheCatalogsCivitaiModelAsksForTheTokenFirst(t *testing.T) {
	const id = "haruki-mix-kr2-v2-int8"
	m, ok := catalog.Default().Model(id)
	require.True(t, ok)
	fake := civitaitest.New(t)
	r, _ := newRig(t, fake, false, func(d *modelmanager.Deps, _ *mmtest.Rig) { d.Catalog.Models = append(d.Catalog.Models, m) })
	require.NoError(t, r.Svc.SetAdultContent(true, &modelmanager.AdultConfirmation{Adult: true, NoticeVersion: modelmanager.AdultNoticeVersion}))

	_, err := r.Svc.InstallModel(context.Background(), id, &modelmanager.LicenseRef{ID: m.License.ID, Version: m.License.Version})
	var invalid *modelmanager.InvalidError
	require.ErrorAs(t, err, &invalid)
	assert.Equal(t, civitai.NoToken, invalid.Message)
	assert.Contains(t, invalid.Message, civitai.TokenSection)
	assert.Empty(t, fake.Requests(), "Civitai is not asked without a token")
	view, err := r.Svc.Model(id)
	require.NoError(t, err)
	assert.Empty(t, view.InstallJob)
	assert.True(t, view.RequiresCivitai)
}
