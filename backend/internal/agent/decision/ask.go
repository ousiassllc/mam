package decision

import "encoding/json"

// Question types.
const (
	TypeChoice = "choice"
	TypeNoul   = "noul" // yes / no, answered with the probability of yes
)

// Question is one typed question of the System One API.
type Question struct {
	Type         string            `json:"type"`
	Instructions string            `json:"instructions"`
	Criteria     map[string]string `json:"criteria,omitempty"`
}

// Image is a picture the questions are about. The instructions refer to the images by their order.
type Image struct {
	MimeType string
	Data     []byte
}

// Scope is whose work a call is part of: its cost goes on that ledger.
type Scope struct{ ProjectID, ShotID string }

// Request is what is asked: State (marshalled as JSON), the images, and the questions by ID.
type Request struct {
	Scope     Scope
	State     any
	Images    []Image
	Questions map[string]Question
}

// Answer is the answer to one question: Noul for a yes / no question, else Choice.
type Answer struct {
	Noul          float64            `json:"noul"`
	Choice        string             `json:"choice"`
	Confidence    float64            `json:"confidence"`
	Probabilities map[string]float64 `json:"probabilities"`
}

// Result is the answers and what the call used.
type Result struct {
	Answers      map[string]Answer
	Provider     string
	Model        string
	InputTokens  int
	OutputTokens int
	// CostUSD is the cost by the published price (0 when the price is not known); ActualUSD what the provider billed, when it says.
	CostUSD   float64
	ActualUSD *float64
}

// stateJSON is the state of a request that carries images: the context and the image references in order.
type stateJSON struct {
	Context any      `json:"context,omitempty"`
	Images  []string `json:"images"`
}

func marshalState(state any, refs []string) (json.RawMessage, error) {
	if len(refs) > 0 {
		state = stateJSON{Context: state, Images: refs}
	} else if state == nil {
		state = "no context"
	}
	return json.Marshal(state)
}
