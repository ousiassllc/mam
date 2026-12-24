package templatestest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
)

// MiniMax H3 (#1307): every value of a generation reaches the node of the official Comfy workflow that reads it, the sound is made from the
// same latent as the picture, and Ref2VA reads its own diffusion model without the first/last frame LoRA.
func TestMiniMaxH3TemplatesPutTheValuesWhereTheModelReadsThem(t *testing.T) {
	for _, tc := range []struct {
		id               string
		first, last, ref bool
	}{
		{id: "txt2video-minimax-h3"},
		{id: "img2video-minimax-h3", first: true},
		{id: "flf2v-minimax-h3", first: true, last: true},
		{id: "ref2video-minimax-h3", ref: true},
	} {
		tpl, ok := localcfg.TemplateByID(tc.id)
		require.True(t, ok, tc.id)
		w, g := *tpl.Model.Workflow, graphOf(t, tc.id)
		to := map[localcfg.Param]localcfg.Assignment{}
		for _, a := range w.Assignments {
			to[a.Param] = a
		}

		cond := to[localcfg.ParamPrompt].Node
		assert.Equal(t, cond, to[localcfg.ParamFrames].Node, tc.id)
		assert.Equal(t, "length", to[localcfg.ParamFrames].Input, tc.id)
		assert.Equal(t, 120, w.Frames(5), tc.id+": the node itself rounds up to 17k+5 (124)")

		for param, input := range map[localcfg.Param]string{localcfg.ParamWidth: "width", localcfg.ParamHeight: "height"} {
			a := to[param]
			if a.Node != cond {
				from, _ := linked(t, g, cond, input)
				assert.Equal(t, a.Node, from, tc.id+" "+input)
			}
		}
		for param, frame := range map[localcfg.Param]struct {
			want  bool
			input string
		}{localcfg.ParamFirstFrame: {tc.first, "first_frame"}, localcfg.ParamLastFrame: {tc.last, "last_frame"}} {
			require.Equal(t, frame.want, w.Has(param), tc.id+" "+frame.input)
			if !frame.want {
				assert.NotContains(t, g[cond].Inputs, frame.input, tc.id)
				continue
			}
			resize, _ := linked(t, g, cond, frame.input)
			load, _ := linked(t, g, resize, "input")
			assert.Equal(t, to[param].Node, load, tc.id+" "+frame.input)
		}

		unet := g[idsOf(g, "UNETLoader")[0]]
		if tc.ref {
			assert.Equal(t, "MiniMaxH3ReferenceToVideo", g[cond].ClassType, tc.id)
			from, _ := linked(t, g, cond, "ref_images.ref_image_0")
			assert.Equal(t, to[localcfg.ParamReferenceImage].Node, from, tc.id)
			assert.Contains(t, string(unet.Inputs["unet_name"]), "ref2va", tc.id)
			assert.Empty(t, idsOf(g, "LoraLoaderModelOnly"), tc.id)
		} else {
			assert.Equal(t, "MiniMaxH3ImageToVideo", g[cond].ClassType, tc.id)
			assert.False(t, w.Has(localcfg.ParamReferenceImage), tc.id)
			assert.Contains(t, string(unet.Inputs["unet_name"]), "fl2va", tc.id)
			assert.Len(t, idsOf(g, "LoraLoaderModelOnly"), 1, tc.id)
		}

		video, _ := linked(t, g, idsOf(g, "VAEDecode")[0], "samples")
		audio, _ := linked(t, g, idsOf(g, "VAEDecodeAudio")[0], "samples")
		assert.Equal(t, video, audio, tc.id)
		sound, _ := linked(t, g, idsOf(g, "CreateVideo")[0], "audio")
		assert.Equal(t, idsOf(g, "VAEDecodeAudio")[0], sound, tc.id)

		caps, ok := tpl.Model.VideoCaps()
		require.True(t, ok, tc.id)
		assert.True(t, caps.NativeAudio, tc.id)
	}
}
