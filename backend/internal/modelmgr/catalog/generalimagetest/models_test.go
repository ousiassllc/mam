// Package generalimagetest_test checks the general image models added for Issues #1289 to #1294.
package generalimagetest_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/domain/modellicense"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/catalog"
)

type pin struct {
	path, repo, sha string
	size            int64
}

// Each file is pinned at a commit of its repository with the SHA-256 and the size Hugging Face's API reports (the LFS oid; 2026-12-23).
var models = []struct {
	id, template string
	commercial   modellicense.Commercial
	consent, hf  bool
	files        []pin
}{
	{"krea2-turbo-int8", "txt2img-krea2-turbo", modellicense.Conditional, true, false, []pin{
		{"diffusion_models/krea2_turbo_int8_convrot.safetensors", "Comfy-Org/Krea-2@588feaf955b08b9ac4723eeb751752ab045dba71", "8e4eeda70dd5037ab1ba2bef6b417f9f901e26093117cf397f741fc1fdaaf3f1", 13492686496},
		{"text_encoders/qwen3vl_4b_fp8_scaled.safetensors", "Comfy-Org/Krea-2@588feaf955b08b9ac4723eeb751752ab045dba71", "54bd5144df0bbc25dd6ccadfcb826b521445a1b06ae5a42570bdd2974ca87094", 5242467968},
		{"vae/qwen_image_vae.safetensors", "Comfy-Org/Qwen-Image@1f12b17be14c89b026c51a91d67c32f84bb047bc", "a70580f0213e67967ee9c95f05bb400e8fb08307e017a924bf3441223e023d1f", 253806246},
	}},
	{"z-image-turbo", "txt2img-z-image-turbo", modellicense.Yes, false, false, []pin{
		{"diffusion_models/z_image_turbo_int8_convrot.safetensors", "Comfy-Org/Z-Image-Turbo@6fc90a3b1b653e935a0d175e260736de25b84df5", "be517ebd47c912a5626a588e1aeea43e6be4a43c0cdcd2b48a2a780d9f358635", 6201001296},
		{"text_encoders/qwen_3_4b.safetensors", "Comfy-Org/Z-Image-Turbo@6fc90a3b1b653e935a0d175e260736de25b84df5", "6c671498573ac2f7a5501502ccce8d2b08ea6ca2f661c458e708f36b36edfc5a", 8044982048},
		{"vae/ae.safetensors", "Comfy-Org/Z-Image-Turbo@6fc90a3b1b653e935a0d175e260736de25b84df5", "afc8e28272cd15db3919bacdb6918ce9c1ed22e96cb12c4d5ed0fba823529e38", 335304388},
	}},
	{"anima-turbo", "txt2img-anima-turbo", modellicense.No, true, false, []pin{
		{"diffusion_models/anima-turbo-v1.2b.safetensors", "circlestone-labs/Anima@1bb9a04f43992ebb2ad28bcdb79bf14fc6ddf101", "15e47432107d9786008f9f0e0825b84db65f5b1a83f9cb6bdae08bd612abc25e", 4182230656},
		{"text_encoders/qwen_3_06b_base.safetensors", "circlestone-labs/Anima@1bb9a04f43992ebb2ad28bcdb79bf14fc6ddf101", "cd2a512003e2f9f3cd3c32a9c3573f820bb28c940f73c57b1ddaa983d9223eba", 1192135096},
		{"vae/qwen_image_vae.safetensors", "Comfy-Org/Qwen-Image@1f12b17be14c89b026c51a91d67c32f84bb047bc", "a70580f0213e67967ee9c95f05bb400e8fb08307e017a924bf3441223e023d1f", 253806246},
	}},
	{"flux3-image-klein", "txt2img-flux3-klein", modellicense.Conditional, true, true, []pin{
		{"diffusion_models/flux3-image-klein-int8-convrot.safetensors", "black-forest-labs/flux-3-image-klein-comfy@09192d1abae1e57e1a2fcbc5b701cd1d9e2abd51", "847d8933548afd93df4af2cac2498e70891bf28d9dae06d695f536992e168fe2", 5827874779},
		{"text_encoders/qwen3vl_4b_int8_convrot.safetensors", "black-forest-labs/flux-3-image-klein-comfy@09192d1abae1e57e1a2fcbc5b701cd1d9e2abd51", "32de113cbf8282b02cbff0794b637b9d6676da09314a1db5a30bcea9bf4ee01c", 4858559240},
		{"vae/flux2-vae.safetensors", "black-forest-labs/flux-3-image-klein-comfy@09192d1abae1e57e1a2fcbc5b701cd1d9e2abd51", "868fe7b343cc8f3a19dbcfcafbc3d5f888802be3f89bd81b65b3621a066ce8f3", 336211292},
	}},
	{"moss-image-sft", "txt2img-moss-image", modellicense.Yes, false, false, []pin{
		{"diffusion_models/moss_image_sft_int8_convrot.safetensors", "Comfy-Org/MOSS-Image@2929efe3cdd506c0a430bcfca70a9a8d805cc095", "b4d1475bc7eeffd7b809e82ea13a1fba1fb85c4e18365af3813722faa5c0fe4f", 5413698958},
		{"text_encoders/qwen3.5_9b_w4a8_gptq.safetensors", "Comfy-Org/MOSS-Image@2929efe3cdd506c0a430bcfca70a9a8d805cc095", "4cc6a1543ad2061806da46f35f90cadb4801dcba246c44782cf42ec0feb6407c", 7343591088},
		{"vae/flux2-vae_small.safetensors", "Comfy-Org/MOSS-Image@2929efe3cdd506c0a430bcfca70a9a8d805cc095", "d8d52ba036475f5fb07c8b435e176d3d97ebfa82f0d1a1c317f9cc1e25bd013b", 249521340},
	}},
	{"ming-image-02-design", "txt2img-ming-image-design", modellicense.Yes, false, false, []pin{
		{"diffusion_models/ming_image_0.2_design_int8_convrot.safetensors", "Comfy-Org/Ming-Image@6d403d8d73dcad7de33d60c856ceeb1e6a90e591", "40732a86d99e47df8decc99acdee45ee42fd5d7ea6d3c70d5b6d40ec999a55a1", 6175239953},
		{"text_encoders/ming_image_0.2_ling_mini_2.0_w4a8.safetensors", "Comfy-Org/Ming-Image@6d403d8d73dcad7de33d60c856ceeb1e6a90e591", "568f398909e5333877f8eae6167f97550541b6b568cf130da7b6900083c20cb0", 12813574339},
		{"vae/ming_image_vae_bf16.safetensors", "Comfy-Org/Ming-Image@6d403d8d73dcad7de33d60c856ceeb1e6a90e591", "7f5bed402dc8c77dc2e0ab1929a85d4df433b7cf7b599dfa8c353da98db0b90a", 253816696},
	}},
}

