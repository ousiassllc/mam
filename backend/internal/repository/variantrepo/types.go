package variantrepo

import (
	"time"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

// Bounds of how many patterns are proposed at once.
const (
	DefaultCount = 3
	MinCount     = 2
	MaxCount     = 5
)

// Pattern is one proposal: how it approaches the Brief and the Concept / Script written from that angle.
type Pattern struct {
	Angle  string           `json:"angle"`
	Hook   string           `json:"hook"`
	Intent string           `json:"intent"`
	Doc    domain.ScriptDoc `json:"doc"`
}

// Variant is a stored Pattern of a Set.
type Variant struct {
	ID       string
	SetID    string
	Position int
	Pattern
	// ChildProjectID is the Project that makes this pattern, "" until it is chosen for generation.
	ChildProjectID string
	// ConfirmedAt is when the generation was allowed to start (the estimate was confirmed, or it costs nothing); nil while the gate holds.
	ConfirmedAt *time.Time
	// AutoExport: the pattern is part of a submission set and is exported as soon as its Project is READY.
	AutoExport  bool
	ExportError string
}

// Label is the letter the pattern is called by: A, B, C ...
func (v Variant) Label() string { return "ABCDEFGHIJKLMNOPQRSTUVWXYZ"[v.Position : v.Position+1] }

// Set is the patterns proposed together for one source Project.
type Set struct {
	ID        string
	ProjectID string
	CreatedAt time.Time
	Variants  []Variant
}
