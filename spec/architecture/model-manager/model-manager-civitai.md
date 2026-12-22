# モデルマネージャー: Civitai の原本からの取得

[model-manager.md](model-manager.md) の続き（`model-manager.md` が長いため別ファイル）。**カタログに載せたモデルのファイルを、Civitai の原本から直接取得する**（ログイン／API トークンが必須のものを含む）。実装は `backend/internal/modelmgr/fetch`（許可ホスト・取得）・`modelmgr/catalog`（検証）・`service/modelmanager/civitai`（トークン・拒否の文言）。画面は [../../api/endpoints-model-manager.md](../../api/endpoints-model-manager.md)、MCP ツールは [../../api/mcp-tools-model-manager.md](../../api/mcp-tools-model-manager.md)。Issue #1282。

## 1. 範囲

- 取得元はカタログに固定した URL だけ。**利用者が任意の Civitai の URL を入力して導入する機能と、Civitai のモデル検索は作らない**。
- Hugging Face からの導入（[model-manager-hf.md](model-manager-hf.md)）と、手元の LoRA の取り込み（[model-manager-lora.md](model-manager-lora.md)）は変わらない。
- Hugging Face・GitHub の URL の規則と許可ホストは変えない。

## 2. カタログ

- `files[].url`: `https://civitai.com/api/download/models/<version ID>?fileId=<file ID>`（どちらも正の整数）。**ほかのクエリ（`?token=` を含む）・`fileId` の省略・`civitai.com` 以外のホスト（`civitai.red` を含む）・`http` は `catalog.Validate` が断る**。
- `sha256`・`size` は他のファイルと同じく必須。取得後に検証し、合わなければ置かない。
- `requires_civitai_token`（省略可・既定 false）: 作者がログインを必須にしているモデル。true のモデルは Civitai のファイルを持つ（`catalog.Validate`）。

## 3. トークン

- 保存先は `credential.Store` のプロバイダー `civitai`（OS の安全な保存先。平文ファイルには書かない）。入力の検査は `credential.CleanAPIKey`（前後の空白を除き、空・途中の空白や改行・長すぎるものを断る）。
- 保存・置き換え・削除は、画面の「Civitai のトークン（任意）」の区画（`/model-manager/hf-external#mm-civitai`。Hugging Face のトークンと同じページ）と、MCP の `set_civitai_token`・`clear_civitai_token`・`get_civitai_token_status`。
- **画面・MCP に返すのは「設定済みか」と末尾の数文字だけ**。値はログ・エラー・応答のどこにも出さない（`get_app_logs` はキーストアの値として伏せる）。
- 分類ページの概要の行（`Hugging Face・外部の ComfyUI`）は、2 つのトークンの状態を並べて出す。

## 4. 取得の規則

- トークンは `Authorization: Bearer <token>` ヘッダーで、**`civitai.com` への最初の要求にだけ**付ける。URL（`?token=`）には入れない。Hugging Face のトークンは Civitai に送らない。
- **リダイレクト先（`b2.civitai.com`・署名つきのオブジェクトストレージ）には `Authorization` を送らない**。
- 許可ホスト（`fetch.CivitaiAllowedURL`。最初の URL とリダイレクトの各先に掛ける）: `civitai.com` とそのサブドメイン、Civitai の配信用の Cloudflare R2 のアカウント 1 つ（`5ac0637cfd0766c97916cefa3764fbdf.r2.cloudflarestorage.com` とそのサブドメイン）。`r2.cloudflarestorage.com` 全体は許さない（誰でもバケットを置ける）。HTTPS だけ・公開アドレスだけ（`safefetch`）も他の取得と同じ。
- Civitai の許可ホストは Civitai の URL のファイルにだけ使う。他のファイルの取得は Civitai に届かない。
- レジュームは他のモデルと同じ（`.part` に `Range` で続ける。続きの要求も `civitai.com` から取り直すので、署名つき URL の期限切れに影響されない）。

## 5. 導入前の確認と案内

`InstallModel`（画面・MCP・チャットの共通の入口）が、**ジョブを作る前**に確かめる。どれかで止まるときはジョブを作らず、何もダウンロードしない（画面は 422、MCP は `validation`）。

1. `requires_civitai_token` のモデルでトークン未設定: 同意の記録より前に止め、Civitai に要求しない（「このモデルの取得には Civitai のトークン（API キー）が要る」＋区画の場所と `set_civitai_token`）。
2. 成人向けの年齢確認・ライセンスの同意は他のモデルと同じ。
3. Civitai の必須ファイルのうち、これから取得するもの（導入済みで記録のあるファイルは除く）ごとに、**先頭 1 バイト**（`Range: bytes=0-0`）を取得と同じ規則で要求する。`requires_civitai_token` が無いモデルでも行う（作者は後からログインを必須にできる）。

| Civitai の応答 | 案内 |
|---|---|
| 401（トークン未設定） | 上の 1 と同じ文言 |
| 401（トークンあり） | 取得を認めなかった（無効・期限切れ、または作者がダウンロードを止めている）。モデルのページと区画で保存し直す |
| 403 | 取得できない（早期アクセス・有料・トークンの権限不足）。モデルのページで条件を確かめる |
| 404・410 | ファイルが見つからない（削除・公開終了） |
| 429 | ダウンロードの上限。時間をおく |
| その他・接続できない | 応答できない／接続できない |

ダウンロードの途中の 401・403（トークンの削除・失効、作者の設定の変更）は、同じ文言でジョブを失敗にする。任意のファイルが 401・403 のときは導入は成功にし、完了の文にファイル名と同じ案内を添える。`requires_civitai_token` のモデルは、カードに「Civitai トークンが必要」のバッジを出し、未設定のあいだは詳細に上の 1 の文言と区画へのリンクを出す。チャットの「導入して」も、トークン未設定なら同じ文言で断る。

## 6. テスト

偽の Civitai（`service/modelmanager/civitaitest`。本番の URL・ホストの規則・リダイレクトの規則のまま、接続先だけを 1 台の TLS サーバーに向ける）で、トークンが `civitai.com` にだけ付くこと・リダイレクト先で外れること・トークンがエラーとログに出ないこと・SHA-256 の不一致の拒否・レジューム・拒否の文言を確かめる。画面（`web/handler/modelmgr`）・MCP（`mcp/tools/modelmgr/civitaitools`）・ログ（`mcp/tools/logs`）・カタログ（`catalog/civitaitest`）のテストがある。

## 7. 未検証（実機・実ネットワーク）

| 項目 | 状態 |
|---|---|
| ログインが要るファイルを、実物の API キーで取得すること | **未検証**（キーが無い） |
| 配信先のホスト | 2026-12-22 に匿名で公開ファイルの `GET /api/download/models/<id>` を約 60 件確かめた: 307 の先は `b2.civitai.com`・`b2-large.civitai.com` と上の R2 のアカウント。Civitai が配信先を増やすと「取得できるホストではない」で失敗する（許可リストを足す） |
| 実物の Civitai からの大きなファイルの取得・レジューム | **未検証** |
| このカタログに Civitai の URL を持つモデル | `haruki-mix-kr2-v2-int8`（Issue #1283。`requires_civitai_token`）。実物のトークンでの取得と GPU での生成は**未検証** |

## 改訂履歴

| 版 | 日付 | 変更内容 | 理由 |
|----|------|---------|------|
| 1.0 | 2026-12-22 | 新規作成 | Issue #1282 |
| 1.1 | 2026-12-22 | §7: Civitai の URL を持つ最初のモデル（`haruki-mix-kr2-v2-int8`）を追加した | Issue #1283 |
