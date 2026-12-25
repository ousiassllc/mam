package artdirector_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/artdirector"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

func TestDesign_PromptsCarryTheTextConstraintsAndNoRequiredText(t *testing.T) {
	answer := `{"references":[
		{"kind":"product","name":"p","prompt":"A bottle, label 「ネムーバ」, price tag 1,980円."},
		{"kind":"keyframe","name":"","prompt":"A bedroom with the words \"今すぐ購入\"."}]}`

	plans, err := design(answer, artdirector.Input{Brief: domain.Brief{RequiredTexts: []textel.Required{{Role: textel.RolePrice, Text: "1,980円"}}}})

	require.NoError(t, err)
	require.Len(t, plans, 2)
	for _, p := range plans {
		assert.False(t, textel.HasCJK(p.Prompt), p.Prompt)
		assert.Contains(t, p.Prompt, textel.NoTextDirective)
	}
	assert.NotContains(t, plans[0].Prompt, textel.SafeAreaDirective)
	assert.Contains(t, plans[1].Prompt, textel.SafeAreaDirective, "the Keyframe is the first frame of the video")
}
