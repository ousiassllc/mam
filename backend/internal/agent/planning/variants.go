package planning

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository/variantrepo"
)

const variantSystem = systemPrefix + `あなたは Producer Agent です。同じ Creative Brief・素材・Brand 制約から、切り口（訴求の軸）とフック（冒頭のつかみ）と構成が互いに違う企画案を、指定された数だけ作ります。
言い換えただけの案は作らないでください。どの案も Brief の Subject と固定の制約を守ります。次の JSON オブジェクトだけを返してください:
{
  "patterns": [
    {
      "angle": "切り口（例: 朝の習慣の物語）。案ごとに必ず違う",
      "hook": "冒頭 1〜2 秒のつかみ。案ごとに必ず違う",
      "intent": "構成意図（なぜこの切り口とフックが Brief の目的に効くか）",
      "concept": {"title": "", "logline": "", "concept": "", "tone": "", "protagonist": "", "structure": [{"name": "", "description": "", "duration_seconds": 3}]}
    }
  ]
}`

// VariantPlanner proposes differently angled Concept / Script patterns of one Brief (Issue #1302): the Producer proposes the angles
// together, so that they differ, and the Writer writes the script of each.
type VariantPlanner struct {
	llm    llm.Completer
	writer *Writer
}

// NewVariantPlanner returns a VariantPlanner that reasons through c.
func NewVariantPlanner(c llm.Completer) *VariantPlanner {
	return &VariantPlanner{llm: c, writer: NewWriter(c)}
}

// VariantInput is what the patterns are made from. Every pattern shares it.
type VariantInput struct {
	Brief    domain.Brief
	Template domain.ProductionTemplate
	Brand    domain.BrandConstraints
	Count    int
}

type proposedPattern struct {
	Angle   string         `json:"angle"`
	Hook    string         `json:"hook"`
	Intent  string         `json:"intent"`
	Concept domain.Concept `json:"concept"`
}

// Propose returns up to in.Count patterns and how many proposals were thrown away (a forbidden expression, a repeated angle or hook,
// an unusable answer or script). A shortfall is asked for once more; fewer than variantrepo.MinCount patterns is an error. A failure of
// that second request does not lose a set that is already large enough.
func (p *VariantPlanner) Propose(ctx context.Context, in VariantInput) ([]variantrepo.Pattern, int, error) {
	var (
		out      []variantrepo.Pattern
		rejected int
		seen     = map[string]bool{}
	)
	// keep reports whether err of a top-up is dropped in favor of the patterns there are.
	keep := func(attempt int) bool { return attempt > 0 && len(out) >= variantrepo.MinCount && ctx.Err() == nil }
requests:
	for attempt := 0; attempt < 2 && len(out) < in.Count; attempt++ {
		proposals, err := p.angles(ctx, in, out, in.Count-len(out))
		if err != nil {
			if keep(attempt) {
				break
			}
			return nil, rejected, err
		}
		for _, pr := range proposals {
			if len(out) == in.Count {
				break
			}
			angle, hook := key(pr.Angle), key(pr.Hook)
			if !usable(in, pr) || seen["a"+angle] || seen["h"+hook] {
				rejected++
				continue
			}
			script, err := p.writer.Write(ctx, ScriptInput{Brief: in.Brief, Template: in.Template, Concept: pr.Concept, Rules: patternRules(in.Brand, pr)})
			if errors.Is(err, ErrInvalidPlan) {
				rejected++
				continue
			}
			if err != nil {
				if keep(attempt) {
					break requests
				}
				return nil, rejected, err
			}
			doc := domain.ScriptDoc{Concept: pr.Concept, Script: script}
			if len(in.Brand.ForbiddenIn(docText(doc))) > 0 {
				rejected++
				continue
			}
			seen["a"+angle], seen["h"+hook] = true, true
			out = append(out, variantrepo.Pattern{Angle: pr.Angle, Hook: pr.Hook, Intent: pr.Intent, Doc: doc})
		}
	}
	if len(out) < variantrepo.MinCount {
		return nil, rejected, invalidf("fewer than %d patterns are usable (%d were rejected)", variantrepo.MinCount, rejected)
	}
	return out, rejected, nil
}

func (p *VariantPlanner) angles(ctx context.Context, in VariantInput, have []variantrepo.Pattern, n int) ([]proposedPattern, error) {
	user := "## Creative Brief\n" + briefText(in.Brief, in.Template) + brandRules(in.Brand) + fmt.Sprintf("\n## 作る案の数\n%d\n", n)
	if len(have) > 0 {
		var used []string
		for _, h := range have {
			used = append(used, "切り口: "+h.Angle+" / フック: "+h.Hook)
		}
		user += "\n## 既にある案（この切り口・フックは使わない）\n" + strings.Join(used, "\n") + "\n"
	}
	out, err := llm.CompleteJSON[struct {
		Patterns []proposedPattern `json:"patterns"`
	}](ctx, p.llm, llm.AgentProducer, llm.Request{System: variantSystem, User: user})
	if err != nil {
		return nil, fmt.Errorf("producer: %w", err)
	}
	for i := range out.Patterns {
		pr := &out.Patterns[i]
		pr.Angle, pr.Hook, pr.Intent = strings.TrimSpace(pr.Angle), strings.TrimSpace(pr.Hook), strings.TrimSpace(pr.Intent)
		pr.Concept.Title, pr.Concept.Concept = strings.TrimSpace(pr.Concept.Title), strings.TrimSpace(pr.Concept.Concept)
	}
	return out.Patterns, nil
}

// usable reports whether the proposal is complete, keeps the protagonist of the Brief and says nothing Brand forbids.
func usable(in VariantInput, pr proposedPattern) bool {
	c := pr.Concept
	if pr.Angle == "" || pr.Hook == "" || c.Title == "" || c.Concept == "" || len(c.Structure) == 0 || protagonistProblem(in.Brief, c.Protagonist) != "" {
		return false
	}
	return len(in.Brand.ForbiddenIn(pr.Angle+"\n"+pr.Hook+"\n"+pr.Intent+"\n"+docText(domain.ScriptDoc{Concept: c}))) == 0
}

// docText is every word of the Concept and Script a viewer or the user reads.
func docText(d domain.ScriptDoc) string {
	c := d.Concept
	parts := []string{c.Title, c.Logline, c.Concept, c.Tone}
	for _, b := range c.Structure {
		parts = append(parts, b.Name, b.Description)
	}
	parts = append(parts, d.Script.Title)
	for _, s := range d.Script.Scenes {
		parts = append(parts, s.Title, s.Location, s.Time, s.Objective, s.Description)
		parts = append(parts, s.Dialogue...)
	}
	return strings.Join(parts, "\n")
}

func brandRules(b domain.BrandConstraints) string {
	if len(b) == 0 {
		return ""
	}
	return "\n## Brand / Safety Constraints（固定。違反する案は作らない）\n" + b.PromptSection()
}

func patternRules(b domain.BrandConstraints, pr proposedPattern) string {
	return "\n## この案の切り口（固定）\n切り口: " + pr.Angle + "\nフック: " + pr.Hook + "\n" + brandRules(b)
}

// key makes two angles or hooks that differ only in spacing or letter case the same.
func key(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), "")) }
