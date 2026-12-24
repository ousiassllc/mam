// Package progresscard words the progress card the chat shows while a job of the Generation Orchestrator runs.
package progresscard

import (
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/frames"
)

// Text is the content of the card of a job of the action (generation.Action) for the Shot; models names the models it uses. frame is set for a job that makes one frame.
func Text(action, shot, models string, frame frames.Frame) string {
	return line(action, shot, frame) + "\n" + models
}

func line(action, shot string, frame frames.Frame) string {
	switch {
	case frame != "":
		return fmt.Sprintf("%s の%sを作成しています", shot, frame.Label())
	case action == "promote":
		return fmt.Sprintf("%s の選んだドラフト Take を仕上げています", shot)
	case action == "reference_pack":
		return fmt.Sprintf("%s の Reference Pack（キャラクター・商品・場所・スタイル・ライティング・Keyframe）を作成しています", shot)
	case action == "candidates":
		return fmt.Sprintf("%s の撮影戦略の候補を生成しています（Prompt Candidate → 動画生成 → Judge）", shot)
	}
	return fmt.Sprintf("%s を生成しています（Shot Spec の作成 → 動画生成）", shot)
}
