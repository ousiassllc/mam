package modelmanager

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/modelmgr/catalog"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/fetch"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/store"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/track"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/accesstoken"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/diskfile"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/hfguide"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/nodegate"
)

// LicenseRef names the license a user accepted: the ID and the version the screen showed.
type LicenseRef struct {
	ID      string `json:"id"`
	Version string `json:"version"`
}

// AcceptLicense records that the user accepted the license of the model (ID and version as in the catalog). The
// install of a model that requires consent refuses without it (ErrConsentRequired): the API enforces it, not only
// the screen. A new version of a license asks for a new acceptance.
func (s *Service) AcceptLicense(modelID string, ref LicenseRef) error {
	m, ok := s.cat.Model(modelID)
	if !ok {
		return ErrNotFound
	}
	if !s.allowed(m) {
		return ErrAdultNotConfirmed
	}
	if ref.ID != m.License.ID || ref.Version != m.License.Version {
		return invalid("同意するライセンスが違います（%s %s が必要です）", m.License.ID, m.License.Version)
	}
	return s.state.Update(func(st *store.State) {
		if st.Consents == nil {
			st.Consents = map[string]store.Consent{}
		}
		st.Consents[consentKey(m)] = store.Consent{Version: m.License.Version, AcceptedAt: s.Now().UTC()}
	})
}

// accepted reports whether the license of m was accepted in its current version.
func (s *Service) accepted(m catalog.Model) bool {
	c, ok := s.state.Get().Consents[consentKey(m)]
	return ok && c.Version == m.License.Version
}

// InstallModel downloads and installs a model of the catalog, as a job (JobStatus; resumable: an interrupted
// download continues from its .part file, and every file is checked against its pinned SHA-256). It refuses at
// once, before anything is downloaded: without the engine, when the license needs an acceptance that was not given
// (accept records one, with the ID and version the screen showed), when the disk lacks the room
// (*fetch.NoSpaceError), when the model file setting is pinned, and, for a model behind a Hugging Face login
// (RequiresHFToken), when no token is stored, the token is not accepted or the access was not granted (*InvalidError with the
// guidance of hfguide.go; only the first byte of a file is asked for). A model with files on Civitai is checked the same way
// (package civitai). The models of the install appear on the managed
// endpoint when the job succeeds.
func (s *Service) InstallModel(ctx context.Context, modelID string, accept *LicenseRef) (JobRef, error) {
	m, ok := s.cat.Model(modelID)
	if !ok {
		return JobRef{}, ErrNotFound
	}
	if !s.allowed(m) {
		return JobRef{}, ErrAdultNotConfirmed
	}
	if !s.bundled {
		return JobRef{}, ErrUnsupported
	}
	if !s.engine.Status().Installed {
		return JobRef{}, ErrEngineNotInstalled
	}
	if view, err := s.Models.View(); err != nil {
		return JobRef{}, err
	} else if view.Pinned {
		return JobRef{}, ErrPinned
	}
	if err := nodegate.Check(s.Nodes, m); err != nil { // a workflow of the model needs a custom node that is not installed
		return JobRef{}, err
	}
	if m.RequiresHFToken {
		if err := hfguide.RequireToken(s.hf); err != nil { // before the consent: nothing is recorded for a model that cannot be fetched
			return JobRef{}, err
		}
	}
	if err := s.Civitai.RequireToken(m); err != nil {
		return JobRef{}, err
	}
	if m.ConsentRequired {
		if accept != nil {
			if err := s.AcceptLicense(modelID, *accept); err != nil {
				return JobRef{}, err
			}
		}
		if !s.accepted(m) {
			return JobRef{}, ErrConsentRequired
		}
	}
	if v := s.view(m, s.state.Get()); v.State == ModelInstalled && len(v.MissingOptional) == 0 { // a model that lacks optional files may be installed again for them
		return JobRef{}, ErrAlreadyInstalled
	}
	if err := s.Layout.CheckWritable(); err != nil {
		return JobRef{}, err
	}
	if err := s.checkModelFiles(m); err != nil {
		return JobRef{}, err
	}
	if err := s.checkModelSpace(m); err != nil {
		return JobRef{}, userFacing(ctx, err)
	}
	if m.RequiresHFToken {
		if err := hfguide.CheckAccess(ctx, s.hf, m); err != nil {
			var refusal *InvalidError
			if errors.As(err, &refusal) {
				return JobRef{}, err
			}
			return JobRef{}, s.hfError(err)
		}
	}
	if err := s.Civitai.CheckAccess(ctx, m, s.Fetch, s.inPlace); err != nil {
		return JobRef{}, err
	}
	return s.enqueue(ctx, "model:"+m.ID, installPayload{Target: "model:" + m.ID})
}

