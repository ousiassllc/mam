package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// BranchService makes and shows Branches: other developments of the story that start at a Scene,
// Shot or Frame, each with its own World State and derived tree (F-17, UC-5). The chat thread is
// not split by Branch: a Project has one thread.
type BranchService struct {
	*core
	shots     *repository.GenerationRepository
	continues *ContinueService
	// brands are the Safety / Brand Constraints a Direction is checked against before anything is made.
	brands *repository.BrandRepository
}

// BranchInput is the request to branch at a Shot (POST /shots/:id/branch).
type BranchInput struct {
	// PointType is scene (the Scene of the Shot), shot (after the Shot) or frame; "" is shot.
	PointType domain.BranchPointType
	// OffsetSeconds is the position inside the Shot of a frame Branch Point, in seconds as typed.
	OffsetSeconds string
	// Name is the name of the Branch; "" numbers it ("Branch 2") or, with a Direction, names it after it.
	Name string
	// Direction, when set, has the AI plan and generate the first Shot of the Branch from it.
	Direction string
}

// BranchNode is a Branch of the tree with the numbers the user reads.
type BranchNode struct {
	domain.Branch
	Children []*BranchNode
}

// BranchTree is the Branch tree page: the Branches of the Project by where they hang, and the
// Shots a new Branch can start from.
type BranchTree struct {
	Project  domain.Project
	Roots    []*BranchNode
	Branches []domain.Branch
	Shots    []BranchShotOption
}

// BranchShotOption is a Shot a Branch can be made at, labelled by where it lies.
type BranchShotOption struct {
	ShotID string
	// Label is "Scene 2 · Shot 1", prefixed with the Branch name for the Shot of a Branch.
	Label string
}

// BranchShot is a Shot of the derived tree of a Branch; Scene is the 1-based number of its Scene.
type BranchShot struct {
	Shot  domain.Shot
	Scene int
}

// BranchDetail is the branch_page: the Branch, where it hangs, its own derived tree and its versions.
type BranchDetail struct {
	Project domain.Project
	Branch  domain.Branch
	// Parent is the Branch the Branch Point lies in; nil for the trunk.
	Parent *domain.Branch
	Scenes []domain.Scene
	// Shots are the Shots of the Branch's own Scenes in story order.
	Shots    []BranchShot
	Versions []domain.BranchVersion
	// LatestWorldVersion is the newest version of the Branch's own World State series: the versions
	// the Branch can refer to are 1 to LatestWorldVersion.
	LatestWorldVersion int
	// Started is true when the first Shot of the Branch is being generated.
	Started bool
}

// Tree returns the Branch tree of the Project.
func (s *BranchService) Tree(ctx context.Context, projectID string) (BranchTree, error) {
	project, err := s.getProject(ctx, projectID)
	if err != nil {
		return BranchTree{}, err
	}
	branches, err := s.branches.List(ctx, projectID)
	if err != nil {
		return BranchTree{}, err
	}
	shots, err := s.shots.ListAllShots(ctx, projectID)
	if err != nil {
		return BranchTree{}, err
	}
	tree := BranchTree{Project: project, Roots: buildTree(branches), Branches: branches}
	for _, sh := range shots {
		tree.Shots = append(tree.Shots, BranchShotOption{ShotID: sh.Shot.ID, Label: sh.Label()})
	}
	return tree, nil
}

// Detail returns the Branch page.
func (s *BranchService) Detail(ctx context.Context, branchID string) (BranchDetail, error) {
	branch, err := s.branches.Get(ctx, branchID)
	if err != nil {
		return BranchDetail{}, notFound(err)
	}
	return s.detail(ctx, branch)
}

