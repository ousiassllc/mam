# API 仕様: 全体の設定画面（`/settings`）のルートと応答

[endpoints.md](endpoints.md) §1 の `GET /settings` の行の本体。画面の作りは [../components/settings-screen.md](../components/settings-screen.md)（枠・ナビ・概要）・[../components/settings-screen-categories.md](../components/settings-screen-categories.md)（分類ごとの一覧とモーダル）、部品は [../components/shared-ui-parts.md](../components/shared-ui-parts.md)、新しいルートの経緯と応答の決まりの下書きは [../components/settings-screen-routes.md](../components/settings-screen-routes.md)（Issue #847）。「ローカル・代替モデル」のルートは [endpoints-local-models.md](endpoints-local-models.md)。`endpoints.md` は行数の上限（300 行）に収めるため、この分類のルートはここに書く。

実装の段階（settings-screen.md §7）: ① ナビ・分類ごとの URL・概要、②-1 モーダルと一覧の行の部品、②-2 API キーとログイン、②-3 テキスト生成（LLM）、②-4 画像・動画モデル、②-5 ローカル・代替モデル、②-6 MCP サーバーが実装済み。

## 1. ページ（HTMX でないときはページ全体、HTMX のときは本体だけ）

すべて GET。`Cache-Control: no-store` と `Vary: HX-Request` を付ける（履歴の復元の再取得は `HX-History-Restore-Request: true` で、HTMX でも**ページ全体**を返す）。出す条件を満たさないルートは 404。

| Path | 内容 | 出す条件 |
|------|------|----------|
| `/settings` | **概要**。分類ごとのカード（`molecules.ToolCard`。名前・1 行の説明・いまの状態・「開く」）。先頭が「API キーとログイン」、続いて「テキスト生成（LLM）」「画像・動画モデル」「ローカル・代替モデル」「MCP サーバー」「ffmpeg」「バージョンとアップデート」、最後に「モデルマネージャー」（別の画面 `/tools/model-manager`）。カードの状態は設定ファイル・キーストアを読むだけで、外部へは通信しない | 常に |
| `/settings/api-keys` | API キーとログイン（API キーのカード、ChatGPT のログインのカード 3 枚） | 常に |
| `/settings/llm` | テキスト生成（Agent ごとの表。§3 の「表の行の保存」。使われない Agent は折りたたみ） | LLM のサービスがあるとき |
| `/settings/models` | 画像・動画モデル（画像の用途の表と Quality Policy の表。§3 の「表の行の保存」） | モデル設定のサービスがあるとき |
| `/settings/local-models` | ローカル・代替モデル（モデルマネージャーのカード・接続先のカード）。HTMX のときは本体だけ、HTMX でなければ分類のページ | `localmodels.Service` があるとき |
| `/settings/local-models/endpoints/:name` | 接続先のサブページ（接続先のカードと、そのモデルの表。モデルの追加・編集のフォームはこのページの中に開く）。タイトルは「設定: ローカル・代替モデル: <名前>」、ナビの現在の分類は「ローカル・代替モデル」。無い接続先は 404。名前が `new` の接続先（古い設定ファイルにだけある）は、追加フォームの URL に隠れるのでページが無い（一覧のカードがそう書く） | 同上 |
| `/settings/audio` | 音声・口パク（声と口パクのプロバイダー・ローカルの状態・この PC で動かせない理由・出典とライセンス・フォールバックのチェック。§5.3） | `audiosettings.Service` があるとき |
| `/settings/mcp` | MCP サーバー（今の区画をそのまま） | `app` が MCP サーバーを起動したとき |
| `/settings/facefusion` | FaceFusion（Python とフォルダのパス・探した結果・モデルのライセンス。§5.2.2）。**#1106 で、モデルマネージャーの `/model-manager/companion` の `#mm-facefusion` へ移った**（`GET` は 303。状態: 実装済み） | `facefusionsettings.Service` があるとき |
| `/settings/ffmpeg` | ffmpeg（ffmpeg と ffprobe のパスの欄と、探した結果。§5.2）。**#1106 で、`/model-manager/companion` の `#mm-ffmpeg` へ移る**（`GET` は 303。ダウンロード §5.2.1 のルートも移った。状態: 実装済み） | `ffmpegsettings.Service` があるとき |
| `/settings/update` | バージョンとアップデート（今の区画をそのまま） | 常に |
| `/settings/licenses` | 第三者のライセンス（`THIRD_PARTY_NOTICES.md` を埋め込んだ文字列を項目に分けた、グループごとの `<details>` の一覧。全文はページに入れない。§5.4） | 常に |
| `/settings/chatgpt` | HTMX: 今の区画の断片（`#chatgpt-panel`。クエリ `method` は読まない。ログイン中・ダウンロード中は区画が 2 秒ごとにこの URL を取り直す）。HTMX でなければ `/settings/api-keys` のページ全体で、`<link rel="canonical" href="/settings/api-keys">` を付ける（`/settings/chatgpt/models` も同じ） | ChatGPT のサービスがあるとき |
| `/settings/local-models/health` | 概要の「ローカル・代替モデル」のカード用: 接続先ごとの接続状態の断片（接続先ごとに接続テスト `localmodels.Service.TestEndpoint` と同じ確認を同時に行い、各 3 秒で打ち切る）。常に 200（接続先が無ければ空）、`Cache-Control: no-store` | `localmodels.Service` があるとき |

- ページのタイトルは概要が「設定」、分類が「設定: <分類名>」。ページ全体は `<nav aria-label="設定">`（現在の分類に `aria-current="page"`）と、分類の `<section id="settings-category">`（`h2#settings-category-title`）を持つ。分類を移るのは通常のリンク（`hx-boost` は使わない）。
- 分類の本文の区画は、API キーとログイン・画像・動画モデル（画像の用途の表・Quality Policy の表）・ローカル・代替モデル（「接続先」）・MCP サーバー（「トークン」）が `h3`（作り直した区画）、テキスト生成（LLM）は見出しの無い 1 つの区画（分類の `h2` が見出し）、ほかは今の区画のまま（見出しは分類の `h2` に統合され、区画の `h2` は出ない）。
- 概要のカードの「いまの状態」の文（例: 「設定済み 3 / 18」）は、サーバーが読める値だけで組み立てる。接続先の状態だけは `/settings/local-models/health` が後から差し込む（`hx-trigger="load"`。読めないときは空にする）。

## 2. モーダル

HTMX 専用の断片（`#mam-modal-body` に入る）。HTMX でない GET は 400 ではなく、該当する分類のページ全体を返す。

