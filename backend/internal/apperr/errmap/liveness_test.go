package errmap_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/liveness"
	"github.com/ousiassllc/mam/backend/internal/apperr"
	"github.com/ousiassllc/mam/backend/internal/apperr/errmap"
)

func TestACutOffCloudJobSaysWhetherItStoppedMovingOrAnswering(t *testing.T) {
	wrap := func(cause error) error {
		return modeladapter.AfterSubmit(fmt.Errorf("%w: %w", modeladapter.ErrTimeout, cause))
	}
	for name, tc := range map[string]struct {
		err  error
		code apperr.Code
		says string
	}{
		"no progress": {wrap(&liveness.StuckError{After: time.Hour, State: "processing"}), apperr.CodeProviderStalled, "進まなかった"},
		"no answer":   {wrap(&liveness.SilentError{After: 15 * time.Minute}), apperr.CodeProviderSilent, "応答しなかった"},
	} {
		got := errmap.Explain(tc.err)
		assert.Equal(t, tc.code, got.Code, name)
		assert.Contains(t, got.View(apperr.LangJa).Cause, tc.says, name)
	}
}
