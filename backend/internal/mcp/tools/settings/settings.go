// Package settings holds the MCP tools of the global settings screen (GET /settings): the LLM assignment,
// the image / video model assignment and the update check. API keys are in tools/credentials. The MCP
// server section (bind address, bearer tokens) has no tool by design: an agent never manages its own access.
//
// The sections show what is saved in the settings files: the LLM assignment and the image / video model assignment
// apply at once (what only a restart applies is llm.restart_pending, and restart_app restarts the app).
package settings

import (
	"context"
	"errors"
	"net/http"

	"github.com/ousiassllc/mam/backend/internal/apperr/errmap"
	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit"
	"github.com/ousiassllc/mam/backend/internal/service"
)

// Register adds the tools of this package. The services of the sections come from r.Settings; a tool whose
// section the app does not have answers "unavailable".
func Register(r *mcpkit.Registrar, _ *service.Services) {
	h := handlers{r: r}
	mcpkit.Read(r, "get_global_settings",
		"全体設定画面の内容（LLM の割り当て・画像／動画モデルの割り当て・バージョンとアップデート）。LLM のプロバイダーごとに今使えるか（llm.provider_states: API キー登録済みかサブスクでログイン済みなら available）と、今の割り当てが使えないプロバイダーを指しているときの警告（llm.route_warnings）、画像・動画モデルの選択肢ごとの available・unavailable_message・settings_route と、使えないモデルを指している割り当て（models.unusable_routes）を含む。API キーは list_credentials。保存した LLM の割り当てと画像・動画モデルは、すぐに反映される（llm.restart_pending は再起動で反映される設定。restart_app）/ The global settings screen without secrets.",
		h.overview)
	mcpkit.Read(r, "list_llm_models",
		"LLM の割り当てで選べるモデルの一覧（プロバイダー指定。省略で全部）。各プロバイダーに available（API キー登録済み・ログイン済みか）・unavailable_message・settings_route が付く（available_only: true で使えるプロバイダーだけ）。source=api はそのアカウント・API キーで使えるモデル（chatgpt-subscription はサインイン済みのアカウントの一覧、chatgpt-codex は Codex の一覧）、default は取得できないとき（キーなし・未ログイン・失敗）の Nefos Video の既定候補。トークン・キーは返さない。10 分ほどキャッシュする / The models to choose for an LLM assignment, from the provider's API when it can be read, else Nefos Video's defaults.",
		h.listModels, mcpkit.OpenWorld())
	mcpkit.Write(r, "set_llm_assignment",
		"Agent ごとの LLM（主・代替）の割り当てを保存する。指定した Agent だけ変わる。保存すると次の LLM 呼び出しからすぐ反映される（再起動は要らない）。モデル名が list_llm_models の一覧にないときは拒否せず保存し、warnings で知らせる / Save the LLM routes of some Agents (effective at once, no restart). A model that is not in the provider's list is saved with a warning.",
		h.setLLM, mcpkit.Idempotent(), mcpkit.OpenWorld())
	mcpkit.Destroy(r, "reset_llm_assignment",
		"LLM の割り当てを既定に戻す（保存した上書きをすべて消す）。次の LLM 呼び出しからすぐ反映される / Drop every saved LLM route override (effective at once).",
		h.resetLLM, mcpkit.Idempotent())
	mcpkit.Write(r, "set_local_llm_server",
		"ローカルの OpenAI 互換 LLM サーバー（Ollama・LM Studio・llama.cpp server。プロバイダー local）の設定を保存する。base_url（アドレス。Ollama は http://localhost:11434、LM Studio は http://localhost:1234）、api_key（サーバーが求めるときだけ。値は返さない）、clear_api_key、unload_before_generation（画像・動画を作る前に Ollama のモデルを降ろす）、use_managed_runtime（true で「この PC の llama.cpp を使う」: Nefos Video が導入・起動する llama.cpp にアドレスなしで向かう。画像・動画を作る前に止まる。導入とモデルは list_local_runtimes・select_local_runtime_model）。use_managed_ollama（true で Nefos Video が導入・起動する Ollama にアドレスなしで向かう。use_managed_runtime と同時に true にはできない。矛盾する指定は validation）。指定した項目だけ変わり、次の LLM 呼び出しからすぐ効く。モデルは list_llm_models の local から選んで set_llm_assignment で Agent に割り当てる。リンクローカルのアドレスは validation / Save the address, the optional API key and the unload switch of the local OpenAI-compatible LLM server (provider local). Effective at once.",
		h.setLocalServer, mcpkit.Idempotent())
	mcpkit.Read(r, "test_local_llm_server",
		"ローカル LLM サーバーに接続できるかを確かめる（GET /v1/models）。base_url・api_key を省略すると保存した設定で試す。接続できないときは ok=false と failure（原因 local_llm_unreachable・直し方）を返す / Try the local LLM server (GET /v1/models); an unreachable server is ok=false with the common error.",
		h.testLocalServer, mcpkit.OpenWorld())
	mcpkit.Write(r, "set_model_assignment",
		"画像・動画モデルの割り当てを保存する。指定した用途・Quality Policy だけ変わる。model には組み込みの名前のほか、ローカル・代替モデルの識別子（comfyui:<接続先>/<名前>）も使える。すぐに反映される / Save image / video model routes, including local models (effective at once).",
		h.setModels, mcpkit.Idempotent())
	mcpkit.Destroy(r, "reset_model_assignment",
		"画像・動画モデルの割り当てを既定に戻す。すぐに反映される / Drop the saved image / video model overrides (effective at once).",
		h.resetModels, mcpkit.Idempotent())
	mcpkit.Read(r, "get_audio_providers",
		"音声・口パクのプロバイダーの設定。声（elevenlabs、中継プロバイダー経由の fal・replicate・openrouter、local＝GPT-SoVITS、irodori）・口パク（synclabs か local＝MuseTalk 1.5）・ローカルが使えないときにクラウドへ切り替えるか（既定はオフ）と、ローカルの状態・使えない理由（macOS の非対応の理由を含む）・クラウドの API キーの有無（値は返さない）。中継プロバイダーの声の単価と、キーが未設定のときの案内。保存した内容は次の音声作成から使われる / The voice and lip-sync providers and whether the local ones can be used.",
		h.getAudio)
	mcpkit.Write(r, "set_audio_providers",
		"声・口パクのプロバイダーと「ローカルが使えないときはクラウドに切り替える」を保存する。指定した項目だけ変わる。この PC で動かせないとき（macOS など）に local を選ぶと validation で、理由を返す。fallback_to_cloud をオンにすると、ローカルが使えない実行がクラウドで作られ、API 費用が出る。次の音声作成から使われる / Save the voice and lip-sync providers and the opt-in fallback to the cloud.",
		h.setAudio, mcpkit.Idempotent())
	mcpkit.Destroy(r, "restart_app",
		"アプリを再起動する（再起動が要る設定の反映用）。confirm: true を明示したときだけ動く。作業が動いているとき（when_busy）: refuse は再起動せず何が動いているか返す（既定）、wait は終わるまで待ってから再起動、stop は中断して再起動（生成ジョブは失敗になる。ダウンロード中は stop でも拒否）。再起動したかは get_health の boot_id が変わるかで確かめる。この版が自分で再起動できないとき（ブラウザ版）は unavailable / Restart the app (needs confirm: true). when_busy: refuse (default) / wait / stop. Check boot_id of get_health afterwards.",
		h.restart)
	mcpkit.Read(r, "get_update_status",
		"アップデートの状態（今のバージョン・最後の確認の結果・新しいバージョン）。アップデートできない版（ヘッドレス）では unavailable / The state of the update check.",
		h.updateStatus)
	mcpkit.Write(r, "check_for_update",
		"今すぐアップデートを確認する。新しいリリースを検証できると、画面と同じく、アプリが終了してインストーラーが走る（生成などの作業中は待つ）/ Check for a newer release now; a verified one makes the app quit and install it.",
		h.checkUpdate, mcpkit.OpenWorld())
}

