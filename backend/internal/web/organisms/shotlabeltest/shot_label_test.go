// Package shotlabeltest tests how the screens of organisms name a Shot.
package shotlabeltest_test

import (
	"bytes"
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/shotref"
	"github.com/ousiassllc/mam/backend/internal/web/organisms"
	"github.com/ousiassllc/mam/backend/internal/web/organisms/takecompare"
)

// The first Shot of each Scene has order 0: the screens that name a Shot say its Scene too, and the Branch of a Branch's Shot (#1314).
func TestShotsOfDifferentScenesAreNamedByTheirScene(t *testing.T) {
	render := func(c interface {
		Render(context.Context, io.Writer) error
	}) string {
		var b bytes.Buffer
		require.NoError(t, c.Render(context.Background(), &b))
		return b.String()
	}

	cost := render(organisms.CostSummaryPanel("p", domain.CostSummary{Scenes: []domain.SceneCost{
		{OrderIndex: 1, Shots: []domain.ShotCost{{Objective: "走る"}}},
		{OrderIndex: 2, Shots: []domain.ShotCost{{}}},
		{BranchID: "b", BranchName: "別の道", Shots: []domain.ShotCost{{}}},
	}}))
	for _, want := range []string{">Scene 2 · Shot 1: 走る<", ">Scene 3 · Shot 1<", ">別の道: Scene 1 · Shot 1<"} {
		assert.Contains(t, cost, want)
	}

	comparison := render(takecompare.Comparison(takecompare.Data{Shot: shotref.Ref{Scene: domain.Scene{OrderIndex: 2}}}))
	assert.Contains(t, comparison, ">Scene 3 · Shot 1 の Take 比較<")
}
