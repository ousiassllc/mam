package planning

import (
	"fmt"
	"math"
	"strconv"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/textutil"
)

// clipLimitText tells the Director the longest clip of the video model ("" when there is no limit).
func clipLimitText(longest float64) string {
	if longest <= 0 {
		return ""
	}
	return fmt.Sprintf("\n## 動画モデルの制約\n動画モデルが 1 回に作れるのは最長 %s 秒です。%s 秒を超える Shot は作らず、別のアクションや画角の Shot に分けてください。\n",
		strconv.FormatFloat(longest, 'f', -1, 64), strconv.FormatFloat(longest, 'f', -1, 64))
}

// splitLongShots divides every Shot longer than the model's longest clip into equal parts that fit it, since a model cannot be trusted
// to keep to the limit and a longer Shot would be cut short when it is generated. longest <= 0 is no limit.
func splitLongShots(plan *domain.ScenePlan, longest float64) {
	if longest <= 0 {
		return
	}
	for i := range plan.Scenes {
		shots := make([]domain.PlannedShot, 0, len(plan.Scenes[i].Shots))
		for _, sh := range plan.Scenes[i].Shots {
			n := int(math.Ceil(sh.DurationSeconds/longest - 1e-9))
			if n <= 1 {
				shots = append(shots, sh)
				continue
			}
			seconds := min(longest, math.Round(sh.DurationSeconds/float64(n)*10)/10)
			for k := range n {
				suffix := fmt.Sprintf("（%d/%d）", k+1, n)
				shots = append(shots, domain.PlannedShot{
					Objective:       textutil.TruncateRunes(sh.Objective, domain.MaxObjectiveRunes-len([]rune(suffix))) + suffix,
					DurationSeconds: seconds,
				})
			}
		}
		plan.Scenes[i].Shots = shots
	}
}
