# MCP ツール一覧

[`spec/architecture/mcp.md`](../architecture/mcp.md) の MCP サーバーが提供するツール。エンドポイントは `POST /mcp`（Streamable HTTP、`Authorization: Bearer <token>` 必須）。画面の操作ごとのツールは、ドメインごとのファイル `mcp-tools-<ドメイン>.md` に足し、下の「ドメイン別」から参照する（1 ファイルの行数上限を守るため、このファイルには基盤のツールだけを書く）。

## 規約

- 名前は `snake_case` の `動詞_名詞`（`list_projects`・`create_project`・`get_job`）。重複と規約違反は起動時に panic する（`mcpkit.Registrar`）。
- 入力・出力は構造体で、`json` / `jsonschema` タグが入力スキーマ・出力スキーマになる。引数はスキーマで検証されてからハンドラが呼ばれる。出力は常にオブジェクト（一覧は 1 つのフィールドに入れる）。
- 説明（description）は日本語を主に、英語でも意味が通る短い形。
- アノテーション: 読み取りだけのツールは `readOnlyHint`、変更するツールは `destructiveHint: false`、削除・上書きするツールは `destructiveHint: true`。どれも `openWorldHint: false`（MCP の既定は `true`）。
- 失敗は MCP の**ツールエラー**（`isError: true`。プロトコルエラーではない）で、テキストは `<code>: <message>`。`code` は `validation`（422 相当。メッセージは画面と同じ）・`not_found`・`conflict`・`locked`・`forbidden`（Brand / Safety の LOCK 違反）・`budget_exceeded`・`rate_limited`・`unavailable`・`upstream`・`internal`（原因はログだけで、メッセージには出さない。代わりに**相関 ID** `error_id`（`err_<UUIDv7>`）を作り、原因のログ行（ERROR。属性 `error_id`）と、エラーの文面 `internal: 予期しないエラーです。Nefos Video のログを確認してください（error_id: err_…）` に同じ値を載せる。エージェントは `get_app_logs` の `attrs: {"error_id": "err_…"}` で原因の行を引く。ファイルの URL のエラー本文も `error.error_id` を持つ）。
- 長い操作は `job_id` を返す（`job_id` と `state` を持つ）。進捗と結果は `get_job` で取る。`job_id` は履歴（30 日・10,000 行）に残るので、Nefos Video を再起動したあとも引ける（[mcp.md](../architecture/mcp.md) §6）。`get_job` の `failure`（失敗の種類 `code`・日本語の `cause` と `remedy`・`settings`・`detail`）は [共通のエラー](../architecture/errors.md) §8。`get_job` の `error_code` は `error` の `<code>: <message>` の `<code>`（`job` テーブルの理由のように `<code>` が無いときは省略）、`project_id` は対象が属する Project（なければ省略）、`ended_at` は終わった時刻（`job` テーブルの記録があればそれ、なければ Nefos Video が終了を最初に確かめた時刻）。`get_job` の `progress`（Issue #966）は、**Nefos Video が動かしているローカルの ComfyUI の生成**が動いている間だけ付く、モデルの呼び出しの進み具合（`node`・`step` / `max_step`（いま動いているノードのステップ。サンプラーが複数あるワークフローはノードごとに数え直す）・`percent`（ワークフロー全体。0〜99）・`eta_seconds`（そのノードの残りステップがこれまでの速さで終わるまでの秒数の見積り。**ジョブ全体の残りではない**。ステップがまだ進んでいなければ省き、理由は `eta_unavailable`。ノードのステップが終わっていて残りが無いときは、見積れなくても理由は付けない））。取れないとき（クラウドのモデル・モデルの読み込み中・終わったあと・Nefos Video の再起動後・Judge 中）は**フィールドごと省く**（0 や空で埋めない）。対象は種別 `generate_shot` と `gentest`（[mcp-tools-shots-generation.md](mcp-tools-shots-generation.md)・[mcp-tools-generation-test.md](mcp-tools-generation-test.md)）。`done` / `total` はこれまでどおり件数。ファイルは URL（`*_url`・`create_upload_ticket`）で受け渡す。

