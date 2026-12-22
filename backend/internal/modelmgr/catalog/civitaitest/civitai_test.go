// The catalog rules of a file fetched from Civitai itself (Issue #1282).
package civitaitest

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/catalog"
)

// mutate returns the validation problems of the embedded catalog after edit changed a copy of it.
func mutate(t *testing.T, edit func(c *catalog.Catalog)) []error {
	t.Helper()
	data, err := json.Marshal(catalog.Default())
	require.NoError(t, err)
	var c catalog.Catalog
	require.NoError(t, json.Unmarshal(data, &c))
	edit(&c)
	return catalog.Validate(&c, localcfg.TemplateByID)
}

// A catalog file may be fetched from Civitai, by its version and file ID only.
func TestValidateAcceptsACivitaiDownloadURLByVersionAndFile(t *testing.T) {
	const ok = "https://civitai.com/api/download/models/3188234?fileId=3080073"
	assert.Empty(t, mutate(t, func(c *catalog.Catalog) {
		c.Models[0].Files[0].URL = ok
		c.Models[0].RequiresCivitaiToken = true
	}))
	for _, bad := range []string{
		"https://civitai.com/api/download/models/3188234",
		ok + "&token=abc",
		"https://civitai.com/api/download/models/3188234?token=abc",
		"https://civitai.com/models/856375/harukimix",
		"http://civitai.com/api/download/models/3188234?fileId=3080073",
		"https://civitai.red/api/download/models/3188234?fileId=3080073",
	} {
		errs := mutate(t, func(c *catalog.Catalog) { c.Models[0].Files[0].URL = bad })
		assert.Contains(t, fmt.Sprint(errs), "url must be", bad)
	}
	errs := mutate(t, func(c *catalog.Catalog) { c.Models[0].RequiresCivitaiToken = true })
	assert.Contains(t, fmt.Sprint(errs), "has a file on civitai.com")
}