// checkModelFiles refuses an install that would replace a file the user added from Hugging Face with a file of another SHA-256
// (a catalog file and an import can share models/<folder>/<name>). The same file is fine: it is recorded for both.
func (s *Service) checkModelFiles(m catalog.Model) error {
	for _, f := range m.Files {
		if um, ok := s.userModelAt(f.Path()); ok && (!strings.EqualFold(um.SHA256, f.SHA256) || um.Size != f.Size) {
			return invalid("%s には、Hugging Face から追加した別のファイルがあります。上書きしません。モデル管理でそのファイルを削除してから導入してください", f.Path())
		}
	}
	return nil
}

// userModelAt is the file the user added from Hugging Face at the relative path (compared without case).
func (s *Service) userModelAt(rel string) (store.UserModel, bool) {
	for _, um := range s.state.Get().UserModels {
		if strings.EqualFold(um.Path, rel) {
			return um, true
		}
	}
	return store.UserModel{}, false
}

// checkModelSpace is the refusal of an install that does not fit: what is not downloaded yet against the free space. Only the required files count: an
// optional file that does not fit is left out by the install, with a warning (runModelInstall).
func (s *Service) checkModelSpace(m catalog.Model) error {
	var need int64
	for _, f := range m.Files {
		dest := s.Layout.ModelPath(f.Path())
		if !f.Optional && !diskfile.IsThere(dest, f.Size) {
			need += f.Size - diskfile.PartSize(dest, f.Size)
		}
	}
	if have := s.free(s.Layout.DataDir()); need > 0 && uint64(need) > have {
		return &fetch.NoSpaceError{Need: uint64(need), Free: have, Path: s.Layout.DataDir()}
	}
	return nil
}

// runModelInstall downloads the files of the model one after the other, then records the model and registers its
// workflows. Progress is by bytes over the files that are not in place.
func (s *Service) runModelInstall(ctx context.Context, id string, set func(track.Update)) error {
	m, ok := s.cat.Model(id)
	if !ok {
		return fmt.Errorf("model %q is not in the catalog", id)
	}
	if !s.allowed(m) { // the gate was closed after the job was queued (or before a restart resumed it)
		return ErrAdultNotConfirmed
	}
	rels := make([]string, 0, len(m.Files))
	for _, f := range m.Files {
		rels = append(rels, f.Path())
	}
	defer s.lockDests(rels...)() // held until the record is written: an import of the same file waits and then sees it
	// The gate again: the wait for the lock lasts as long as another download, and the gate may have been closed meanwhile.
	if !s.allowed(m) {
		return ErrAdultNotConfirmed
	}
	if err := s.Layout.CheckWritable(); err != nil {
		return err
	}
	if err := s.checkModelFiles(m); err != nil { // again: an import may have written a file while this one waited
		return err
	}
	if err := s.checkModelSpace(m); err != nil {
		return err
	}
	var total, base int64
	for _, f := range m.Files {
		total += f.Size
	}
	opts := s.Fetch
	if opts.FreeBytes == nil {
		opts.FreeBytes = s.FreeBytes
	}
	opts.Token = s.hfToken().Value
	installed := make([]store.InstalledFile, 0, len(m.Files))
	var skipped []string // the optional files that could not be fetched
	var why string       // the guidance for one that Civitai refused for the token
	for i, f := range m.Files {
		dest := s.Layout.ModelPath(f.Path())
		label := fmt.Sprintf("%s（%d/%d）", f.Name, i+1, len(m.Files))
		opts.Progress = func(done, _ int64) {
			set(track.Update{
				Percent: int(float64(base+done) / float64(total) * 99), Phase: "download", Message: label,
				DoneBytes: base + done, TotalBytes: total,
			})
		}
		set(track.Update{Percent: int(float64(base) / float64(total) * 99), Phase: "download", Message: label, DoneBytes: base, TotalBytes: total})
		if err := s.fetchFile(ctx, dest, f, s.Civitai.Download(f.URL, opts)); err != nil {
			if f.Optional && ctx.Err() == nil { // the model works without it: leave it out of the record, keep going, and say so (#1025)
				s.Logger.Warn("optional model file not fetched", "model", id, "file", f.Path(), "err", err)
				skipped = append(skipped, f.Name)
				if msg, ok := s.Civitai.Denied(ctx, f.URL, err); ok {
					why = msg
				}
				base += f.Size
				continue
			}
			// only a model behind the login is guided to the token and the access; any other keeps the plain 401/403 message (userFacing)
			if msg, ok := hfguide.DownloadDenied(ctx, s.hf, f.URL, err); ok && m.RequiresHFToken {
				return &userError{msg, fmt.Errorf("%w: %w", errAccessDenied, err)}
			}
			if msg, ok := s.Civitai.Denied(ctx, f.URL, err); ok {
				return &userError{msg, fmt.Errorf("%w: %w", errAccessDenied, err)}
			}
			return err
		}
		installed = append(installed, store.InstalledFile{Path: f.Path(), SHA256: f.SHA256, Size: f.Size})
		base += f.Size
	}
	set(track.Update{Percent: 99, Phase: "register", Message: "モデルを登録しています", DoneBytes: total, TotalBytes: total})
	if err := s.registerWorkflows(ctx, m); err != nil {
		return err
	}
	names := make([]string, 0, len(m.Workflows))
	for _, w := range m.Workflows {
		names = append(names, w.Name)
	}
	if err := s.state.Update(func(st *store.State) {
		if st.Models == nil {
			st.Models = map[string]store.InstalledModel{}
		}
		st.Models[id] = store.InstalledModel{InstalledAt: s.Now().UTC(), Files: installed, Workflows: names, LicenseID: m.License.ID, Adult: m.Adult()}
	}); err != nil {
		return err
	}
	done := "導入しました"
	if len(skipped) > 0 { // a warning, not a failure: the model is installed without these (ModelView.PartialNote says which, and how to get them)
		done += "（任意のファイルを取得できなかったため、それを使う機能は使えません: " + strings.Join(skipped, "、") + "）" + why
	}
	set(track.Update{Percent: 100, Phase: "done", Message: done, DoneBytes: total, TotalBytes: total})
	return nil
}