## 基盤のツール

| ツール | 説明 | 入力 | 出力 | readOnly |
|--------|------|------|------|----------|
| `get_server_info` | サーバーの名前・バージョン・待ち受けアドレス・登録ツール数。接続とトークンの確認用（サービスを使わない） | なし | `name`, `version`, `listen_addr`, `tool_count` | はい |
| `list_projects` | Project の一覧（新しい順）。ホーム画面と同じ | なし | `projects[]`: `id`, `name`, `state`, `mode`, `confirmation_level`, `series_id`, `episode_number`, `created_at` | はい |
| `get_job` | 長い操作の状態・進捗・結果・失敗理由 | `job_id` | `job_id`, `kind`, `target`, `state`（`queued` / `running` / `succeeded` / `failed` / `cancelled`）, `message`, `done`, `total`, `progress`, `activity`（動いているモデル呼び出し: `source`・`state`・`elapsed_seconds`・`since_change_seconds`・`checked_seconds_ago`・`stall_in_seconds`。ローカル ComfyUI と外部 API の両方）, `result`, `error`, `failure`, `error_code`, `error_id`, `next_steps`, `project_id`, `started_at`, `finished_at`, `ended_at` | はい |
| `get_app_logs` | Nefos Video のアプリログ（`mam.log` とローテーション済みの世代。圧縮されたものも）を新しい順に返す。`internal` エラーの原因はここだけにある。API キー・トークンなどの秘密は返さない（既知の形とキーストアの値を `[redacted]` にしてから絞り込む） | すべて省略可: `level`（`debug` / `info` / `warn` / `error`。省略は `info`）, `since`・`until`（RFC 3339。`until` は含まない）, `keyword`（メッセージ・属性名・属性値。大文字小文字を区別しない）, `attrs`（属性の絞り込み。キーと値の組がすべて一致した行。`project_id`・`shot_id`・`take_id`・`job_id`・`error_id` など。グループの属性は `a.b`。10 個まで）, `limit`（既定 100、上限 500） | `entries[]`: `time`, `level`, `msg`, `attrs`; `truncated`（件数かサイズ（約 200 KB）の上限で、まだ古い行がある）, `next_until`（`truncated` のとき、続きを読む `until`） | はい |
| `list_jobs` | 長い操作（ジョブ）の履歴を新しく始まった順に返す（再起動後も残る。30 日・10,000 件）。終わっていないものは一覧の前に状態を確かめ直す（終わりが見える）。`result` は含めない（`get_job` で取る） | すべて省略可: `kind`, `state`（`queued` / `running` / `succeeded` / `failed` / `cancelled`）, `error_code`（`validation` / `not_found` / `conflict` / `locked` / `forbidden` / `budget_exceeded` / `rate_limited` / `unavailable` / `upstream` / `internal`）, `project_id`, `since`・`until`（開始時刻。RFC 3339。`until` は含まない）, `limit`（既定 50、上限 200）, `cursor`（前のページの `next_cursor`） | `jobs[]`: `job_id`, `kind`, `target`, `project_id`, `state`, `message`, `done`, `total`, `error`, `error_code`, `error_id`, `next_steps`, `started_at`, `finished_at`, `ended_at`; `next_cursor`（次のページがあるときだけ） | はい |
| `list_credentials` | 外部モデルの API キーの登録状況（`openrouter`・`fal`・`replicate`〔動画モデルの API プロバイダーのキー。#1136〕を含む）。キーの値は返さない | なし | `credentials[]`: `provider`, `label`, `configured`, `last_chars`（末尾 4 文字まで。短いキーは空） | はい |
| `set_credential` | API キーを登録・置き換える（OS のセキュアストレージ。再起動不要。冪等。保存の直後に読み戻して確かめ、ストレージが書き込みを拒む・書いたキーを返さないときは `unavailable` で理由を返す。#1006） | `provider`, `api_key` | `provider`, `label`, `configured`, `last_chars`（キーは返さない） | いいえ（破壊的でない） |
| `delete_credential` | API キーを削除する（未設定でもエラーにならない。冪等） | `provider` | 同上 | いいえ（破壊的） |
| `list_upload_purposes` | アップロードできる用途と、必須項目・上限サイズ | なし | `purposes[]`: `purpose`, `description`, `max_bytes`, `params[]`（`name`, `description`, `required`） | はい |
| `create_upload_ticket` | 用途に結び付いた、15 分・1 回限りのアップロード URL を発行する | `purpose`, `params` | `url`, `expires_at`, `purpose`, `method`（`POST`）, `content_type`（`multipart/form-data`）, `file_field`（`file`）, `headers`, `max_bytes`, `curl_example` | いいえ（破壊的でない） |
| `get_asset_download_url` | Project にアップロードされた画像・動画・音声（アセット）のダウンロード URL（15 分） | `project_id`, `asset_id` | `url`, `expires_at`, `file_name` | はい |

