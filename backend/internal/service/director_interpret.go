package service

import (
	"context"
	"errors"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/commandinterpreter"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

func (s *DirectorService) interpret(ctx context.Context, projectID, message string, shots []repository.ShotRef, target *repository.ShotRef) (commandinterpreter.Command, error) {
	in := commandinterpreter.Input{Message: message}
	cur, err := s.policy.Policy(ctx, projectID)
	if err != nil {
		return commandinterpreter.Command{}, err
	}
	in.Budget = commandinterpreter.BudgetCeilings{Project: cur.Policy.ProjectBudgetCeiling, Shot: cur.Policy.ShotBudgetCeiling}
	for _, sh := range shots {
		in.Shots = append(in.Shots, optionOf(sh))
	}
	if target != nil {
		opt := optionOf(*target)
		in.Target = &opt
		if spec, ok := target.Shot.CanonicalSpec(); ok {
			in.Spec = &spec
		}
		locks, err := s.locks.ShotLocks(ctx, target.Shot.ID)
		if err != nil {
			return commandinterpreter.Command{}, err
		}
		in.Locks = locks
	}
	cmd, err := s.interpreter.Interpret(ctx, in)
	if err != nil {
		return cmd, err
	}
	// A note is made only when the message asks for it (spec/spec.md §9.4), and a setting changes only when it names it (§24): the model's word alone is not enough
	// in any mode (commandinterpreter.Spec.Asked).
	cmd.Operations = commandinterpreter.Unasked(cmd.Operations, message)
	return cmd, nil
}

// interpretError gives a failure of the Command Interpreter's LLM call the status the API
// documents: no API key is 503 (ErrUnavailable), a 429 is ErrRateLimited (through the AIError), and a
// timeout, an open circuit breaker, a failing API or an answer that is not the expected JSON is 502. Errors of other origin
// (the repository) are returned as they are.
func interpretError(err error) error {
	switch {
	case errors.Is(err, llm.ErrNoAPIKey):
		return ErrUnavailable
	case isInterpreterAIError(err):
		return aiError(err)
	}
	return err
}

// isInterpreterAIError reports whether err is a failure of the Command Interpreter's LLM call (as
// opposed to one of the repository reads around it).
func isInterpreterAIError(err error) bool {
	var api *llm.APIError
	return errors.Is(err, llm.ErrNoAPIKey) || errors.Is(err, llm.ErrInvalidOutput) || errors.Is(err, llm.ErrTimeout) ||
		errors.Is(err, llm.ErrCircuitOpen) || errors.As(err, &api)
}

func optionOf(sh repository.ShotRef) commandinterpreter.ShotOption {
	return commandinterpreter.ShotOption{Scene: sh.Scene.OrderIndex + 1, Shot: sh.Shot.OrderIndex + 1, Objective: sh.Shot.Objective}
}

// outcome is what the operations of one direction did, as lines for the thread.
type outcome struct {
	lines   []string
	started bool
	// cards are the confirmation cards of the operations that ask for confirmation (director_ops.go): they follow the lines in the thread.
	cards []domain.ChatMessage
}

// messages is what the thread shows of the outcome: the lines as one message, then the cards. A direction that made only cards needs no line that says nothing was found.
func (o outcome) messages() []domain.ChatMessage {
	var msgs []domain.ChatMessage
	if len(o.lines) > 0 || len(o.cards) == 0 {
		msgs = append(msgs, assistantText(o.text()))
	}
	return append(msgs, o.cards...)
}

func (o outcome) text() string {
	if len(o.lines) == 0 {
		return "指示として実行できる内容が見つかりませんでした。対象の Shot と変えたい点（例:「Scene 1 の Shot 2 のカメラを固定して」）を教えてください。"
	}
	return strings.Join(o.lines, "\n")
}
