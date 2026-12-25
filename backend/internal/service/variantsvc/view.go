package variantsvc

import (
	"context"
	"errors"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/gpugate"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/genapprovalrepo"
	"github.com/ousiassllc/mam/backend/internal/repository/variantrepo"
)

// Phase is where a pattern is.
type Phase string

// Phases.
const (
	PhaseProposed   Phase = "proposed"          // not chosen: nothing of it is made
	PhasePlanning   Phase = "planning"          // its Scene / Shot plan is being made
	PhaseEstimate   Phase = "awaiting_estimate" // waits for the combined estimate to be confirmed
	PhaseGenerating Phase = "generating"        // generating and editing
	PhaseApproval   Phase = "awaiting_approval" // an approval or escalation card waits in its thread
	PhaseStopped    Phase = "stopped"           // a start was refused or failed: see its thread
	PhaseReady      Phase = "ready"             // passed Final QC, not exported
	PhaseExported   Phase = "exported"          // the video is there
)

// Item is one pattern with where it is and what it made.
type Item struct {
	VariantID string           `json:"variant_id"`
	Label     string           `json:"label"`
	Angle     string           `json:"angle"`
	Hook      string           `json:"hook"`
	Intent    string           `json:"intent"`
	Doc       domain.ScriptDoc `json:"doc"`
	Phase     Phase            `json:"phase"`
	// ProjectID is the Project that makes it ("" while not chosen).
	ProjectID string `json:"project_id,omitempty"`
	Shots     int    `json:"shots,omitempty"`
	ShotsDone int    `json:"shots_done,omitempty"`
	// QueuedJobs wait for a worker; GPUWaiting are Shots whose generation waits for the GPU of this PC.
	QueuedJobs  int    `json:"queued_jobs,omitempty"`
	GPUWaiting  int    `json:"gpu_waiting,omitempty"`
	ExportID    string `json:"export_id,omitempty"`
	AutoExport  bool   `json:"auto_export,omitempty"`
	ExportError string `json:"export_error,omitempty"`
}

// View is the newest set of a Project, side by side.
type View struct {
	ProjectID   string `json:"project_id"`
	ProjectName string `json:"project_name"`
	SetID       string `json:"set_id,omitempty"`
	Items       []Item `json:"items"`
}

// Busy reports whether some pattern is still being worked on.
func (v View) Busy() bool {
	for _, i := range v.Items {
		exporting := i.Phase == PhaseReady && i.AutoExport && i.ExportError == ""
		if i.Phase == PhasePlanning || i.Phase == PhaseGenerating || exporting {
			return true
		}
	}
	return false
}

// Source returns the Project whose set holds the pattern made by projectID ("" when it is no variant).
func (s *Service) Source(ctx context.Context, projectID string) (string, error) {
	_, source, err := s.repo.ByChild(ctx, projectID)
	if errors.Is(err, repository.ErrNotFound) {
		return "", nil
	}
	return source, err
}

// View is the newest set of the Project with the state of each pattern; an empty Items when none was proposed. Asked of a variant
// Project, it is the view of its source.
func (s *Service) View(ctx context.Context, projectID string) (View, error) {
	source, err := s.Source(ctx, projectID)
	if err != nil {
		return View{}, err
	}
	if source != "" {
		projectID = source
	}
	p, err := s.project(ctx, projectID)
	if err != nil {
		return View{}, err
	}
	view := View{ProjectID: p.ID, ProjectName: p.Name, Items: []Item{}}
	set, err := s.repo.LatestSet(ctx, projectID)
	if errors.Is(err, repository.ErrNotFound) {
		return view, nil
	}
	if err != nil {
		return View{}, err
	}
	view.SetID = set.ID
	for _, v := range set.Variants {
		item, err := s.item(ctx, v)
		if err != nil {
			return View{}, err
		}
		view.Items = append(view.Items, item)
	}
	return view, nil
}