| Method | Path | 内容 |
|--------|------|------|
| GET | `/settings/credentials/:provider/edit` | API キーのモーダル。パスワード欄（`name=api_key`、`maxlength` は `service.MaxAPIKeyBytes`、`autofocus`、値は入れない）・「保存」・「キャンセル」、接続テストのあるプロバイダーは「接続テスト」も。未知の `provider` は 404（モーダルの断片）。キーストアが読めないときは理由と「閉じる」だけ |
| POST | `/settings/credentials/:provider/test` | API キーの接続テスト（§4）。フォーム `api_key`（空・空白だけなら保存済みのキー）。**保存しない**。接続テストの無いプロバイダーは 404。結果は `role="status"` の 1 行の断片（`#credential-test-result` に入る）。成功・キーが拒否された・通信できない・上限に達した・想定外の応答は、いずれも 200（要求自体は成功）。保存済みのキーが無く欄も空のときと、不正な入力は 422、保存済みのキーを読めないときは 503（どちらも同じ 1 行の断片）。キーは応答・ログ・URL のどこにも出さない。`Cache-Control: no-store` |
| GET | `/settings/llm/agents/:agent/edit` | LLM の Agent のモーダル（プライマリと代替の、モデル選択の欄（プロバイダーとモデルを一緒に選ぶ。`<role>.provider`・`<role>.model` の隠し `<input>`。使えないプロバイダーの警告・一覧にない保存済みモデルの警告つき）と、一覧にない名前を入れる `<input name="<role>.model_custom">`（`maxlength` は `llmassign.MaxModelBytes`）。既定を横に出す。「保存」・「この Agent を既定に戻す」・「キャンセル」）。未知の Agent は 404、固定（`--llm-config`）は 409（理由と「閉じる」だけ） |
| GET | `/settings/models/images/:purpose/edit` | 画像の用途のモーダル（主・代替のモデルの `<select>`、高速版を持つモデルがあるときだけ「高速版」）。開くたびに、いま選べるモデル（登録したローカルのモデルを含む）を読む。選べなくなった保存済みのモデルは「（現在は使えません）」つきで選択済みのまま。未知の用途は 404、固定・設定ファイルが読めないときは 409 |
| GET | `/settings/models/policies/:policy/edit` | Quality Policy のモーダル（主・代替の `<モデル>@<解像度>` の `<select>` とテイク数）。未知は 404、固定・設定ファイルが読めないときは 409 |
| GET | `/settings/chatgpt/:kind/login` | ログインのモーダル。`:kind` は `official` / `image` / `codex`（他は 404）。方式の選択（公式は「Continue with ChatGPT」のブラウザだけ、画像・Codex はブラウザかデバイスコード）。画像が OFF の `image` は 409、エンジンが無い `codex` は 409（理由の断片）。**`?poll=1`**: ログイン中のモーダルが 2 秒ごとに取り直す。ログイン中は進行の表示、終わっていたら成功で `HX-Trigger-After-Swap: modal-close` と区画（`#chatgpt-panel`）の OOB、失敗・取り消しは方式の選択に理由（失敗のとき）を添えて返す |
| GET | `/settings/local-models/endpoints/new`・`…/endpoints/:name/edit` | 接続先の追加・編集のモーダル。追加は名前・種類・`base_url`・同時実行数・タイムアウト・API キー（任意）と「入力中の内容で接続テスト」（`POST …/endpoints/test`。保存しない）。編集は `base_url`・同時実行数・タイムアウトだけ（名前と種類は文字）。**`?page=1`**: 接続先のサブページで開いたとき、保存はそのページの概要のカードを差し替える。固定ファイル（`--model-config`）は 409（理由の断片）、無い接続先の編集は 404 |
| GET | `/settings/mcp/bind/edit` | MCP の待ち受け先のモーダル（候補つきの 1 欄。保存済みのアドレスが入る） |
| GET | `/settings/mcp/tokens/new` | MCP トークンの発行のモーダル（名前の欄 1 つ） |
| GET | `/settings/chatgpt/models`・`/settings/chatgpt/codex/models` | 利用できるモデルの一覧のモーダル（読み取りだけ）。読めないときはその理由 |
| GET | `/settings/chatgpt/:kind/detail` | **#1005**。ChatGPT のカードの「詳細」のモーダル（読み取りと、その場の操作）。`:kind` は `official` / `image` / `codex`（他は 404 のモーダル「対象が見つかりません」）。HTMX でなければ `/settings/api-keys` のページ全体。本文: 公式は説明・トークンの期限・「Manage usage」、画像はリスクの一覧と（OFF の間）確認のチェックと「オンにする」、Codex は商用・ホスティングに使えない条件の全文・エンジンの詳細・パスの欄・「ログアウトして Codex 本体と CODEX_HOME も削除」 |
| GET | `/settings/audio/:choice/:provider` | **#1005**。音声・口パクのカードの「詳細」のモーダル（読み取りだけ）。`:choice` は `voice` / `lip-sync`、`:provider` は `cloud` / `local`。知らない値・ローカルのランタイムが無い `local`・読めない `audio.json` は 404 のモーダル。HTMX でなければ `/settings/audio` のページ全体。ローカルは状態・使えない理由・ビデオメモリ・出典とライセンス・商用利用の条件・はっきりしない依存 |

## 3. 保存・操作の応答の決まり（モーダルを使う操作）

| 結果 | 状態 | ヘッダー | 本文 |
|------|------|---------|------|
| 成功 | 200 | `HX-Trigger-After-Swap: modal-close`、`Cache-Control: no-store`（キーの保存・ログインの開始と終了） | 一覧の行の OOB（`<li id="…" hx-swap-oob="true">`）と、成功のトースト（`atoms.ToastOOB`。`role="status"`、3 秒で消える・同時に 1 つ）。モーダルの本文は空 |
| 入力の誤り | 422 | なし | モーダルの断片（`#mam-modal-body` に入り直す）。理由は `<p id="mam-modal-error" role="alert" tabindex="-1">`、問題の欄に `aria-invalid="true"`・`aria-describedby`・`autofocus`。**秘密の値は描き戻さない**（キーの欄は空に戻る） |
| 条件を満たさない（ChatGPT の画像が OFF・エンジン無し・登録できない） | 409 | なし | モーダルの断片（理由と「閉じる」） |
| 対象が無い | 404 | なし | モーダルの断片（「対象が見つかりません」と「閉じる」）。一覧は変えない |
| 保存先の失敗 | 503 | なし | モーダルの断片（保存できなかった理由。保存済みのキーは変わらない） |
| 通信断・非 HTML の失敗 | — | — | モーダルの中の `#mam-modal-failure`（`htmx:responseError` / `sendError` / `timeout`。`static/src/components/modal/`） |

- `main.ts` の `swapsErrorResponse` が HTML の 4xx/5xx を swap するので、422・409・404・503 の本文がそのまま `#mam-modal-body` に入る。
- `HX-Trigger-After-Swap` のイベントは、リクエストを出した要素がモーダルの本文の空によって DOM から消えるため、htmx 2.0.11 が `<body>` に起こし、`document` で聞く（2026-10-25 に `htmx.js` で確認）。
- OOB の行は `hx-swap-oob="true"` なので、行の `id` が一覧に無いと swap されない。行の `id` は、API キーが `credential-row-<provider>`（一覧 `credential-list`）、ChatGPT が `chatgpt-card-<kind>`（一覧 `chatgpt-cards`）。外部由来の値は `selector.ID` を通す。
- キーストアが保存のあとで読めなくなったときだけ、行の代わりに区画全体（`#credential-panel`、`HX-Retarget` + `HX-Reswap: outerHTML`）を「キーストアの状態を確認できません」つきで返す（保存は成功しているので、成功を失敗に見せない）。