// fetchFile makes dest the pinned file. A file that another installed model recorded with the same SHA-256 and
// that has the right size is trusted without hashing it again (a shared text encoder is several GB).
func (s *Service) fetchFile(ctx context.Context, dest string, f catalog.File, opts fetch.Options) error {
	if s.inPlace(f) {
		if opts.Progress != nil {
			opts.Progress(f.Size, f.Size)
		}
		return nil
	}
	err := fetch.Download(ctx, dest, fetch.Source{URL: f.URL, SHA256: f.SHA256, Size: f.Size}, opts)
	if err == nil || ctx.Err() != nil {
		return err
	}
	var he *fetch.HTTPError
	if errors.As(err, &he) && (he.Status == http.StatusNotFound || he.Status == http.StatusGone) {
		return sourceGone(f, he.Status, err)
	}
	return fmt.Errorf("%s: %w", f.Name, err)
}

// inPlace reports whether the file needs no download: it was recorded as verified and is still there at its size.
func (s *Service) inPlace(f catalog.File) bool {
	return s.recordedGood(f) && diskfile.IsThere(s.Layout.ModelPath(f.Path()), f.Size)
}

// recordedGood reports whether an installed model (or a user model) recorded the file as verified.
func (s *Service) recordedGood(f catalog.File) bool {
	sha, size, ok := s.recordedAt(f.Path())
	return ok && sha == f.SHA256 && size == f.Size
}

// hfToken is the optional Hugging Face token (credential provider "huggingface"). Only the gated models of the catalog
// (RequiresHFToken: LTX-2.5) and gated repositories of the import need it; it is sent as a bearer token to huggingface.co only, never
// to the CDN a download is redirected to.
func (s *Service) hfToken() accesstoken.Token {
	return accesstoken.Token{Keys: s.Keys, Provider: HuggingFaceProvider}
}

// SetHuggingFaceToken stores the Hugging Face token. Empty or malformed is *InvalidError.
func (s *Service) SetHuggingFaceToken(token string) error { return s.hfToken().Set(token) }

// ClearHuggingFaceToken removes the token; removing a missing one is not an error.
func (s *Service) ClearHuggingFaceToken() error { return s.hfToken().Clear() }

// HasHuggingFaceToken says whether a token is stored, without reading it or its hint (the model list asks on every render).
func (s *Service) HasHuggingFaceToken() (bool, error) { return s.hfToken().Has() }

// HuggingFaceTokenStatus says whether a token is stored and its last characters; it never returns the token.
func (s *Service) HuggingFaceTokenStatus() (configured bool, lastChars string, err error) {
	return s.hfToken().Status()
}