### `list_jobs` の補足

- 順序は開始時刻（同時刻は `job_id`）の新しい順。`next_cursor` は「最後に返したジョブの位置」なので、ページの間にジョブが増えても減ってもページはずれない。不正な `cursor`・`state`・`error_code`・時刻・`limit` は `validation`。
- `error_code` は、失敗の理由が `<code>: <message>`（ツールのエラーと同じ形）のときの `<code>`。`job` テーブルの行が持つ理由（ジョブキューがワーカーの `error` をそのまま書いたもの。例: `interrupted by shutdown`）や Probe の理由には `<code>` が無く、`error_code` は空（`state: failed` では絞れる）。その失敗の原因は、ジョブキューが `job_id` と理由を付けて書く ERROR 行（`job failed`）を `get_app_logs` の `attrs: {"job_id": …}` で引く。
- `error_id` は、`internal` の失敗（編集ステージの Editor Judge・音声・書き出しが予期しないエラーで終わったときなど、Nefos Video がエラーを作った時点で原因をログに書いたもの）にだけ付く。`get_job` も同じ値を返す。
- `message`・`error` は、`get_job` と同じ文面から、既知の形の秘密を `[redacted]` にしたもの。
- `next_steps`（Issue #1001）は、**企画（`kind=plan`。`post_chat_message` などで始まる Project の企画）のジョブが、LLM の API キー未設定で失敗したときだけ**付く、続けるためにすることの文章。(1) `set_credential` / `start_chatgpt_login` / `set_llm_assignment` で LLM を使えるようにし、`post_chat_message` で何かメッセージを送って企画を続きから再開する、(2) LLM なしで進めるなら `create_character` で登場人物を直接作る、の 2 つを書く。失敗の文面（`error`）は書き換えず、その下に足す。企画の失敗理由に「登場人物の下書き」の文（Issue #1022。Brief の添付画像から下書きの Character を作ったとき、`planadvice.DraftNote`）が付いているときは、(2) が「下書きを直す」になる: `get_world_state` の `characters` で `draft` が `true` のものを `update_character` で書き足す（保存すると `draft` は `false` になる）、`assign_character_reference` で顔・全身の画像を変える、足りない登場人物は `create_character` で作る。下書きは企画が LLM 未設定で止まった時点（`agent/orchestrator`）で、LLM を使わず Brief の添付画像 1 枚につき 1 件（名前は仮の「登場人物 1」から連番、その画像が face 参照）を、World State の本線に Character が 1 つも無いときだけ作る。再実行しても増えず、画像でない添付・20 MB を超える画像は飛ばす。同じ文は `list_chat_messages` の `progress` のメッセージの `job.next_steps` にも付く。ほかの失敗・ほかの種類のジョブには付かない（省略）。

### `get_app_logs` の補足

- 不正な `level`・時刻・`limit`・`attrs` は `validation`。ログのディレクトリが無いビルドは `unavailable`。
- 1 行の属性は文字列が 2,000 文字で切られる。パースできない行は読み飛ばす。ログを書くときの属性名がそのままキーになる（`project_id`・`shot_id`・`job_id`・`tool`・`err` など）。
- 秘密の扱い: ログへは書かない（キーストア・トークンのサービス・アダプターは値をロガーに渡さない）。読み取りでは、既知の形（署名付き URL の署名 `Signature=`・`X-Amz-Signature=` の値を含む。同じ URL の `X-Amz-Credential`・`X-Amz-Date`・`Expires` など、ほかのクエリは残す）と、キーストアにある API キー・Hugging Face トークンの値を伏せる。名前が `token`・`secret`・`password`・`api_key`・`authorization` などの文字列の属性は値を丸ごと `[redacted]` にする。伏せたあとの文字列で絞り込むので、`keyword` や `attrs` で秘密を探り当てることはできない。