### 表の行の保存（LLM・画像・動画モデル）

| Method | Path | 内容 |
|--------|------|------|
| GET | `/model-picker/:source` | モデル選択のモーダルの中身（Issue #1011。`:source` は `settings-llm`・`settings-image`・`settings-video` ほか。一覧・ソースは [../architecture/model-manager/model-filter.md](../architecture/model-manager/model-filter.md) §8.3）。バーの条件（§2 のキー）をクエリで受け、サーバーが絞ったカードを返す。未知のソースは 404。トークン・API キーは載せない。旧 `GET /settings/llm/agents/:agent/models/:role` は廃止した |
| POST | `/settings/restart` | 「再起動して反映」。フォーム `when_busy`（`refuse`（既定）/ `wait`。`stop` は MCP の `restart_app` だけ）。CSRF 必須。動いている作業が無ければアプリが終了して起動し直す（200 で欄 `#restart-panel`。応答が届かないことがある）。動いているとき `refuse` は **409** で作業の一覧つきの欄、`wait` は 200 で「作業が終わったら再起動します」。再起動できない版は 503、`when_busy` が不正なら 422。実行は [../architecture/restart.md](../architecture/restart.md) |
| GET | `/settings/restart` | 欄 `#restart-panel`（再起動で反映される設定の一覧とボタン）だけを返す。保存のあとに、本文の上の `#restart-slot` が読み直す。待っている設定が無く、答える内容も無いときは空 |
| PUT | `/settings/decision-models` | 判断モデル（Issue #1309）の保存。`GET /settings/llm` の「判断モデル」の区画のフォーム（ロール × `primary`/`fallback` × `provider`・`model`、`cloudflare_account_id`、`local_base_url`。プロバイダーが「使わない」の欄は無し）。成功は 200、呼べない割り当ては 422（入力を残して理由を出し、書かない）。どちらも区画 `#decision-models` を返す |
| PUT | `/settings/llm/agents/:agent` | 1 つの Agent の保存。フォーム `primary.provider`・`primary.model`・`primary.model_custom`・`fallback.provider`・`fallback.model`・`fallback.model_custom`（`*.model_custom` が空でなければ `*.model` より優先。前後の空白は落とす）。**保存済みの他の Agent と合わせて**検証して書く（`llmassign.Service.Save` に 1 件だけの `map`）。成功は 200、行（`<tr id="llm-row-<agent>" hx-swap-oob="true">`。**応答の先頭**。HTML のパーサーは先頭の `<tr>` だけを行として読む）・成功のトースト・`HX-Trigger-After-Swap: modal-close`。行に「再起動で反映」の印は出さない（#1006: 保存した割り当てはすぐ反映される）。422 は `InvalidError.Message`（例「Writer（脚本） のプライマリ: モデル名を入力してください」）をモーダルの `role="alert"` に出し、入力を残し、問題の欄に `aria-invalid` と `autofocus`。固定は 409、未知の Agent は 404、書き込みの失敗は 500 |
| DELETE | `/settings/llm/agents/:agent` | その Agent を既定に戻す（`Save` に既定の route を渡す。既定と同じ route は設定ファイルから消える）。`hx-confirm` は付けない（モーダルの中の操作で、いつでもやり直せる。オーナー決定）。応答は PUT と同じ |
| （廃止） | `/settings/llm/local`・`/settings/llm/local/test` | **#1104 で廃止**（状態: 実装済み。ルートを登録しない。404）。カード「ローカル LLM サーバー」の保存と接続テストは、モデルマネージャーの `PUT /model-manager/local-llm/connection`・`POST /model-manager/local-llm/connection/test` に移った（フォーム・状態コード・文言は同じ。[endpoints-model-manager.md](endpoints-model-manager.md) §1）。`GET /settings/llm` には、入力欄のない「ローカル LLM サーバー」のリンクのカード（`llm-local-link`・`llm-local-state`）だけが残る |
| PUT | `/settings/models/images/:purpose` | 1 つの画像の用途の保存。フォームは全体の保存と同じ欄の名前（`image_<用途>_<primary\|fallback>_model`・`…_fast`）。**その行だけ**検査して書く（`modelsettings.Service.SaveImage`。他の行は保存済みのまま。他の行が年齢確認で使えないモデルを指していても、この行の保存は止まらない）。成功は 200、行（`media-image-<purpose>`）・`#model-status`（注意とすべて既定に戻すの置き場。保存で変わるので同じ応答で OOB）・トースト・`modal-close`。**すぐに反映される**（再起動は要らない）。422・409・404・500 は上と同じ形（422 は選択を残す） |
| PUT | `/settings/models/policies/:policy` | 1 つの Quality Policy の保存（`policy_<…>_<primary\|fallback>`・`policy_<…>_takes`。`SavePolicy`）。応答は上と同じ（行は `media-policy-<policy>`） |

- 行の `id` と一覧: LLM は `llm-row-<agent>`（表 `llm-table`、折りたたみの表 `llm-unused-table`）、画像・動画は `media-image-<purpose>`（`media-images`）・`media-policy-<policy>`（`media-policies`）。開くボタンの `data-focus-key` は `edit-<agent>`・`edit-image-<purpose>`・`edit-policy-<policy>`（行が差し替わっても同じ）。
- 全体の保存・リセット（`PUT` / `DELETE /settings/llm`・`/settings/models`）は MCP のツールとテストのために残す。応答は分類の本文（LLM は `#llm-assignment-panel`、画像・動画は `#model-assignment`。`hx-swap="outerHTML"`）で、画面の「すべて既定に戻す」（`hx-confirm` つき）がこの `DELETE` を呼ぶ。
- 「画像・動画モデル」の選択肢は、ローカルのモデルを足す・消す応答には添えない（`#model-assignment` の OOB は外した。モーダルを開くたびに最新を読む）。

### 新しいルート（Issue #1136）

| Method | Path | 内容 |
|--------|------|------|
| PUT | `/settings/api-provider` | **#1136**。動画モデル（Kling）の API プロバイダー（[model-adapters.md §9.6](../architecture/model-adapters.md)）。フォーム `provider`（`official` / `openrouter` / `fal` / `replicate`）。`models.json` の `video_provider` に保存し、`localmodels.Service.Reload` で即反映する（`official` はキーを消す）。応答は `#credential-panel` の全体（先頭に選択、選んだ先のキー欄を先頭に）。200＋お知らせ、未知の値は 422、`--model-config` で固定されていると 409、`models.json` が読めないときも 422（`credential-error` に「画像・動画モデルの設定ファイルを読み込めません: …」。ファイルは書き換えず、区画は選択の代わりに理由〔`api-provider-problem`〕を出すまま。判定の順は、不正な値の 422、固定の 409、読めない 422）（いずれも `role="alert"` の文）。`Cache-Control: no-store`。`Services.Models` がないと登録しない（404）。キー（`openrouter` / `fal` / `replicate`）は `PUT /credentials/:provider` で保存する |

