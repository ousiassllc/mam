// Package variants draws the "複数案" page (Issue #1302, spec/spec.md §16.1): the plan variants of a Project side by side, the
// combined estimate and the submission set.
package variants

import (
	"fmt"
	"strconv"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/web/atoms"
	"github.com/ousiassllc/mam/backend/internal/web/paths"
)

// Data is the page: the patterns of the source Project and the estimate of those that wait for a confirmation (nil when none does).
type Data struct {
	ProjectID string
	// Busy is whether some pattern is still being worked on: the body reloads itself.
	Busy     bool
	Items    []Item
	Estimate *Estimate
}

// Item is one pattern as the page shows it.
type Item struct {
	VariantID, Label, Angle, Hook, Intent string
	Doc                                   domain.ScriptDoc
	Phase                                 Phase
	// ProjectID is the Project that makes it ("" while not chosen).
	ProjectID                                string
	Shots, ShotsDone, QueuedJobs, GPUWaiting int
	ExportID, ExportError                    string
	AutoExport                               bool
}

// Phase is where a pattern is (the values of Phase).
type Phase string

// Phases.
const (
	PhaseProposed   Phase = "proposed"
	PhasePlanning   Phase = "planning"
	PhaseEstimate   Phase = "awaiting_estimate"
	PhaseGenerating Phase = "generating"
	PhaseApproval   Phase = "awaiting_approval"
	PhaseStopped    Phase = "stopped"
	PhaseReady      Phase = "ready"
	PhaseExported   Phase = "exported"
)

// Estimate is the combined estimate of the patterns that wait for the confirmation.
type Estimate struct {
	Lines        []EstimateLine
	TotalUSD     float64
	Unknown      bool
	Ready        bool
	AvailableUSD *float64
	OverBudget   string
	Token        string
}

// EstimateLine is the estimate of one of them.
type EstimateLine struct {
	Label        string
	Planned      bool
	Shots, Takes int
	USD          float64
	Unknown      bool
}

func url(d Data, segments ...string) string {
	return paths.Project(d.ProjectID, append([]string{"variants"}, segments...)...)
}

func countOptions() []int { return []int{2, 3, 4, 5} }

func phaseBadge(p Phase) (atoms.BadgeTone, string) {
	switch p {
	case PhasePlanning:
		return atoms.BadgeInfo, "Scene / Shot を計画中"
	case PhaseEstimate:
		return atoms.BadgeWarn, "見積もりの確認待ち"
	case PhaseGenerating:
		return atoms.BadgeInfo, "生成中"
	case PhaseApproval:
		return atoms.BadgeWarn, "確認・相談への返事待ち"
	case PhaseStopped:
		return atoms.BadgeError, "止まっています（チャットを確認）"
	case PhaseReady:
		return atoms.BadgeOK, "完成（未書き出し）"
	case PhaseExported:
		return atoms.BadgeOK, "書き出し済み"
	}
	return atoms.BadgeNeutral, "未生成"
}

// progress says how far the pattern is and what it waits for.
func progress(i Item) string {
	if i.ProjectID == "" || i.Shots == 0 {
		return ""
	}
	s := fmt.Sprintf("Shot %d / %d 完了", i.ShotsDone, i.Shots)
	if i.GPUWaiting > 0 {
		s += "・GPU の順番待ち " + strconv.Itoa(i.GPUWaiting) + " Shot"
	}
	if i.QueuedJobs > 0 {
		s += "・ジョブの順番待ち " + strconv.Itoa(i.QueuedJobs) + " 件"
	}
	return s
}

func costText(usd float64, unknown bool) string {
	s := fmt.Sprintf("$%.2f", usd)
	if unknown {
		s += "（ほかに単価不明あり）"
	}
	return s
}

func lineText(l EstimateLine) string {
	if !l.Planned {
		return "案 " + l.Label + ": 計画中"
	}
	return fmt.Sprintf("案 %s: %d Shot / 最大 %d Take / %s", l.Label, l.Shots, l.Takes, costText(l.USD, l.Unknown))
}

func exported(d Data) bool {
	for _, i := range d.Items {
		if i.ExportID != "" {
			return true
		}
	}
	return false
}
