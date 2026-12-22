package civitaitest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/domain/modellicense"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/catalog"
)

const harukiID = "haruki-mix-kr2-v2-int8"

// HARUKI_MIX KR2 V2.0 (Issue #1283): the diffusion model is the original file of Civitai behind a login, the text encoder and the
// VAE are the files of the other Krea 2 model, and the Krea 2 workflow reads it with the author's settings.
func TestHarukiMixIsTheCivitaiOriginalOnTheKrea2Workflow(t *testing.T) {
	c := catalog.Default()
	m, ok := c.Model(harukiID)
	require.True(t, ok)
	assert.True(t, m.Adult())
	assert.Equal(t, catalog.TierAdvanced, m.Tier)
	assert.True(t, m.ConsentRequired)
	assert.True(t, m.RequiresCivitaiToken)
	assert.True(t, m.VRAM.Estimate, "the author states no VRAM and nothing was measured")

	lustify, ok := c.Model("lustify-v10-krea2-turbo-fp8")
	require.True(t, ok)
	require.Len(t, m.Files, 3)
	assert.Equal(t, catalog.File{
		Name:   "HARUKI_MIX_KR2_V2.0_int8_convrot.safetensors",
		Folder: "diffusion_models",
		URL:    "https://civitai.com/api/download/models/3188234?fileId=3080073",
		SHA256: "7b903f38bc8a6f9e988a46f373b70beaf4fb70534a7a94fb94f300d461361bb9",
		Size:   13492078408,
	}, m.Files[0])
	assert.Equal(t, lustify.Files[1:], m.Files[1:])

	require.Len(t, m.Workflows, 1)
	assert.Equal(t, "txt2img-krea2-turbo", m.Workflows[0].Template)
	w, err := m.Workflows[0].Model(localcfg.TemplateByID)
	require.NoError(t, err)
	g, err := localcfg.ParseGraph(w.Workflow.Graph)
	require.NoError(t, err)
	assert.JSONEq(t, `"HARUKI_MIX_KR2_V2.0_int8_convrot.safetensors"`, string(g["10"].Inputs["unet_name"]))
	assert.JSONEq(t, `8`, string(g["3"].Inputs["steps"]))
	assert.JSONEq(t, `1`, string(g["3"].Inputs["cfg"]))
	assert.JSONEq(t, `"euler"`, string(g["3"].Inputs["sampler_name"]))
}

// The license says what the author and Krea 2 say: conditional commercial use, and the bans on passing the model on, on paid
// generation services and on merging.
func TestHarukiMixLicenseStatesTheAuthorsAndKreasConditions(t *testing.T) {
	m, ok := catalog.Default().Model(harukiID)
	require.True(t, ok)
	l := m.License
	assert.Equal(t, modellicense.Conditional, l.Commercial)
	assert.Equal(t, "2026-12-22", l.CheckedAt)
	for _, want := range []string{"再配布・共有・販売・転載", "有料で画像を生成するサービス", "マージ", "Krea 2 Community License"} {
		assert.Contains(t, l.Summary, want)
	}
	assert.NotEmpty(t, l.CommercialCondition)
	assert.NotEmpty(t, l.Notice)
	require.Len(t, l.Components, 4)
	assert.Equal(t, modellicense.Conditional, l.Components[0].Commercial, "Krea 2")
	assert.Equal(t, modellicense.Conditional, l.Components[1].Commercial, "the author's conditions")
}