### チャットとの対応（#1140）

アプリ内チャットからも、MCP と同じサービスを通して次の設定を頼める（`spec/components/chat-settings-operations.md`）。チャットは確認カードの後に実行し、API キーだけは発言に書かず入力欄のカードで受ける（MCP の `set_credential` に相当）。

| チャットの操作 | 対応する MCP ツール |
|---|---|
| `set_credential` / `set_video_provider` | `set_credential` / `set_video_provider` |
| `install_model` / `install_model_engine` / `install_hf_file` / `install_local_runtime` | 同名のツール（[mcp-tools-model-manager.md](mcp-tools-model-manager.md)） |
| `set_model_assignment` / `set_llm_assignment` | 同名のツール（[mcp-tools-settings-policy.md](mcp-tools-settings-policy.md)・[mcp-tools-chatgpt.md](mcp-tools-chatgpt.md)） |
| `add_lora` | LoRA の取り込み（`create_upload_ticket` の `purpose=model_lora_import`・[mcp-tools-model-manager.md](mcp-tools-model-manager.md)） |
| `export_video` / `get_export_download_url` / `export_project_bundle` | `export_video` / `get_export_download_url` / `export_project_bundle` |
| `assign_character_reference` | 同名のツール（[mcp-tools-world-notes.md](mcp-tools-world-notes.md)） |

ffmpeg・FaceFusion の実行ファイルの場所と MCP のトークンはチャットでは変えない（MCP も同じ扱い）。

### プロバイダー ID（`provider`）

`anthropic`・`openai`・`google`・`flux`・`kling`・`kling4`・`seedance`・`runway`・`minimax`・`alibaba`・`luma`・`openrouter`・`fal`・`replicate`・`topaz`・`elevenlabs`・`synclabs`・`typesafe`・`cloudflare`（画面の「API キー」と同じ 19 個。`openrouter`・`fal`・`replicate` は動画モデルの API プロバイダーのキー〔#1136〕。`list_credentials` が返す一覧が正）。未対応の値は `validation`。

### アップロードの用途（`purpose`）

| purpose | `params` | 上限 | 結果 |
|---------|---------|------|------|
| `import_bundle` | なし | 8 GiB（`service.MaxBundleBytes`） | `{"project_id"}`（バンドルから新しい Project を作る。同じ ID があれば `conflict`） |
| `reference_image` | `project_id`（必須）, `kind`（必須: character / product / location / style / lighting）, `name`（必須）, `tags`（カンマ区切り） | 画像 20 MB | `{"reference_id", "asset_id"}`（Reference Library に登録） |
| `character_voice_reference` | `series_id`（Series の正本の登場人物のとき）か `project_id`（Project の登場人物のとき）のどちらか一方, `character_id`（必須）, `text`（書き起こし、500 文字以内）, `language`（`ja` 既定 / `en` / `zh` / `ko` / `yue`） | 音声 10 MB（`.wav/.mp3/.flac/.ogg/.m4a`、3〜10 秒。長さは ffprobe があるときだけ検証） | `{"series_id"?, "project_id"?, "character_id", "voice_reference"}`（登場人物の参照音声を置き換える。[mcp-tools-world-notes.md](mcp-tools-world-notes.md)「参照音声」） |
| `character_voice_training_clip` | `series_id`（Series の正本の登場人物のとき）か `project_id`（Project の登場人物のとき）のどちらか一方, `character_id`（必須）, `text`（書き起こし、500 文字以内。必須） | 音声 10 MB（`.wav/.mp3/.flac/.ogg/.m4a`、2〜30 秒。長さは ffprobe が要る。合計 60 秒〜30 分・200 個まで） | `{"id", "name", "text", "duration_ms", "seconds"}`（声の学習に使う音声を 1 つ足す。[mcp-tools-world-notes.md](mcp-tools-world-notes.md)「声の学習」） |

