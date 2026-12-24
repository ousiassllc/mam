// Package judgefeature is which of the optional abilities of the AI Video Judge and the Repair Agent a
// Project has switched on. Every one is off until the user switches it on: a Project without a setting
// behaves as before.
package judgefeature

// Features are the switches of one Project.
type Features struct {
	// AudioJudge makes the Judge evaluate the sound of a Take together with its picture.
	AudioJudge bool `json:"audio_judge"`
	// Replan proposes changes to the following Shots when an adopted Take changed what they build on.
	Replan bool `json:"replan"`
	// RepairMemory gives past repairs and their outcomes to the Prompt Planner and the Repair Agent.
	RepairMemory bool `json:"repair_memory"`
}
