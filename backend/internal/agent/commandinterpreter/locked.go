package commandinterpreter

import (
	"maps"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

// LockedByAll lists the LOCKed parameters that the regenerations of ops change once the ops' own
// settings are applied to locks, which is not modified.
func LockedByAll(locks domain.ParameterLocks, ops []Operation) []domain.LockParameter {
	effective := domain.ParameterLocks{}
	maps.Copy(effective, locks)
	for _, op := range ops {
		if op.Type == OpSetLock && op.Parameter.ValidForShot() {
			effective[op.Parameter] = domain.LockSetting{Mode: op.Mode}
		}
	}
	var hit []domain.LockParameter
	for _, op := range ops {
		if op.Regenerates() {
			hit = append(hit, LockedBy(effective, op)...)
		}
	}
	return hit
}

// LockedBy lists the LOCKed parameters that the regeneration of op changes: the parameter of each
// changed part, and Prompt, which covers the whole spec.
func LockedBy(locks domain.ParameterLocks, op Operation) []domain.LockParameter {
	var hit []domain.LockParameter
	for _, part := range op.Changes {
		if p, ok := part.Parameter(); ok && locks.Locked(p) {
			hit = append(hit, p)
		}
	}
	if locks.Locked(domain.ParamPrompt) && !slices.Contains(hit, domain.ParamPrompt) {
		hit = append(hit, domain.ParamPrompt)
	}
	return hit
}
