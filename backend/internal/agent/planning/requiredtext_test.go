package planning_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/planning"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

func TestStoryboarder_PlacesOnlyTheTextsTheBriefRequires(t *testing.T) {
	answer := `{"scenes":[{"shots":[{"description":"商品","texts":[{"role":"price","text":"1,980円"},{"role":"cta","text":"勝手な文言"}]}]}]}`
	price := textel.Required{Role: textel.RolePrice, Text: "1,980円"}
	in := planning.BoardInput{Brief: brief(), Plan: domain.ScenePlan{Scenes: []domain.PlannedScene{{Shots: []domain.PlannedShot{{}}}}}}

	for _, tc := range []struct{ required, want []textel.Required }{
		{required: []textel.Required{price}, want: []textel.Required{price}},
		{required: nil, want: nil},
	} {
		in.Brief.RequiredTexts = tc.required
		f := &fakeLLM{answers: []string{answer}}

		board, err := planning.NewStoryboarder(f).Draw(context.Background(), in)

		require.NoError(t, err)
		assert.Equal(t, tc.want, board.Shots[0][0].Texts)
	}
}
