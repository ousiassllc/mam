# MCP ツール: 複数案（Plan Variants）

[`mcp-tools.md`](mcp-tools.md) の規約に従う、1 つの Brief から切り口の違う企画案を作って比べ、生成して提出セットにするツール（Issue #1302、[`spec/spec.md`](../spec.md) §16.1）。画面の「複数案」（[`endpoints.md`](endpoints.md)）と同じ `variantsvc.Service` を呼ぶ。実装は `backend/internal/mcp/tools/variants`。

| ツール | 説明 | 入力 | 出力 | readOnly |
|--------|------|------|------|----------|
| `propose_variants` | 同じ Brief・素材・Brand 制約から、切り口・フック・構成の違う Concept / Script をまとめて提案して保存する。何も生成しない。Brand の禁止表現に当たる案と切り口・フックが重なる案は除く。使える案が 2 件に届かなければ `conflict` | `project_id`, `count`（2〜5、省くと 3） | `list_variants` の出力と `rejected`（除いた件数） | いいえ（破壊的でない） |
| `list_variants` | 最新の提案の案を並べて返す。variant Project の ID を渡すと元の Project の一覧 | `project_id` | `project_id`, `project_name`, `set_id`, `items[]`: `variant_id`, `label`（A, B, …）, `angle`, `hook`, `intent`, `doc`（`concept` と `script`）, `phase`（`proposed` / `planning` / `awaiting_estimate` / `generating` / `awaiting_approval` / `stopped` / `ready` / `exported`）, `project_id`, `shots`, `shots_done`, `queued_jobs`, `gpu_waiting`, `export_id`, `auto_export`, `export_error` | はい |
| `generate_variants` | 選んだ案（`variant_ids` を省くと全案）ごとに Project を作って Scene / Shot を計画する。ローカル（0 USD）はそのまま生成が始まる。有料（音声を含む）・単価不明は `confirm_variant_estimate` まで始まらない。`export=true` で提出セット（READY になった案を自動で書き出す）。選ばなかった案は何も作らない | `project_id`, `variant_ids`, `export` | `list_variants` の出力 | いいえ（破壊的でない） |
| `get_variant_estimate` | 確認を待っている案（以前の提案の案も含む）の合計見積もりと予算上限との照合 | `project_id`, `variant_ids`（合計に含める案。省くと全部） | `lines[]`: `variant_id`, `label`, `angle`, `project_id`, `earlier`, `included`, `failed`, `planned`, `shots`, `takes`, `usd`, `audio_usd`, `unknown`, `unpriced`、`total_usd`, `unknown`, `ready`, `ceiling_usd`, `available_usd`, `over_budget`, `token` | はい |
| `confirm_variant_estimate` | `token` の見積もりで有料の生成を始める。計画中の案がある・見積もりが変わった・予算上限を超えるときは `conflict`。利用者の同意を得てから呼ぶ | `project_id`, `variant_ids`（見積もりと同じ）, `token` | `list_variants` の出力 | いいえ（破壊的でない） |
| `export_variant_submission` | 提出セットの ZIP のダウンロード URL（15 分）。中身は §16.1 | `project_id` | `url`, `expires_at`, `file_name`, `items[]`: `label`, `angle`, `video`, `thumbnail`, `memo`、`skipped[]` | はい |

## 画面との対応

| 画面の操作 | ツール |
|-----------|--------|
| `GET /projects/:id/variants` | `list_variants`・`get_variant_estimate` |
| `POST /projects/:id/variants` | `propose_variants` |
| `POST /projects/:id/variants/generate` | `generate_variants` |
| `POST /projects/:id/variants/confirm` | `confirm_variant_estimate` |
| `GET /projects/:id/variants/export.zip` | `export_variant_submission` |
| `GET /projects/:id/variants/:variantId/thumbnail` | なし（画面の表示だけ。サムネイルは ZIP に入る） |

## 改訂履歴

| 版 | 日付 | 内容 | 理由 |
|----|------|------|------|
| 1.0 | 2026-12-24 | 新規 | Issue #1302 |
| 1.1 | 2026-12-25 | 見積もり・確認が対象の `variant_ids` を取り、有料の音声の概算を含む | Issue #1302 のレビュー指摘 |
