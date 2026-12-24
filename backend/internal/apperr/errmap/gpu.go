package errmap

import (
	"errors"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/apperr"
	"github.com/ousiassllc/mam/backend/internal/gpugate"
)

// gpuFailure is a failure of this PC's GPU work: a local generation that timed out, a ComfyUI that stopped answering, or a local LLM
// that kept the GPU.
func gpuFailure(err error) *apperr.Error {
	var (
		silent *localcfg.UnresponsiveError
		held   *gpugate.ReleaseError
		te     *localcfg.TimeoutError
	)
	switch {
	case errors.As(err, &te):
		return localTimeout(te)
	case errors.As(err, &silent):
		token, n := duration(silent.After)
		return apperr.New(apperr.CodeUnresponsive).With("after", token).With("n", n)
	case errors.As(err, &held):
		return apperr.New(apperr.CodeGPUNotFreed).With("service", held.Label)
	}
	return nil
}