func (s *BranchService) detail(ctx context.Context, branch domain.Branch) (BranchDetail, error) {
	project, err := s.getProject(ctx, branch.ProjectID)
	if err != nil {
		return BranchDetail{}, err
	}
	scenes, err := s.branches.Scenes(ctx, branch.ID)
	if err != nil {
		return BranchDetail{}, err
	}
	all, err := s.shots.ListAllShots(ctx, branch.ProjectID)
	if err != nil {
		return BranchDetail{}, err
	}
	versions, err := s.branches.Versions(ctx, branch.ID)
	if err != nil {
		return BranchDetail{}, err
	}
	latest, err := s.branches.LatestWorldVersion(ctx, branch.ID)
	if err != nil {
		return BranchDetail{}, err
	}
	d := BranchDetail{Project: project, Branch: branch, Scenes: scenes, Versions: versions, LatestWorldVersion: latest}
	for _, sh := range all {
		if sh.Scene.BranchID == branch.ID {
			d.Shots = append(d.Shots, BranchShot{Shot: sh.Shot, Scene: sh.Scene.OrderIndex + 1})
		}
	}
	if branch.ParentID != "" {
		parent, err := s.branches.Get(ctx, branch.ParentID)
		if err != nil {
			return BranchDetail{}, notFound(err)
		}
		d.Parent = &parent
	}
	return d, nil
}

// Create saves the Branch Point at the Shot and snapshots the World State there (POST /shots/:id/branch). With a Direction the AI also plans the
// first Shot of the Branch and starts generating it; a Direction needs generation to be configured (ErrUnavailable otherwise) and must not hold a
// forbidden expression of a LOCK Brand constraint (ErrBrandViolation), both before anything is made. An unknown Shot is ErrNotFound; an unusable
// type, offset or name is a ValidationError. An identical request still being served (a double click, a second tab) is ErrConflict, not a second Branch.
func (s *BranchService) Create(ctx context.Context, shotID string, in BranchInput) (BranchDetail, error) {
	key := fmt.Sprintf("branch\x00%s\x00%q", shotID, in) // answering also holds Shot IDs: the prefix keeps the keys apart
	if _, busy := s.answering.LoadOrStore(key, struct{}{}); busy {
		return BranchDetail{}, ErrConflict
	}
	defer s.answering.Delete(key)
	return s.create(ctx, shotID, in, false)
}

// create is Create; aiChoice has the AI plan and generate the first Shot even without a Direction (the development is left to it).
func (s *BranchService) create(ctx context.Context, shotID string, in BranchInput, aiChoice bool) (BranchDetail, error) {
	ref, err := s.shots.GetShot(ctx, shotID)
	if err != nil {
		return BranchDetail{}, notFound(err)
	}
	spec, err := s.newBranch(ctx, ref, in)
	if err != nil {
		return BranchDetail{}, err
	}
	direction := strings.TrimSpace(in.Direction)
	if utf8.RuneCountInString(direction) > domain.MaxInstructionRunes {
		return BranchDetail{}, invalid("direction", "%d 文字以内で入力してください", domain.MaxInstructionRunes)
	}
	generate := direction != "" || aiChoice
	if generate && !s.canContinue() {
		return BranchDetail{}, ErrUnavailable
	}
	if err := s.checkDirections(ctx, ref.ProjectID, direction); err != nil {
		return BranchDetail{}, err
	}
	branch, err := s.branches.Create(ctx, spec)
	if err != nil {
		return BranchDetail{}, notFound(err)
	}
	if generate {
		if err := s.continueBranch(ctx, ref, branch, direction); err != nil {
			return BranchDetail{}, err
		}
	}
	d, err := s.detail(ctx, branch)
	d.Started = generate // continueBranch started the first Shot
	return d, err
}