### 今のルートに起きた変更（パス・フォーム・状態コードは変えない）

| Method | Path | 変更 |
|--------|------|------|
| PUT | `/credentials/:provider` | 成功の本文が、区画ではなく**カードの OOB ＋成功のトースト＋ `#api-provider-models`（API プロバイダーの選択の下の「モデルごとの状況」。そこに「API キー: 設定済み／未設定」の行がある）の `hx-swap-oob` での差し替え（選択が出ていないときは足さない）＋ `HX-Trigger-After-Swap: modal-close`**。空・空白入り・長すぎるキーは 422（モーダルの断片）、キーストアの拒否は 503（同）、未知の `provider` は 422（赤いトースト）。キーは返さない |
| DELETE | `/credentials/:provider` | 成功の本文が**カード**（`hx-swap="outerHTML"`）＋成功のトースト＋ `#api-provider-models`（API プロバイダーの選択の下の「モデルごとの状況」。そこに「API キー: 設定済み／未設定」の行がある）の `hx-swap-oob` での差し替え（選択が出ていないときは足さない）。未設定でも 200。未知の `provider` は 422（トースト）、キーストアの拒否は 503（トースト） |
| POST | `/settings/chatgpt/:kind/login` | 本文が**モーダルの断片**（ブラウザ: 開いたことと認可 URL、デバイスコード: 確認 URL・コード・期限、どちらも 2 秒ごとの取り直しつき）＋区画の OOB。公式のデバイスコードは 422、画像が OFF は 409、エンジンが無い `codex` は 409（モーダルの断片に理由） |
| POST | `/settings/chatgpt/:kind/login/cancel` | ログインの中止。モーダルを閉じ（`HX-Trigger-After-Swap: modal-close`）、カードを OOB で差し替える |
| DELETE・PUT・POST | `/settings/chatgpt/…`（ログアウト・画像の ON/OFF・Codex の取得・中断・パス・更新） | 本文は今のまま区画（`#chatgpt-panel`、`hx-swap="outerHTML"`）。区画の中身がカードの一覧になった。**詳細のモーダルから送った操作**（画像の「オンにする」・Codex のパス・「ログアウトして…も削除」。リクエストの `HX-Target` が `mam-modal-body`）: 成功は 200 と `HX-Trigger-After-Swap: modal-close`、本文は区画の OOB（`hx-swap-oob="true"`）。失敗（422 など）は、モーダルの本文に `#mam-modal-error`（`role="alert"`）つきの詳細と、区画の OOB |
| GET | `/settings/local-models` | HTMX でなければ分類のページ全体、HTMX は本体だけ（上の §1）。今の断片（`#local-models-panel` の区画）はもう返さない |

## 4. API キーの接続テスト

`service.CredentialService.TestConnection` → `internal/credential/probe`。無料で読むだけの GET が公式ドキュメントにあるプロバイダーだけ（決定事項 5(a)）。外部への通信は 10 秒で打ち切り、別のホストへのリダイレクトは追わない（`httpclient.New`）。キーはヘッダーにだけ入れ、URL・ログ・応答には出さない。

| provider | 呼び出し | 公式資料の確認（2026-10-25） | 実キー |
|----------|---------|------------------------------|--------|
| `anthropic` | `GET https://api.anthropic.com/v1/models?limit=1`（`x-api-key`・`anthropic-version: 2023-06-01`） | モデル一覧 API の記載を確認。ヘッダーはアダプター（`agent/modeladapter`）と同じ | 未検証 |
| `openai` | `GET https://api.openai.com/v1/models`（`Authorization: Bearer`） | 記載を確認 | 未検証 |
| `google` | `GET https://generativelanguage.googleapis.com/v1beta/models?pageSize=1`（`x-goog-api-key`。キーが不正なときの 400 も「拒否」） | 記載を確認 | 未検証 |
| `flux` | `GET https://api.bfl.ai/v1/credits`（`x-key`。残高を読むだけ） | `docs.bfl.ml` の OpenAPI に記載 | 未検証 |
| `runway` | `GET https://api.dev.runwayml.com/v1/organization`（`Authorization: Bearer`・`X-Runway-Version: 2024-11-06`） | `api.md` に記載（組織の残高と階層） | 未検証 |
| `elevenlabs` | `GET https://api.elevenlabs.io/v1/user/subscription`（`xi-api-key`） | 認証ヘッダー `xi-api-key` は公式の認証の頁で確認。このエンドポイントは記載を確認 | 未検証 |
| `topaz` | `GET https://api.topazlabs.com/account/v1/credits/balance`（`X-API-Key`） | 公式の FAQ に「通常の `X-API-Key` で残高を返す」と記載（2026-11-04）。クレジットを使わず読むだけ | 未検証 |
| `openrouter` | `GET https://openrouter.ai/api/v1/key`（`Authorization: Bearer`。キーの情報を読むだけ） | 記載を確認（2026-11-10、#1136）。モデルの API プロバイダー（公式 / OpenRouter / fal.ai / Replicate）で OpenRouter を選んだときに使うキー | 未検証 |
| `replicate` | `GET https://api.replicate.com/v1/account`（`Authorization: Bearer`。アカウントを読むだけ） | 記載を確認（2026-11-10、#1136）。同上で Replicate を選んだときに使うキー | 未検証 |
| `kling`・`kling4`・`seedance`・`minimax`・`alibaba`・`luma`・`fal`・`synclabs`・`typesafe` | なし | 読むだけの無料の API を公式資料で確認できなかった（`fal` は `Authorization: Key` で呼ぶ動画生成のキーだが、読むだけの無料の API が無い）。ボタンは出さず「保存したあと、最初の生成で確かめられます」を出す | — |

結果の分類: 2xx = 受け付けられた、401/403 = キーが拒否された、429 = 上限に達した、通信の失敗・タイムアウト = 通信できない、そのほか = 想定外の応答（ステータスコードを添える）。

## 5. 今のルートのまま残すもの

§3・§5.1 のとおり、LLM・画像動画（②-3・②-4）とローカル・MCP（②-5・②-6）の保存の応答は行の OOB に作り直した。全体の保存・リセット（`PUT`・`DELETE /settings/llm`・`/settings/models`）は今のルートのまま（§6）。

## 5.1 ローカル・代替モデルと MCP サーバーの保存の応答（②-5・②-6）

