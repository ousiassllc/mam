package domain

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// BranchPointType is what a Branch starts from (F-17, spec/spec.md §16). The values are the branch_point_type of the branch table.
type BranchPointType string

// Branch point types.
const (
	// BranchAtScene branches at the Scene of a Shot.
	BranchAtScene BranchPointType = "scene"
	// BranchAtShot branches after a Shot.
	BranchAtShot BranchPointType = "shot"
	// BranchAtFrame branches at a moment inside a Shot (Branch.PointOffsetSeconds).
	BranchAtFrame BranchPointType = "frame"
)

// BranchPointTypes lists the types in display order.
func BranchPointTypes() []BranchPointType {
	return []BranchPointType{BranchAtScene, BranchAtShot, BranchAtFrame}
}

// Valid reports whether t is a branch point type.
func (t BranchPointType) Valid() bool { return slices.Contains(BranchPointTypes(), t) }

// MaxBranchNameRunes bounds the name of a Branch.
const MaxBranchNameRunes = 100

// MaxBranchesPerRequest bounds how many Branches one direction ("別展開を3つ作って") creates.
const MaxBranchesPerRequest = 5

// Branch is a row of branch: another development of the story that starts at a Branch Point and keeps its own World State and derived tree of Scenes.
type Branch struct {
	ID        string
	ProjectID string
	// ParentID is the Branch the Branch Point lies in; "" when it lies in the trunk.
	ParentID  string
	PointType BranchPointType
	// PointSceneID is set for BranchAtScene, PointShotID for BranchAtShot and BranchAtFrame.
	PointSceneID string
	PointShotID  string
	// PointSceneNumber and PointShotNumber are the 1-based numbers of the Scene and the Shot of the
	// point in the series they lie in (PointShotNumber is 0 for BranchAtScene).
	PointSceneNumber, PointShotNumber int
	// PointOffsetSeconds is the position inside the Shot of a BranchAtFrame.
	PointOffsetSeconds float64
	Name               string
	// WorldStateVersionID is the world_state_version the Branch refers to: the Snapshot taken when
	// it was created, until the reference is updated.
	WorldStateVersionID string
	// WorldStateVersion is the number of that version in the Branch's own series (0 when none).
	WorldStateVersion int
	// Version is the number of the latest branch_version.
	Version   int
	CreatedAt time.Time
}

// BranchVersion is a row of branch_version: one state of the Branch itself.
type BranchVersion struct {
	ID                  string
	BranchID            string
	Number              int
	Name                string
	WorldStateVersionID string
	// WorldStateVersion is the number of the referenced world_state_version (0 when none).
	WorldStateVersion int
	CreatedAt         time.Time
}

// PointText says where the Branch starts, in the numbers of the series it hangs from ("Scene 2 / Shot 1 の後").
func (b Branch) PointText() string {
	switch b.PointType {
	case BranchAtScene:
		return fmt.Sprintf("Scene %d の頭", b.PointSceneNumber)
	case BranchAtFrame:
		return fmt.Sprintf("Scene %d / Shot %d の %.1f 秒", b.PointSceneNumber, b.PointShotNumber, b.PointOffsetSeconds)
	}
	return fmt.Sprintf("Scene %d / Shot %d の後", b.PointSceneNumber, b.PointShotNumber)
}

// CleanBranchName trims a Branch name and reports whether it is usable: not empty and at most MaxBranchNameRunes characters.
func CleanBranchName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	n := utf8.RuneCountInString(name)
	return name, n > 0 && n <= MaxBranchNameRunes
}

// TruncateBranchName shortens a name (a direction of the user or of the AI) to MaxBranchNameRunes.
func TruncateBranchName(name string) string {
	name = strings.TrimSpace(name)
	if r := []rune(name); len(r) > MaxBranchNameRunes {
		return string(r[:MaxBranchNameRunes])
	}
	return name
}

// Export codecs and the container each is written in.
const (
	CodecH264 = "h264"
	CodecH265 = "h265"
	CodecVP9  = "vp9"
)

// ExportCodecs lists the codecs an export can use.
func ExportCodecs() []string { return []string{CodecH264, CodecH265, CodecVP9} }

// ExportExtension is the file extension of the codec's container.
func ExportExtension(codec string) string {
	if codec == CodecVP9 {
		return "webm"
	}
	return "mp4"
}

// ExportAspectRatios lists the aspect ratios an export can use.
func ExportAspectRatios() []string { return []string{"16:9", "9:16", "1:1", "4:5"} }

// ExportResolutions lists the resolutions an export can use: the pixels of the short side.
func ExportResolutions() []string { return []string{"720p", "1080p", "1440p", "2160p"} }

// ExportOptions is what the user chooses for an export.
type ExportOptions struct {
	AspectRatio string
	Resolution  string
	Codec       string
}

// Size is the picture size of the options: the short side is the resolution and the long side
// follows the aspect ratio (1080p at 9:16 is 1080x1920), both even.
func (o ExportOptions) Size() (width, height int, err error) {
	w, h, ok := strings.Cut(o.AspectRatio, ":")
	rw, err1 := strconv.Atoi(w)
	rh, err2 := strconv.Atoi(h)
	if !ok || err1 != nil || err2 != nil || rw <= 0 || rh <= 0 {
		return 0, 0, fmt.Errorf("aspect ratio %q is not W:H", o.AspectRatio)
	}
	short := ResolutionHeight(o.Resolution)
	if short <= 0 {
		return 0, 0, fmt.Errorf("resolution %q is not like 1080p", o.Resolution)
	}
	long := int(math.Round(float64(short) * float64(max(rw, rh)) / float64(min(rw, rh))))
	long &^= 1
	if rw >= rh {
		return long, short, nil
	}
	return short, long, nil
}

// Export is one row of export: a video written to disk.
type Export struct {
	ID          string
	ProjectID   string
	BranchID    string // "" for an export of the trunk
	FilePath    string // relative to the assets directory
	Resolution  string
	AspectRatio string
	Codec       string
	ExportedAt  time.Time
}
