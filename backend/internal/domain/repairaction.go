package domain

// RepairAction is a repair strategy of the Repair / Retake Loop (spec/spec.md §13).
type RepairAction string

// Repair actions.
const (
	RepairPrompt              RepairAction = "prompt_repair"
	RepairPartialRegeneration RepairAction = "partial_regeneration"
	RepairFullRetake          RepairAction = "full_retake"
	RepairDifferentModel      RepairAction = "different_model"
	RepairReferenceReinforce  RepairAction = "reference_reinforcement"
	RepairReferenceRebuild    RepairAction = "reference_rebuild" // the Reference Pack is made again
	RepairEditLevel           RepairAction = "edit_level_repair"
)

// InstructionIncreaseFaceReference is the repair instruction that goes with face_identity_drift.
const InstructionIncreaseFaceReference = "increase_face_reference_strength"

// RepairActions lists every repair action.
func RepairActions() []RepairAction {
	return []RepairAction{
		RepairPrompt, RepairPartialRegeneration, RepairFullRetake, RepairDifferentModel, RepairReferenceReinforce, RepairReferenceRebuild, RepairEditLevel,
	}
}

// Valid reports whether a is a known repair action.
func (a RepairAction) Valid() bool {
	for _, v := range RepairActions() {
		if v == a {
			return true
		}
	}
	return false
}