§3 の決まり（成功は行の OOB ＋トースト、モーダルの閉じる合図。誤りは 422 でモーダルの断片）に従う。パス・フォーム・状態コードは [endpoints-local-models.md](endpoints-local-models.md) §2 と [endpoints.md](endpoints.md) のとおり。応答の形だけが変わった。

| 操作 | 成功の本文 | 失敗 |
|------|-----------|------|
| `POST …/local-models/endpoints`（追加） | 新しいカードを `<ul hx-swap-oob="beforeend:#local-endpoints">` で足し、「接続先はまだ…」の文（`#local-endpoints-empty`）を `hx-swap-oob="delete"` で外す。モーダルを閉じる。API キーの保存だけが失敗したときは、接続先は追加したので、エラーのトースト（理由）とその状態コードで、カードは足す | 名前の重複は 409、入力の誤り（名前 `new`・リンクローカルのアドレス・数字でない値）は 422。どちらもモーダルの断片（理由と、キー以外の入力値）。固定ファイルは 409（理由だけ） |
| `PUT …/endpoints/:name`（変更） | カード（`#local-endpoint-<名前>`）を OOB で置き換える。フォームの `page=1` のとき（サブページで開いたモーダル）は、サブページの概要のカード（削除ボタンとモデルへのリンクが無い形）に置き換える | 422・409・404 は同上 |
| `DELETE …/endpoints/:name` | 残りのカードを一覧（`#local-endpoints`）に `innerHTML` で入れる（押したボタンが消えても、フォーカスは次のカードの同じボタンに戻る）。最後の 1 件なら「接続先はまだ…」の文を `beforebegin:#local-endpoints` で足す。トースト | 使用中のモデルがあると 422、固定は 409、無いと 404。いずれもトーストだけ（`HX-Reswap: none`）で、カードは残る |
| `POST`・`PUT …/endpoints/:name/models(/:model)` | サブページのエディタ（`#local-models-editor`）を空にし、モデルの行（`#local-model-<接続先>-<モデル>`）を OOB で置き換える（追加は表 `#local-models-table` に足し、「モデルはまだ…」の行を外す）。概要のカードも OOB で件数を直す。トースト。**`#model-assignment` は返さない**（「画像・動画モデル」は別のページで、開くたびに最新のモデルを選択肢にする） | 422・409 は、エディタの中にフォームと理由。404・固定は理由だけ |
| `DELETE …/models/:model` | 残りの行を表に `innerHTML` で入れる（先頭に置く。表の行は先頭でないと HTML として読まれない）。概要のカードを OOB で直す。トースト | 使用中は 422（トースト） |
| `GET …/endpoints/:name/models/new`・`…/:model/edit`・`POST …/models/start` | エディタの中のフォーム（ComfyUI は 2 段階）。固定ファイルは 409。HTMX でない `GET` は、接続先のサブページ全体 | |
| `PUT /settings/mcp/bind` | 待ち受け先のカード（`#mcp-bind-row`）を OOB で置き換え、トースト、モーダルを閉じる | 許されないアドレスは 422、開けない・保存できないは 500。モーダルの断片（理由と入力値） |
| `POST /settings/mcp/tokens` | **201**。モーダルの本文を「発行したトークン」に替える（`<input readonly>` の値・コピーのボタン・「閉じると二度と表示できません」）。表に新しい行（先頭 8 文字だけ）を足し、「発行済みのトークンはありません」の行を外す。**`HX-Trigger-After-Swap` は付けない**（モーダルを閉じない）。`Cache-Control: no-store`。値はこの応答の欄に 1 回だけ。モーダルを閉じると本文が空になる | 名前が空・長すぎるは 422（モーダルに理由と入力値）。値は出ない |
| `DELETE /settings/mcp/tokens/:id` | そのトークンの行を OOB ではなくそのまま（押したボタンのある行を `outerHTML` で）「失効済み」にして返す。トースト | 無いトークンは 404（トースト） |

行（`<tr>`）と表の本体（`<tbody>`）を OOB で足す・置き換えるときは、`<template>` に包む（HTML の構文解析は、`<tr>` を表の外で読むと捨てるため。htmx は `<template>` の中の OOB を読む）。`<ul>` に足すときは `<ul hx-swap-oob="beforeend:#…">` の子として、置き換えでない OOB は要素の**中身**が入ることに注意する。

## 5.2 ffmpeg の保存（Issue #856。#1106 で `/model-manager/companion/ffmpeg` へ移る）

> **#1106（状態: 実装済み）**: この節（§5.2・§5.2.1）の `PUT /settings/ffmpeg` と `/settings/ffmpeg/download…` は、`PUT`・`POST`・`DELETE /model-manager/companion/ffmpeg`・`…/download`・`…/download/cancel` に**そのまま移る**（本文・状態コード・文言・`data-testid` は変えない。ルートは [endpoints-model-manager.md](endpoints-model-manager.md) §1）。`GET /settings/ffmpeg` は 303 で `/model-manager/companion`。設定画面の分類・概要のカードは外れ、概要に「付随ソフト」のカード 1 枚になる（[../components/settings-screen-categories.md](../components/settings-screen-categories.md) §8）。

| 操作 | 成功の本文 | 失敗 |
|------|-----------|------|
| `PUT /settings/ffmpeg`（フォーム `ffmpeg`・`ffprobe`。空は指定なし） | **200**。分類の本文（`#ffmpeg-panel`。`hx-swap="outerHTML"`）に `role="status"` の結果（「保存しました。すぐに使われます（Nefos Video を再起動する必要はありません）」。両方空は「パスの指定を解除しました。…」）。`ffmpeg.json` に書く（両方空ならファイルを消す） | 絶対パスでない・実在しない・実行できないパスは **422**。書かずに、分類の本文に `role="alert"` の理由と入力値を返す（探し直さない）。ファイルを書けないは 500。CSRF は他の `PUT` と同じ |

ルートは `ffmpegsettings.Service` があるときだけ登録する（ない構成では 404）。方針は [../architecture/ffmpeg-lookup.md](../architecture/ffmpeg-lookup.md)。

### 5.2.1 ffmpeg のダウンロード（Issue #900）

`ffmpegdl.Service`（`Services.FFmpegDownload`）があるときだけ登録する（ない構成では 404）。応答の本文は、どれも**ダウンロードの部品**（`#ffmpeg-download`。`hx-swap="outerHTML"`）で、`Cache-Control: no-store`。進行中の部品は `hx-get=/settings/ffmpeg/download` `hx-trigger="every 2s"` で自分を取り直す（終わると付かない）。方針・取得元・検証・ライセンス・更新は [../architecture/ffmpeg-download.md](../architecture/ffmpeg-download.md)。

