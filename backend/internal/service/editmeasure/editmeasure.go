// Package editmeasure measures the Takes of the clips of an Edit Timeline for the Editor Judge. It is a package of its own
// because service is at its size limit.
package editmeasure

import (
	"context"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/media/measure"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// Takes reads Takes (*repository.TakeRepository).
type Takes interface {
	GetMany(ctx context.Context, takeIDs []string) (map[string]repository.TakeDetail, error)
}

// Clips measures the used range of every clip, by Shot ID. path resolves the stored path of a Take ("" for one that is not
// to be read). What cannot be measured is not there: the Editor Judge works without it.
func Clips(ctx context.Context, tools *media.Tools, takes Takes, path func(string) string, tl domain.EditTimeline) map[string]editfx.Measure {
	if !tools.Available() {
		return nil
	}
	details, err := takes.GetMany(ctx, tl.TakeIDs())
	if err != nil {
		return nil
	}
	out := map[string]editfx.Measure{}
	for _, c := range tl.Clips {
		file := path(details[c.TakeID].FilePath)
		if file == "" {
			continue
		}
		m, ok := measure.Range(ctx, tools, file, c.In, c.Out)
		if !ok {
			continue
		}
		// Two clips of one Shot share the entry: it says only what holds for both, so that neither is changed for the other.
		if other, seen := out[c.ShotID]; seen {
			m.Motion = max(m.Motion, other.Motion)
			if m.Bars != other.Bars {
				m.Bars = editfx.Crop{}
			}
		}
		out[c.ShotID] = m
	}
	return out
}
