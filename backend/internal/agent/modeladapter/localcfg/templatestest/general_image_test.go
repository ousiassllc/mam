package templatestest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
)

// The text-to-image templates of the general models (Issues #1290 to #1294): the CLIPLoader type that makes ComfyUI v0.42.1 pick the
// model's text encoder, the sampling values of the official workflow (or of the author, for Anima Turbo), and where the request's
// values go.
func TestGeneralImageTemplatesFollowTheOfficialSampling(t *testing.T) {
	for id, want := range map[string]struct {
		clipType, steps, cfg, sampler, scheduler, latent string
		negative                                         bool
	}{
		"txt2img-z-image-turbo": {`"lumina2"`, "8", "1", `"res_multistep"`, `"simple"`, "EmptySD3LatentImage", false},
		"txt2img-anima-turbo":   {`"stable_diffusion"`, "10", "1", `"euler"`, `"simple"`, "EmptyLatentImage", true},
		"txt2img-flux3-klein":   {`"flux3"`, "16", "1", `"euler"`, `"simple"`, "EmptyFlux2LatentImage", false},
		"txt2img-moss-image":    {`"moss_image"`, "25", "2.5", `"er_sde"`, `"simple"`, "EmptyFlux2LatentImage", true},
	} {
		g := graphOf(t, id)
		str := func(node, input string) string { return string(g[node].Inputs[input]) }
		assert.Equal(t, want.clipType, str("11", "type"), id)
		assert.Equal(t, want.steps, str("3", "steps"), id)
		assert.Equal(t, want.cfg, str("3", "cfg"), id)
		assert.Equal(t, want.sampler, str("3", "sampler_name"), id)
		assert.Equal(t, want.scheduler, str("3", "scheduler"), id)
		assert.Equal(t, want.latent, g["5"].ClassType, id)
		from, _ := linked(t, g, "3", "positive")
		assert.Equal(t, "6", from, id)

		tpl, _ := localcfg.TemplateByID(id)
		assert.Equal(t, want.negative, tpl.Model.Workflow.Has(localcfg.ParamNegativePrompt), id)
		assert.False(t, tpl.Model.ImageInputs(localcfg.KindComfyUI), "%s: text to image only", id)
	}

	z := graphOf(t, "txt2img-z-image-turbo")
	from, n := linked(t, z, "3", "model")
	assert.Equal(t, "ModelSamplingAuraFlow", n.ClassType, "node %s", from)
	assert.Equal(t, "3", string(n.Inputs["shift"]))
	_, n = linked(t, z, "3", "negative")
	assert.Equal(t, "ConditioningZeroOut", n.ClassType)
}

// Ming-Image samples without CFG: ModelSamplingFlux (which needs the size of the latent) feeds BasicGuider and BasicScheduler, and a
// request's width and height go to both nodes.
func TestMingImageTemplateSizesTheSamplingShiftWithTheLatent(t *testing.T) {
	const id = "txt2img-ming-image-design"
	g := graphOf(t, id)
	assert.Equal(t, `"qwen_image"`, string(g["11"].Inputs["type"]))
	assert.Equal(t, "12", string(g["62"].Inputs["steps"]))
	for _, to := range [][2]string{{"63", "model"}, {"62", "model"}} {
		from, n := linked(t, g, to[0], to[1])
		assert.Equal(t, "ModelSamplingFlux", n.ClassType, "node %s", from)
	}
	assert.Empty(t, idsOf(g, "KSampler"))

	tpl, ok := localcfg.TemplateByID(id)
	require.True(t, ok)
	w := tpl.Model.Workflow
	assert.False(t, w.Has(localcfg.ParamCFG))
	assert.False(t, w.Has(localcfg.ParamNegativePrompt))
	assert.Equal(t, 2, w.Count(localcfg.ParamWidth))
	assert.Equal(t, 2, w.Count(localcfg.ParamHeight))
}