| 操作 | 成功 | 失敗 |
|------|------|------|
| `GET /settings/ffmpeg/download`（htmx） | **200**。いまの部品（進み具合の取り直し）。htmx でないときは `/settings/ffmpeg` のページ | - |
| `POST /settings/ffmpeg/download`（本文なし） | **200**。取得を始め（背景で、ダウンロード → 展開 → 動作確認 → 入れ替え）、進行中の部品を返す（「ダウンロードを始めました」）。すでに進行中なら何も始めず同じ部品（「すでにダウンロード中です」）。**ここで通信が始まる。ボタン以外に通信の契機は無い** | この環境で取得できない（Windows x64・macOS arm64 以外）は **409**（案内の文）。削除の最中（`ffmpegdl.ErrBusy`）も **409**（「削除しています。終わってからもう一度」）。保存先に書き込めない（読み取り専用の場所のポータブル版など）は **409**。空き容量が足りないは **507**（必要・空きの MB）。どれも通信の前に答える。ほかは **500**（ログに理由） |
| `POST /settings/ffmpeg/download/cancel` | **200**。取得を止めて（部分ファイルは残す。もう一度押すと続きから）、部品を返す。「中断しました」は失敗ではない | - |
| `DELETE /settings/ffmpeg/download` | **200**。入れた ffmpeg と記録とダウンロードの残りを消し、部品を返す（「削除しました。ほかの場所の ffmpeg が見つかればそれを使い、無ければ…」） | 進行中は **409**。この環境に取得したものが無いは **409**。消せなければ **500** |

取得の失敗は、部品の `role="alert"`（`data-testid=ffmpeg-download-install-error`）に出る: SHA-256・サイズの不一致（**ファイルは削除し、使わない**）、アーカイブの中身の不一致、実行できない、配布元が 404（Nefos Video を更新する）・そのほかの HTTP エラー、通信の失敗。取得に失敗しても、前に入れた版はそのまま残る。CSRF の対象（`POST`・`DELETE`）。

## 5.2.2 FaceFusion の保存（Issue #995。#1106 で `/model-manager/companion/facefusion` へ移る）

> **#1106（状態: 実装済み）**: `PUT /settings/facefusion` は `PUT /model-manager/companion/facefusion` に**そのまま移る**（フォーム・状態コード・文言は変えない）。`GET /settings/facefusion` は 303 で `/model-manager/companion`（モデルマネージャーの `GET …/companion/facefusion` が探し直しの取り直しを兼ねる）。Nefos Video は FaceFusion を取得しない（[../architecture/gentest/face-swap.md](../architecture/gentest/face-swap.md) §1。変えない）。

| 操作 | 成功の本文 | 失敗 |
|------|-----------|------|
| `GET /settings/facefusion` | 分類の本文（Python とフォルダの欄・探した結果・版と自己申告のライセンス・モデルの表（ライセンスの級つき）・標準の注意・ライセンスの出典のリンク） | — |
| `PUT /settings/facefusion`（フォーム `python`・`path`。空は指定なし） | **200**。分類の本文（`#facefusion-panel`。`hx-swap="outerHTML"`）に `role="status"` の結果（「保存しました。次の顔の入れ替えから使われます」「パスの指定を解除しました…」） | 絶対パスでない・実行ファイルでない・`facefusion.py` が無い・FaceFusion のフォルダでない: **422**、`role="alert"` の理由と、入力した値を欄に残す。何も書かない。設定ファイル（`facefusion.json`）が壊れているときは分類に `facefusion-problem`。書き込めないときは 500 |

ルートは `Services.FaceFusion`（`facefusionsettings.Service`）があるときだけ登録する（ない構成では 404）。ffmpeg と違い、保存したパスは**次の入れ替えからすぐ**使われる（起動時に組み立てるツールが無いため）。方針・引数・モデルの表は [../architecture/gentest/face-swap.md](../architecture/gentest/face-swap.md) §2。

## 5.3 音声・口パクの保存（Issue #924）

| 操作 | 成功の本文 | 失敗 |
|------|-----------|------|
| `PUT /settings/audio`（フォーム `voice_provider`＝`elevenlabs` / `fal` / `replicate` / `openrouter` / `local` / `irodori`、`lip_sync_provider`＝`synclabs` / `local`、`fallback_to_cloud`＝`1`。フォームに無い項目は保存済みのまま。`fallback_to_cloud` だけは、無ければオフ（チェックボックスの外れ）） | **200**。分類の本文（`#audio-panel`。`hx-swap="outerHTML"`）に `role="status"` の「保存しました。次の音声作成から使われます」。`audio.json` に保存し、再起動後も残る | **422**: 知らないプロバイダー、またはこの PC で動かせないローカル（macOS・NVIDIA の GPU 無し・ビデオメモリ不足など）。`role="alert"` にランタイム管理の理由とクラウドの案内。書かない。**409**: `audio.json` が読めない（書き換えない）。**500**: 書き込めない |

ルートは `audiosettings.Service` があるときだけ登録する（ない構成では 404）。規則は [../architecture/model-adapters-m3.md](../architecture/model-adapters-m3.md) §14.10、画面は [../components/settings-screen-categories.md](../components/settings-screen-categories.md) §9。同じ設定を MCP の `get_audio_providers`・`set_audio_providers` で読み書きできる（[mcp-tools-settings-policy.md](mcp-tools-settings-policy.md)）。

## 5.4 第三者のライセンス（Issue #910）

| 操作 | 成功の本文 | 失敗 |
|------|-----------|------|
| `GET /settings/licenses`（§1） | 分類のページ。グループ（`h3`＋件数）と、項目ごとの閉じた `<details>`（`data-testid="license-entry"`。`hx-get="/settings/licenses/<id>"`・`hx-trigger="toggle once"`）。**全文は入れない** | - |
| `GET /settings/licenses/:id`（HTMX。`:id` は項目の通し番号） | **200**。その項目の全文だけの断片（`<pre data-testid="license-text">`。プレーンテキスト。HTML としては読まず、`<`・`&` などはエスケープする）。`Cache-Control: no-store`・`Vary: HX-Request` は §1 と同じ | `:id` が無い項目は **404**。HTMX でない GET（アドレスを打ち込んだ・再読み込み）は分類のページ全体 |

どちらも GET で、状態を変えない（CSRF は要らない）。ルートは常に登録する。項目の出どころとグループは `internal/licenses.Catalog`（今は埋め込んだ `THIRD_PARTY_NOTICES.md`）で、項目が増えても、ルートの形・画面は変わらない。仕様は [../components/settings-screen-licenses.md](../components/settings-screen-licenses.md)。

## 6. 区画の保存の規則（LLM の割り当て・画像・動画モデルの全体の保存と、アップデート）。LLM・画像動画の画面は §3 の「表の行の保存」の表とモーダルに作り直した

旧 `GET /settings` の行（`endpoints.md` §1。Issue #847 で本文をここへ移した）から。

