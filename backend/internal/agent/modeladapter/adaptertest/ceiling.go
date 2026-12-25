// Package adaptertest has the helpers of the Model Adapter tests.
package adaptertest

import (
	"time"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

// ShortCeiling is for modeladapter.WithTimeLimit: a Policy cannot hold a ceiling under an hour, so a test runs the
// shortest one out in 10 ms.
func ShortCeiling(d time.Duration) time.Duration {
	if d == domain.MinGenerationSeconds*time.Second {
		return 10 * time.Millisecond
	}
	return d
}
