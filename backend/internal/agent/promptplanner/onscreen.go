package promptplanner

import (
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// onScreenTexts are the texts that reach the viewer as overlays or speech, never as part of the generated picture: the
// required texts of the Brief and the required disclaimers of the Brand constraints.
func onScreenTexts(in Input) []textel.Required {
	out := slices.Clone(in.Brief.RequiredTexts)
	for _, c := range in.Brand {
		if c.Type == domain.BrandDisclaimer {
			out = append(out, textel.Required{Role: textel.RoleBody, Text: strings.TrimSpace(c.Text)})
		}
	}
	return out
}

// stripOnScreenText takes the lettering out of the spec a model answered, so that neither reaches the video model nor
// fails the English check. A package label that is not in Latin letters is dropped: the reference images show it.
func stripOnScreenText(s *domain.ShotSpec, texts []textel.Required) {
	strip := func(fields ...*string) {
		for _, f := range fields {
			*f = textel.StripRequired(*f, texts)
		}
	}
	strip(&s.ShotObjective, &s.Style, &s.Camera.Movement, &s.Lighting.Mood)
	if c := s.Character; c != nil {
		strip(&c.ID, &c.Wardrobe, &c.Hair)
	}
	if p := s.Product; p != nil {
		strip(&p.ID, &p.Orientation, &p.Label)
		if textel.HasCJK(p.Label) {
			p.Label = ""
		}
	}
	if l := s.Location; l != nil {
		strip(&l.ID, &l.Time, &l.Weather)
	}
	for i := range s.Acting {
		strip(&s.Acting[i].Action)
	}
	s.Acting = slices.DeleteFunc(s.Acting, func(a domain.ActingBeat) bool { return a.Action == "" })
	for i := range s.Constraints {
		strip(&s.Constraints[i])
	}
	s.Constraints = slices.DeleteFunc(s.Constraints, func(c string) bool { return c == "" })
}
