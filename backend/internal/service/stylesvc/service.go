// Package stylesvc is the Style Preset of a Project: the settings screen, the MCP tools and the Rough Cut go through
// this one Service.
package stylesvc

import (
	"context"
	"errors"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/domain/stylepreset"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/stylerepo"
	"github.com/ousiassllc/mam/backend/internal/service/editplace"
)

var (
	// ErrNotFound means the Project does not exist.
	ErrNotFound = errors.New("stylesvc: not found")
	// ErrInvalidPreset means the value is not one of stylepreset.Settings.
	ErrInvalidPreset = errors.New("演出プリセットの指定が正しくありません")
)

// Service reads, changes and applies the Style Preset setting.
type Service struct {
	repo     *stylerepo.Repository
	editors  *repository.EditorRepository
	announce func(ctx context.Context, projectID, content string)
}

// New returns a Service over db; announce records a change in the thread of the Project (nil when the Service only
// reads).
func New(db *repository.DB, announce func(ctx context.Context, projectID, content string)) *Service {
	return &Service{repo: stylerepo.New(db), editors: repository.NewEditorRepository(db), announce: announce}
}

// View is the setting of a Project and the preset it stands for now.
type View struct {
	ProjectID string
	Setting   stylepreset.Setting
	// Preset is what the next Rough Cut applies; nil when the setting is unspecified.
	Preset *stylepreset.Preset
}

// Get returns the setting of the Project.
func (s *Service) Get(ctx context.Context, projectID string) (View, error) {
	stored, err := s.repo.Get(ctx, projectID)
	if err != nil {
		return View{}, notFound(err)
	}
	v := View{ProjectID: projectID, Setting: stored.Preset}
	if p, ok := stylepreset.Resolve(stored.Preset, string(stored.Template), stored.Mood); ok {
		v.Preset = &p
	}
	return v, nil
}

// Set changes the setting; it applies from the next Rough Cut on. The change is recorded in the thread.
func (s *Service) Set(ctx context.Context, projectID string, setting stylepreset.Setting) (View, error) {
	if !setting.Valid() {
		return View{}, ErrInvalidPreset
	}
	if err := s.repo.Set(ctx, projectID, setting); err != nil {
		return View{}, notFound(err)
	}
	v, err := s.Get(ctx, projectID)
	if err != nil {
		return View{}, err
	}
	name := setting.Label()
	if setting == stylepreset.Auto && v.Preset != nil {
		name += "（いまは" + v.Preset.Name.Label() + "）"
	}
	s.announce(ctx, projectID, fmt.Sprintf("演出プリセットを%sにしました。次に作る Rough Cut から反映します。", name))
	return v, nil
}

// Recut is what a Rough Cut of the trunk or of the Branch takes from the setting.
func (s *Service) Recut(ctx context.Context, projectID, branchID string) (editplace.Style, error) {
	v, err := s.Get(ctx, projectID)
	if err != nil || v.Preset == nil {
		return editplace.Style{}, err
	}
	prev, err := s.editors.LatestEditTimeline(ctx, projectID, branchID)
	if err != nil && !errors.Is(err, repository.ErrNotFound) {
		return editplace.Style{}, err
	}
	return editplace.Style{Preset: v.Preset, Previous: prev.Timeline}, nil
}

func notFound(err error) error {
	if errors.Is(err, repository.ErrNotFound) {
		return ErrNotFound
	}
	return err
}
