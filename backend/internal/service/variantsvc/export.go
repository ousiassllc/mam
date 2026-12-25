package variantsvc

import (
	"archive/zip"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/ousiassllc/mam/backend/internal/bundlezip"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/variantrepo"
)

// ExportReady exports the video of a submission-set pattern once its Project is READY. It does nothing for every other Project, and a
// failure is kept on the pattern instead of being tried again. A nil Service does nothing.
func (s *Service) ExportReady(ctx context.Context, projectID string) {
	if s == nil || s.d.Export == nil {
		return
	}
	v, _, err := s.repo.ByChild(ctx, projectID)
	if err != nil || !v.AutoExport || v.ExportError != "" {
		if err != nil && !errors.Is(err, repository.ErrNotFound) {
			s.d.Logger.Error("read the variant of a project failed", "project_id", projectID, "err", err)
		}
		return
	}
	p, err := s.projects.Get(ctx, projectID)
	if err != nil || p.State != domain.StateReady {
		return
	}
	err = s.d.Export(ctx, projectID)
	if err == nil || errors.Is(err, s.d.Busy) || ctx.Err() != nil {
		return
	}
	s.d.Logger.Error("export a variant failed", "project_id", projectID, "err", err)
	if err := s.repo.SetExportError(ctx, v.ID, err.Error()); err != nil {
		s.d.Logger.Error("record the export failure failed", "project_id", projectID, "err", err)
	}
}

// Thumbnail returns a JPEG of the first frame of the exported video of the pattern of the newest set.
func (s *Service) Thumbnail(ctx context.Context, projectID, variantID string) (string, error) {
	chosen, err := s.chosen(ctx, projectID, []string{variantID})
	if err != nil {
		return "", ErrNotFound
	}
	export, err := s.latestExport(ctx, chosen[0].ChildProjectID)
	if err != nil || export.ID == "" {
		return "", errors.Join(ErrNotFound, err)
	}
	return s.thumbnail(ctx, export)
}

func (s *Service) thumbnail(ctx context.Context, e domain.Export) (string, error) {
	if s.d.Media == nil || !s.d.Media.Available() || s.d.Previews == nil {
		return "", ErrUnavailable
	}
	src, err := s.file(e.FilePath)
	if err != nil {
		return "", err
	}
	dst := s.d.Previews.Path("variant-" + e.ID + ".jpg")
	if dst == "" {
		return "", ErrNotFound
	}
	err = s.d.Previews.Make(ctx, dst, 10*time.Minute, func(ctx context.Context) error { return s.d.Media.Thumbnail(ctx, src, dst, 0) })
	return dst, err
}

// file resolves a stored path inside the assets directory to a file that exists.
func (s *Service) file(rel string) (string, error) {
	if !filepath.IsLocal(filepath.FromSlash(rel)) {
		return "", ErrNotFound
	}
	abs := filepath.Join(s.d.AssetsDir, filepath.FromSlash(rel))
	if _, err := os.Stat(abs); err != nil {
		return "", ErrNotFound
	}
	return abs, nil
}

// SubmissionItem is what the ZIP holds of one pattern.
type SubmissionItem struct {
	Label     string `json:"label"`
	Angle     string `json:"angle"`
	Video     string `json:"video"`
	Thumbnail string `json:"thumbnail,omitempty"`
	Memo      string `json:"memo"`
}

// Submission is the ZIP of a submission set: per pattern <label>/video.<ext>, <label>/thumbnail.jpg and <label>/memo.md, and
// patterns.csv (UTF-8 with BOM) at the root.
type Submission struct {
	Name  string
	Items []SubmissionItem
	// Skipped are the labels of the chosen patterns that have no exported video yet.
	Skipped []string
	files   []zipFile
}

type zipFile struct {
	name string
	path string // a file to copy, or
	text string // the content itself
}

// ContentType of a Submission.
const ContentType = "application/zip"