- 「API キー」は §2・§3・§4 のとおり作り直した（カード＋モーダル）。キーの保存・削除は今のパスのまま `PUT` / `DELETE /credentials/:provider`。キーストアが読めないときはその区画だけが「利用できません」になり、画面自体は 200 で返る。
- 「LLM の割り当て」は Agent ごとの主・代替の Provider / モデル、「画像・動画モデル」は画像の用途（`new_reference` / `edit_reference` / `preview` / `unified_openai`）ごとの主・代替モデルと「高速版」、Quality Policy ごとの主・代替の動画モデル（そのモデルが対応する解像度との組み合わせで選ぶ）とテイク数。どちらも保存済みの割り当て（データディレクトリの `llm.json` / `models.json`。無ければ既定値）を表示し、実行中のものではない。`--llm-config` / `--model-config`（`MAM_LLM_CONFIG` / `MAM_MODEL_CONFIG`）で固定されている区画は読み取り専用で、その旨を表示する。設定ファイルが読めない区画は、その理由だけを表示する（画面は 200）。
- 年齢確認がオフの間は、導入済みの成人向けモデルを画像・動画モデルの選択肢に出さず、それを指す保存済みの割り当ては「（現在は使えません）」を付けて選択済みのまま見せ、区画の上に注意（`model-assignment-gated`）を出す。保存は、その割り当てが残っていれば 422（[../architecture/model-manager/model-manager.md](../architecture/model-manager/model-manager.md) §6.1。Issue #848）。
- 割り当てが使えないときの注意（Issue #1113）: 保存した割り当てのうち、使えるモデルが 1 つもない行（主・代替とも API キーなし・未ログイン・未導入）は、区画の上に注意（`Warning`）として、**生成が実際にどうなるか**を言う。(1) 利用者が変えていない既定の行は「割り当てが使えないため、生成は条件に合う利用可能なモデル X（経路・費用の扱い）で行います。品質で選んだモデルではありません」、(2) 使える候補がない行・利用者が変えた行・起動オプションで固定した行は「使えるモデルがありません。生成は断られます」と、直す画面。画像はプレビュー・統合 OpenAI の用途を除く（Reference Pack が頼らない用途）。内容は [model-adapters.md](../architecture/model-adapters.md) §3.1 の `RouteReport`（MCP の `models.routes[]` と同じ）で、画面は生成を起こさない。

- 「バージョンとアップデート」（`updatepanel`）は実行中の版（開発ビルドは「開発版」）と、最後の確認の時刻・結果（最新・新版あり（取得中）・作業が動いているため待機中・エラーの種類・リリースなし・開発版）を表示し、自動更新に対応する Wails 版では「今すぐ確認」ボタンも出す（ヘッドレスの `cmd/server` は版だけ）。
- ランディングページ（`GET /`）の「設定」カードと `GET /projects/:id/settings` のリンクから開き、「← プロジェクト一覧に戻る」で戻る。キーの保存・削除は `PUT` / `DELETE /credentials/:provider`。LLM の割り当ては `PUT` / `DELETE /settings/llm`（Form `<agent>.<primary\|fallback>.<provider\|model>`。14 Agent すべて）、画像・動画モデルは `PUT` / `DELETE /settings/models`（Form `image_<用途>_<primary\|fallback>_model`・`image_<用途>_<primary\|fallback>_fast`・`policy_<fast\|balanced\|max_quality>_<primary\|fallback>`（値は `<モデル>@<解像度>`）・`policy_<…>_takes`）。PUT は既定と違う割り当てだけを設定ファイルへ書き（既定と同じものは書かないので、後で既定が変わればそれに従う。ほかのキー — `providers`・`retry`・`models`・`routing` など — は手書きのままそのまま残し、残るものが無ければファイルを消す）、DELETE はその区画の上書きだけを消す。書く前に起動時と同じ検査（`llm.LoadConfig` / `configcheck.Load`）を通し、画像・動画モデルは、そのモデルが対応しない解像度・動画モデルでないモデル・テイク数 0 以下・高速版を持たないモデルの「高速版」を 422 で断る。応答はどちらも区画（`#model-assignment` など）の HTML で、200 は、LLM が「保存しました。次の呼び出しからすぐ使われます（再起動は要りません）」（保存した割り当てを実行中のクライアントに渡す。`llm.Client.Apply`。#1006。[restart.md](../architecture/restart.md) §1）、画像・動画モデルが「保存しました。すぐに反映されます」（保存で Model Adapter を作り直す。#831）を添える（DELETE は「既定に戻しました。…」）。422 は理由と入力値付きで区画を返しファイルは変えない。固定された区画は 409、書き込みの失敗は 500。画像の用途で参照画像を使えないモデル（`modeladapter.AcceptsImageInputs` が偽。組み込みにはなく、参照画像を受け取れない登録モデルだけ）を選ぶと、そのモデルで作るときは参照画像を渡さず Prompt だけから作る（ログに警告。画面はその旨の注意を出す）。保存済みの `models.json` が終了した Imagen 4（`imagen-4`）を指していれば、読み込み時に Nano Banana（高速版は Nano Banana Lite）として表示・検査する（`spec/architecture/model-adapters.md` §6）

## 改訂履歴