用途は各ドメインのパッケージが `Files.RegisterUpload` で足す（チャットの添付・音声サンプルなど）。足したら、この表かドメイン別のファイルに書く。

単発生成の用途 `gentest_reference`（入力画像。画像だけ）と `gentest_audio`（入力の音声ファイル。WAV・MP3・FLAC・OGG・M4A・50 MiB。結果 `{"audio_id", "mime_type"}`。Issue #1153）は [mcp-tools-generation-test.md](mcp-tools-generation-test.md) の「アップロードの用途とダウンロードの種類」に書く。

### ファイル URL の使い方

```text
# アップロード: create_upload_ticket の url に multipart で 1 回だけ送る（Authorization は不要）
curl -X POST -F 'file=@/path/to/file' 'http://100.101.102.103:8788/mcp-files/<ticket>'
# → 201 {"purpose": "...", "result": {...}}    失敗: {"error": {"code": "...", "message": "..."}}

# ダウンロード: 返された url を GET する（Range 可。15 分以内なら繰り返せる）
curl -OJ 'http://100.101.102.103:8788/mcp-files/<ticket>'
```

ステータス: 無効・期限切れ・使用済み・方向違いは 404、サービスの検証の失敗は 422、上限超過は 413、発行したトークンが失効していれば 401。

## ドメイン別

ドメインごとのツールは、次のファイルに足す。

| ドメイン | ファイル |
|---------|---------|
| （基盤: このファイル） | `mcp-tools.md` |
| Project・Brief・チャット・バンドル | [mcp-tools-projects-chat.md](mcp-tools-projects-chat.md) |
| Scene・Shot・Director・生成・Judge・Repair・Take | [mcp-tools-shots-generation.md](mcp-tools-shots-generation.md) |
| World State・Reference Library・Branch・バージョン・Series・メモ | [mcp-tools-world-notes.md](mcp-tools-world-notes.md)（対応表: [mcp-tools-world-notes-coverage.md](mcp-tools-world-notes-coverage.md)） |
| Project 設定・Brand・原価・制作指標・全体設定（LLM・モデル・動画モデルの API プロバイダー・音声・口パクのプロバイダー・更新） | [mcp-tools-settings-policy.md](mcp-tools-settings-policy.md) |
| ローカル・代替モデル（ComfyUI・OpenAI 互換の接続先とモデル） | [mcp-tools-local-models.md](mcp-tools-local-models.md) |
| 複数案（提案・比較・生成・見積もりの確認・提出セット） | [mcp-tools-variants.md](mcp-tools-variants.md) |
| ComfyUI ワークフロー（保存・取り込み・実行・Shot への固定） | [mcp-tools-workflows.md](mcp-tools-workflows.md) |
| ChatGPT でログイン（ログイン・ログアウト・状態・画像生成の ON/OFF） | [mcp-tools-chatgpt.md](mcp-tools-chatgpt.md) |
| モデルマネージャー（ComfyUI エンジン・ローカルモデルのカタログと導入・ライセンスの同意） | [mcp-tools-model-manager.md](mcp-tools-model-manager.md) |
| 単発生成（プロジェクトに属さない画像・動画の比較生成・履歴・プロンプト履歴・プロジェクトへの取り込み） | [mcp-tools-generation-test.md](mcp-tools-generation-test.md) |
| 編集（Edit Timeline・音声・書き出し） | [mcp-tools-editor-review.md](mcp-tools-editor-review.md) |
| レビュー（依頼・受信箱・コメント・判定） | [mcp-tools-editor-review-reviews.md](mcp-tools-editor-review-reviews.md) |

MCP ツールの対象外: MCP サーバー自身の設定（待ち受け先の変更・トークンの発行・失効）は設定画面だけで行う（エージェントが自分のアクセス権を変えないため）。

## 改訂履歴