func TestGeneralImageModelsArePinnedAndRunOnTheirTemplate(t *testing.T) {
	c := catalog.Default()
	for _, want := range models {
		m, ok := c.Model(want.id)
		require.True(t, ok, want.id)
		assert.Equal(t, catalog.RatingGeneral, m.ContentRating, want.id)
		assert.False(t, m.Traits.Uncensored, want.id)
		assert.Equal(t, want.commercial, m.License.Commercial, want.id)
		assert.Equal(t, want.consent, m.ConsentRequired, want.id)
		assert.Equal(t, want.hf, m.RequiresHFToken, want.id)
		assert.True(t, m.VRAM.Estimate, "%s: not measured on mam's GPU", want.id)

		require.Len(t, m.Files, len(want.files), want.id)
		for i, p := range want.files {
			f := m.Files[i]
			assert.Equal(t, p.path, f.Folder+"/"+f.Name, want.id)
			assert.Regexp(t, "^https://huggingface.co/"+repoPattern(p.repo), f.URL, want.id)
			assert.Equal(t, p.sha, f.SHA256, want.id+" "+f.Name)
			assert.Equal(t, p.size, f.Size, want.id+" "+f.Name)
		}

		templates := []string{want.template}
		if want.id == "flux3-image-klein" { // Issue #1296: editing with reference images is a second workflow on the same files
			templates = append(templates, "edit-flux3-klein")
		}
		require.Len(t, m.Workflows, len(templates), want.id)
		for i, w := range m.Workflows {
			assert.Equal(t, templates[i], w.Template, want.id)
		}
		model, err := m.Workflows[0].Model(localcfg.TemplateByID)
		require.NoError(t, err, want.id)
		g, err := localcfg.ParseGraph(model.Workflow.Graph)
		require.NoError(t, err, want.id)
		assert.JSONEq(t, `"`+m.Files[0].Name+`"`, string(g["10"].Inputs["unet_name"]), "%s reads its own diffusion model", want.id)
	}
}

// Anima's model license forbids commercial use of the model while its outputs may be sold: the catalog answer is the model's (no),
// and the text says both. FLUX 3 Image Klein is behind the gated official repository and under a revenue cap.
func TestAnimaAndFlux3LicensesStateWhatThePrimarySourceSays(t *testing.T) {
	c := catalog.Default()
	anima, ok := c.Model("anima-turbo")
	require.True(t, ok)
	assert.Equal(t, "circlestone-labs-non-commercial", anima.License.ID)
	for _, want := range []string{"非商用", "生成した画像は商用を含めて使える", "NVIDIA Open Model License", "Civitai"} {
		assert.Contains(t, anima.License.Summary, want)
	}
	flux, ok := c.Model("flux3-image-klein")
	require.True(t, ok)
	assert.Contains(t, flux.License.CommercialCondition, "500 万米ドル未満")
	for _, f := range flux.Files {
		assert.Contains(t, f.URL, "huggingface.co/black-forest-labs/flux-3-image-klein-comfy/", "the official repository, no mirror: %s", f.Name)
	}
}

// Ming-Image's text encoder is large: a 16 GB GPU runs it with limits, 24 GB is the recommendation (Issue #1294).
func TestMingImageSaysTheVRAMItNeeds(t *testing.T) {
	m, ok := catalog.Default().Model("ming-image-02-design")
	require.True(t, ok)
	assert.Equal(t, 16, m.VRAM.MinGB)
	assert.Equal(t, 24, m.VRAM.RecommendedGB)
	assert.NotEmpty(t, m.VRAM.Limits)
}

func repoPattern(repoAtRev string) string {
	repo, rev, _ := strings.Cut(repoAtRev, "@")
	return regexp.QuoteMeta(repo + "/resolve/" + rev + "/")
}
