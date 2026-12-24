package variants_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/web/organisms/variants"
)

func TestView_TheConfirmFormNamesOnlyThePatternsOfTheEstimate(t *testing.T) {
	var out strings.Builder
	require.NoError(t, variants.View(variants.Data{ProjectID: "p", Items: []variants.Item{{Label: "A"}}, Estimate: &variants.Estimate{
		Ready: true, Token: "tok",
		Lines: []variants.EstimateLine{{VariantID: "in", Label: "A", Planned: true, Included: true, USD: 1}, {VariantID: "out", Label: "B", Planned: true, USD: 1}},
	}}).Render(context.Background(), &out))

	assert.Contains(t, out.String(), `<input type="hidden" name="variant_id" value="in">`)
	assert.NotContains(t, out.String(), `<input type="hidden" name="variant_id" value="out">`)
}
