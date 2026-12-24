// Package shotref is a Shot with the place it has in the story, and the one way it is named to the user.
package shotref

import (
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

// Ref is a Shot with the Project and Scene it belongs to.
type Ref struct {
	Shot      domain.Shot
	ProjectID string
	// BranchName is the name of the Branch of the Scene ("" for the trunk).
	BranchName string
	Scene      domain.Scene
}

// Label names the Shot as the screens do, "Scene 2 · Shot 1": the order of a Shot alone counts within its Scene, so it does not tell Shots apart. The Scenes of a
// Branch count from 0 again, so the Shot of a Branch has the Branch name in front.
func (r Ref) Label() string {
	label := fmt.Sprintf("Scene %d · Shot %d", r.Scene.OrderIndex+1, r.Shot.OrderIndex+1)
	if r.BranchName != "" {
		return r.BranchName + ": " + label
	}
	return label
}
