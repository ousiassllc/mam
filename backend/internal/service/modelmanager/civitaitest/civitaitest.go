// Package civitaitest is a fake of Civitai for the tests of the model manager, its screen and its MCP tools: civitai.com's download
// API and the storage hosts it redirects to, served by one TLS server that the client of the downloads is made to dial for every
// host. The URLs, the host rules and the redirect rules are those of production.
package civitaitest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/domain/modellicense"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/catalog"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/fetch"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/mmtest"
)

// The model that WithModel adds (one checkpoint fetched from Civitai; its license needs the consent).
const (
	ModelID   = "m-civitai"
	FileURL   = "https://civitai.com/api/download/models/3188234?fileId=3080073"
	filePath  = "/api/download/models/3188234"
	extraURL  = "https://civitai.com/api/download/models/3188235?fileId=3080074"
	extraPath = "/api/download/models/3188235"
)

// Token is the bearer token the fake accepts.
const Token = "civitaitesttoken0123456789abcdef"

// File is the file of the model.
var File = mmtest.File{Folder: "checkpoints", Name: "cv.safetensors", Body: bytes.Repeat([]byte("C"), 200_000)}

// Extra is the optional file of the model, there when Server.WithExtra is set.
var Extra = mmtest.File{Folder: "vae", Name: "cv-extra.safetensors", Body: bytes.Repeat([]byte("E"), 1_000)}

// License is the license of the model (what an acceptance carries).
var License = modelmanager.LicenseRef{ID: "civitai-license", Version: "1"}

// Request is a request the fake got.
type Request struct {
	Host, Path, Query, Auth, Range string
}

// Server is the fake. The fields are set before the requests they change.
type Server struct {
	// LoginRequired: the creator gives the file to signed-in users only.
	LoginRequired atomic.Bool
	// Status, when not 0, is the answer of the download API to every request.
	Status atomic.Int32
	// DenyDownload answers 401 to a download, but not to the check of the first byte.
	DenyDownload atomic.Bool
	// CDN is the host the download API redirects to (default b2.civitai.com).
	CDN string
	// WithExtra adds Extra to the model (read by WithModel); ExtraNeedsLogin gives it to signed-in users only.
	WithExtra       bool
	ExtraNeedsLogin atomic.Bool
	// Body is what the storage host serves for File (default File.Body).
	Body []byte

	srv  *httptest.Server
	mu   sync.Mutex
	seen []Request
}

// New starts the fake.
func New(t *testing.T) *Server {
	t.Helper()
	s := &Server{CDN: "b2.civitai.com", Body: File.Body}
	s.srv = httptest.NewTLSServer(http.HandlerFunc(s.serve))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	q := Request{Host: r.Host, Path: r.URL.Path, Query: r.URL.RawQuery, Auth: r.Header.Get("Authorization"), Range: r.Header.Get("Range")}
	s.mu.Lock()
	s.seen = append(s.seen, q)
	s.mu.Unlock()
	if r.Host != "civitai.com" {
		body := s.Body
		if r.URL.Path == "/model/"+Extra.Name {
			body = Extra.Body
		}
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
		return
	}
	switch {
	case s.Status.Load() != 0:
		w.WriteHeader(int(s.Status.Load()))
	case r.URL.Path == extraPath && s.ExtraNeedsLogin.Load() && q.Auth != "Bearer "+Token:
		w.WriteHeader(http.StatusUnauthorized)
	case r.URL.Path == extraPath:
		http.Redirect(w, r, "https://"+s.CDN+"/model/"+Extra.Name+"?X-Amz-Signature=signed", http.StatusTemporaryRedirect)
	case r.URL.Path != filePath:
		w.WriteHeader(http.StatusNotFound)
	case s.LoginRequired.Load() && q.Auth != "Bearer "+Token, s.DenyDownload.Load() && q.Range != "bytes=0-0":
		w.WriteHeader(http.StatusUnauthorized)
	default:
		http.Redirect(w, r, "https://"+s.CDN+"/model/cv.safetensors?X-Amz-Signature=signed", http.StatusTemporaryRedirect)
	}
}

// Requests are the requests so far.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.seen)
}

// Hosts are the hosts that were asked, without repetition, in order.
func (s *Server) Hosts() []string {
	var out []string
	for _, q := range s.Requests() {
		if !slices.Contains(out, q.Host) {
			out = append(out, q.Host)
		}
	}
	return out
}

// Client sends every request to the fake, whatever its host, with the redirect rules of production.
func (s *Server) Client() *http.Client {
	addr := strings.TrimPrefix(s.srv.URL, "https://")
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		},
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS12}, // #nosec G402 -- the fake's own certificate, in a test
	}
	return fetch.WithRedirectRules(&http.Client{Transport: tr}, fetch.CivitaiAllowedURL, "civitai.com")
}

// WithModel adds the model to the rig's catalog and points the downloads from Civitai at the fake. requiresToken is the catalog's
// requires_civitai_token.
func WithModel(s *Server, requiresToken bool) mmtest.Option {
	return func(d *modelmanager.Deps, _ *mmtest.Rig) {
		d.CivitaiOptions.Client = s.Client()
		sum := sha256.Sum256(File.Body)
		d.Catalog.Models = append(d.Catalog.Models, catalog.Model{
			ID: ModelID, Name: "CV", Kind: localcfg.MediaImage, Tier: catalog.TierAdvanced, Description: "d", ConsentRequired: true, RequiresCivitaiToken: requiresToken,
			VRAM:      catalog.VRAM{MinGB: 8, Source: "test", Estimate: true},
			License:   catalog.License{ID: License.ID, Version: License.Version, Name: "civitai", URL: "https://example.com/l", Summary: "s", Commercial: modellicense.Unknown, CheckedAt: "2026-12-22"},
			Files:     []catalog.File{{Name: File.Name, Folder: File.Folder, URL: FileURL, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(File.Body))}},
			Workflows: []catalog.Workflow{{Name: "wf-cv", Template: "txt2img-sdxl"}},
		})
		if s.WithExtra {
			m := &d.Catalog.Models[len(d.Catalog.Models)-1]
			sum := sha256.Sum256(Extra.Body)
			m.Files = append(m.Files, catalog.File{Name: Extra.Name, Folder: Extra.Folder, URL: extraURL, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(Extra.Body)), Optional: true})
		}
	}
}
