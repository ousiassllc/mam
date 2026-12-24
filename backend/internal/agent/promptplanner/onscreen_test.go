package promptplanner_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/promptplanner"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

func TestPlan_RequiredTextsNeverReachTheSpecAndAreNoLanguageError(t *testing.T) {
	f := &fakeLLM{answer: `{"shot_objective":"A bottle stands on a desk with the price \"1,980円\"",
		"product":{"id":"NEMUVA","label":"ネムーバ"},"camera":{"framing":"medium"},
		"acting":[{"time":"0.0-2.0","action":"今すぐ購入"},{"time":"2.0-4.0","action":"light moves"}],
		"constraints":["※個人の感想です","preserve_logo"]}`}
	in := input()
	in.Brief.RequiredTexts = []textel.Required{{Role: textel.RolePrice, Text: "1,980円"}, {Role: textel.RoleCTA, Text: "今すぐ購入"}}
	in.Brand = domain.BrandConstraints{{Type: domain.BrandDisclaimer, Level: domain.EnforceLock, Text: "※個人の感想です"}}

	spec, err := promptplanner.New(f).Plan(context.Background(), in)

	require.NoError(t, err)
	raw, err := json.Marshal(spec)
	require.NoError(t, err)
	assert.False(t, textel.HasCJK(string(raw)), string(raw))
	assert.Equal(t, []domain.ActingBeat{{Time: "2.0-4.0", Action: "light moves"}}, spec.Acting)
	assert.Equal(t, []string{"preserve_logo"}, spec.Constraints)
	assert.Contains(t, f.user, "価格: 1,980円", "the planner is told what editing lays over the video")
}
