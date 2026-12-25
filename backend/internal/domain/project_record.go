package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

// Project is one video production and its single chat thread (F-25, F-30).
type Project struct {
	ID                string
	Name              string // derived, see ProjectName
	State             ProjectState
	Mode              Mode
	ConfirmationLevel ConfirmationLevel
	// CustomCheckpoints is the selection used when ConfirmationLevel is CUSTOM CHECK.
	CustomCheckpoints  []Checkpoint
	ProductionTemplate ProductionTemplate
	QualityPolicy      QualityPolicy
	// SeriesID and EpisodeNumber place the Project in a Series (F-29); "" and 0 for a single Project.
	SeriesID      string
	EpisodeNumber int
	CreatedAt     time.Time
}

// UntitledProject is the display name of a Project with neither Subject nor first message.
const UntitledProject = "無題のプロジェクト"

const projectNameMaxRunes = 40

// ProjectName derives the display name (the schema stores none): the Brief Subject,
// otherwise the first user message, truncated to one line.
func ProjectName(subject, firstMessage string) string {
	for _, s := range []string{subject, firstMessage} {
		s = strings.Join(strings.Fields(s), " ")
		if s == "" {
			continue
		}
		if utf8.RuneCountInString(s) > projectNameMaxRunes {
			return string([]rune(s)[:projectNameMaxRunes]) + "…"
		}
		return s
	}
	return UntitledProject
}

// FinalQCVerdict is the result of Final QC.
type FinalQCVerdict string

// Final QC verdicts.
const (
	FinalQCPass FinalQCVerdict = "pass"
	FinalQCFail FinalQCVerdict = "fail"
)

// QCFinding is one finding of Final QC. Stage is where the Project goes back to: StateEditing or
// StateAudio. An Advisory finding (a broken Advisory Brand constraint) is a warning: it does not
// fail Final QC.
type QCFinding struct {
	Check    string       `json:"check"`
	Message  string       `json:"message"`
	Stage    ProjectState `json:"stage"`
	Advisory bool         `json:"advisory,omitempty"`
}

// FinalQCResult is one row of final_qc_result.
type FinalQCResult struct {
	ID                     string
	ProjectID              string
	AudioTimelineVersionID string
	Verdict                FinalQCVerdict
	Findings               []QCFinding
	CreatedAt              time.Time
}
