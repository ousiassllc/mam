package errmap

import (
	"errors"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/liveness"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/apperr"
	"github.com/ousiassllc/mam/backend/internal/gpugate"
)

// gpuFailure is a generation that was cut off (a local one that timed out or stopped answering, a cloud one that stopped moving or
// answering), or a local LLM that kept the GPU.
func gpuFailure(err error) *apperr.Error {
	var (
		silent *localcfg.UnresponsiveError
		held   *gpugate.ReleaseError
		busy   *gpugate.StuckError
		te     *localcfg.TimeoutError
		stuck  *liveness.StuckError
		quiet  *liveness.SilentError
	)
	switch {
	case errors.As(err, &stuck):
		token, n := duration(stuck.After)
		return apperr.New(apperr.CodeProviderStalled).With("after", token).With("n", n)
	case errors.As(err, &quiet) && !errors.As(err, &te): // a registered endpoint says its own
		token, n := duration(quiet.After)
		return apperr.New(apperr.CodeProviderSilent).With("after", token).With("n", n)
	case errors.As(err, &te):
		return localTimeout(te)
	case errors.As(err, &silent):
		token, n := duration(silent.After)
		return apperr.New(apperr.CodeUnresponsive).With("after", token).With("n", n)
	case errors.As(err, &held):
		return apperr.New(apperr.CodeGPUNotFreed).With("service", held.Label)
	case errors.As(err, &busy):
		return apperr.New(apperr.CodeGPUStuck).With("service", busy.Endpoint)
	}
	return nil
}