// Submission collects the deliverables of the chosen patterns of the newest set.
func (s *Service) Submission(ctx context.Context, projectID string) (Submission, error) {
	set, err := s.repo.LatestSet(ctx, projectID)
	if errors.Is(err, repository.ErrNotFound) {
		return Submission{}, conflict("案がまだありません")
	}
	if err != nil {
		return Submission{}, err
	}
	out := Submission{Name: "mam-submission-" + set.CreatedAt.Format("20060102-150405") + ".zip"}
	var table strings.Builder
	table.WriteString("\ufeff")
	w := csv.NewWriter(&table)
	rows := [][]string{{"label", "angle", "hook", "intent", "title", "logline", "video", "thumbnail", "memo"}}
	for _, v := range set.Variants {
		if v.ChildProjectID == "" {
			continue
		}
		export, err := s.latestExport(ctx, v.ChildProjectID)
		if err != nil {
			return Submission{}, err
		}
		src, ferr := s.file(export.FilePath)
		if export.ID == "" || ferr != nil {
			out.Skipped = append(out.Skipped, v.Label())
			continue
		}
		item := SubmissionItem{Label: v.Label(), Angle: v.Angle, Video: path.Join(v.Label(), "video."+domain.ExportExtension(export.Codec)), Memo: path.Join(v.Label(), "memo.md")}
		out.files = append(out.files, zipFile{name: item.Video, path: src})
		thumb, err := s.thumbnail(ctx, export)
		switch {
		case err == nil:
			item.Thumbnail = path.Join(v.Label(), "thumbnail.jpg")
			out.files = append(out.files, zipFile{name: item.Thumbnail, path: thumb})
		case !errors.Is(err, ErrUnavailable):
			return Submission{}, fmt.Errorf("thumbnail of pattern %s: %w", v.Label(), err)
		}
		out.files = append(out.files, zipFile{name: item.Memo, text: memo(v)})
		out.Items = append(out.Items, item)
		row := []string{item.Label, v.Angle, v.Hook, v.Intent, v.Doc.Concept.Title, v.Doc.Concept.Logline, item.Video, item.Thumbnail, item.Memo}
		for i, cell := range row {
			if cell != "" && strings.ContainsRune("=+-@\t\r", rune(cell[0])) {
				row[i] = "'" + cell // a spreadsheet must not read the text of a model as a formula
			}
		}
		rows = append(rows, row)
	}
	if len(out.Items) == 0 {
		return Submission{}, conflict("書き出し済みの案がまだありません")
	}
	if err := w.WriteAll(rows); err != nil {
		return Submission{}, err
	}
	out.files = append(out.files, zipFile{name: "patterns.csv", text: table.String()})
	return out, nil
}

// Write streams the ZIP.
func (z Submission) Write(w io.Writer) error {
	zw := zip.NewWriter(w)
	now := time.Now()
	for _, f := range z.files {
		var r io.Reader = strings.NewReader(f.text)
		method := zip.Deflate
		var src *os.File
		if f.path != "" {
			var err error
			if src, err = os.Open(f.path); err != nil { // #nosec G304 -- resolved inside the assets / preview directory
				return err
			}
			r, method = src, zip.Store // videos and JPEGs do not shrink
		}
		err := bundlezip.WriteEntry(zw, f.name, method, now, r)
		if src != nil {
			err = errors.Join(err, src.Close())
		}
		if err != nil {
			return err
		}
	}
	return zw.Close()
}

// memo is the intent memo of a pattern: the angle, the hook and why.
func memo(v variantrepo.Variant) string {
	c := v.Doc.Concept
	var b strings.Builder
	fmt.Fprintf(&b, "# 案 %s: %s\n\n## 切り口\n%s\n\n## フック\n%s\n\n## 構成意図\n%s\n\n## コンセプト\n%s\n\n%s\n\n## 構成\n", v.Label(), c.Title, v.Angle, v.Hook, v.Intent, c.Logline, c.Concept)
	for i, beat := range c.Structure {
		fmt.Fprintf(&b, "%d. %s — %s\n", i+1, beat.Name, beat.Description)
	}
	b.WriteString("\n## 脚本\n")
	for i, sc := range v.Doc.Script.Scenes {
		fmt.Fprintf(&b, "%d. %s — %s\n", i+1, sc.Title, sc.Description)
		for _, line := range sc.Dialogue {
			fmt.Fprintf(&b, "   - %s\n", line)
		}
	}
	return b.String()
}