func (s *Service) item(ctx context.Context, v variantrepo.Variant) (Item, error) {
	item := Item{
		VariantID: v.ID, Label: v.Label(), Angle: v.Angle, Hook: v.Hook, Intent: v.Intent, Doc: v.Doc, Phase: PhaseProposed,
		ProjectID: v.ChildProjectID, AutoExport: v.AutoExport, ExportError: v.ExportError,
	}
	if v.ChildProjectID == "" {
		return item, nil
	}
	p, err := s.project(ctx, v.ChildProjectID)
	if err != nil {
		return Item{}, err
	}
	scenes, err := s.plans.ListScenes(ctx, p.ID)
	if err != nil {
		return Item{}, err
	}
	launches, err := s.launches.Launches(ctx, p.ID)
	if err != nil {
		return Item{}, err
	}
	stopped, err := s.progress(ctx, &item, scenes, launches)
	if err != nil {
		return Item{}, err
	}
	export, err := s.latestExport(ctx, p.ID)
	if err != nil {
		return Item{}, err
	}
	item.ExportID = export.ID
	switch {
	case export.ID != "" && p.State == domain.StateExported:
		item.Phase = PhaseExported
	case p.State == domain.StateReady:
		item.Phase = PhaseReady
	case p.State == domain.StateAwaitingApproval:
		item.Phase = PhaseApproval
	case len(scenes) == 0 && s.d.Planning != nil && !s.d.Planning(p.ID):
		item.Phase = PhaseStopped // the planning failed: the thread says why, and choosing the pattern again retries it
	case len(scenes) == 0:
		item.Phase = PhasePlanning
	case v.ConfirmedAt == nil:
		item.Phase = PhaseEstimate
	case stopped:
		item.Phase = PhaseStopped
	default:
		item.Phase = PhaseGenerating
	}
	return item, nil
}

// progress counts the Shots, the finished ones and what waits, into item. It reports whether a Shot without a Selected Take is stuck:
// its start was refused or failed, or the job it started failed (a cancelled job is a failed one). Nothing starts it again by itself,
// and such a failure leaves the Shot PLANNING: in any other state the user started it again and the old launch says nothing.
func (s *Service) progress(ctx context.Context, item *Item, scenes []domain.Scene, launches map[string]map[genapprovalrepo.Stage]genapprovalrepo.Launch) (bool, error) {
	var jobIDs, unfinished []string // unfinished: the jobs of the Shots without a Selected Take
	stopped := false
	for _, scene := range scenes {
		shots, err := s.plans.ListShots(ctx, scene.ID)
		if err != nil {
			return false, err
		}
		for _, shot := range shots {
			item.Shots++
			if shot.SelectedTakeID != "" {
				item.ShotsDone++
			}
			if gpugate.Default.Waiting(shot.ID) {
				item.GPUWaiting++
			}
			for _, l := range launches[shot.ID] {
				jobIDs = append(jobIDs, l.JobID)
				if shot.SelectedTakeID == "" && shot.State == domain.ShotPlanning {
					unfinished = append(unfinished, l.JobID)
					stopped = stopped || l.Outcome != genapprovalrepo.OutcomeStarted
				}
			}
		}
	}
	jobs, err := s.jobs.ListByIDs(ctx, jobIDs)
	if err != nil {
		return false, err
	}
	for _, j := range jobs {
		if j.Status == domain.JobQueued {
			item.QueuedJobs++
		}
	}
	for _, id := range unfinished {
		stopped = stopped || jobs[id].Status == domain.JobFailed
	}
	return stopped, nil
}

// latestExport is the newest export of the trunk (the zero value when there is none).
func (s *Service) latestExport(ctx context.Context, projectID string) (domain.Export, error) {
	all, err := s.editors.ListExports(ctx, projectID)
	if err != nil {
		return domain.Export{}, err
	}
	for _, e := range all {
		if e.BranchID == "" {
			return e, nil
		}
	}
	return domain.Export{}, nil
}
