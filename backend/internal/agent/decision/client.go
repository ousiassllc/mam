package decision

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/ousiassllc/mam/backend/internal/credential"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/httpclient"
)

// ErrNotConfigured means the role has no model: the caller goes on as it did without decision models.
var ErrNotConfigured = errors.New("decision: no model is assigned to the role")

// Ledger takes the cost of a call. *repository.GenerationRepository implements it.
type Ledger interface {
	AddCost(ctx context.Context, e domain.CostEntry) error
}

// Deps are the collaborators of a Client.
type Deps struct {
	// Config is the saved assignment, read at every call so that a save applies at once.
	Config func() (Config, error)
	Keys   credential.Store
	// VLM calls a model of the LLM providers. Nil: those providers fail.
	VLM    VLM
	Ledger Ledger
	HTTP   *http.Client
	Logger *slog.Logger
	// BaseURL replaces the origin of the hosted System One providers (tests).
	BaseURL string
}

// Client calls the decision models. It is safe for concurrent use. A nil *Client has no role configured.
type Client struct {
	config   func() (Config, error)
	keys     credential.Store
	vlm      VLM
	ledger   Ledger
	http     *http.Client
	logger   *slog.Logger
	override string
	timeout  time.Duration
}

// New returns a Client.
func New(d Deps) *Client {
	c := &Client{config: d.Config, keys: d.Keys, vlm: d.VLM, ledger: d.Ledger, http: d.HTTP, logger: d.Logger, override: d.BaseURL, timeout: time.Minute}
	if c.http == nil {
		c.http = httpclient.New()
	}
	if c.logger == nil {
		c.logger = slog.New(slog.DiscardHandler)
	}
	return c
}

func (c *Client) base(origin string) string {
	if c.override != "" {
		return c.override
	}
	return origin
}

func (c *Client) route(role Role) (Config, Route, error) {
	if c == nil {
		return Config{}, Route{}, ErrNotConfigured
	}
	cfg, err := c.config()
	if err != nil {
		return Config{}, Route{}, err
	}
	route, ok := cfg.Roles[role]
	if !ok || !route.Primary.Set() {
		return cfg, Route{}, ErrNotConfigured
	}
	return cfg, route, nil
}

// Configured reports whether the role has a model. An unreadable setting counts as none (and is logged).
func (c *Client) Configured(role Role) bool {
	_, _, err := c.route(role)
	if err != nil && !errors.Is(err, ErrNotConfigured) {
		c.logger.Warn("decision model settings unreadable", "role", role, "err", err)
	}
	return err == nil
}

// Decide asks the primary model of the role, then the fallback. Every call that used tokens goes on the ledger of
// req.Scope, an unusable answer included.
func (c *Client) Decide(ctx context.Context, role Role, req Request) (Result, error) {
	cfg, route, err := c.route(role)
	if err != nil {
		return Result{}, err
	}
	targets := []Target{route.Primary}
	if route.Fallback.Set() && route.Fallback != route.Primary {
		targets = append(targets, route.Fallback)
	}
	var failures []error
	for _, t := range targets {
		var res Result
		if isLLM(t.Provider) {
			res, err = c.askVLM(ctx, t, req)
		} else {
			res, err = c.call(ctx, cfg, t, req)
		}
		c.record(ctx, req.Scope, t, res)
		if err == nil {
			return res, nil
		}
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		c.logger.Warn("decision model failed", "role", role, "provider", t.Provider, "model", t.Model, "err", err)
		failures = append(failures, fmt.Errorf("%s/%s: %w", t.Provider, t.Model, err))
	}
	return Result{}, errors.Join(failures...)
}

func (c *Client) record(ctx context.Context, s Scope, t Target, res Result) {
	if c.ledger == nil || s.ProjectID == "" || (res.InputTokens == 0 && res.ActualUSD == nil) {
		return
	}
	err := c.ledger.AddCost(context.WithoutCancel(ctx), domain.CostEntry{
		ProjectID: s.ProjectID, ShotID: s.ShotID, Provider: domain.ModelName(t.Model), EstimatedCost: res.CostUSD, ActualCost: res.ActualUSD,
	})
	if err != nil {
		c.logger.Error("record decision cost failed", "model", t.Model, "err", err)
	}
}
