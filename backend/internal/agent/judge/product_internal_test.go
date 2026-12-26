package judge

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

func TestUserPrompt_AProductCommercialHasThePackageCheckedAndOthersDoNot(t *testing.T) {
	in := Input{Template: domain.TemplateProductCM, Spec: domain.ShotSpec{Product: &domain.SpecProduct{ID: "serum"}}}
	ask := func(in Input) string { return userPrompt(in, Clip{}, domain.JudgeMetrics{}) }

	assert.Contains(t, ask(in), "product_logo_deformation")
	in.Template = domain.TemplateDrama
	assert.NotContains(t, ask(in), "product_logo_deformation")
	in.Template, in.Spec.Product = domain.TemplateProductCM, nil
	assert.NotContains(t, ask(in), "product_logo_deformation", "a Shot without the product")
}