| 版 | 日付 | 変更内容 | 変更理由 |
|----|------|---------|---------|
| 1.0 | 2026-10-25 | 新規作成。分類ごとのページ、API キーとログインのモーダル・接続テスト、モーダルの保存の応答の決まりを書いた | Issue #847。`endpoints.md` の行数上限（300 行）に収めるため、設定画面の分類のルートを別ファイルにした |
| 1.1 | 2026-10-25 | §6 に、年齢確認がオフの間の成人向けモデルの扱い（選択肢から外す・保存済みの割り当ては「（現在は使えません）」・保存は 422）を足した | Issue #848 が `endpoints.md` §1 の `GET /settings` の行に足した規則を、#847 で行をここへ移したのに合わせて移した |
| 1.2 | 2026-10-25 | LLM・画像動画の分類を表とモーダルにした。`GET /settings/llm/agents/:agent/edit`・`/settings/models/images/:purpose/edit`・`…/policies/:policy/edit`、`PUT`・`DELETE /settings/llm/agents/:agent`、`PUT /settings/models/images/:purpose`・`…/policies/:policy` を足した（§2・§3）。全体の保存・リセットは残し、応答を分類の本文にした。ローカルのモデルの変更の応答は `#model-assignment` を添えなくなった | Issue #847 段階 ②-3・②-4 |
| 1.3 | 2026-10-25 | §1 に接続先のサブページ（`GET /settings/local-models/endpoints/:name`）、§2 に接続先・MCP のモーダル（`GET …/endpoints/new`・`…/:name/edit`・`/settings/mcp/bind/edit`・`/settings/mcp/tokens/new`）、§5.1 にローカル・代替モデルと MCP の保存の応答（行の OOB、`#model-assignment` の OOB の廃止、トークンの発行の 201）を書いた。§5 の「実装していないもの」を「今のルートのまま残すもの」に改めた | Issue #847 ②-5・②-6 |
| 1.4 | 2026-10-25 | §1 の概要の接続先の状態を、読めないとき空にする（実装どおり）に直した。§6 のランディングページの入口の名前を、カードの現在の名前「設定」に直した | PR #849 の第 2 周の独立レビューの指摘 |
| 1.5 | 2026-11-01 | §1 に `/settings/ffmpeg` を、§5.2 に `PUT /settings/ffmpeg`（ffmpeg と ffprobe のパスの保存。使えないパスは 422）を足した | Issue #856 |
| 1.6 | 2026-11-01 | §5.2.1 に、ffmpeg と ffprobe のダウンロードのルート（`GET`・`POST`・`DELETE /settings/ffmpeg/download`、`POST /settings/ffmpeg/download/cancel`）を足した | Issue #900 |
| 1.7 | 2026-11-01 | §5.2.1 の `POST /settings/ffmpeg/download` に、削除の最中は 409 で断ることを足した（削除と導入が重ならないように） | Issue #900 |
| 1.8 | 2026-11-01 | §1 の表に `GET /settings/audio` を、§5.3 に `PUT /settings/audio`（声・口パクのプロバイダーとフォールバックの保存）を足した | Issue #924 |
| 1.9 | 2026-11-02 | §1 の表に `GET /settings/licenses` を、§5.4 に `GET /settings/licenses/:id`（項目の全文の断片）を足した | Issue #910 |
| 1.10 | 2026-11-03 | LLM のモーダルのモデル名を、プロバイダーごとの候補のプルダウンにした。`GET /settings/llm/agents/:agent/models/:role` を足し、`PUT /settings/llm/agents/:agent` に `*.model_custom` を足した | Issue #988 |
| 1.11 | 2026-11-03 | §5.2.2 に `PUT /settings/facefusion`（FaceFusion の Python とフォルダのパス）を足した | Issue #995 |
| 1.12 | 2026-11-03 | §5.2 に `GET /settings/chatgpt/:kind/detail`・`GET /settings/audio/:choice/:provider`（カードの「詳細」のモーダル）を足し、ChatGPT の操作を詳細のモーダルから送ったときの答え（`HX-Target` が `mam-modal-body`）を足した | Issue #1005 |
| 1.13 | 2026-11-03 | §5.2 に `PUT /settings/llm/local`・`POST /settings/llm/local/test` を足した（「ローカル LLM サーバー」のカード） | Issue #1008 |
| 1.14 | 2026-11-04 | LLM の Agent のモーダルの 2 つの `<select>` をモデル選択の欄（`GET /model-picker/:source`）にし、`GET /settings/llm/agents/:agent/models/:role` を廃止した。`PUT` のフィールド名は変えていない | Issue #1011 |
| 1.15 | 2026-11-06 | §5 の `PUT /settings/llm/local`・`POST /settings/llm/local/test` を廃止し、モデルマネージャーの `local-llm` へ移した（`GET /settings/llm` はリンクのカードだけ。状態は仕様のみ） | Issue #1104 |
| 1.16 | 2026-11-06 | §5.2・§5.2.1・§5.2.2 の ffmpeg・FaceFusion のルートを、モデルマネージャーの `companion` へ移した（`GET /settings/ffmpeg`・`/settings/facefusion` は 303。分類と概要のカードは外れる。状態は仕様のみ） | Issue #1106 |
| 1.17 | 2026-11-07 | §5.2・§5.2.1・§5.2.2 の ffmpeg・FaceFusion のルートの移し替え（#1106）を実装した。状態を「実装済み」にした（`GET /settings/ffmpeg`・`/settings/facefusion` は 303、`PUT`・`POST`・`DELETE` は 404） | Issue #1106 |
| 1.18 | 2026-11-07 | §5 の `PUT /settings/llm/local`・`POST /settings/llm/local/test` の廃止（#1104）を実装した。状態を「実装済み」にした（ルートは登録しない。404。`GET /settings/llm` はリンクのカード） | Issue #1104 |
| 1.19 | 2026-11-08 | §6 に、割り当てが使えない行の注意（生成が条件に合うモデルで行われるか、断られるか）を足した | Issue #1113 |
| 1.20 | 2026-11-10 | §3 の「新しいルート」に `PUT /settings/api-provider`（動画モデル〔Kling〕の API プロバイダーの選択。`models.json` の `video_provider` に保存して即反映。未知の値は 422、`--model-config` で固定中は 409）を足した（当初は §1 と書いたが、§1 は GET のページの表なので、1.23 で §3 の「新しいルート」の節に直した） | Issue #1136 |
| 1.21 | 2026-11-10 | §3 の `PUT`・`DELETE /credentials/:provider` の成功の本文に、`#api-provider-models` の OOB の差し替えを足した（キーの保存・削除のあと、プロバイダー選択の下の「API キー: 設定済み／未設定」が古いままにならない） | PR #1141 のレビュー指摘 |
| 1.22 | 2026-11-11 | §4 の接続テストの表に `openrouter`・`replicate`（実装の `credential/probe` にあるが書いていなかった）を足し、ボタンを出さない行に `fal` を足した | PR #1141 のレビュー指摘 |
| 1.23 | 2026-11-11 | §3 の `PUT /settings/api-provider` の行を「今のルートに起きた変更」（パス・フォーム・状態コードは変えない）の表から、新しい節「新しいルート」へ移した（新規のルートで、見出しと食い違っていた）。1.20 の「§1」は誤りで、§3 が正しい。ブラウザは選びが落ち着いてから（`change` の 600ms 後）この PUT を送る（[settings-screen-categories.md](../components/settings-screen-categories.md) §1.0）。キーストアが読めないときのカードの並びも選択に追従する | PR #1141 のレビュー指摘 |
| 1.24 | 2026-11-11 | §3 の `PUT /settings/api-provider` の行に、`models.json` が読めないときは 422 で断り、ファイルを書き換えず、区画は読めないときの表示（`api-provider-problem`）のままであること、判定の順（不正な値の 422 → 固定の 409 → 読めない 422）を足した（実装の `SaveVideoProvider` と `TestSaveProvider_AnUnreadableSettingsFileIsRefusedAndLeftAsItIs` に合わせた） | PR #1141 のレビュー指摘 |
| 1.25 | 2026-11-19 | 本文の製品名の表示を「MAM」から「Nefos Video」に改めた（過去の改訂履歴の文は当時のまま） | #1170: 製品名を MAM から Nefos Video に変更（表示名のみ。識別子・パス・実行ファイル名は変更しない） |
| 1.26 | 2026-11-28 | §2 の成功応答の説明を実装に合わせた: トーストは `atoms.SuccessToastOOB`（存在しない）ではなく `atoms.ToastOOB`、「閉じるまで残る」ではなく 3 秒で消える・同時に 1 つ（`toast.templ`・`toast.ts` の `TOAST_MS`）。コード・挙動は変えない | Issue #1226（仕様書と実装の乖離） |
| 1.27 | 2026-12-25 | §2 に `PUT /settings/decision-models` を足した | Issue #1309 |
