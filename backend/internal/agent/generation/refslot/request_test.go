package refslot_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/agent/artdirector"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refslot"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

// A local workflow with a reference mode drops the images Options.Refs does not describe, so every input is described (#1308).
func TestRequest_DescribesEveryInputForEachKindOfWorkflow(t *testing.T) {
	inputs := []modeladapter.Input{{Data: []byte("a")}, {Data: []byte("b")}}
	whole := localcfg.RefOption{Role: localcfg.RoleWhole}
	loose := localcfg.RefOption{Role: localcfg.RoleWhole, Strength: 0.5}
	for name, c := range map[string]struct {
		wf   *localcfg.Workflow
		kind domain.ReferenceKind
		want []localcfg.RefOption
	}{
		"cloud":                       {nil, domain.RefProduct, []localcfg.RefOption{whole, whole}},
		"local without mode":          {&localcfg.Workflow{}, domain.RefProduct, []localcfg.RefOption{whole, whole}},
		"edit":                        {&localcfg.Workflow{ReferenceMode: localcfg.ModeEdit}, domain.RefKeyframe, []localcfg.RefOption{whole, whole}},
		"ipadapter":                   {&localcfg.Workflow{ReferenceMode: localcfg.ModeIPAdapter}, domain.RefKeyframe, []localcfg.RefOption{whole, whole}},
		"img2img product":             {&localcfg.Workflow{ReferenceMode: localcfg.ModeImg2Img}, domain.RefProduct, []localcfg.RefOption{whole, whole}},
		"img2img keyframe":            {&localcfg.Workflow{ReferenceMode: localcfg.ModeImg2Img}, domain.RefKeyframe, []localcfg.RefOption{loose, loose}},
		"controlnet that draws edges": {&localcfg.Workflow{ReferenceMode: localcfg.ModeControlNet, ReferencePreprocess: "canny"}, domain.RefProduct, []localcfg.RefOption{whole, whole}},
		"controlnet of a pose map":    {&localcfg.Workflow{ReferenceMode: localcfg.ModeControlNet}, domain.RefProduct, nil},
	} {
		t.Run(name, func(t *testing.T) {
			req := refslot.Request(artdirector.Plan{Kind: c.kind, Prompt: "p"}, c.wf, "16:9", inputs)

			assert.Equal(t, inputs, req.Inputs)
			assert.Equal(t, c.want, req.Options.Refs)
		})
	}
}