type handlers struct{ r *mcpkit.Registrar }

// Input has no field.
type Input struct{}

// pinnedMessage is what the screen says for a file the operator fixed with a start-up option.
const pinnedMessage = "起動オプションで固定されているため、この画面では変更できません"

// Unavailable is the error of a tool whose section the app does not have.
func Unavailable(what string) error {
	return &mcpkit.ToolError{Code: mcpkit.CodeUnavailable, Message: what + " はこのアプリでは使えません", Status: http.StatusServiceUnavailable}
}

func invalidInput(field, message string) error {
	return &service.ValidationError{Field: field, Message: message}
}

// Overview is the global settings screen without secrets.
type Overview struct {
	LLM    LLMSection    `json:"llm"`
	Models ModelsSection `json:"models"`
	Update UpdateSection `json:"update"`
}

func (h handlers) overview(_ context.Context, _ Input) (Overview, error) {
	s := h.r.Settings
	out := Overview{LLM: LLMSection{Available: s.LLM != nil}, Models: ModelsSection{Available: s.Models != nil}}
	if s.LLM != nil {
		out.LLM = llmSection(s.LLM, s.LLMModels, s.LLMLocal)
	}
	if s.Models != nil {
		out.Models = modelsSection(s.Models)
	}
	out.Update = updateSection(h.r)
	return out, nil
}

// MapSaveError turns the refusals of the settings services (also for the tools beside this package, videoprovider) into the errors the tools map: an invalid input
// is a validation error, a pinned file a conflict. Anything else (a file that cannot be written) is the common error of a failed save (errmap.SaveFailure: the
// same cause and remedy as the screens give).
func MapSaveError(err error, invalid func(error) (string, bool), pinned error) error {
	if msg, ok := invalid(err); ok {
		return invalidInput("", msg)
	}
	if errors.Is(err, pinned) {
		return &service.ConflictError{Message: pinnedMessage}
	}
	return errmap.SaveFailure(err)
}