| 版 | 日付 | 変更内容 | 変更理由 |
|----|------|---------|---------|
| 1.0 | 2026-10-24 | 新規作成。規約と基盤のツール（`get_server_info`・`list_projects`・`get_job`・`list_credentials`・`set_credential`・`delete_credential`・`list_upload_purposes`・`create_upload_ticket`・`get_asset_download_url`）、アップロードの用途 `import_bundle`・`reference_image` | Issue #830。画面の全操作を MCP ツールにするための基盤 |
| 1.1 | 2026-10-24 | 「ドメイン別」に 6 ファイル（Project・チャット／Shot・生成／World・メモ／設定・Brand／編集／レビュー）を載せ、MCP サーバー自身の設定を MCP の対象外にすると書いた | Issue #830。画面の全操作の MCP ツール化 |
| 1.2 | 2026-10-24 | 「ドメイン別」に `mcp-tools-chatgpt.md`（ChatGPT でログイン）を足した | Issue #832。ChatGPT のログイン・ログアウト・状態・画像生成の ON/OFF の MCP ツール |
| 1.3 | 2026-10-25 | 「ドメイン別」に [mcp-tools-local-models.md](mcp-tools-local-models.md)（ローカル・代替モデル）を足した | Issue #831。ComfyUI・OpenAI 互換の接続先とモデルの操作を MCP ツールにする（#830 の方針: 画面の全操作を MCP で操作できる） |
| 1.4 | 2026-10-25 | 「ドメイン別」に [mcp-tools-model-manager.md](mcp-tools-model-manager.md)（モデルマネージャー）を足した | Issue #833。ComfyUI エンジン・モデルのカタログ・導入・同意・試し生成を MCP ツールにする（#830 の方針） |
| 1.5 | 2026-10-25 | 「ドメイン別」に [mcp-tools-workflows.md](mcp-tools-workflows.md)（ComfyUI ワークフロー）を足した | Issue #834。保存したワークフローの一覧・取り込み・実行・Shot への固定を MCP ツールにする（ノード画面は対象外） |
| 1.6 | 2026-10-26 | 「ドメイン別」に [mcp-tools-generation-test.md](mcp-tools-generation-test.md)（生成テスト）を足し、モデルマネージャーの試し生成のツールをそこへ統合した | Issue #835。モデル × プロンプトの比較生成・履歴・取り込みを MCP ツールにする（#830 の方針） |
| 1.7 | 2026-10-31 | `get_job` の出力に `error_code`・`project_id`・`ended_at` を足し、`job_id` が履歴（30 日・10,000 行）に残って再起動後も引けることを書いた。状態の決め方は変えない | Issue #890（親 #889） |
| 1.8 | 2026-10-31 | 基盤のツールに `get_app_logs`（アプリログの読み取り。レベル・時刻・件数・キーワード・属性で絞り込み、秘密は返さない）を足した | Issue #891（親 #889） |
| 1.9 | 2026-10-31 | `list_jobs`（履歴の一覧。種別・状態・エラーコード・Project・期間で絞り込み、新しい順・カーソルのページング）を足し、`get_job` に `error_id` を足した。`internal` エラーに相関 ID `error_id` を持たせ、ログの ERROR 行・エラーの文面・ジョブの履歴・`get_job` / `list_jobs` に同じ値を載せ、`get_app_logs` の属性の絞り込みでログ行をたどれることを規約に書いた | Issue #892（親 #889） |
| 1.10 | 2026-11-01 | アップロードの用途の表に `character_voice_reference`（登場人物の参照音声。Series の正本か Project の登場人物）を足した | Issue #919（#912）。参照音声の MCP の入口 |
| 1.11 | 2026-11-01 | ツールの一覧の「全体設定」の行に、音声・口パクのプロバイダー（`get_audio_providers`・`set_audio_providers`。`mcp-tools-settings-policy.md`）を足した | Issue #924。ツールの詳細は [mcp-tools-settings-policy.md](mcp-tools-settings-policy.md) |
| 1.12 | 2026-11-01 | `generate_audio` のジョブの結果に、ローカルからクラウドに切り替えた実行のときだけ `provider_notes`（切り替えの理由の配列）が付くことを [mcp-tools-editor-review.md](mcp-tools-editor-review.md) に足した | Issue #912。`model-adapters-m3.md` §14.10 が「ジョブの結果に書く」と言っていたのに、実装がチャットの要約にしか書いていなかったため |
| 1.13 | 2026-11-02 | `get_job` の出力に `progress`（ローカル ComfyUI の生成のステップ・%・残りの見積り。取れないときは省く）を足した | Issue #966（#914 の `get_gpu_status` と同じ進みの記録を使う） |
| 1.14 | 2026-11-02 | `get_job` の `progress` に、ノードのステップが終わっていて残りが無いときは `eta_unavailable`（ステップがまだ進んでいない）を付けないことを書いた | #983 の統合レビュー指摘。完了したノードに「まだ進んでいない」と出る誤りを直した |
| 1.15 | 2026-11-03 | `get_job` の `progress` に `elapsed_seconds`（ComfyUI に渡してからの経過秒。モデルの読み込み中も増える）を足した。`eta_seconds` はいま動いているノードだけの残りで、ジョブ全体の残りではないことを書いた | Issue #1002 |
| 1.16 | 2026-11-03 | `get_job` と `list_jobs` の出力に `next_steps`（企画のジョブが LLM の API キー未設定で失敗したときだけ、続けるためにすること）を足した | Issue #1001。LLM が止まった Project で、何をすれば続けられるかが画面にも MCP にも出ていなかった |
| 1.17 | 2026-11-03 | `get_job` / `list_jobs` の `next_steps` が、企画の失敗理由に登場人物の下書き（Brief の添付画像から作ったもの）の文があるときは「下書きを直す」案内になる。`error` にその文が足される | Issue #1022（#1001 の残り） |
| 1.18 | 2026-11-04 | アップロードの用途の表に `character_voice_training_clip`（登場人物の声の学習に使う音声）を足した | Issue #936。GPT-SoVITS の fine-tune の MCP の入口 |
| 1.19 | 2026-11-10 | ツールの一覧の「全体設定」の行に、動画モデルの API プロバイダー（`get_video_provider`・`set_video_provider`）を足した。`list_credentials`・`set_credential` の `provider` に `openrouter`・`fal`・`replicate` が増えた | Issue #1136。ツールの詳細は [mcp-tools-settings-policy.md](mcp-tools-settings-policy.md) |
| 1.20 | 2026-11-10 | 「チャットとの対応」を足した。アプリ内チャットから同じ設定を頼める（#1140） | Issue #1140 |
| 1.21 | 2026-11-10 | 画面名・機能名の「生成テスト」を「単発生成」に改めた（本文の文言だけ。仕様は変えない。過去の改訂履歴の文は当時のまま） | Issue #1137 |
| 1.22 | 2026-11-11 | 「プロバイダー ID」の一覧に `openrouter`・`fal`・`replicate` を足した（画面の 18 個と同じ）。1.20 の行に欠けていた変更理由の欄を足した | PR #1141 のレビュー指摘 |
| 1.23 | 2026-11-19 | 本文の製品名の表示を「MAM」から「Nefos Video」に改めた（過去の改訂履歴の文は当時のまま） | #1170: 製品名を MAM から Nefos Video に変更（表示名のみ。識別子・パス・実行ファイル名は変更しない） |
| 1.24 | 2026-11-15 | 「アップロードの用途」の表の下に、単発生成の用途 `gentest_reference`・`gentest_audio`（Wan 2.2 S2V の音声ファイル。WAV・MP3・50 MiB）の置き場を足した | Issue #1153（関連: #1014・PR #1152） |
| 1.25 | 2026-11-16 | `gentest_audio` の形式を WAV・MP3・FLAC・OGG・M4A に広げた。`get_asset_download_url` の対象に Project の音声アセットを足した | Issue #1153 |
| 1.26 | 2026-12-24 | `get_job` に `activity`（経過時間と、生成が進んでいるか）を足した | Issue #1301 |
| 1.27 | 2026-12-24 | 「ドメイン別」に [mcp-tools-variants.md](mcp-tools-variants.md)（複数案）を足した | Issue #1302 |
