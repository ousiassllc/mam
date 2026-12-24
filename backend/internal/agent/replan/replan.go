// Package replan is the Replan Agent (spec/spec.md §12.7): when a Shot got an adopted Take, it looks at
// the Take and proposes changes to the following Shots that build on something the Take does not show.
// Nothing is changed here: the proposal waits for the user's approval.
package replan

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/agent/replan/rules"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/replan"
)

// Following is a Shot after the one that got the Take.
type Following struct {
	rules.Target
	// Label names the Shot for the user ("Scene 1 / Shot 2").
	Label string
}

// Input is what the Agent works from.
type Input struct {
	// Label and Spec are of the Shot with the adopted Take; Spec is what the Take was generated from.
	Label string
	Spec  json.RawMessage
	// Issues are what the AI Video Judge said about the Take.
	Issues []domain.JudgeIssue
	// Frames are pictures of the Take, in order.
	Frames    []llm.Image
	Following []Following
	World     domain.WorldContext
	// WorldLocks are the LOCKed attributes of the World State.
	WorldLocks domain.LockSet
	Brand      domain.BrandConstraints
}

const system = `You are the Replan Agent of an AI video production team.
One shot has an adopted take. Compare what the take really shows (the attached frames and the judge's issues) with the shot spec it was made from.
When the take differs in a way that the FOLLOWING shots build on (what a character wears, holds or does, where things are, what already happened, how long something takes), propose the smallest edits of the following shots that make the story consistent again.

Return ONLY one JSON object:
{"summary": "one or two Japanese sentences: how the take differs and why the following shots change",
 "edits": [{"shot": 1, "field": "one of the listed fields of that shot", "value": <new value>, "reason": "one short Japanese sentence"}]}

Rules:
- "shot" is the number of the following shot as listed in the request.
- Use only the fields listed for that shot; the other fields are locked by the user and must not change.
- Never contradict a locked world state attribute, in any field (the free text of the storyboard and objectives included).
- "value" has the same JSON shape and the same language as the current value. "duration" is a number of seconds. Values of "spec." fields are English.
- Never edit what the take does not affect. When nothing has to change, return {"summary": "", "edits": []}.`

// maxFollowing bounds how many Shots one proposal looks at.
const maxFollowing = 12

type answer struct {
	Summary string `json:"summary"`
	Edits   []struct {
		Shot   int             `json:"shot"`
		Field  replan.Field    `json:"field"`
		Value  json.RawMessage `json:"value"`
		Reason string          `json:"reason"`
	} `json:"edits"`
}

// Propose returns the edits that can be applied to the following Shots as they are now: an edit of a
// LOCKed or unknown field, an unchanged value and a value the Shot cannot take are left out. No
// following Shot with an editable field means no call of the model.
func Propose(ctx context.Context, c llm.Completer, in Input) (string, []replan.Edit, error) {
	following := in.Following[:min(len(in.Following), maxFollowing)]
	prompt, editable := userPrompt(in, following)
	if !editable {
		return "", nil, nil
	}
	ans, err := llm.CompleteJSON[answer](ctx, c, llm.AgentVideoJudge, llm.Request{System: system, User: prompt, Images: in.Frames})
	if err != nil {
		return "", nil, fmt.Errorf("replan: %w", err)
	}
	var out []replan.Edit
	for i, f := range following {
		var edits []replan.Edit
		f.World, f.WorldLocks = in.World, in.WorldLocks
		for _, e := range ans.Edits {
			cur, ok := f.Current(e.Field)
			if e.Shot != i+1 || !ok || slices.ContainsFunc(edits, func(x replan.Edit) bool { return x.Field == e.Field }) {
				continue
			}
			edits = append(edits, replan.Edit{ShotID: f.Shot.ID, Label: f.Label, Field: e.Field, From: cur, To: e.Value, Reason: strings.TrimSpace(e.Reason)})
		}
		out = append(out, f.Apply(edits, in.Brand).Applied...)
	}
	return strings.TrimSpace(ans.Summary), out, nil
}

func userPrompt(in Input, following []Following) (string, bool) {
	var b strings.Builder
	fmt.Fprintf(&b, "## Adopted take: %s\nShot spec it was made from:\n%s\n", in.Label, in.Spec)
	if len(in.Issues) > 0 {
		raw, _ := json.Marshal(in.Issues)
		fmt.Fprintf(&b, "\nJudge issues of the take:\n%s\n", raw)
	}
	if len(in.Frames) == 0 {
		b.WriteString("\nNo frames of the take are available: rely on the judge issues only.\n")
	}
	if w := in.World.Text(); w != "" {
		b.WriteString("\n## World state\n" + w)
	}
	b.WriteString(lockedText(in.World, in.WorldLocks))
	editable := false
	for i, f := range following {
		fmt.Fprintf(&b, "\n## Following shot %d (%s)\n", i+1, f.Label)
		for _, field := range rules.Fields() {
			cur, ok := f.Current(field)
			if !ok {
				continue
			}
			if f.Allowed(field) {
				editable = true
				fmt.Fprintf(&b, "- %s: %s\n", field, cur)
			} else {
				fmt.Fprintf(&b, "- %s (locked, do not edit): %s\n", field, cur)
			}
		}
	}
	return b.String(), editable
}

// lockedText tells the model which attributes of the World State are LOCKed: the free text cannot be checked.
func lockedText(w domain.WorldContext, locks domain.LockSet) string {
	var lines []string
	for k := range locks {
		name := k.ID
		switch k.Target {
		case domain.TargetCharacter:
			if c, ok := w.Character(k.ID); ok {
				name = c.Name
			}
		case domain.TargetProduct:
			if p, ok := w.Product(k.ID); ok {
				name = p.Name
			}
		case domain.TargetLocation:
			if l, ok := w.Location(k.ID); ok {
				name = l.Name
			}
		}
		lines = append(lines, fmt.Sprintf("- %s %q: %s\n", k.Target, name, k.Field))
	}
	if len(lines) == 0 {
		return ""
	}
	slices.Sort(lines)
	return "\n## Locked world state attributes (never change them)\n" + strings.Join(lines, "")
}