// newBranch validates the request and turns it into what the repository stores.
func (s *BranchService) newBranch(ctx context.Context, ref repository.ShotRef, in BranchInput) (repository.NewBranch, error) {
	typ := in.PointType
	if typ == "" {
		typ = domain.BranchAtShot
	}
	if !typ.Valid() {
		return repository.NewBranch{}, invalid("point_type", "分岐点の種類は scene / shot / frame のいずれかです")
	}
	spec := repository.NewBranch{ShotID: ref.Shot.ID, PointType: typ}
	if typ == domain.BranchAtFrame {
		offset, err := strconv.ParseFloat(strings.TrimSpace(in.OffsetSeconds), 64)
		if err != nil || math.IsNaN(offset) || math.IsInf(offset, 0) || offset < 0 || (ref.Shot.Duration > 0 && offset > ref.Shot.Duration) {
			return repository.NewBranch{}, invalid("offset_seconds", "分岐する位置を 0 秒以上、Shot の長さ以内の秒数で指定してください")
		}
		spec.OffsetSeconds = offset
	}
	name := strings.TrimSpace(in.Name)
	switch {
	case name != "":
		clean, ok := domain.CleanBranchName(name)
		if !ok {
			return repository.NewBranch{}, invalid("name", "Branch の名前は %d 文字以内で入力してください", domain.MaxBranchNameRunes)
		}
		spec.Name = clean
	case strings.TrimSpace(in.Direction) != "":
		spec.Name = domain.TruncateBranchName(in.Direction)
	default:
		existing, err := s.branches.List(ctx, ref.ProjectID)
		if err != nil {
			return repository.NewBranch{}, err
		}
		spec.Name = fmt.Sprintf("Branch %d", len(existing)+1)
	}
	return spec, nil
}

// canContinue reports whether the AI can plan and generate Shots (the Continue Agent and the
// generation queue are configured).
func (s *BranchService) canContinue() bool {
	return s.continues != nil && s.continues.agent != nil && s.continues.generation.gen != nil
}

// continueBranch has the AI plan the first Shot of the Branch from direction, adds it to the
// Branch's own tree (a Scene that inherits the Scene of the Branch Point unless the AI moves the
// story on) and starts generating it from the Branch's World State. When the Branch was made but
// this fails, the Branch stays and the error says so.
func (s *BranchService) continueBranch(ctx context.Context, ref repository.ShotRef, branch domain.Branch, direction string) error {
	// the story so far is the Branch's: the Shots up to its Branch Point, not the Shots of the series
	// that follow it (generation works from the same series); the Shot continued from lies in it too
	in, err := s.continues.branchInput(ctx, ref, branch.PointType, branch.ID)
	if err != nil {
		return err
	}
	plan, err := s.continues.agent.Plan(ctx, in, direction)
	if err != nil {
		return branchMadeError(aiError(err))
	}
	scene := domain.Scene{
		BranchID: branch.ID, Title: ref.Scene.Title, Location: ref.Scene.Location, Time: ref.Scene.Time, Objective: ref.Scene.Objective,
	}
	if plan.NewScene {
		scene.Title, scene.Location, scene.Time, scene.Objective = plan.Scene.Title, plan.Scene.Location, plan.Scene.Time, plan.Scene.Objective
	}
	shot, err := s.plans.AppendContinuation(ctx, ref.ProjectID, &scene, domain.Shot{Objective: plan.Shot.Objective, Duration: plan.Shot.DurationSeconds})
	if err != nil {
		return notFound(err)
	}
	if _, err := s.continues.generation.gen.StartByPolicy(ctx, shot.ID, direction, nil); err != nil {
		return branchMadeError(mapGenerationError(err))
	}
	s.recordIntervention(ctx, domain.Intervention{ShotID: shot.ID, Kind: domain.InterventionGenerate}) // the user asked for the Branch's first Shot
	return nil
}

// branchMadeError tells the user that the Branch exists although starting its first Shot failed.
func branchMadeError(err error) error {
	var ai *AIError
	if errors.As(err, &ai) {
		return &AIError{Reason: "Branch は作成しましたが、最初の Shot を計画できませんでした: " + ai.Reason, Err: ai.Err}
	}
	return err
}
