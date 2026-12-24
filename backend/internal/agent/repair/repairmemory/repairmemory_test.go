package repairmemory_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/agent/repair/repairmemory"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

func issues(types ...string) []domain.JudgeIssue {
	var out []domain.JudgeIssue
	for _, t := range types {
		out = append(out, domain.JudgeIssue{Type: t, Severity: domain.SeverityHigh})
	}
	return out
}

func TestText_CountsPerIssueAndStrategyWhatWorkedAndWhatFailed(t *testing.T) {
	text := repairmemory.Text([]domain.RepairAttempt{
		{Action: domain.RepairPrompt, Instructions: []string{"slow_camera"}, Before: issues("camera_speed"), After: nil},
		{Action: domain.RepairPrompt, Instructions: []string{"steady_camera"}, Before: issues("camera_speed"), After: issues("camera_speed")},
		{Action: domain.RepairFullRetake, Before: issues("flicker"), After: issues("hands")},
		{Action: domain.RepairFullRetake, Before: []domain.JudgeIssue{{Type: "minor", Severity: domain.SeverityLow}}},
	})

	assert.Equal(t, "- camera_speed: prompt_repair fixed it 1 time(s), failed 1 time(s); worked with: slow_camera; did not work with: steady_camera\n"+
		"- flicker: full_retake fixed it 1 time(s), failed 0 time(s)\n", text)
	assert.Empty(t, repairmemory.Text(nil))
}
