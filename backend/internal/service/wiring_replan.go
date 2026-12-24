package service

import (
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/service/judgefeatures"
)

// features is the switches of the optional abilities of the Judge and the Repair Agent.
func (w *wiring) features() *judgefeatures.Service {
	return judgefeatures.New(w.deps.DB, w.policyService().announce, w.logger)
}

// wireReplanning sets up the replanning of the following Shots (spec/spec.md §12.7), woken after a Take was
// selected and after a job ended: it follows wireEditor and runs before watchJobs.
func (w *wiring) wireReplanning() {
	d := w.deps
	if d.LLM == nil {
		return
	}
	w.c.replans = w.features().Replanner(judgefeatures.ReplanDeps{
		DB: d.DB, LLM: d.LLM, Frames: d.Frames, AssetsDir: d.AssetsDir, Announce: w.chat.Announce,
		Posted: func(projectID string, card domain.ChatMessage) {
			w.chat.publishCreated(projectID, []domain.ChatMessage{card})
		},
		Updated: func(projectID, messageID string) {
			w.c.hub.Publish(projectID, Event{Type: EventCardUpdated, MessageID: messageID})
		},
	})
	selected := w.takes.afterSelect // wireEditor's
	w.takes.afterSelect = func() {
		selected()
		w.c.replans.Wake()
	}
}
