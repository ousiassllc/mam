# Model Adapter 選定（LLM / 画像生成 / 動画生成 / 音声）

`spec/architecture/overview.md` §2 の「エージェント推論用LLM連携」「外部生成モデル連携」を具体化し、どのプロバイダー・モデルを Model Adapter / Reasoning LLM Adapter の対象とするかを定義する。2026-09時点の最新モデルから選定。

## 1. 目的・原則

- **2層構造**: 自然言語推論を担う **Reasoning LLM Adapter**（Orchestrator/Producer/Writer/Director/Judge 等の思考エンジン）と、画像/動画生成を担う **Model Adapter**（`spec/components/overview.md` 既定義）は別レイヤーとして扱う。前者は Agent の「頭脳」、後者は「撮影機材」に相当する
- **ベンダーロックイン禁止**（`spec/overview.md` 「含まないもの」）: 各カテゴリで複数プロバイダーを採用し、Agent種別/用途/Quality-Costポリシーに応じてルーティングする。特定ベンダーのAPI仕様に Canonical Shot Spec や Agent ロジックを直接依存させない
- **Repair Agent の "Different Model" 戦略**（F-14）と **Quality/Cost Policy**（F-22: FAST/BALANCED/MAX QUALITY）は、本ドキュメントのプライマリ/代替の切り替えとして実装する
- 本書はプロバイダー候補と選定理由（アーキテクチャ決定）を記録するものであり、SDKバージョン・エンドポイント等の実装詳細は `internal/credential`, `internal/agent/*` 側で別途管理する
- 生成AI市場は変化が速いため、本書は半期ごとに見直す（§8）

## 2. Reasoning LLM Adapter（エージェント推論）

| Agent | プライマリ | 代替（Different Model / レート制限時） | 選定理由 |
|-------|-----------|--------------------------------------|---------|
| Orchestrator Agent | Anthropic Claude Opus系 | OpenAI GPT-5系 | 状態機械運用のような長時間・多段の自律タスクでのエージェントベンチマーク最上位。判断の一貫性が Core State Machine の安定運用に直結 |
| Producer Agent | OpenAI GPT-5系 | Claude Opus系 | Creative Brief からのコンセプト展開はクリエイティブライティング適性が高いモデルを優先 |
| Writer Agent | OpenAI GPT-5系 | Claude Opus系 | 脚本生成も同様にクリエイティブライティング適性を優先 |
| Director Agent / Storyboard Agent | Claude Opus系 | Google Gemini 3.1 Pro | Scene/Shot Planningという構造化出力の安定性・再現性を優先 |
| Art Director Agent | Google Gemini 3.1 Pro | OpenAI GPT-5系 | Reference Pack構築は参照画像解析を伴うマルチモーダル入力+ 大コンテキストが有利 |
| Prompt Planner | Claude Opus系 | Google Gemini 3.1 Pro | Canonical Shot Spec（YAML）という構造化出力の安定生成、Prompt Candidate Generation（Stability First/Acting First/Dynamic Camera）でのツール的思考。単発生成のプロンプトの英訳（[gentest/gentest.md](gentest/gentest.md) §3.1。Issue #913）と、単発生成のチャット（[gentest/gentest-chat.md](gentest/gentest-chat.md)。Issue #1138。モデルの提案・見積りの依頼の組み立て）にも、このルートを使う |
| AI Video Judge | Google Gemini 3.1 Pro | OpenAI GPT-5系 | 生成動画のフレーム/時間単位解析はネイティブマルチモーダル・長尺コンテキストに強いモデルを優先 |
| Repair Agent | Claude Opus系 | OpenAI GPT-5系 | Judge Issueに基づく複数戦略（Prompt修正/部分再生成/別モデル選択等）の選択はツール利用を伴うエージェントタスクの適性を優先 |
| Editor Agent / Editor Judge | Google Gemini 3.1 Pro | Claude Opus系 | Rough Cut全体の長尺タイムライン解析は大コンテキスト窓が有利 |
| Audio Director | OpenAI GPT-5系 | Claude Opus系 | Scene Emotion・編集テンポの解釈にマルチモーダル入力適性を優先 |
| Command Interpreter | Claude Opus系 | OpenAI GPT-5系 | 自然言語 DIRECTOR 指示 → 構造化操作への変換精度・一貫性を優先 |
| State Extractor | Google Gemini 3.1 Pro | Claude Opus系 | World State全体からの差分抽出は大コンテキスト窓が有利 |
| Final QC | Claude Opus系 | Google Gemini 3.1 Pro | Brand/Safety制約適合の厳格判定における一貫性を優先 |

注記: 現在の実装では、Orchestrator Agent と Final QC のモデル割り当て（`orchestrator` / `final_qc`）はどのコードからも参照されない。Orchestrator は Core State Machine の遷移を決定的に進め（Producer 以降の LLM 呼び出しは各 Agent の割り当てに従う）、Final QC は決定的なチェックのみを行う（`spec/components/overview.md`）。この 2 行は将来 LLM 判定を導入するための予約で、設定ファイルでこの 2 つの Agent のモデルを変えても動作は変わらない（全体の設定画面の「LLM の割り当て」では、この 2 つを折りたたみの「現在は使われません」にまとめる。値は編集・保存でき、検証は他の Agent と同じ）。

補足: 上表は各モデルの相対的な強み（Claude=長時間エージェントタスク・構造化出力の一貫性、GPT-5系=クリエイティブライティング・マルチモーダルツール利用、Gemini 3.1 Pro=長尺コンテキスト・マルチモーダル解析・価格対性能）に基づく初期割当であり、実装後のベンチマーク結果に応じて調整可能な設定値として扱う（ハードコード禁止）。

## 3. 画像生成 Model Adapter（Keyframe / Reference Pack）

| 用途 | プライマリ | 代替 | 選定理由 |
|------|-----------|------|---------|
| Character / Product / Location Reference（新規生成、テキスト正確性が必要な素材） | OpenAI GPT Image 2.6 Flare（`gpt-image-2.6-flare`。既定。Issue #1096） | Google Nano Banana（Gemini Image） | テキストレンダリング精度・製品写実性が高く、ラベル/ロゴ等 Brand Constraints 適合の素材生成に強い。Google の Imagen 4 は 2026-08-17 に終了し、参照画像を使える Nano Banana が代替になる。Flare は OpenAI が「速い反復」向けと位置づけるモデルで、従来の GPT Image 2（`gpt-image-2`）と 2.6 Sunburst（`gpt-image-2.6-sunburst`、細部の作り込み向け）も設定で選べる（§9.5） |
| Style / Lighting Reference、既存素材の参照ベース編集・差分変更 | Google Nano Banana（Gemini Image） | OpenAI GPT Image 2.6 Flare | 編集・変換・参照ベース変更・キャラクター一貫性維持に強く、World State継承の再生成に向く。代替の GPT Image 2.6 Flare も参照画像を受け取れるので、同一性の基準が代替でも保たれる |
| 高速反復・低コストプレビュー生成 | Black Forest Labs FLUX.2 | Google Nano Banana Lite（Gemini 3.1 Flash Lite Image、1K のみ） | オープンウェイトでセルフホスト可能（ベンダーロックイン回避の保険）、生成速度重視のCandidate Generation向き。代替は低遅延・低価格の Gemini 画像モデル |
| OpenAI系LLM（GPT-5）と認証・請求を統合したい場合 | OpenAI GPT Image 2.6 Flare | Google Nano Banana | 品質ベンチマーク最上位、GPT-5系のAgentと同一ベンダーで運用しやすい |
| ChatGPT のサブスクで描く場合（**非公式・既定 OFF**。設定画面で ON にするときにリスクを確認する） | GPT Image 2.6 Flare / 2.6 Sunburst / GPT Image 2（`gpt-image-2.6-flare:chatgpt-subscription` / `gpt-image-2.6-sunburst:chatgpt-subscription` / `gpt-image-2:chatgpt-subscription`） | 利用者が割り当てる | API キーなしで ChatGPT のプランの枠を使える。ChatGPT の内部 API（`chatgpt.com/backend-api/codex/responses` の `image_generation`）を使うため、予告なく使えなくなることがあり、公式のプレビューでは画像生成はサポート外で、プランの利用上限を消費する（`spec/architecture/chatgpt-signin.md` §5.2） |

利用者が登録した ComfyUI・OpenAI 互換 API の画像モデルも、上の用途（`new_reference` / `edit_reference` / `preview` / `unified_openai`）の主・代替に割り当てられる（OpenAI 互換は画像のみ。設計は [local-models.md](local-models.md)）。

> **注（Imagen 4 の終了と、参照画像を捨てる場合）**: Imagen 4（`imagen-4.0-*-001`）は Google が 2026-08-17 に終了した（後継は `gemini-nano-banana-2.1`。<https://ai.google.dev/gemini-api/docs/deprecations>）ため、識別子 `imagen-4` ごと組み込みから外した。保存済みの `models.json` が `imagen-4` を指していれば、起動時に Nano Banana へ読み替える（§6）。組み込みの 4 モデル（Nano Banana・Nano Banana Lite・GPT Image 2・FLUX.2）はどれも参照画像を受け取れるので、組み込み同士の代替では参照画像は捨てられない。参照画像を受け取れない登録モデル（`accepts_image_inputs` が偽のローカルモデル。[local-models.md](local-models.md)）が `edit_reference` などの主・代替に回ったときは、参照画像は警告ログを残して**黙って捨てられ**、プロンプトだけの新規生成になる（利用者への通知や失敗扱いはなく、画像の結果にも代替に回ったことは残らない）。その画像ではアップロード素材・World State の見た目やキャラクターの同一性は保たれず、以降の Judge の Identity 評価も参照なしで作られた画像が基準になる。同一性を保ちたい用途では、そのモデルを主・代替に割り当てない。

### 3.1 使えるモデルの選択（生成の開始前の確認・条件に合うモデルへの切り替え・実際に使ったモデルの記録。Issue #1113）

画像・動画の割り当て（§3・§4・§9.2）が、API キーのないモデルだけを指していても、使えるモデル（ChatGPT サブスクの画像、ローカルの ComfyUI の画像、ローカルの動画モデルなど）が他にあるなら、生成は止まらずにそれで進む。使えるモデルが 1 つもないときは、ジョブを積む前に、原因と直し方を添えて断る（Reference Pack がすべての Shot で失敗する・動画ジョブが始まらない、を起こさない）。

**「使える」の判定**: モデル一覧・単発生成（[gentest.md](gentest/gentest.md)）と同じ判定（API キーの登録・ChatGPT のログイン・ローカルモデルの導入と起動・[model-filter.md](model-manager/model-filter.md) の絞り込み）。生成のために別の判定は持たない。

**開始前の確認（preflight）**: Reference Pack の開始（`StartReferencePack`）と動画生成の開始（`start`。MANUAL / AUTO / MCP / 再生成 / 自動修復のどの入口も同じ）は、ジョブを積む前に次を確認する。確認はファイルとメモリの設定を読むだけで、ネットワークも課金も DB の書き込みも起こさない。

- 画像: Reference Pack が作る画像の用途（`new_reference` / `edit_reference`）のそれぞれに、使えるモデルがある
- 動画: Shot の Quality Policy・解像度・長さ・First Frame の有無に合う、使えるモデルがある
- ない場合は `ErrNoUsableModel`（エラーコード `no_usable_model`。[errors.md](errors.md)）で断る。理由は `generation.FailureReason(err)` が日本語で返す。割り当てのモデルごとの使えない理由と直す画面、条件に合って今使えるモデル（あれば）、直し方（API キーの登録・ChatGPT のログイン・ローカルモデルの導入・割り当ての変更）を含む。HTTP は 409、チャット・AUTO の自動起動の失敗通知・MCP も同じ文を返す
- ジョブが積まれてから実行までの間にモデルが使えなくなったとき（キーの削除など）は、ジョブが同じ判定を実行時にやり直し、同じ原因を失敗としてチャットに残す（Shot は PLANNING へ戻る）

**割り当てをどう扱うか**:

| 状況 | 既定の割り当て（利用者が変えていない役割） | 利用者が変えた割り当て・`PreferOpenAI`・起動オプションで固定した割り当て | Shot で固定した動画モデル |
|------|------|------|------|
| 主か代替のどちらかが使える | 割り当てのまま（主が使えなければ代替へ。§7・§9.3） | 同じ | 固定したモデルのまま |
| 主も代替も使えず、条件に合う使えるモデルがある | **条件に合う使えるモデル 1 つで生成する**（理由と通過しなかった割り当てを記録し、チャットと進捗に出す） | **替えない**。`ErrNoUsableModel` で断り、条件に合う使えるモデルを提案として添える | 替えない。同じく断る |
| 主も代替も使えず、条件に合うモデルもない | `ErrNoUsableModel` で断る | 同じ | 同じ |
| 割り当てが成人向けモデルで年齢確認がオフ | 経路ごと断る（[model-filter.md](model-manager/model-filter.md)）。成人向けモデル（カタログの成人向け・無検閲、Hugging Face から入れた NFAA のモデル、成人向けのファイルを読むワークフロー。年齢確認がオンでも）は自動では選ばない | 同じ | 同じ |

「利用者が変えた」とは、役割（画像の用途・Quality Policy）の経路が組み込みの既定（`DefaultConfig`）と違うこと、または起動オプションで割り当てを固定していること（`pinned`）。経路の違いは、使うモデルの選択（主・代替のモデル、動画は解像度を含む）だけで見る。Quality Policy の Take 数だけを変えても、モデルを選んだことにはならない（既定のモデルが使えなければ、条件に合うモデルへ替える）。設定画面の「既定に戻す」で既定に戻した役割は、また既定として扱う。**利用者が選んだものを黙って別のモデルに替えない**。替えるのは、利用者が選んでいない既定が、使えないときだけである。

**候補の条件**（すべて満たすものだけが候補。満たさない使えるモデルは「条件に合わない理由」を断りの文に出す）:

- 今使える（上の判定）。成人向けモデルでない。ライセンスが「不可」でなく、「商用 OK のモデルだけを使う」設定（[model-license.md](model-license.md)）を通る
- 用途: 画像は `edit_reference` なら参照画像を受け取れるモデルだけ。入力の画像がないと動かないワークフローは、画像には自動では選ばない（すべての画像に入力があるとは限らないため）。動画は動画モデルだけ
- 入力: Shot に Keyframe（First Frame）があるなら First Frame を受け取れる動画モデルだけ（音声つきの Shot の S2V は Keyframe を参照画像として受ける。下の「音声つきの Shot」）。First Frame を必須とするワークフローは Keyframe があるときだけ。Last Frame を必須とするワークフロー（FLF2V 専用）は終了フレーム（`spec/spec.md` §10）のある Shot だけ（無ければ理由は「最後のフレーム（終了フレーム）が必須（この Shot にはない）」。割り当てにあっても、もう一方の主 / 代替を使い、routing の候補にも入れない）。参照画像・**音声ファイル**（Wan 2.2 S2V 14B など。Issue #1153）を必須とするワークフローは、**音声のない Shot には自動では選ばない**（理由は「mam が渡さない入力（参照画像・音声）が必須」。音声ファイルを入力にするのは、Shot に音声を結び付けたときだけ。Audio Director の声の生成は別の機能）
- 解像度・長さ: Quality Policy の解像度に対応し、最長のクリップが Shot の長さ以上の動画モデルだけ
- Quality Policy: 解像度は Quality Policy が決める（上の「解像度」）。Policy ごとに別の割り当てを持つので、切り替えは Policy の経路が使えないときだけ働く

**選ぶ規則**（決定的。同じ設定・同じ入力なら同じモデルになる）: 候補を次の順に並べ、先頭の 1 つを使う。

1. 経路: ローカル（この PC。無料）→ ChatGPT サブスク（プランの枠。従量課金なし）→ API（従量課金）。思いがけない課金を避けるための順で、品質の順ではない
2. 同じ経路の中では、単価（動画は秒あたり、画像は 1 枚あたり）が分かるものを先に、安い順。単価が分からないものは後
3. モデル ID の辞書順

これは**条件への一致**で選ぶ規則であって、品質の順位づけではない。画面・チャット・MCP の文言も「条件に合うモデルを自動選択」とだけ言い、「おすすめ」「より高品質」とは言わない。切り替えた経路は主・代替が同じ 1 つのモデルで、他の経路へのフェイルオーバーはしない（途中で課金の経路が変わらないようにするため）。Multi-model routing（[model-adapters-m3.md](model-adapters-m3.md)）も切り替えたときは使わない。

**費用**: 経路ごとに次のとおり。

| 経路 | 見積・記録 | 上限（Shot・Project の予算） |
|------|------|------|
| ローカル | 無料（0 USD。モデルに単価を登録していれば、その単価） | 数えない（0 なので上限を超えない） |
| ChatGPT サブスク | **不明**（0 ではない。Cost Ledger の合計にも足さない。画面には「単価不明」と出す） | 数えない（既存の「価格が分からないモデルは数えない」規則。§9.5） |
| API | `models.json` の単価で見積もる | 上限を適用する。1 Take も収まらなければ従来どおり 402 で開始しない |

切り替え後は、**切り替え後のモデル**の単価で見積もる（genplan の見積も、`agent/genplan` に渡す設定が同じ判定を通すので、切り替え後のモデルで出る。Shot の特性は問わず Keyframe ありとして見る）。

**音声つきの Shot（Issue #1153）**: Shot に Project の音声アセット（`asset.type = audio`）を結び付けられる（`shot.shot_spec.audio.asset_id`。[er.md](er.md)。結び付け・外しは Shot 画面・`PUT /shots/:id/audio`・MCP `set_shot_audio`・チャットの `set_shot_audio` が `shotaudiosvc.Service` を通して同じ規則で行う: 生成中・修復中は `conflict`、Prompt が LOCK なら `locked`、音声でないアセット・他の Project のアセットは断る）。音声つきの Shot の動画は、音声を入力に取るモデル（`VideoCapabilities.AudioInput`。S2V）だけが作る。

- 経路: 候補の条件（上）の「入力」が音声つきの Shot では次のとおりになる。**音声を使えないモデルは候補にならない**（理由は「音声を使えない」。割り当てのモデルが S2V でなければ、条件に合う S2V へ替える。理由は「条件に合うモデルを自動選択」として Take に残る）。割り当てを替えるのは**既定のまま**のときだけで、利用者が固定した Video Model（LOCK）と起動オプションで固定した割り当て（`pinned`）は替えず、使える S2V があればそれを示して断る。使える S2V が 1 つもないときは、ジョブを積む前に `ErrNoUsableModel` で断る。文は「この Shot には音声ファイルが付いているため、音声を入力に取る動画モデル（Wan 2.2 S2V 14B など。モデル管理で導入できます）と、その参照画像になる Keyframe か参照画像が要ります。導入するか、Shot の音声を外してください。」で、モデルごとに使えない理由（「音声を使えない」「参照画像が必要（この Shot には Keyframe も参照画像もない）」など）を添える
- 入力: S2V は First Frame を取らないので、Keyframe は**参照画像として**渡す（`Prepare` が、参照画像の枠があり、Reference Pack の参照も無いときに Keyframe を 1 枚目の参照にする。Pack に参照があるときはそれが絵）。参照画像が必須のモデルは、Shot に Keyframe も参照画像も無いと候補にならない（理由「参照画像が必要（この Shot には Keyframe も参照画像もない）」）。音声は `refimage.Reader.Audio` が Shot の `shot_spec` から読み（ファイルの種類はバイト列から決める）、結び付けた音声が見つからない・音声でない・読めない・上限（`gentest.max_audio_seconds`）を超えるときは、ジョブを積む前に `input_missing` / `input_unsupported` で、どの音声かと選び直すか外すことを添えて断る
- 長さ: `AudioLength` のモデルの動画の長さは**音声の長さ**で、Shot の計画尺は上限にならない（尺が長いことを理由に候補から外さない）。費用の見積りも音声の長さで出す（ローカルは 0 のまま）。genplan の見積りは、音声つきの Shot だけ音声つき・Keyframe あり・参照画像ありとして同じ判定を通す（`genplan.Builder.Env`）。Candidates・Repair・Retake・Reshoot も同じ音声で作り直す（`videoJob` が毎回 Shot の音声を読む）
- 音声なしの Shot は変わらない: 音声を必須とするワークフローは、上の理由（「mam が渡さない入力…が必須」）で候補にならない
- Multi-model routing（[model-adapters-m3.md](model-adapters-m3.md) §13）は音声つきの Shot では使わない（候補が音声を使えるモデルに限られ、`routing_candidate` の重み付けの対象外。方針の経路は同じ条件で選ぶ）
- 記録: Take の `model_parameters.audio_asset_id`（`TakeLineage`）に作った音声のアセット ID を残す（[er.md](er.md)）

**使ったモデルの記録と見え方**: 画像と動画のどちらも、使ったモデル・経路（`api` / `chatgpt-subscription` / `local`）・選んだ理由（割り当て / 条件に合う自動選択、通過しなかった割り当てとその理由）・費用の扱い（従量課金 / 無料 / 単価不明）を残す。

- Take: `take.model_parameters.model_use`。Reference Pack の画像: `shot.shot_spec.references[].model_use`（[er.md](er.md)）
- 進捗カード・Take / Keyframe カード: 使うモデルと経路（「ローカル・無料」「ChatGPT サブスク・単価不明」「API・従量課金」）、切り替えたときは「条件に合うモデルを自動選択」
- Take の Trace パネル（`GET /takes/:id/trace`。[endpoints.md](../api/endpoints.md)）と MCP `get_take_trace` の `model_use`
- 設定画面・MCP `get_global_settings`（`models.routes`）は、保存してある割り当てを今実行したらどうなるか（`assignment_usable` / `condition_match` / `blocked`）を、生成せずに（読み取りだけで）示す。API は [mcp-tools-settings-policy.md](../api/mcp-tools-settings-policy.md)

**自動の開始のお知らせに使うモデルと経路・理由を書く（Issue #1112）**: AUTO の開始のお知らせ（[spec.md](../spec.md) §4.3）は、Reference Pack の画像（`new_reference` / `edit_reference`）と Quality Policy の動画について、現在の割り当てで使う見込みのモデル・経路（API / ChatGPT サブスク / ローカル）・費用の基準（従量課金 / 無料 / 単価不明）と、割り当てのモデルを使わなかった理由（使えないモデルとその理由）を 1 行ずつ書く（経路は括弧に書くので、ChatGPT サブスクのモデルの識別子は末尾の `:chatgpt-subscription` を外した名前で書く。Reference Pack の画像モデルは、この一覧が書くときは Reference Pack の行に重ねて書かない。一覧が無いときだけ Reference Pack の行に書く）。判定は用途と Quality Policy ごとで Shot ごとの入力は見ないため、「使う」と断定せず「現在の割当で使う見込み」と書く（実行時の状況で変わることがある）。内容は `modelroute.Env.Report`（設定画面・MCP `get_global_settings` の `models.routes` と同じもの）で、`Orchestrator.RouteReports` が読み取りだけで返し、`genplan.Builder.Routes` が計画に載せる。切り替えたときは「条件に合うモデルを選んだ（品質で選んだものではない）」と書き、「最高の」「おすすめ」とは書かない。

**同じ失敗をまとめる（Issue #1112）**: 使えるモデルが全滅したときは起動前に 1 度だけ断る（上）。起動後に同じ原因で失敗する場合（ジョブが待つあいだにキーが消えた、サービスが止まったなど）に、Shot ごと・画像ごとに同じ文を繰り返さない。

- 同じ Project の生成ジョブが積まれて終わるまでを 1 つのまとまりとして、同じ原因（利用者に見せる文）の失敗は、まとまりの中の最初の 1 件だけを「Scene X · Shot Y の〜に失敗しました: 原因と対処」としてチャットに書く。まとまりの最後のジョブが終わったときに、同じ原因で失敗したほかの Shot を 1 件のお知らせ（「先にお知らせした失敗と同じ原因で、ほかにも失敗しました（N 件）: Shot …」）にまとめる。まとまりのあとに起きた失敗（利用者の再試行）はまた書く。原因を特定できない失敗（エラー ID を持つもの）は、ID が違うので 1 件ずつ書く
- 1 つの Reference Pack の複数の画像が同じ原因で失敗したときは、ジョブのエラー・ログに同じ文を 1 度だけ残す
- 失敗したジョブを自動では再試行しない（ジョブは再開しない。生成は課金されうるため）。AUTO の自動の開始は、失敗した Shot を記録して自動では進めない（[spec.md](../spec.md) §4.3）

実装は `internal/agent/modeladapter/modelroute`（判定・選択・見積）、`internal/agent/modeladapter/usable`（使えるかの判定の供給）、`internal/agent/generation`（開始前の確認と実行）。

## 4. 動画生成 Model Adapter（Take生成）

| Quality/Cost Policy | プライマリ | 代替（Different Model） | 選定理由 |
|---------------------|-----------|--------------------------|---------|
| FAST / Economy Mode | Kuaishou Kling 3.0 (Standard) | ByteDance Seedance 2.0 (480p) | 業界最安値クラス。大量SNSショート動画・高頻度撮り直しに向く |
| BALANCED | ByteDance Seedance 2.0 (720p) | Kling 3.0 | ネイティブ音声同時生成でAudio Director側の合成コストを削減。テキスト/画像/音声/動画の最大12参照ファイル入力がReference Pack・World State継承と相性が良い |
| MAX QUALITY / クライアント案件 | Runway Gen-4.5 | Kling 3.0 | 生成間の再現性・一貫性が高くNG率（外れ値）が低い。プロンプト制御力が高くDIRECTOR MODEでの細かい演出指示に向く |

- Repair Agent の **Different Model** 戦略（F-14）は上記3モデル間の自動フォールバックとして実装し、同一 Canonical Shot Spec から別ベンダーへの再試行で品質不足・レート制限の双方をヘッジする
- **M1 実装順**: コスト効率と音声同時生成による検証のしやすさを優先し、Kling 3.0 + Seedance 2.0 の2アダプタを先行実装する。Runway Gen-4.5 は M2 で追加した（§9.1、MAX QUALITY のプライマリ）
- OpenAI Sora 2 は候補から除外: API提供が2026-09-24付で終了済みのため
- ローカルの動画モデルは ComfyUI の接続先に登録したワークフローで、Quality Policy の主・代替に割り当てられる。OpenAI 互換の動画は対象外（公式 Videos API が 2026-09-24 に終了し、互換サーバーごとに仕様が違うため。[local-models.md](local-models.md) §1）
- 音声ファイルを入力にする動画モデル（音声から動画を作る S2V。Wan 2.2 S2V 14B）は、単発生成（[gentest/gentest.md](gentest/gentest.md) §6.1）と、**音声を結び付けた Project の Shot（本線。下の §3.1「音声つきの Shot」）**が音声を渡せる。`modeladapter.VideoRequest.Audio`（`*Input`）と `VideoCapabilities.AudioInput`（ワークフローの割り当て `audio` から決まる）を足し、`direct` は音声を使えないモデルへの音声を `ErrInputsUnsupported` で断る。Project の生成が使う `modeladapter.Prepare` も、`VideoJob.Audio` を `AudioInput` のあるモデルにだけ `VideoRequest.Audio` として渡し（`videocaps.CheckAudio`）、音声を使えないモデルへ音声つきのジョブが来たら `input_unsupported`（422）で断る（音声を黙って捨てない）。ワークフローが `audio_chunks` を持つモデル（S2V。`VideoCapabilities.AudioLength` が true）は、動画の長さが**音声の長さ**で決まる: `SnapDuration` は秒数をそのまま返し（`Durations` は目安）、`direct.Video` が `audiolength.Apply`（`modeladapter/audiolength`）で音声の長さ（`audiofile.Duration`。0.1 秒に切り上げ）をリクエストの `DurationSeconds` に入れ（呼び出し側が入れた値は上書きする）、`models.json` の `gentest.max_audio_seconds`（既定 60。`gentestcfg.Limits.AudioSeconds()`）を超える音声と長さを読めない音声を `input_unsupported`（422。「音声が長すぎます（○○ 秒。上限は ○○ 秒）」「音声の長さを読めません」）で、何も送る前に断る。出力の長さ・見積りの費用・結果の記録はこの長さを使う（Project の Shot は `Prepare` が `videocaps.SoundClip` で同じ長さをリクエストに入れ、`refimage.Audio.ClipSeconds` が見積りに使う）。ComfyUI のグラフは `comfyui/extend` が `audio_chunks` に従って Extend を足す（[comfy/comfy-workflows.md](comfy/comfy-workflows.md) §8.1）。ComfyUI へは `POST /upload/image` に 音声の種類の拡張子（`.wav` / `.mp3` / `.flac` / `.ogg` / `.m4a`）で上げて `LoadAudio` に渡す（[local-models.md](local-models.md) §4.11）。クラウドの動画モデルは音声ファイルを入力に取らない（`native_audio` は映像と一緒に音声を作る能力で、別物）

**追加の動画モデル（Issue #872・#873・#874・#875・#876・#878）**: 次の動画モデルは組み込みの識別子（§6）で呼べるが、上の Quality/Cost Policy の既定の主・代替にも Multi-model routing の既定の候補にも**入れていない**（実機で品質と単価を見たうえで別途判断する。使うときは設定画面の「画像・動画モデル」か `models.json` の `policies` で割り当てる）。API・制約・単価は §9.4。

| 識別子 | モデル | 選定の理由と注意 |
|--------|--------|------------------|
| `gemini-omni-flash` | Google Gemini Omni Flash（API の `gemini-omni-1.2-flash`） | Gemini API の Veo 3.1 Preview は 2026-10-22 に終了し、公式が後継に案内するモデル（Veo の識別子は追加しない）。画像と同じ `google` の API キーで呼べる。3〜15 秒・ネイティブ音声つき・720p で約 0.0695 USD/秒・1080p（アップスケール）で約 0.104 USD/秒。縦横比は 16:9 / 9:16 だけ |
| `kling-4.0` | Kuaishou Kling 4.0（API の `kling-4.0`） | ネイティブ最大 30 秒（3〜30 秒）・720p / 1080p。新 API（`api-singapore.klingai.com`・Bearer の API キー 1 つ）で、Kling 3.0 の旧 API（ACCESS_KEY:SECRET_KEY の JWT）とは別のベンダー `kling4`（API キーも別に保存する）。公式は Early Access（2026-10-28 23:00 北京時間に全面提供と案内）で、単価も公式の料金ページでは Preview。既存の `kling-3.0` は旧 API のまま変えない（§9.4） |
| `seedance-2.5` | ByteDance Dreamina Seedance 2.5（API の `dreamina-seedance-2-5-260628`） | BytePlus ModelArk。ネイティブ最大 30 秒（4〜30 秒）・480p / 720p / 1080p・参照アセット最大 50（画像 30）・ネイティブ音声つき。Seedance 2.0 と同じ `seedance` の API キー・ベース URL・同時実行・ブレーカー。単価は ModelArk の公式の料金ページのトークン単価から秒あたりに換算（480p 0.103 / 720p 0.231 / 1080p 0.569 USD/秒）。既存の `seedance-2.0` は変えない（§9.4） |
| `minimax-h3` | MiniMax H3（API の `MiniMax-H3`） | 新ベンダー `minimax`（API キーは MiniMax の API キー 1 つ・`https://api.minimax.io`・Bearer）。768p / 2k・4〜15 秒（整数）・T2V / First・Last Frame / 参照画像（Nefos Video は先頭 5 枚、1 タスクの無料枠まで）。出力の秒単価は 768p 0.08 / 2k 0.13 USD。MiniMax の旗艦で、公式は Pay-as-you-go の API が要るとし、Video Packages は H3 に未対応。既存のベンダー・モデルは変えない（§9.4） |
| `minimax-h3-max` | MiniMax H3 Max（API の `MiniMax-H3-Max`） | 同じ `minimax`。MiniMax と fal.ai が H3 を後調整した、高速生成向けの版。480p / 768p・5〜15 秒・参照画像は先頭 2 枚（H3 Max の無料枠）。出力の秒単価は 480p 0.05 / 768p 0.08 USD（§9.4） |
| `wan-3.0` | Alibaba Cloud Model Studio の Wan 3.0（API の `wan3.0-video`。公式は preview） | 新ベンダー `alibaba`（キーは「ワークスペース ID:API キー」の 1 つ。Model Studio の非同期 `video-synthesis` API、Singapore リージョンの `{WorkspaceId}.ap-southeast-1.maas.aliyuncs.com`、Bearer）。ネイティブ最大 30 秒（2〜30 秒）・480p / 720p / 1080p・T2V / First・Last Frame / 参照画像（最大 10）・ネイティブ音声つき。単価は Singapore の秒単価（480P 0.05 / 720P 0.10 / 1080P 0.20 USD）で、ほかのリージョンは別単価（§9.4）。ローカルの Wan 2.2（Model Manager のカタログ・ComfyUI のテンプレート）とは別物で、そちらは変えない |
| `luma-ray-3.2` | Luma Ray 3.2（Agents API の `ray-3.2`） | 新ベンダー `luma`（API キーは Luma Agents API の API キー 1 つ・`https://agents.lumalabs.ai`・Bearer）。5 秒 / 10 秒・360p（ドラフト）/ 540p / 720p / 1080p・T2V / First・Last Frame（フレームつきは 5 秒だけ）。参照画像は動画では取れない。単価はクレジット（5 秒で 360p 20 / 540p 50 / 720p 100 / 1080p 400、10 秒はその 3 倍）を、公式の既定のリスト価格 1 クレジット = 0.003 USD（Runway Gen-4.5 の 0.01 USD とは別）で USD に換算する（§9.4） |

## 4.5 評価・判断の補助（Judge / Repair 用）

Reasoning LLM Adapter にも動画/画像生成 Model Adapter にも属さない、判定精度と判断コストを補う2つの部品。いずれも生成物ではないため Take / Cost Ledger の対象外（§6）。

| 用途 | 採用 | 実行場所 | 入力 | 選定理由 |
|------|------|---------|------|---------|
| Face Identity Similarity（F-13、`spec/spec.md` §12.4） | 顔検出 YuNet + 顔埋め込み SFace（ONNX、ローカル実行。確定の経緯と検証は §10.1） | ローカル（外部送信なし） | Take のサンプルフレーム、`character.face_reference_asset_id` の参照顔 | Gemini の定性評価だけでは微妙な顔のズレを見逃す恐れがあり、シリーズ制作で致命的になる。数値化により閾値判定と時系列追跡ができる |
| Repair Strategy の前段選別（F-14） | TypeSafe AI Jev（System One API。外部 API、`POST https://api.typesafe.ai/v1/systemone`） | 外部 API | Judge Result の issues（`type` / `severity` / `time_range`）を英語の構造化 JSON にしたもの | Choice で Repair 戦略を選び、確率と confidence を返す。confidence を閾値ゲートに使えるため、低 confidence の場合のみ Repair Agent（LLM）に回して LLM 呼び出しを減らせる |

Jev の利用ルール:

- **テキスト専用**: 画像・動画・音声は入力できない。顔や映像の判定には使わず、Judge が出した Issue の構造化データのみを入力とする
- **前段選別**: Choice で Repair 戦略（`spec/spec.md` §13 の6種）から1つを選ぶ。confidence が閾値以上なら採用、閾値未満なら Repair Agent（Claude Opus 系）へ回す
- **決定的ルールを優先**: LOCK 違反・Critical constraints・Retry Policy の上限判定は決定的ルールで行い、Jev を経由しない
- **言語**: Jev の主学習言語は英語で、日本語を含む CJK は精度が低い。`type` / `severity` 等の英語スキーマ値のみを渡し、日本語の自由記述は渡さない
- **送信範囲**: Issue の構造化フィールドのみ。Brief・脚本・画像・動画は送らない。API キーは `internal/credential` で管理する
- **バージョン固定**: `jev-latest` は使わず、具体バージョンを指定する。モデル更新で選別結果が変わることを避けるため
- **導入手順**: M1 では Repair Agent の LLM 判断のみで動かし、Jev を並走（シャドー）実行して LLM の選択との一致率・confidence 分布・遅延・コストを記録する。許容水準に達した場合のみ前段選別を有効化する。閾値と許容水準は実測で決定する（仕様では固定しない）

## 4.6 判断モデル（Decision Model。Issue #1309。`internal/agent/decision`）

型付きの質問（yes/no・選択）に画像と構造化データで答えるモデル。ロールごとに primary / fallback（プロバイダーとモデル）を `decision.json`（データディレクトリ）に持ち、設定画面「テキスト生成（LLM）」の「判断モデル」と MCP `get_decision_models`・`set_decision_models` で変える。保存は次の呼び出しから反映する。**割り当てが無いロールは何も呼ばず、これまでどおり動く**（VLM へ暗黙には切り替えない。費用が出る呼び出しを利用者が選んでいないのに増やさないため）。

| ロール | 使うところ | 割り当てが無いとき |
|---|---|---|
| `reference_gate` | 参照・Keyframe・開始/終了フレームの品質ゲート（`spec/spec.md` §10.2） | 審査しない |
| `asset_classifier` | 支給画像の正面／生活シーン／ロゴの仕分け | 仕分けない |
| `repair_router` | Repair の戦略の前段選別（§11） | Repair Agent の LLM と Jev のシャドー実行（これまでどおり） |

| プロバイダー | 呼び出し | API キー（資格情報） |
|---|---|---|
| `typesafe` | `POST https://api.typesafe.ai/v1/systemone`。画像は `assets`（base64。state から参照）と `TypeSafe-Danger-Zone-Images: true` ヘッダー（TypeSafe の画像入力は Danger Zone で、形式が変わりうる）。モデルは固定版のみ（[images](https://docs.typesafe.ai/images)） | `typesafe` |
| `cloudflare` | `@cf/cloudflare/clef…` は `POST https://api.cloudflare.com/client/v4/accounts/<account>/ai/run/<model>`。本文の `model` はモデル名の末尾（`clef-2`）、画像は Clef の拡張 `images`（data URL）。`typesafe/jev…` は `…/ai/run` に `{model, input}`（AI Gateway）。応答は `result` に包まれる場合も受ける（[clef-2](https://developers.cloudflare.com/workers-ai/models/clef-2/)） | `cloudflare` |
| `openrouter`（中継） | `POST https://openrouter.ai/api/v1/systemone`。画像は `assets`。応答の `usage.cost` を実費にする | `openrouter` |
| `local-systemone` | 利用者が指定した System One 互換サーバーの `/v1/systemone`（オープンウェイトの Clef のローカル実行）。キーなし。モデル名に `clef` を含むときは `images`、それ以外は `assets` | なし |
| LLM の各プロバイダー（`anthropic`・`openai`・`google`・`chatgpt-*`・`local`） | 既存の Reasoning LLM Adapter で同じ質問を JSON で答えさせる（`local` はローカル VLM） | 各 LLM と同じ |

- **ローカル制限**: ほかのモデルと同じく「選んだものだけを呼ぶ」。外部へ出さないときは、各ロールの primary / fallback を `local`・`local-systemone` にする（判定だけを外部へ許す別の設定は置かない）。
- **失敗**: primary が失敗（通信・HTTP エラー・キー未設定・答えが選択肢に無い）したら fallback を呼ぶ。両方失敗しても生成・Repair は止めない（審査なしで通して記録する／仕分けない／Repair Agent が選ぶ）。
- **コスト**: 呼び出しごとに `cost_ledger_entry`（`provider` はモデル名）へ記録する。見積りは入力トークン × 公開単価（Jev $0.042・Clef 2 $0.24 / 100 万。VLM は LLM の単価表。単価を確かめていないモデルは 0）、実費は応答が返すプロバイダーだけ。予算の事前予約はしない（1 回の費用が画像 1 枚より 2 桁以上小さいため）。

## 5. 音声（Audio Director）

| 機能（F-20対応） | プロバイダー | 選定理由 |
|------------------|-------------|---------|
| Dialogue / Voice / Narration（TTS・音声クローン） | ElevenLabs | 音声品質最高水準、秒単位の音声クローニングが成熟したAPIで提供される |
| BGM（Music） | ElevenLabs Music (v2) | Voice/SFXと同一ベンダー・同一APIで統合済み。セクション単位のアレンジ制御が可能 |
| SE / Foley / Ambience | ElevenLabs Sound Effects | テキスト→効果音生成に加え、動画を解析して自動でSEを生成するVideo-to-Sound機能を持つ |
| Lip Sync | Sync Labs | 音声ソースを問わないAPI-first設計。ElevenLabsで生成したクローン音声IDをそのままLip Sync入力に使える連携を前提に選定 |
| Mixing / Loudness最適化 | （AI API不使用）ローカルDSP処理 | ラウドネス正規化・ミキシングは決定的信号処理であり生成AIの対象外。`internal/agent/audiodirector` 内でffmpeg等を用いて実装する |

上の表は**クラウドの既定**のプロバイダーである。声と口パクには、利用者の PC で動かすローカルの選択肢（`gpt-sovits-tts`・`musetalk-1.5`。[model-adapters-m3.md](model-adapters-m3.md) §14.8〜14.10）もあり、設定画面「音声・口パク」で選べる。

## 6. `model_name` / `provider` 識別子命名規約

`architecture/er.md` の `TAKE.model_name`、`COST_LEDGER_ENTRY.provider` に格納する識別子は以下の文字列を正規値とする（Model Adapter実装時のenum定義元）。

```
画像: nano-banana, nano-banana-lite, flux-2, gpt-image-2.6-flare, gpt-image-2.6-sunburst, gpt-image-2
動画: kling-3.0, seedance-2.0, runway-gen-4.5, gemini-omni-flash, kling-4.0, seedance-2.5, minimax-h3, minimax-h3-max, wan-3.0, luma-ray-3.2
音声: elevenlabs-tts, elevenlabs-music, elevenlabs-sfx, sync-labs
```

`imagen-4` は 2026-08-17 の Imagen 4 の終了で、この集合から外した。過去に保存した Take・Cost Ledger・参照画像（Shot Spec の `references[].model`）・単発生成の履歴には、実際に生成して課金したモデルとして `imagen-4` が残る（書き換えない。表示するだけで、動作を決めない。履歴の `imagen-4` の結果を再実行しようとすると、組み込みのモデルではないので断られる）。**動作を決める設定**だけを起動時（設定画面の読み込み・保存・`--model-config` の固定ファイルも同じ）に読み替える: `models.json` の `images` の `imagen-4` は `nano-banana` に、`fast: true` の `imagen-4` は `nano-banana-lite`（高速な代替。`fast` は外す）に読み、`models.imagen-4` の項目は読み込みのたびに捨てる。ファイルは書き換えない: 設定画面で保存すると `images` と `policies` だけを今の割り当てで書き直し、ほかのキー（`models.imagen-4` を含む）は手書きのままファイルに残る（無視されるだけで害はない）。

利用者が登録した接続先のモデルは `comfyui:<接続先名>/<モデル名>`、`openai-compat:<接続先名>/<モデル名>` で保存する（例: `comfyui:gpu-box/wan22-i2v`）。接続先名・モデル名は作成後に変えられない（Take と Cost Ledger の識別子が指すため。変えるときは削除して作り直す）。見積コストが 0 USD でも Cost Ledger の行は書く。組み込みの識別子は列挙のまま、登録したモデルを足した開いた集合として扱う（[local-models.md](local-models.md) §2）。

ChatGPT のサブスク経由の画像は `gpt-image-2:chatgpt-subscription`・`gpt-image-2.6-flare:chatgpt-subscription`・`gpt-image-2.6-sunburst:chatgpt-subscription`（API キー経由の同名のモデルと区別できる識別子。`take.model_name`・`cost_ledger_entry.provider` に制約はないのでマイグレーション不要。見積もり 0 USD で、台帳には 0 円の行を残す）。上の表は組み込みの識別子で、設定で増える識別子も同じ列に入る。

Reasoning LLM Adapter側の呼び出しモデルは Take/Cost Ledger の対象外（生成物ではなく思考プロセスのため）。将来的にLLM呼び出しコストの可視化が必要になった場合は、別テーブル（例: `AGENT_INVOCATION_LOG`）の追加を別途検討する。

## 7. フォールバック / サーキットブレーカー

`spec/requirements/non-functional.md` §6「モデル呼び出し耐性」（プロバイダ単位のタイムアウト・429指数バックオフ・サーキットブレーカー。画像・動画生成ではタイムアウトは再試行せず代替へ、§9.3）は、本書§2〜§4の「代替」列をフェイルオーバー先として実装する。あるプロバイダーのサーキットブレーカーがOPENになった場合、Model/LLM Adapterは同一用途の代替プロバイダーへ自動的にルーティングする。 経路の全モデルがブレーカー OPEN でスキップされたときだけ、その呼び出し全体が `ErrCircuitOpen`（「待って再実行」）になる。プライマリがスキップされ、代替が別の理由（拒否・タイムアウトなど）で失敗したときは、代替の失敗理由で通知する。 年齢確認のゲート（Issue #848。[model-manager/model-manager.md](model-manager/model-manager.md) §6.1）は、この代替には**回さない**: 経路（用途・Quality Policy の主と代替、固定した Video Model）のどちらかが、年齢確認がオフの間の成人向けモデルなら、`Adapter` はどのバックエンドも呼ぶ前に経路ごと `agegate.ErrRefused` で断る。主モデルが成人向けで代替が非成人向けでも、代替の結果には変わらない（利用者に気づかれない結果の変化を作らない）。Multi-model routing の候補としては `Adapter.Unavailable` が外す（理由は「年齢確認がオフ」）。

## 8. 未確定事項・レビュー方針

- 各プロバイダーのSDKバージョン・具体的なエンドポイント・レート制限値は実装フェーズで確定する
- コスト実測値（$/秒、$/画像等）は市場変動が大きいため、`non-functional.md` §6「コスト可視化」機能で継続的に検証し、本書の数値は参考値として扱う
- 動画/画像/LLM市場は数ヶ月単位でモデル改廃が発生するため、本書は半期ごとに見直しレビューを行う（次回レビュー目安: 2027-03）
- LLM のモデル名の選択肢（#988）: 設定画面のプルダウンと MCP の `list_llm_models` は、プロバイダーの API が一覧を返すとき（`chatgpt-subscription`・`chatgpt-codex`・API キーのある `openai` / `anthropic` / `google`）はその一覧、取れないとき（キーなし・未ログイン・失敗）は Nefos Video の既定候補 `backend/internal/agent/llm/data/models.json` を出す。この候補はリリースごとに、各社の公式のモデルページで確かめた ID だけに更新する（確かめられない ID は入れない）。既定の割り当て（§2）のモデルは必ず候補に含める（テストで確かめる）。一覧にない名前も保存はでき、警告だけ出す。API キーの一覧は、`llm.json` の `providers.<名前>.base_url`（起動時に読んだもの。Agent の呼び出しと同じ接続先）に問い合わせる（変えているときに、キーが公式のベンダーへ送られない）。一覧の取得が呼び出し側のキャンセル（プルダウンの切り替えで htmx が要求を中断した）で終わったときは「取得失敗」を保持せず、次に開いたときに取り直す。メールのないサインインのアカウントは別アカウントと見分けられないので、一覧を保持しない（開くたびに取る）
- Face Identity Similarity の顔検出・埋め込みモデルと推論ランタイム（ONNX Runtime）は M1 で検証済み（§10.1）。残る確認事項は、SFace の学習データの権利関係（配布元リポジトリは重みのライセンス（Apache-2.0）のみを明記し、学習データセットを明記していない）で、商用配布前に法務確認が必要（本アプリはモデルファイルを同梱しない）。2026-11-02 に一次情報（OpenCV Zoo `models/face_recognition_sface` の README・LICENSE、元のリポジトリ `zhongyy/SFace` の README）を再確認し、重み = Apache-2.0・YuNet = MIT・ONNX の学習データは明記なし、という結論は変わらない。商用可否が確かめられていないので、プロンプトマッチの似てる度に顔を混ぜる機能（`gentest.match_face`。[gentest/prompt-match.md](gentest/prompt-match.md)）は既定で OFF にしている。商用可能な顔の埋め込みへの差し替えは別 Issue（#960）で扱い、混ぜ方の数字は `imagematch.FaceMix` の 1 か所にある閾値は実測で決定する（仕様では固定しない）
- Jev の外部 API 利用は、シャドー実行の結果（一致率・confidence・遅延・コスト）で採否を判断する。`spec/requirements/non-functional.md` §5 の外部送信方針との整合を導入時に確認する

## 2.1 実装（`internal/agent/llm`）

- 設定: Agent ごとの `routes`（`primary` / `fallback` の `provider`+`model`）、`providers`（`base_url`）、`timeout_seconds`（既定 120）、`retry`（`max_attempts` 3 / `base_delay_ms` 1000 / `max_delay_ms` 16000）、`breaker`（`failure_threshold` 5 / `open_seconds` 30）。既定値は §2 の表と同じ割り当てで、JSON ファイルで上書きできる（未知のキーはエラー）。読むファイルは `--llm-config`（`MAM_LLM_CONFIG`）で指定したもの、指定が無ければデータディレクトリの `llm.json`（無ければ既定値）。全体の設定画面（`GET /settings`）の「LLM の割り当て」は、14 Agent の `primary` / `fallback` を `llm.json` の `routes` に保存する（`internal/service/llmassign`）: 既定と同じ割り当ては書かず（のちに既定が変わっても追従する）、`providers`・`retry` など `routes` 以外のキーと手書きの他の Agent の経路はそのまま残し、全体を `llm.ParseConfig`（起動時の `llm.LoadConfig` と同じ検証）に通して通らなければ 422 で何も書かない。起動オプションで指定したファイルは書き換えず読み取り専用で表示する。保存・「既定に戻す」は、実行中のクライアントに渡され（`llm.Client.Apply`）、次の呼び出しからすぐ使われる（再起動は要らない。#1006。`providers` の `base_url`・`timeout_seconds`・`retry`・`breaker` を手で書き換えたときだけ再起動が要る。[restart.md](restart.md)）。呼び出しが「API キーが設定されていません」で失敗したときの文面は `llm.NoKeyMessage`（失敗した Agent・試したプロバイダーとモデル・登録するキー・ChatGPT のサブスクで動かす案内・再起動待ちの設定。チャットの通知は `global_settings` / `llm` の設定画面へのリンクを付ける）。モデル名は設定値であり Agent のコードには書かない
- API キーは `credential.Store` のプロバイダー名（`anthropic` / `openai` / `google`）で呼び出しごとに読む。設定画面で保存したキーは再起動なしで有効になる
- プロバイダー `chatgpt-subscription`（`llm.Providers()` の 4 つ目）は API キーではなく「ChatGPT でログイン」（Sign in with ChatGPT、公式の ChatGPT plan usage）のアクセストークンで、公式の Responses API（`POST https://api.openai.com/v1/responses`、`store:false`・`stream:true`・`instructions`・`max_output_tokens` 等は送らない）を呼ぶ（`internal/agent/llm/chatgptsub`）。成功は `response.completed` だけ。プランの利用上限（`subscription_sharing_usage_limit_exceeded`、429）など待っても戻らない失敗（`APIError.Permanent`）は再試行せず・ブレーカーに数えず、直ちに代替へ回して理由と `https://chatgpt.com/settings/usage` のリンクをチャットに出す（`llm.WithFallbackNotice`）。5xx・503 の利用量取得失敗は §2.1 の指数バックオフで再試行する。JSON は `text.format` ではなく `instructions` で求め、上の検証で受ける。モデル名は `GET https://api.openai.com/v1/models` で選ぶ（固定しない）。詳細は `spec/architecture/chatgpt-signin.md` §5.1
- プロバイダー `chatgpt-codex`（`llm.Providers()` の 5 つ目。**既定の `routes` には入れない**。設定画面の「LLM の割り当て」で利用者が選ぶ。`internal/agent/llm/chatgptcodex`）は、Business / Enterprise / Edu のワークスペースのアカウントなど、公式の `chatgpt-subscription` が使えないアカウント向けの**テキスト生成だけ**の経路で、「ChatGPT でログイン」の Codex 経由のログインの Codex app-server（OpenAI 公式。標準入出力の JSON-RPC）に `turn/start` で頼む。`base_url` は `stdio://codex-app-server`（接続先は無い）。API キーも Nefos Video が読むトークンも使わない。画像・動画・音声には使わない（画像入力を送るのは、対応するモデルのときだけ）。Codex の道具（シェル・ファイル編集・Web 検索など）は設定と読み取り専用の sandbox で切り、道具を使い始めたターンは中断して失敗にする。失敗の分け方は `chatgpt-subscription` と同じ: 利用上限・未ログイン・認可の失敗・エンジンが無い・未対応の機能は `APIError.Permanent`（再試行せず・ブレーカーに数えず代替へ回し、理由と日本時間のリセット時刻、`https://chatgpt.com/settings/usage` をチャットに出す）、通信の一時的な失敗は 503 で再試行する。同時実行数の上限は設けない（`chatgpt-subscription` と同じ）。設計は `chatgpt-codex/codex-login.md`。
- プロバイダー `local`（`llm.Providers()` の 6 つ目。**既定の `routes` には入れない**。`internal/agent/llm/localllm`）は、自分の PC・LAN の OpenAI 互換サーバー（Ollama・LM Studio・llama.cpp server）の `POST /v1/chat/completions` と `GET /v1/models`。アドレスは `llm.json` の `providers.local.base_url`（既定 `http://localhost:11434`。http・LAN・tailnet は可、リンクローカル等は拒否。保存すると再起動なしで効く）、API キーは任意（`credential.Store` の `local`）、料金は 0、モデルは Nefos Video が持たずサーバーの一覧から選ぶ。JSON モード・thinking のオフ（`chat_template_kwargs`）は拒否されたら外して再試行し、`<think>` は取り除き、JSON が読めなければ最大 2 回やり直す。接続できないときは共通エラー `local_llm_unreachable`。設計・画面・MCP・VRAM の取り合い・推奨モデルは [`local-llm.md`](local-llm.md)
- 再試行: タイムアウト・ネットワーク断・429・5xx を指数バックオフで再試行する。`Retry-After` があれば、待ち時間は現在のバックオフ以上にし（バックオフより短い指示には従わず、長い指示を優先する）、`max_delay_ms`（既定 16 秒）で頭打ちにする（ベンダーが長い待ちを求めても呼び出しを長時間止めない）。認証エラー等の 4xx は再試行しない
- サーキットブレーカー: プロバイダー単位。連続失敗が `failure_threshold` に達すると OPEN になり、`open_seconds` 経過後に 1 回だけ試行（HALF-OPEN）して成功で CLOSED に戻る。OPEN のプロバイダーは呼ばず、代替へ自動でルーティングする（§7）
- 出力は構造化 JSON を要求し、コードフェンスや前置きを除いて検証する。検証に失敗した回答は保存せず、チャットにエラーを通知して再開できる状態に留める。出力は 1 回の呼び出しあたり最大 8192 トークン（`Request.MaxTokens` が 0 のときに必ず適用される固定値 `DefaultMaxTokens`。Anthropic の `max_tokens`・OpenAI の `max_completion_tokens`・Gemini の `maxOutputTokens` に渡す。現状 `MaxTokens` を指定する呼び出し元は無く、全 Agent に掛かる。設定（`--llm-config`）では変えられない）で、長い回答が途中で切れると上の検証に失敗する。プロバイダー応答の読み取りは 8 MiB までで、それ以上は読まない
- 使用量（Issue #981）: `Backend.Complete` は答えの文字列ではなく `Completion{Text, Usage *Usage}` を返し、`Client.Complete` は答えたターゲットのものを `Response.Usage` に入れる（失敗した試行・代替へ回る前の分は含まない）。`Usage` はプロバイダーの応答の使用量で、Anthropic は `usage.input_tokens`（+ キャッシュの作成・読み取り）と `output_tokens`、OpenAI は `usage.prompt_tokens` / `completion_tokens`（推論トークン込み）、Gemini は `usageMetadata.promptTokenCount` と `candidatesTokenCount` + `thoughtsTokenCount`、`chatgpt-subscription` は `response.completed` の `response.usage.input_tokens` / `output_tokens`。使用量の欄が無い応答と `chatgpt-codex`（本文だけを返す）は **nil（不明）で、0 と混同しない**。呼び出し元は `CompleteJSONResponse` で `Response` ごと受け取れる（`CompleteJSON` は本文の JSON だけ）。単価表（`price.go` の `prices`）は公式の価格ページで確かめたモデルだけで、載っていない ID は `PriceOf` が false（見積りは `no_price`）。実測の使い道はプロンプトマッチ（[gentest/prompt-match.md](gentest/prompt-match.md) §3「実測」）
- 既定の Gemini のモデル ID は `gemini-3.1-pro-preview`（Google の公式のモデル一覧 <https://ai.google.dev/gemini-api/docs/models/gemini-3.1-pro-preview> と料金表 <https://ai.google.dev/gemini-api/docs/pricing> が載せる API の ID。2026-11-03 に確認）。以前の既定 `gemini-3.1-pro` はアプリ内だけの名前で、API の ID ではなく単価表にも載らなかった（既定のルートの見積りが `no_price` になる）。保存済みの `llm.json`（と設定画面が書いたルート）に旧 ID `gemini-3.1-pro`（プロバイダー `google`）が残っていても、`llm.ParseConfig` / `LoadConfig` が `gemini-3.1-pro-preview` に読み替える（ファイルは書き換えない。次に設定画面で保存すると新しい ID になる）。ほかのプロバイダーの同名のモデルは読み替えない。既定のルートの全ターゲットが単価表に載ることはテストで固定している（`TestDefaultConfig_EveryTargetOfTheDefaultRoutesHasAPrice`）

## 9. 画像・動画生成 Model Adapter の実装（`internal/agent/modeladapter`、`internal/agent/generation`）

M1 Issue #7（F-06/F-07/F-11/F-12）の実装仕様。Reasoning LLM Adapter（§2.1）とは別パッケージで、耐障害部品（サーキットブレーカー・指数バックオフ・同時実行数の上限 `Limiter`）は `internal/agent/resilience` を両者が共有する。ローカル・代替モデルは `modeladapter/` の下位パッケージ（`localcfg`・`localhttp`・`comfyui`・`openaicompat`・`localbackends`）に置く。

### 9.1 M1 で実装するプロバイダー

- **画像**: §3 の 4 モデル（Nano Banana / Nano Banana Lite / FLUX.2 / GPT Image 2）のアダプターと、用途→プライマリ/代替の設定（§3 の表どおり。`new_reference` / `edit_reference` / `preview` / `unified_openai`）を実装する。Nano Banana と Nano Banana Lite は同じ Gemini の `models/<モデル ID>:generateContent`（`responseModalities` は `IMAGE`、`imageConfig.aspectRatio`、`imageSize` は送らず既定の 1K）を呼ぶ。Reference Pack の Character/Product/Location は新規生成として `new_reference`（アップロード素材や World State の参照画像がある場合は参照ベース編集として `edit_reference`）、Style/Lighting/Keyframe は `edit_reference` を使う。`prefer_openai` を有効にすると新規参照を `unified_openai` へ回す。`preview`（FLUX.2 による高速プレビュー）は、現状どの機能からも呼ばれない予約ルートである（FLUX.2 を使うには `images.new_reference` などの `primary` に FLUX.2 を指定する）
- **動画**: Kling 3.0 / Seedance 2.0（M1）と Runway Gen-4.5（M2）の 3 アダプタ（§4）。Runway Gen-4.5 は `POST /v1/text_to_video`（Shot に先頭フレームがなければ）または `POST /v1/image_to_video`（先頭フレームのみ）を非同期タスクとして起動して `GET /v1/tasks/:id` をポーリングし、`X-Runway-Version` ヘッダーを付ける。出力は 720p のみ、長さは 2〜10 秒、ネガティブプロンプトはなく（Avoid は本文に含める）プロンプトは 1000 文字まで、自由な参照画像は取れない。縦横比は `text_to_video` が 16:9 / 9:16 だけ、`image_to_video` は 1:1 も取れる。そのため Brief の縦横比が 1:1 で Shot に先頭フレーム（Keyframe）がないときは、リクエストを送らず 422 相当の `ProviderError` で失敗し、§9.3 のフェイルオーバーで代替モデルに回る（MAX QUALITY では Kling 3.0）。1:1 の Shot で Runway を主に使うには先頭フレームを用意する。価格はクレジット（12 クレジット/秒、1 クレジット = 0.01 USD）から USD に換算して見積る
- **追加の動画モデル（Issue #872・#873・#874・#875・#876・#878）**: Gemini Omni Flash・Kling 4.0・Seedance 2.5・MiniMax H3 / H3 Max・Wan 3.0・Luma Ray 3.2 は、既定の割り当てには入れずに識別子で呼べる動画モデルとして足した。API・制約・単価・未検証の点は §9.4
- **`model_name` / `provider`**: `take.model_name`・`cost_ledger_entry.provider` は §6 の正規識別子で保存する。API のモデル ID（`gemini-nano-banana-2.1` など。既定は §9.2 の表）は設定値で、保存値には使わない。`gpt-image-2` の既定 API モデル ID は `gpt-image-2`（`gpt-image-1` は 2026-10-23 に終了した）。リクエストは OpenAI の公式仕様（`openai-openapi` の `CreateImageRequest` / `CreateImageEditRequest`）に合わせる: 生成は `POST /v1/images/generations` の JSON（`model`・`prompt`・`size`・`quality`・`n`）、参照画像つきは `POST /v1/images/edits` の multipart（`model`・`prompt`・`size`・`quality`・`image[]`）。`gpt-image-2` では `input_fidelity`（常に高精細で処理され、API が変更を許さない）と `response_format`（GPT Image は常に base64 で返す）を送らない。`quality` は `auto` にせず、**品質プロファイル**（`models.gpt-image-2.quality`: `low` / `medium` / `high`。既定 `medium`。§9.2）を毎回明示して送る（`auto` ではモデルが品質を選び、1 枚の価格を前もって決められないため）。サイズは Brief の縦横比から `1536x1024` / `1024x1536` / `1024x1024`（16 の倍数・比 3:1 以内・画素数の範囲を満たす）に決める（サイズは向きごとに 1 つで、3:4 などの縦長は `1024x1536`、4:3 などの横長は `1536x1024`、1:1 は `1024x1024`。`aspectsize.OpenAI`。Issue #1320）
- **ローカル・代替モデル（Issue #831）**: 登録した ComfyUI（画像・動画。`POST /prompt` と `/ws` の進捗、取り消しは自分の `prompt_id` だけ）と OpenAI 互換（画像のみ。`/v1/images/generations`・`/v1/images/edits`）の接続先のモデルを、組み込みと同じ用途・Quality Policy の割り当て、フェイルオーバー、ブレーカー（接続先ごとに `endpoint:<名>`）、同時実行数（既定 1）に載せる。識別子は §6 のとおり。保存した接続先・モデルは再起動なしで反映する。詳細は [local-models.md](local-models.md)
- **ChatGPT のサブスク経由の画像（非公式、`internal/agent/modeladapter/chatgptimage`）**: `gpt-image-2:chatgpt-subscription`（Issue #1096 で `gpt-image-2.6-flare:chatgpt-subscription`・`gpt-image-2.6-sunburst:chatgpt-subscription` も同じ backend に載せた。§9.5）。Codex のエンドポイントの `image_generation` ツールを、画像専用のログイン（Codex の公開クライアント）のトークンで呼ぶ。参照画像は `input_image` で渡せる。Codex のエンドポイントはツールの `size` を使わないため、縦横比はプロンプトの末尾にも文で足す（`chatgpt-signin.md` §5.2。Issue #1320）。**既定 OFF**で、OFF のあいだは外部への呼び出しを一切しない。ON にするには設定画面でリスクを確認する。選択肢（設定画面・MCP）に出るのは ON のあいだだけで、すでに割り当ててあって OFF になった場合は呼ばずに代替モデルへ回る。専用のベンダー `chatgpt-subscription`（ブレーカー・同時実行数 1）を持つ。呼び出しの失敗は §9.3 と同じ再試行・代替の対象で、無音が 180 秒続くと中止する。Codex のドライバーのモデルは固定せず、アカウントが使える Codex のモデル一覧から自動で選び、「このモデルは使えない」と答えられたら次のモデルを試す（全部拒否されたら、画面には対処つきの文面を出す。Issue #907）。設計は `spec/architecture/chatgpt-signin.md` §5.2

### 9.2 設定

`--model-config`（`MAM_MODEL_CONFIG`）の JSON ファイルで既定値を部分的に上書きできる（未知のキーはエラー）。指定しないときは、データディレクトリの `models.json` があれば起動時に同じ規則で読む。全体の設定画面（`GET /settings`）の「画像・動画モデル」は、この `models.json` の `images`（用途ごとの主・代替モデルと `fast`）と `policies`（Quality Policy ごとの主・代替モデル・解像度・`takes`）だけに、既定と違う割り当てを保存する（既定と同じものは書かず、ほかのキーは残し、書く前に起動時と同じ検査を通して通らなければ 422 で何も書かない。選べるのは、画像は画像バックエンドのあるモデル、動画は `Capabilities` が対応する解像度との組み合わせ。保存した割り当ては次の起動から効く）。`--model-config` で指定したファイルは読み取り専用で、画面から書かない。`fast` を選べるのは `models.<識別子>.fast_model` を設定したモデルだけで、既定では組み込みのどのモデルにも `fast_model` はない。参照画像を使えない画像モデル（`AcceptsImageInputs` が偽。組み込みにはなく、`accepts_image_inputs` が偽の登録モデルだけ）で生成するときは、主モデルでも代替モデルでも参照画像を渡さず Prompt だけで作る（`Adapter.GenerateImage`。ログに警告が出るだけで、呼び出し側へのエラーにはならない）。

| キー | 内容 | 既定 |
|---|---|---|
| `vendors.<google\|openai\|flux\|kling\|kling4\|seedance\|runway\|minimax\|alibaba\|luma\|openrouter\|fal\|replicate>` | `base_url` / `max_concurrency`（同時実行の上限） / `timeout_seconds` | 4 / 4 / 4 / 3 / 3 / 3 / 2 / 3 / 3 / 3 / 3 / 3 / 3、180〜1800 秒（`google` は動画（Gemini Omni Flash）の生成を待つため 600 秒。画像の呼び出しにも同じ値が掛かる。`alibaba` は Wan 3.0 の生成が公式の例で 12 分かかっているため 1800 秒。`openrouter`・`fal`・`replicate` は 900 秒）。`kling` は `https://api.klingai.com`、`kling4` は `https://api-singapore.klingai.com`、`minimax` は `https://api.minimax.io`、`luma` は `https://agents.lumalabs.ai`、`alibaba` は `https://{WorkspaceId}.ap-southeast-1.maas.aliyuncs.com`（`{WorkspaceId}` は保存したキーの先頭の値に置き換える。別のリージョンを使うときの設定は §9.4 の Wan 3.0）、`openrouter` は `https://openrouter.ai/api/v1`、`fal` は `https://queue.fal.run`、`replicate` は `https://api.replicate.com/v1`（§9.6） |
| `models.<正規識別子>` | `model`（API のモデル ID）、`fast_model`、`cost_per_image_usd`、`cost_per_second_usd`（解像度別）、`quality`（GPT Image の 3 モデル〔`gpt-image-2`・`gpt-image-2.6-flare`・`gpt-image-2.6-sunburst`〕だけ。`low` / `medium` / `high`。品質プロファイル。下の「GPT Image 2 の品質プロファイルと価格」）。価格は参考値（§8）で見積コストにのみ使う（GPT Image 2 の `actual_cost` は応答の `usage` から計算する） | §3 / §4 の割り当て。`quality` は `medium` |
| `images.<purpose>` | `primary` / `fallback`（`model` と `fast`） | §3 の表 |
| `policies.<fast\|balanced\|max_quality>` | `primary` / `fallback`（`model` と `resolution`）、`takes`（Take 数） | FAST: Kling 3.0 720p → Seedance 2.0 480p、2 Take。BALANCED: Seedance 2.0 720p → Kling 3.0 720p、3 Take。MAX QUALITY: Runway Gen-4.5 720p → Kling 3.0 1080p、4 Take |
| `endpoints.<名>` / `local_models.<接続先>/<名>` | 登録した接続先（`kind`・`base_url`・`max_concurrency`・`timeout_seconds`）とそのモデル（ワークフロー・割り当て表・動画の長さと解像度・価格）。`images`・`policies` の `model` には `<kind>:<接続先>/<名>` を書ける。接続先の API キーは `credential.Store` の `endpoint:<名>`（任意）に置く。スキーマは [local-models.md](local-models.md) §3 | 空（価格 0、同時実行 1、タイムアウト ComfyUI 10800 秒（3 時間。`localcfg.DefaultTimeoutComfyUI`。接続先ごとに変えられる。ComfyUI では進まなくなってから打ち切るまでの時間で、呼び出しの全体は 24 時間が上限。越えた呼び出しは打ち切り、ComfyUI のそのジョブも止める。[local-models.md](local-models.md) §3「タイムアウト」）・互換 900 秒） |
| `video_provider` | トップレベルの文字列。クラウド動画モデル（Kling）を呼ぶ API プロバイダー: `official`（既定）・`openrouter`・`fal`・`replicate`（§9.6）。設定画面の「API キー」の先頭で選ぶ | `official` |
| `prefer_openai` | トップレベルの真偽値。`true` で新規参照（`new_reference`）を `unified_openai` へ回す（§3） | `false` |
| `retry` / `breaker` | §2.1 と同じ形式・同じ既定値 | 3 回 / 1000ms〜16000ms、5 回失敗で 30 秒 OPEN |

API キーは `credential.Store` のベンダー名（`google` / `openai` / `flux` / `kling` / `kling4` / `seedance` / `runway` / `minimax` / `alibaba` / `luma` / `openrouter` / `fal` / `replicate`）で呼び出しごとに読む。`openrouter`・`fal`・`replicate` は API 統合サービスのキー 1 つで、「API プロバイダー」（§9.6）でそれを選んだ Kling が使う（設定画面の「OpenRouter」「fal.ai」「Replicate」）。`kling`（Kling 3.0）のキーは `ACCESS_KEY:SECRET_KEY` の形式、`kling4`（Kling 4.0）のキーは Kling の API キー 1 つで保存する（設定画面の「Kling」と「Kling 4.0」）。`minimax`（MiniMax H3 / H3 Max）のキーは MiniMax の API キー 1 つで、設定画面の「MiniMax（H3）」から保存・削除する（ほかのベンダーと同じ `credential.Store`）。`alibaba`（Wan 3.0）のキーは `ワークスペース ID:API キー` の形式で、設定画面の「Alibaba Cloud（Wan 3.0）」から保存・削除する（理由は §9.4 の Wan 3.0）。`luma`（Luma Ray 3.2）のキーは Luma Agents API の API キー 1 つで、設定画面の「Luma（Ray 3.2）」から保存・削除する。Kling の本文と公式ドキュメントとの突き合わせ、旧経路が `kling-v3` を受け付けるかの未検証は [kling-api.md](kling/kling-api.md)。

既定の API モデル ID と見積価格（`cost_per_image_usd`。2026-10-25 に公式の料金表で確認。価格は参考値で、見積コストにのみ使う）:

| 識別子 | 既定の API モデル ID | `cost_per_image_usd` | 出どころ |
|---|---|---|---|
| `nano-banana` | `gemini-nano-banana-2.1` | 0.0336 | [Gemini API pricing](https://ai.google.dev/gemini-api/docs/pricing)「Nano Banana 2.1」Standard: 1K 画像（1120 トークン × $30 / 100 万トークン）。`imageSize` を送らない既定が 1K。2K は 0.0504、4K は 0.113 |
| `nano-banana-lite` | `gemini-3.1-flash-lite-image` | 0.0336 | 同「Gemini 3.1 Flash Lite Image」Standard: 1K 画像（1K のみ対応） |
| `flux-2` | `flux-2-pro` | 0.03 | [BFL の料金表](https://bfl.ai/pricing)「FLUX.2 [pro]」: 生成画像の最初の 1 メガピクセルが $0.03（参照画像は 1 メガピクセルごとに $0.015 加算。Nefos Video の出力サイズ 1344×768 などは 1 メガピクセル未満）。参照画像つきの呼び出しではこの値より高くなる |
| `gpt-image-2` | `gpt-image-2` | 未設定。`quality` とサイズで決まる（既定 `medium` で 1536×1024 / 1024×1536 は 0.041、1024×1024 は 0.053。下の表）。`cost_per_image_usd` を書くとそれが優先される | [OpenAI の料金表](https://developers.openai.com/api/docs/pricing)（画像トークン: 出力 $30 / 100 万トークン、入力は画像 $8・テキスト $5）と、[画像生成ガイド](https://developers.openai.com/api/docs/guides/image-generation)の「Calculating costs」の GPT Image 2 の表（2026-10-25 に取得）。下の「GPT Image 2 の品質プロファイルと価格」 |
| `gpt-image-2.6-flare`・`gpt-image-2.6-sunburst` | 同名（Issue #1096） | 未設定（価格不明。1 枚の価格表が公開されていない。`cost_per_image_usd` を書くとそれが優先される） | OpenAI の各モデルのページと料金表（トークン単価は `gpt-image-2` と同じ。2026-11-06 に取得）。§9.5 |

#### Kling 3.0・Seedance 2.0 の見積単価（`cost_per_second_usd`。Issue #880）

見積（`estimate`）・Cost Ledger の `estimated_cost` は 秒数 × この単価。公式の料金ページを 2026-11-01 に取得した値で、価格は参考値（見積コストにのみ使う）。

| 識別子 | 解像度 | `cost_per_second_usd` | 出どころと計算式 |
|---|---|---|---|
| `kling-3.0` | 720p / 1080p | 0.084 / 0.112 | [Kling API Pricing](https://kling.ai/dev/pricing)「Kling 3.0」の **No Native Audio**（映像入力なし、秒課金）: 720P 0.6 units/秒、1080P 0.8 units/秒。1 unit = 0.14 USD（同ページの General の 180-Day Package「Standard Package 1・2」の list price「$0.14 per unit」）。0.6 × 0.14 = 0.084、0.8 × 0.14 = 0.112 |
| `seedance-2.0` | 480p / 720p / 1080p | 0.07 / 0.15 / 0.37 | [BytePlus ModelArk の Model pricing](https://docs.byteplus.com/en/docs/modelark/model-pricing)「Video generation models」の「Dreamina Seedance 2.0 series」の **Input without video**（既定のタブ）、Dreamina Seedance 2.0、16:9・出力 5 秒の例の「per second」: 480p 0.07（$0.35 / 動画）、720p 0.15（$0.76 / 動画）、1080p 0.37（$1.87 / 動画）。4K は 0.78 だが Nefos Video は 4K を使わない。値は同ページが載せる「per second」の表示を採る |

- **Kling 3.0 の `sound` と音声なしの選択**: `klingBackend` は `sound` を送らない。Nefos Video が使う旧 API（`POST /v1/videos/text2video`・`image2video`）の `sound` は、公式（[Text to Video（legacy）](https://kling.ai/document-api/api/video/3-0-omni/text-to-video/legacy)、2026-11-01 に取得）が「Default to off」とするので、送らない呼び出しは音声なしで、料金表の「No Native Audio」の行に当たる。音声ありの行（720P 0.9 / 1080P 1.2 units/秒 = 0.126 / 0.168 USD/秒）は使わない。`sound: on` を送るようにしたら、この単価も音声ありの値へ変える。`mode` は `std`（720p）/ `pro`（1080p）で、料金表の 720P / 1080P に対応する
- **Seedance 2.0 の単価の条件**: 映像入力なし（Nefos Video は動画を入力に使わない）。映像入力があると同ページの「Input with video」の別の単価（最低トークン数つき）になる
- **未確認**: 両ページとも実際の請求との照合はしていない（API キーが要る）。Kling の料金表は新 API の見出し（Kling 3.0）の価格で、旧 API（`kling-v3`）に同じ価格が適用されるかは、ページに明記が無いので未確認

#### GPT Image 2 の品質プロファイルと価格（Issue #843）

`gpt-image-2` の 1 枚の価格は画像出力トークン数（`quality` とサイズで変わる）で決まる。`quality: auto` ではモデルが品質を選び、見積を前もって決められないため、Nefos Video は**品質プロファイルを設定として選べる**ようにし、選んだ品質を**毎回明示して**送る（`POST /v1/images/generations` の `quality`、`POST /v1/images/edits` の `quality` フィールド。`auto` は設定できない）。プロファイルは `models.json` の `models.gpt-image-2.quality`（`low` / `medium` / `high`。未知の値と `gpt-image-2` 以外のモデルへの指定は起動時の検査で拒否する）。書かない既存の設定ファイルは既定のプロファイルになる。この項目は設定画面にはまだ出していない（設定画面の「画像・動画モデル」は §9.2 冒頭のとおり `images` と `policies` だけを書く）。今は `models.json` を直接書いて選ぶ。

（Issue #1096 以降、この `quality` の設定・検査・送り方は `gpt-image-2.6-flare`・`gpt-image-2.6-sunburst` にも同じに使う。`models.<識別子>.quality` は 3 つの GPT Image のモデルに指定でき、それ以外のモデルへの指定は検査で拒否する。見積の表は `gpt-image-2` だけの値で、2.6 の見積は §9.5 のとおり価格不明。）

- **既定は `medium`**: 参照画像（Character / Product / Location / Style）の質を落とさず、`high` の約 1/4 の価格（1536×1024 で $0.041 対 $0.165）に収める中間である。`low`（$0.005）は下書き向けで、参照画像の一貫性に響くおそれがあり、`high` は予算の消費が大きい。Issue #843 の例示が `medium` で、ほかに既定を示す記述は無い。送る品質と見積が同じプロファイルから出るため、見積が実際の請求と食い違う主因（`auto` でモデルが品質を選ぶこと）が無くなり、予算の確認が 0 や代替モデルの価格に落ちない（出力トークン分の見積。入力分は下の未検証①）
- **見積（`estimate`）= プロファイルの 1 枚の価格（サイズ別）**: Cost Ledger の `estimated_cost` と単発生成の単価は、生成する縦横比のサイズの価格。縦横比を指定しない呼び出しの `estimated_cost` は最も高いサイズ（1024×1024）の価格で、実際に送るサイズ（既定の 16:9 → 1536×1024）より多めになる。予算の確認（`Adapter.EstimateImage`）は用途の主・代替のうち高いほうで、サイズは最も高いもの（1024×1024）を使う。Brief の縦横比と OpenAI のサイズの対応は `aspectsize.OpenAI`（16:9 → 1536×1024、9:16 → 1024×1536、1:1 → 1024×1024）
- **実コスト（`actual_cost`）**: 応答の `usage`（`input_tokens_details` のテキスト・画像の入力トークンと `output_tokens`）に、下の単価（テキスト入力 $5、画像入力 $8、出力 $30、いずれも 100 万トークンあたり）を掛けて計算し、Cost Ledger の `actual_cost` に記録する。`usage` は画像本体とは別に読み、読めない形（数が文字列・小数・整数に収まらない値など）でも画像は返し、`actual_cost` は空にする（画像の取得に課金済みなので、`usage` の不備で再試行や代替への切り替えをしない）。次のときは `actual_cost` が空（NULL）で、見積が集計に使われる: `usage` が無い・読めない応答、`gpt-image-2`（日付つきのスナップショットを含む）以外の API モデル ID（価格が表に無い）、ありえない数を含む `usage`（どれかのトークン数が負、または上限を超える。上限は出力 100,000、入力（合計・テキスト・画像のそれぞれ）200,000 で、Nefos Video が送る最大の画像（`high`・1024×1024）の出力約 7,000 トークンの十数倍。壊れた・悪意ある応答が巨額の実コストを予算の合計に入れるのを防ぐ）
- **API モデル ID を別のものにした場合**: 下の表は `gpt-image-2` の値で、ほかのモデルの価格は推測しない。`gpt-image-2` 以外の API モデル ID に変えたときは、`cost_per_image_usd` を書かない限り見積は 0（価格不明）になる。この組み合わせは `configcheck.Load` が起動時（設定ファイルの読み込み時）に警告ログで知らせる（拒否はしない。価格を自分で決めて使う運用は許す）

| `quality` | 1024×1024 | 1024×1536（9:16） | 1536×1024（16:9） |
|---|---|---|---|
| `low` | $0.006 | $0.005 | $0.005 |
| `medium`（既定） | $0.053 | $0.041 | $0.041 |
| `high` | $0.211 | $0.165 | $0.165 |

出どころ: OpenAI「Image generation」ガイドの Cost and latency「Calculating costs」の GPT Image 2 の表（<https://developers.openai.com/api/docs/guides/image-generation>、2026-10-25 に取得）。この表は画像の**出力トークンの価格のみ**で、入力（プロンプトのテキストトークン、参照画像つきの編集では画像の入力トークン）は含まない。トークン単価は料金表の「Image generation models」Standard の `gpt-image-2`（<https://developers.openai.com/api/docs/pricing>、2026-10-25 に取得）: 画像 入力 $8.00 / 出力 $30.00 / キャッシュ入力 $2.00、テキスト 入力 $5.00 / キャッシュ入力 $1.25（100 万トークンあたり）。モデルのページ（<https://developers.openai.com/api/docs/models/gpt-image-2>）にはサイズ別の価格は無い。Nefos Video が送る 3 つのサイズは表にすべてあり、補間や推測した値は無い。

未検証: ① 見積は出力のみで、入力トークンの分（参照画像つきの `/v1/images/edits` では画像入力 $8 / 100 万トークンが加わる）を含まない。実コストは `usage` から入力も含めて計算するので、編集では実コストが見積を超えることがありうる。つまり**編集の予算の確認は実際の支出より緩い**。見積に入力の余裕を足さないのは、公式の資料に `gpt-image-2` の入力画像 1 枚あたりのトークン数の根拠（式や表）が無く、上限を決められないため（2026-10-25 に確認: ビジョンのガイドの画像トークンの計算（パッチ方式）は「GPT Image の生成・編集には使えない」と書き、入力トークンの規則を載せるのは 2026-10-23 に終了した `gpt-image-1` だけ。`gpt-image-2` は入力画像をすべて高忠実度で処理するのでトークンが多くなりうる、とだけ書く）。推測の値を足すとかえって根拠のない上限になる。また、編集の応答に `usage` が無いと、Cost Ledger には出力のみの見積が残り、編集の支出を少なく数える。公式が数式を示すか、実アカウントで入力トークンを測れたら、見積に入力分を足す。② 実際の `gpt-image-2` の Images API 応答に `usage`（`input_tokens` / `output_tokens` / `input_tokens_details`）が付くか、`quality` を明示したときの請求が上の表と一致するかは、実アカウントでの呼び出しで確かめていない（公式の OpenAPI は `usage` を `gpt-image-1` のみと書き、ガイドは「応答の `usage` でトークン消費を測る」と書く。テストは `usage` つきの偽応答で計算だけを確かめる）。③ 料金表は 2026-10-25 時点の値で、半期ごとの見直し（§8）で取り直す。

### 9.3 動作

- **Canonical Shot Spec → モデル固有プロンプト（F-07）**: `Prepare` が Shot Spec を英語のプロンプトへ変換する。モデルごとに対応する長さ（Kling 3.0 は 5/10 秒〔API プロバイダー経由は 3〜15 秒の整数秒で、キーもそのプロバイダーのもの。§9.6〕、Seedance 2.0 は 4〜12 秒、Kling 4.0 は 3〜30 秒、Seedance 2.5 は 4〜30 秒、MiniMax H3 は 4〜15 秒・H3 Max は 5〜15 秒、Wan 3.0 は 2〜30 秒、Luma Ray 3.2 は 5/10 秒（フレームがあるときは 5 秒に固定。10 秒はフレームと一緒に送れない）。要求を満たす最短の長さ）、First/Last Frame、参照画像の上限（Seedance 2.0 は 9 枚、Seedance 2.5 は 30 枚、MiniMax H3 は 5 枚・H3 Max は 2 枚、Wan 3.0 は 10 枚、Luma Ray 3.2 は無し）に合わせて入力を絞る。First Frame と自由な参照画像は同じリクエストに入れない（Seedance は両方を別のシナリオとして拒否する。2.5・MiniMax・Wan 3.0 も同じ。First Frame を優先し、Reference Reinforcement のときだけ参照を優先する）。Negative Prompt を持たないモデルでは本文へ折り込む。プロンプトは英語のみ（`non-functional.md` §9）。プロンプトの長さの上限（文字数は rune）は、Kling 3.0 が本文 2400 文字・ネガティブプロンプト 400 文字（Avoid の項目を `, ` で連結して 400 文字で切る）、Runway Gen-4.5 が 1000 文字、Kling 4.0 が 26000 文字（公式の英語だけの入力の上限。ネガティブプロンプトの欄は無く Avoid は本文へ折り込む）、MiniMax H3 / H3 Max が 7000 文字（公式の `text` 1 つの上限。ネガティブプロンプトの欄は無く Avoid は本文へ折り込む）、Luma Ray 3.2 が 6000 文字（公式の `prompt` の 1〜6,000 文字。ネガティブプロンプトの欄は無く Avoid は本文へ折り込む）、Wan 3.0 が 20000 文字（公式の `prompt` の上限。超えた分は API が黙って切り捨てるので、Constraints と Avoid 文を守るために Nefos Video が先に収める。ネガティブプロンプトの欄は無く Avoid は本文へ折り込む）、ネガティブプロンプトを持たないその他のモデル（Seedance 2.0・2.5・Gemini Omni Flash など）が 2400 文字。超えるときは、末尾の Constraints 文（ネガティブプロンプトを持たないモデルでは続く「Avoid:」文も）を丸ごと残し、Shot の描写（本文）の末尾側を削って収める（LOCK 由来の制約・ブランド制約を生成に届けるため）。末尾の文だけで上限を超えるときは、その末尾の文を上限で切る Constraints には Shot Spec の内容に関係なく「文字を描かない（商品に印刷された文字は除く）」と「上下の端に被写体の要点を置かない」を必ず足し、Avoid には `captions`・`overlaid text` を含める（Issue #1310）。
- **打ち切り（Issue #1301）**: 生成は、時間がかかっただけでは打ち切らない。打ち切るのは次のときだけで、理由は `get_job` の `failure` とチャットに出る。
  - **応答がない**（`provider_unresponsive`）: 受付後のジョブの状態確認が、ベンダーの `timeout_seconds` のあいだ一度も答えを返さない（`modeladapter/liveness`）。答えが返るたびに数え直す。状態を照会しない呼び出し（受付のリクエストや同期の応答）は、従来どおり `timeout_seconds` が呼び出し全体の上限（`timeout`）。
  - **進みが止まった**（`provider_stalled`）: 同じ状態（`queued`・`processing` など）のまま `max(timeout_seconds, 1 時間)` が過ぎた。ベンダーは生成の間ずっと 1 つの状態を返すので、この上限は生成全体の上限を兼ねる。
  - **天井**: Policy の Max generation time を入れたときだけ、その時間で打ち切る（`generation_time_limit`。既定は上限なし）。ローカル ComfyUI の停滞は `local-models.md` §4。
  - **ベンダーへの取り消しは送らない**（決定）: 取り消し API の有無と範囲はベンダーごとに違い（待機中のジョブしか取り消せないもの、API が無いものがある）、取り消しで課金が止まるかも実 API で未確認。打ち切るのは状態を確かめられないときか、1 時間以上状態が変わらないときに限り、打ち切りの文言で「ベンダー側ではジョブが続き、課金されることがある」と伝える。ユーザーの取り消しでも同じで、ベンダー側のジョブは止まらない。
  - **見え方**: 状態が変わったときと 30 秒ごとに、Shot の進捗に「外部 API: processing・経過・状態の確認」を出し、`get_job` の `activity` に `state`・`elapsed_seconds`・`checked_seconds_ago`・`stall_in_seconds` を返す。
- **フェイルオーバー（§7）**: ベンダー単位のブレーカーが OPEN、または再試行しても失敗したとき、同じ Shot Spec を代替モデル向けに再変換して呼ぶ。クリップの長さは主モデルのクリップではなく Shot の長さから各モデルの `Prepare` が決める（主モデルが Luma Ray 3.2 でフレーム付きの 5 秒クリップになっても、引き継いだ代替は Shot の長さのクリップを作る）。429・5xx・ネットワーク断のみ同じモデルで再試行し、認証エラー等の 4xx は再試行しない（待ち時間は §2.1 の再試行と同じく、`Retry-After` をバックオフの下限として加味し `max_delay_ms` で頭打ちにする）。タイムアウトは同じモデルでは再試行せず、直ちに代替モデルへフェイルオーバーする（ベンダー側でジョブが継続・課金されている可能性があり、再提出すると二重に課金されるため。LLM の §2.1 は課金を伴う非同期ジョブを持たないためタイムアウトも再試行する）。タイムアウトもブレーカーの失敗に数える。ベンダーがジョブを受け付けた後（状態確認・結果のダウンロード）の 429・5xx・ネットワーク断は、同じジョブ ID への GET だけを再試行する。出力は課金済みで、短い障害で失うと取り戻せないため、回数の上限は置かず、呼び出し全体のタイムアウトまで続ける（待ち時間は状態確認の間隔（既定 5 秒）から倍々に増やして 1 分で頭打ちにし、`Retry-After` がそれより長ければ従う。ただし 1 分を超えない）。タイムアウトに達してもなお失敗していたときは、ジョブを再提出せず（二重課金回避）代替モデルへ進む。Sync Labs（`model-adapters-m3.md` §14.1）のポーリング・ダウンロードも同じ規則で、`Retry-After` と呼び出し全体のタイムアウト（Lip Sync の `timeout`）まで再試行する。ただし結果ファイルの保存先（ステージングディレクトリ）の作成・書き込み・同期の失敗（ディスクフル・権限など、ベンダーではなくこのマシンの問題）は再試行せず、ベンダーの一時障害としても数えない（ダウンロードを期限まで繰り返さず、ブレーカーも開かない）
- **ベンダー応答の URL の扱い**: API キーを付けるリクエストは、ベンダーのベース URL と同じスキーム・ポートで、同じホスト（FLUX だけは、公式がリージョンのホストで答えるため、ベースホストの親ドメイン配下の例 `api.bfl.ai` → `api.eu.bfl.ai` も）の URL にだけ送る。親ドメインの規則を使うのは FLUX だけで、`googleapis.com` のように親ドメインを他者と共有するベンダー（Google）には使わない（`storage.googleapis.com` のバケットなどへキーを送らないため）。FLUX の `polling_url` がそれ以外を指すときは、キーを送らずエラーにする。API キーを付けるダウンロード（Gemini Omni Flash）は、ダウンロード先をベース URL から組み立て、リダイレクトされたときはベンダーのホスト以外ではキーのヘッダーを外す（§9.4）。生成結果のダウンロード（Sync Labs の `outputUrl` を含む。登録した接続先の例外は次の項目）は https の URL だけを受け付け、公開インターネットのアドレス以外へは接続しない（許可リスト型。`localhost`、ループバック、リンクローカル（クラウドのメタデータサービス `169.254.169.254` など）、プライベート、未指定、マルチキャストに加え、IANA の特殊用途範囲 — キャリアグレード NAT `100.64.0.0/10`・`0.0.0.0/8`・ドキュメント用・ベンチマーク用・予約済みクラス E・6to4 リレー anycast・Teredo など — は全て拒否する。IPv4 互換・6to4・NAT64 の IPv6 アドレスは埋め込まれた IPv4 アドレスで判定する。ホスト名の解決後のアドレスも検査する。リダイレクト先も同じ規則。プロキシ設定は使わない）。ローカルの常駐アプリがベンダー応答を経由して内部ネットワークを読み出さないための制限である。ベンダー API を呼ぶ既定の HTTP クライアント（LLM・Model Adapter・Audio Director・Jev 共通、`internal/httpclient`）は、別ホストへのリダイレクトと https から http へのリダイレクトを拒否し（独自ヘッダーの API キーを別ホストへ転送しない）、接続・TLS ハンドシェイク・レスポンスヘッダーの待ちにタイムアウトを持つ。ベンダーの JSON 応答は 64 MiB まで読み、超えると失敗扱いにする（画像は base64 で JSON に入って返るため）。生成動画のダウンロード（上限 300 MB）は本文をメモリに載せずアセットディレクトリ配下の一時ファイル（`<assets>/.staging/`）へストリーム書き込みし、保存時にアセットのパスへリネームする（失敗・サイズ超過時は一時ファイルを削除し、異常終了で残った分は起動時に掃除する）。画像は小さいためメモリ上で扱う
- **登録した接続先（ローカルモデル）の URL の扱い**: 組み込みベンダーの規則をゆるめるのは、登録した接続先の `base_url` と**同じスキーム・ホスト・ポート**の URL に対してだけで、http・`localhost`・プライベート・`100.64.0.0/10` へ接続できる。それ以外の URL（第三者ベンダーの応答 URL を含む）は上の規則のまま拒否する。ホスト違いと https から http へのリダイレクトは拒否し、API キーは接続先の `base_url` 配下にだけ付ける。**リンクローカル（`169.254.0.0/16`、`fe80::/10`）は登録した接続先でも常に拒否**し、判断は接続時に解決した IP（ダイヤラの `Control`）で行う（DNS リバインディング対策。`local-models.md` §6）
- **同時実行数（`non-functional.md` §4）**: ベンダーごとの上限を Model Adapter が持つ。429 を受けると上限を半分（最小 1）にし、成功が上限回数続くごとに 1 ずつ戻す。上限を超える呼び出しはスロットが空くまで待つ。Prompt Candidate Generation（F-08）が Candidate を並列に生成しても、外部 API への同時呼び出し数はこの上限（Runway は既定 2）で抑えられる
- **Generation Orchestrator（F-12）**: Quality Policy でモデル・解像度・Take 数を決め（その前に、割り当てのモデルが使えるかを確認し、既定の割り当てが使えなければ条件に合うモデルへ切り替える。§3.1）、(1) Shot が主モデルの最長クリップを超え代替モデルなら収まる場合は入れ替え（代替が今使えないときは主モデルを代替にも使い、入れ替えない）、(2) Shot/Project の予算上限（残額）に Take 数が収まらなければ Take 数を減らし、主モデルが 1 Take も収まらず代替なら収まるなら代替を主にし、(3) 1 Take も収まらなければ 402 で開始しない。決定理由は `prompt_version.model_adapter_output`（`reasons`）に残る。Take は並列に生成し、1 つ以上成功すれば成功とする
- **Prompt Autopilot（F-06）**: Prompt Planner（Reasoning LLM）が Shot の指示と World State・直前 Shot の Spec・Reference Pack から Canonical Shot Spec（JSON、英語）を作る。検証（目的・フレーミングあり、Acting が Shot 内で時系列順、日本語などを含まない）に失敗した回答は保存しない。既存 Spec は、追加指示がある場合だけ改訂し、無ければ再利用する。生成のたびに `prompt_version` が 1 行増え、`shot_spec_snapshot` に保存時点の Spec、`model_adapter_output` に各モデルへ渡す内容（プロンプト・解像度・参照枚数）を記録する
- **Reference Pack（F-11）**: Art Director（Reasoning LLM）が Character/Product/Location/Style/Lighting/Keyframe の各画像のプロンプトを決め、画像 Model Adapter が生成する。Character/Product/Location/Style/Lighting を先に並列生成し、Product のロゴ・文字ディテールシート（`sheet=detail`）は形状・尺度シートを入力にして次に生成し、Keyframe は先行する Character/Product/Location を入力にして最後に生成する（`spec/spec.md` §10）。全画像が揃ったときだけ `shot.shot_spec.references` を置き換え（途中で失敗したら旧 Pack を残し、作成済みファイルも削除する）。Keyframe は動画生成の First Frame になる。画像モデルへ入力として渡す参照画像は、Brief に添付したアップロード素材も、World State の参照（Character の顔・体、Product の形・ラベル、Location のレイアウト）も、種類ごとに読み込めた先頭の 4 枚までで、5 枚目以降は通知なしで使われない。1 枚 20 MiB を超える保存済み画像は入力にせず、警告ログを残すだけで除外する（AI Video Judge に渡す参照画像も同じ 20 MiB で、超えるものは黙って渡さない）
- **参照画像の受け渡しと支給写真**（`spec/spec.md` §10.2）: Reference Pack の画像生成は `Inputs` と同じ並びで `Options.Refs`（役割は全体の参照）を渡す（`reference_mode` のあるローカルワークフローは、説明の無い画像を使わない）。どの画像で参照を埋めるか・どの画像をモデルに渡すかは `agent/generation/refslot` の 1 箇所で決める。
- **ジョブ**: 生成・Reference Pack 作成は `job.kind = generate` の非再開ジョブ（課金を伴うため、異常終了後と、シャットダウン（Ctrl+C など）で実行中に中断された場合は、キューに戻さず失敗として扱い、Shot を PLANNING へ戻す）。開始時に Shot を GENERATING にし、同じ Shot の二重実行は 409 とする。進捗は `/ws/shots/:id`、チャットの進捗カードと Take/Keyframe カードで通知する

### 9.4 追加の動画モデル（Gemini Omni Flash・Kling 4.0・Seedance 2.5・MiniMax H3 / H3 Max・Wan 3.0・Luma Ray 3.2）

§4 の「追加の動画モデル」の API・制約・単価。どれも既定の割り当てには入れず、識別子で呼べる。単価は公式の料金ページで確認できたものだけを `cost_per_second_usd` に入れる（価格は参考値で、見積コストにのみ使う。§8）。公式に秒あたりの価格が無い解像度は `Capabilities` の解像度から外して提供しない。

#### Gemini Omni Flash（`gemini-omni-flash`、Issue #872）

- **API**: Gemini の Interactions API。ベンダーは `google`（画像と同じ API キー・ベース URL・同時実行・ブレーカー）。`POST {base_url}/v1beta/interactions`（`x-goog-api-key`）。本文は `model`（既定 `gemini-omni-1.2-flash`。GA。旧 `gemini-omni-1.1-flash` は 2026-12-03 に 1.2 へ自動で切り替わり 1.2 の料金になるので、先に 1.2 へ上げた（Issue #1154）。Preview の `gemini-omni-flash-preview` と Veo 3.1 Preview の識別子は終了済みなので入れない）・`input`（画像 `{type: image, mime_type, data}`（Base64）を先に、最後に `{type: text}`）・`response_format`（`type: video`・`aspect_ratio`・`resolution`・`delivery: uri`）・`generation_config.video_config.task`
- **入力**: テキストだけなら `text_to_video`。First Frame があれば画像を送り、プロンプトの先頭に `<FIRST_FRAME> ` を付けて `image_to_video`。First と Last の両方があれば 2 枚を順に送り `<FIRST_FRAME> <LAST_FRAME> ` を付ける（公式の `task` の値に補間は無いので `task` は送らず、タグで指示する）。自由な参照画像は、画像を送り、プロンプトの先頭に `[# References <IMAGE_REF_0>@Image1 …]`、末尾に公式の案内文（参照画像を最初のフレームとして使わない）を付けて `reference_to_video`。フレームと参照は同時に送らない（`Prepare` が片方を残す。§9.3）。参照画像は公式が全ての長さで 6 枚までとするので、6 枚を `MaxReferenceImages` にした。音声・動画の参照は使わない
- **結果**: `steps[]` の `model_output` の `video`。`delivery: uri` では `uri`（Files API のファイル）が返る。ファイルが `ACTIVE` になるまで `GET {base_url}/v1beta/files/<名前>` を状態確認の間隔でポーリングし（`FAILED` は失敗）、`GET {base_url}/v1beta/files/<名前>:download?alt=media` をダウンロードする。`uri` からは**ファイル名だけ**を取り、`uri` のホストは信用しない（状態確認もダウンロードも `base_url` から組み立てる。`uri` が別のホスト・`googleapis.com` 配下の別ホストを指しても、そこへは何も送らない）。API キーはダウンロードでも他の呼び出しと同じ `x-goog-api-key` ヘッダーで送り、URL のクエリには付けない（クエリのキーはリダイレクトのとき Go の HTTP クライアントが付ける `Referer` に入って別ホストへ漏れる）。ダウンロードがリダイレクトされたときは、リダイレクト先が `base_url` と同じスキーム・ホスト・ポートでなければキーのヘッダーを外して続ける（署名つきの URL にキーは要らない）。リダイレクト先は結果 URL の規則（§9.3。https・公開アドレス・回数の上限）も満たす必要がある。動画が `data`（インライン）で返ったときはそのまま読む。応答が動画を含まず `in_progress` などのときは `GET {base_url}/v1beta/interactions/<id>` を同じ間隔でポーリングする。`completed` なのに動画が無い（プロンプトのフィルタ）ときは空の結果の `ProviderError`、`failed` / `cancelled` / `incomplete` は 422 相当の拒否。受付後の失敗は §9.3 のとおり同じジョブへの GET だけを再試行し、再提出しない
- **長さ・解像度**: 長さは `response_format.duration` に `"7s"` の形（整数の秒）で送る。公式（[Generate and edit videos with Gemini Omni Flash](https://ai.google.dev/gemini-api/docs/omni)、2026-11-15 に取得）は「`response_format` に長さがあれば、プロンプトに書かれた長さより優先する」「長さを送らないと 10 秒になる」とするので、プロンプトの「Duration N seconds」（`Prepare` が全モデルに入れる）だけでは頼めない。プロンプトの文言は残す（API の値と同じ秒数）。対応する長さは 3〜15 秒（整数。1.1 は 3〜10 秒だった）。**First Frame と Last Frame の両方を送る補間は 3〜10 秒だけ**（公式の「First and last frame interpolation」「Limitations」: 2 枚で 10 秒を超える長さを送ると API が invalid argument を返す。1 枚や参照画像・テキストだけなら 15 秒まで）。Nefos Video は 10 秒へ丸めず、**2 枚とも指定された 10 秒超の長さは HTTP 422 で断る**（`videocaps.CheckInterpolation` が `apperr` の `input_unsupported`（`validation`）を返す。`Prepare`・`direct.Video`・generation test の見積り（`gentest.checkInputs`、フォームの `CheckInputs` も同じ）が使い、ベンダーには何も送らない）。メッセージは日本語で「最初と最後のフレームの両方を使うと、Gemini Omni Flash は 10 秒までの動画しか作れません（指定は N 秒）。長さを 10 秒以下にするか、どちらかのフレームを外してください。」。長さを黙って縮めると別の動画になり、Frame を黙って落とすと意図が変わるので、どちらもせず利用者に直させる。1 枚（First Frame だけ）・参照画像・テキストだけなら 15 秒まで通る。`Prepare` の拒否は代替モデルへのフェイルオーバーより前に生成を止める（Shot の生成経路は Keyframe を First Frame に渡すだけで Last Frame を渡さないので、今この拒否に当たるのは generation test だけ。ワークフローは Omni を呼ばない）。コスト見積り（`ClipSeconds`・`genplan`）は Keyframe（First Frame）だけを見るので、この拒否とは矛盾しない。解像度は `720p` と `1080p`（アップスケール）。公式は 360p・4K（アップスケール）も載せるが、Shot の動画の解像度として提供するのは 720p と 1080p だけ
- **縦横比**: `16:9` と `9:16` だけ（公式の `aspect_ratio` の値）。1:1 は送らず、422 相当の `ProviderError` で失敗して §9.3 のフェイルオーバーで代替に回る（Runway と同じ。`direct.AspectProblem` も断る）
- **使えない項目**: ネガティブプロンプト・システム指示・温度などは公式が非対応。Avoid の項目はプロンプトへ折り込み、シードは送らない。プロンプトの上限は公式に記載が無く、折り込みモデルと同じ 2400 文字にする
- **音声**: 生成した動画にモデルのネイティブ音声が付く（既定で、切る項目は無い。`NativeAudio` は真）。Nefos Video はそれを Take のファイルにそのまま残し、Audio Director の既存のミキシングが扱う（Seedance 2.0 と同じ扱い）。ElevenLabs の音声（Audio Director）は変えない
- **単価**: 動画出力 $12.00 / 100 万トークン（1.1 は $17.50）。720p は 5,792 トークン/秒（約 $0.0695/秒）、1080p（アップスケール）は 8,688 トークン/秒（公式の実効 $0.104/秒）。`cost_per_second_usd` は `720p: 0.0695`・`1080p: 0.104`。入力（$1.50 / 100 万トークン）は含めず、`actual_cost` は取らない（見積のみ）。出どころ: <https://ai.google.dev/gemini-api/docs/pricing>（2026-11-15 に取得。1.1 の `720p: 0.10` は 2026-10-28 に取得したもの）
- **同時実行・タイムアウト**: ベンダー `google` のまま（同時実行 4）。呼び出し全体のタイムアウトは画像と共有で、動画は受付から結果の取得まで待つため 120 秒から 600 秒に延ばした（画像が応答しないときの待ちも延びる）
- **未検証（実際の API キーが要る）**: ① `delivery: uri` と Files API の状態（`ACTIVE` / `FAILED`）・`:download` の形、② `generation_config.video_config.task` と `<FIRST_FRAME>`・`[# References …]` のタグの効き方、③ 参照画像の上限、④ `POST` が生成の完了まで返らないときの待ちと、`in_progress` のときの `GET /v1beta/interactions/<id>`、⑤ 実際の請求が 720p 約 0.0695 USD/秒・1080p 約 0.104 USD/秒に合うか、⑥ `response_format.duration`（`"7s"` の形）が API に通り、実際の動画の長さがその秒数になるか、11〜15 秒の長さが通るか、2 枚の Frame を 10 秒（上限ちょうど）で送って断られないか、11 秒以上で API が実際に invalid argument を返すか（Nefos Video は送る前に断る。公式の文書だけが根拠）、⑦ `resolution: 1080p` の指定

#### Kling 4.0（`kling-4.0`、Issue #873）

- **新 API と認証**: ベース URL は `https://api-singapore.klingai.com`（公式の認証のページ。`api.klingai.com` から中国の外のサーバー向けに変わった）、認証は `Authorization: Bearer <API キー>`（キーを 1 つ。AccessKey / SecretKey は旧設計向け）。ベンダーは Kling 3.0（`kling`）と別の `kling4` で、API キー（`credential.Store` の `kling4`）・ベース URL・同時実行・ブレーカーを分ける。キー形式が `ACCESS_KEY:SECRET_KEY` だけの利用者は、Kling のコンソールで API キー（Create a new API Key）を作って「Kling 4.0」に入れる（設定画面の説明にもそう書く）
- **作成**: テキストだけなら `POST /text-to-video/kling-4.0`（本文 `prompt`・`settings`: `duration`（整数の秒）・`resolution`（`720p` / `1080p`）・`aspect_ratio`（`16:9` / `9:16` / `1:1`。公式は 21:9 も取るが Nefos Video の縦横比にない））。First Frame があれば `POST /image-to-video/kling-4.0`（本文 `contents`: `{type: prompt, text}`・`{type: first_frame, url}`・（Last Frame があれば）`{type: last_frame, url}`、`settings` は `duration`・`resolution`。縦横比は画像から決まるので送らない）。画像は Base64（`data:` の接頭辞なし）で `url` に入れる。パスのモデル版（`kling-4.0`）は `models.kling-4.0.model` で、API モデル ID として設定できる。ネガティブプロンプトの欄・シードは無く、Avoid は本文へ折り込む。中間フレーム・オムニ参照（参照 15 件）・マルチショット・編集は使わない
- **取得**: `GET /tasks?task_ids=<id>`。`data[0].status` が `submitted` / `processing`（待つ）・`succeeded`（`outputs[]` の `type: video` の `url` をダウンロード）・`failed`（`message` が理由で、422 相当の拒否）。応答の `code` は Kling 3.0 と同じ扱い（0 が成功、1302 / 1303 は 429、5000 以上は 502、そのほかは 422）。結果は 30 日で消えるので、すぐ保存する（Nefos Video は取得後すぐ保存する）
- **長さ・解像度**: 3〜30 秒の整数。`duration` を渡すと公式はそれを優先する（省かれればプロンプトの意図か 10 秒）。Nefos Video は常に渡す。解像度は `720p` / `1080p`（Capability Map は 4K も載せるが、text-to-video・image-to-video の `settings` の値は 720p / 1080p だけ）。参照画像は取らない（`MaxReferenceImages` は 0）
- **音声**: `settings` に音声の項目は無い。Capability Map の表は文字として読めた範囲ではネイティブ音声の対応を確かめられなかったので、`NativeAudio` は偽にした
- **単価**: 公式の料金ページ（<https://kling.ai/dev/pricing>、2026-10-28 に取得）の Kling 4.0（映像入力なし）は 720p が 1.0 unit/秒、1080p が 1.5 units/秒、1 unit = 0.14 USD（list price）で、`cost_per_second_usd` は `720p: 0.14`・`1080p: 0.21`。ただし同ページは Kling 4.0 を「Coming Soon」とし、この価格を「プレビュー用で、公式の提供日と価格は別途告知」と書く。**正式価格が出たら見直す**
- **Kling 3.0（`kling-3.0`）は変えない**: 旧 API（`api.klingai.com`・`/v1/videos/text2video`・`image2video`・JWT）のまま、キーも `kling` のまま（API プロバイダーに OpenRouter・fal.ai・Replicate を選んだときは、そのプロバイダーのキーと呼び方になる。§9.6）。新ホストへ移すか、API キー 1 つで `kling-v3` が通るかは実機で確かめるまで決められないので、移行しない（理由と確認項目は [kling-api.md](kling/kling-api.md) §5。#838 の未検証と同じ）
- **未検証（実際の API キーが要る）**: ① 新 API の create / `GET /tasks` の応答の形（公式の例を読んだだけ）、② `first_frame` / `last_frame` の Base64 の書式（`data:` の有無）、③ Kling 4.0 が Early Access のあいだ API キーで呼べるか、④ 単価が正式な価格に合うか、⑤ ネイティブ音声の有無

#### Seedance 2.5（`seedance-2.5`、Issue #874）

- **API**: Seedance 2.0 と同じ ModelArk の content generation tasks（ベンダー `seedance`、ベース URL `https://ark.ap-southeast.bytepluses.com`、`POST /api/v3/contents/generations/tasks` と `GET …/tasks/<id>`、`Authorization: Bearer`）で、`model` が `dreamina-seedance-2-5-260628`（`models.seedance-2.5.model`）。`seedanceBackend` を流用し、**2.5 では出力の仕様をプロンプト末尾の `--resolution` などのフラグではなく、公式の例のとおり本文のフィールドで送る**（2.0 は従来のフラグのまま）: `resolution`（`480p` / `720p` / `1080p`）・`ratio`・`duration`（整数の秒）・`generate_audio: true`（ネイティブ音声。公式の例はいずれも `true`）。`watermark` は送らず（公式の既定は付けない）、`output_format` も送らない（既定の mp4。mov は編集・延長の用途）
- **入力と排他**: テキストだけなら本文は `content` のテキストのみ。First Frame は `role: first_frame`、Last Frame は `last_frame`、自由な参照画像は `role: reference_image`（`data:` の Base64）で `content` に載せる。First Frame（と Last Frame）があるときは**参照画像を載せない**（#341 の排他。公式は first-frame / omni reference を別のタスク型として扱う）。First Frame があるときは公式の制約で **`ratio` を `adaptive` にする**（出力の縦横比は最初のフレームの画像に合う。それ以外の値は `InvalidParameter.TaskTypeConstraint` の非同期エラー）。参照画像があるときは `omni_reference_task_type: "reference"` を送り、検証を早める（公式の例の値）。編集・延長・動画や音声の参照・Draft（480p だけ）・最後のフレームの返却は使わない
- **長さ・参照**: 4〜30 秒の整数（公式は `-1` でモデルが長さを選ぶとするが、`Prepare` は常に長さを決める）。参照アセットは公式で最大 50（画像 30・動画 10・音声 10）、Nefos Video が送るのは画像だけなので `MaxReferenceImages` は 30（Seedance 2.0 は 9）。1080p は公式が 10-bit・H.265 と注記し、再生できない環境がある
- **単価**: ModelArk の料金ページ（<https://docs.byteplus.com/en/docs/modelark/model-pricing>、2026-10-28 に取得）の `dreamina-seedance-2-5-260628`（映像入力なしの表）は、480p・720p が $10.70、1080p が $11.7 / 100 万トークン（4K とオフライン推論は非対応）。トークン数は（出力の秒数 × 幅 × 高さ × フレームレート）/ 1024 で、同ページの 16:9・5 秒の例は 480p $0.514（$0.103/秒）・720p $1.156（$0.231/秒）・1080p $2.843（$0.569/秒）。`cost_per_second_usd` はこの 3 つ（例の金額が単価とトークン数の式に合うことを確かめた）。縦横比が違うとピクセル数が変わり、実際の価格も少し変わる（見積は 16:9 の値）。映像入力ありの表は別の単価・最低トークン数があるが、Nefos Video は映像を入力しないので使わない。`actual_cost` は取らない（見積のみ。API 応答の `usage.completion_tokens` から取れる可能性はあるが、このバッチでは扱わない）
- **Seedance 2.0（`seedance-2.0`）は変えない**: API のモデル ID は `seedance-2-0` のまま。公式の ID は `dreamina-seedance-2-0-260128`（ほか fast・mini）で、`seedance-2-0` が今のエンドポイントで通るかは実機で確かめるまで分からない。確かめずに公式 ID へ置き換えると、今通っているなら壊れるので動かさない。通らないときは `models.json` の `models.seedance-2.0.model` を `dreamina-seedance-2-0-260128` にすれば直せる（コードの変更は要らない）。2.0 の見積単価（480p 0.07 / 720p 0.15 / 1080p 0.37）は §9.2「Kling 3.0・Seedance 2.0 の見積単価」に出どころを書いた（Issue #880 で公式の料金ページに合わせた）
- **有効化の条件**: 公式は Seedance 2.5 の利用に、BytePlus のアカウント残高が 30 USD を超えるか、AI Savings Plan の 30 USD 以上、または Seedance 2.5 のリソースパックが必要としている。条件を満たさないアカウントでは API が拒否する（Nefos Video は事前に確かめない）
- **未検証（実際の API キーが要る）**: ① `dreamina-seedance-2-5-260628` がこのリージョン（`ap-southeast`）のエンドポイントで通るか、② 本文のフィールド（`resolution`・`ratio`・`duration`・`generate_audio`）と `omni_reference_task_type: "reference"` の受け付け、③ First Frame と `ratio: adaptive`、Base64 の画像（`data:`）が公式の URL / asset の代わりに受け付けられるか、④ 2.0 の `seedance-2-0` と `dreamina-seedance-2-0-260128` のどちらが通るか、⑤ 単価が実際の請求に合うか

#### MiniMax H3 / H3 Max（`minimax-h3`・`minimax-h3-max`、Issue #875）

出典（2026-10-28 に取得）: Video Generation <https://platform.minimax.io/docs/guides/video-generation>、Create Video Generation Task <https://platform.minimax.io/docs/api-reference/video-generation-v2-create>、Query Task <https://platform.minimax.io/docs/api-reference/video-generation-v2-query>、Pricing <https://platform.minimax.io/docs/pricing/overview>（Video）。

- **ベンダーと認証**: 新ベンダー `minimax`（`modeladapter.VendorMiniMax`）。`credential.Store` のキー名も `minimax`。ベース URL は `https://api.minimax.io`、認証は `Authorization: Bearer <API キー>`（公式の `bearerAuth`。キーは MiniMax のコンソールの Account Management > API Keys で作る）。`minimax-h3` と `minimax-h3-max` は同じベンダー（キー・ベース URL・同時実行・ブレーカーを共有する）。公式は H3 / H3 Max に **Pay-as-you-go の API** を選ぶよう求めている（Video Packages は H3 に未対応）ので、設定画面の説明にもそう書く。同時実行 3・タイムアウト 900 秒は Nefos Video の既定（公式に上限の記載が見つからない。Kling 4.0・Seedance 2.5 と同じ。動画の非同期ジョブが数分かかるため）
- **作成**: `POST {base_url}/v2/video_generation`、本文は `model`（`MiniMax-H3` / `MiniMax-H3-Max`。`models.minimax-h3.model` などで設定できる API モデル ID）・`content[]`・`duration`（整数の秒）・`resolution`（`768P` / `2K` / `480P`。Nefos Video の識別子は小文字の `768p` / `2k` / `480p` で、送るときに大文字にする）・`ratio`。応答は `{task_id}`。`content[]` の要素は `{type: text, text}`（必須。1 つ・7000 文字まで）と `{type: image_url, image_url: {url}, role}`。画像の `url` は Base64 のデータ URI（`data:image/<形式>;base64,…`）で入れる（公式が許す形の 1 つ。リクエスト全体は 64 MB 以下）
- **モード（混ぜない）**: テキストだけなら T2V（`ratio` が必須で `adaptive` 不可。Nefos Video の縦横比 `16:9` / `9:16` / `1:1` は公式の値）。First Frame は `role: first_frame`、Last Frame は `role: last_frame`（First と一緒に送る。単独の Last Frame も公式が許す）で、縦横比は画像から決まるので `ratio` は送らない。参照画像は `role: reference_image` で、`first_frame` / `last_frame` と**同じリクエストに入れない**（公式が排他と明記。#341 の Seedance と同じ）。First Frame があれば参照画像は載せず、`Prepare` も First Frame を優先する。Reference Reinforcement のときだけ参照画像を優先し、その参照モードでは `ratio` に Shot の縦横比を送る。参照動画・参照音声（`reference_video` / `reference_audio`）は使わない
- **取得**: `GET {base_url}/v2/query/video_generation/<task_id>`（認証は同じ。直近 7 日のタスクだけ）。`task.status` が `queued` / `running`（待つ。公式は 10 秒間隔を推奨。Nefos Video は状態確認の間隔で続ける）・`succeeded`（`task.content.url` をダウンロード）・`failed` / `cancelled`（`task.error.message` を理由にした 422 相当の拒否で、再提出しない）。出力の URL は期限つきなので、取得後すぐ保存する。URL は §9.3 の「ベンダー応答 URL の扱い」の許可リスト型（https・公開アドレスだけ）でダウンロードし、API キーは付けない
- **エラー**: HTTP のステータスがそのまま返る（400 / 401 / 402（残高不足）/ 422（入力の内容が審査に触れた）/ 429 / 500。本文は `{type: error, error: {type, message, http_code}}`）。429・5xx は §9.3 のとおり再試行・代替へ、402・422・401 などの 4xx は拒否として再試行しない
- **長さ・解像度**: H3 は 4〜15 秒・`768p` / `2k`、H3 Max は 5〜15 秒（4 秒は不可）・`480p` / `768p`（どちらも整数の秒。2K は H3 だけ）。`Prepare` は要求を満たす最短の長さに丸める（15 秒を超えるときは 15 秒で、Editor が後で詰める）。2k は Take の解像度の表記のまま保存する。公式は 2K の画素数を書いていないので、`domain.ResolutionHeight` は「2k」を 1440 行と見なし、プレビューはプロキシで再生する（プロキシは 1080 行までに縮めるだけで、実際の画素数が小さくても害はない）。プロンプトは 7000 文字まで（`Prepare` の上限。ネガティブプロンプトの欄は無く Avoid は本文へ折り込み、超えるときは §9.3 のとおり末尾の Constraints・Avoid 文を残す）
- **参照画像の上限と課金**: API は参照画像を最大 9 枚まで取るが、公式の料金では**1 タスクの先頭 5 枚（H3 Max は 2 枚）が無料で、超えた分は 1 枚ごとに課金**される（H3 は $0.04、H3 Max は $0.074。出力の解像度や画像の大きさに依存しない）。Nefos Video は**無料枠を超えて送らない**ため、`MaxReferenceImages` は H3 が 5、H3 Max が 2 とし、First / Last Frame（2 枚）も無料枠に収まる。この上限なら秒単価だけが費用になり、追加の画像課金を見積に載せる必要がない（無料枠を超える参照画像を使いたくなったら、その枚数分の単価を見積に足す設計が要るので別 Issue）。参照動画・参照音声は送らない（入力動画は出力解像度の秒単価で別課金、音声は無料）
- **使えない項目**: シード・ネガティブプロンプトは公式の本文に無い（`SupportsSeed` は偽）。H3 Max の `extra.prompt_expansion_mode`（既定 `balanced`）、`callback_url` は使わない。出力の音声の有無は公式が明記していないので `NativeAudio` は偽にした
- **単価**: 出力動画の秒単価（Pay-as-you-go）。H3 が 2K 0.13 / 768P 0.08、H3 Max が 768P 0.08 / 480P 0.05 USD で、`cost_per_second_usd` は `minimax-h3` が `768p: 0.08`・`2k: 0.13`、`minimax-h3-max` が `480p: 0.05`・`768p: 0.08`。同じモデル・解像度ならタスクの種類（T2V・I2V・First/Last・Reference）で単価は変わらない（公式）。見積（`estimate`）・Cost Ledger の `estimated_cost` は秒数 × この単価。`actual_cost` は取らない（応答の `usage` は秒数で金額ではない）。なお公式は H3-Highspeed（768P 0.06）・H3-Lite（768P 0.04 / 480P 0.025）も載せるが、Issue の範囲外なので識別子を足していない
- **ルーティング**: 既定の Quality/Cost Policy・routing の候補には入れない（実機で品質と単価を見てから。§4）
- **未検証（実際の API キーが要る）**: ① 作成・照会の応答の形（公式の例を読んだだけ。`task_id`、`task.status`、`task.content.url`）、② 画像を Base64 のデータ URI で入れたときの受け付け（公式の例は公開 URL。64 MB の上限に画像 Base64 が収まるか）、③ `role` を省いた単独画像と `last_frame` だけの単独指定の効き方、④ 参照画像のモードで `ratio` を明示する指定が通るか（公式は任意で、既定は `adaptive`）、⑤ 出力のネイティブ音声の有無、⑥ 実際の請求が秒単価に合うか、⑦ 同時実行 3・タイムアウト 900 秒が MiniMax のレート制限・生成時間に合うか

#### Wan 3.0（`wan-3.0`、Issue #876）

出典（2026-10-28 に取得）: モデルの紹介と料金 <https://www.alibabacloud.com/help/en/model-studio/wan3-0-video>（Last Updated: Oct 11, 2026）、API Reference <https://www.alibabacloud.com/help/en/model-studio/wan3-video-generation-api-reference>（Last Updated: Oct 15, 2026。**Currently in preview**）、リージョンとエンドポイント <https://www.alibabacloud.com/help/en/model-studio/regions>。

- **ベンダーと識別子**: 新ベンダー `alibaba`（`modeladapter.VendorAlibaba`。Alibaba Cloud Model Studio。DashScope は同社の API の名前で、この API キーを使う公式の環境変数名も `DASHSCOPE_API_KEY`）。`credential.Store` のキー名も `alibaba`。Nefos Video の識別子は `wan-3.0`、API のモデル ID は `wan3.0-video`（標準版。`models.wan-3.0.model` で設定できる）。公式にはもう 1 つ `wan3.0-video-prime`（標準版と能力は同じで、エンド・ツー・エンドの速度を大きく上げた高速版）があるが、料金ページに価格が載っていないので識別子を足さない（`models.wan-3.0.model` を `wan3.0-video-prime` にすれば呼べるが、見積は標準版の単価のままになる）。ローカルの Wan 2.2（`wan22-ti2v-5b`・`wan22-i2v-14b`、ComfyUI のテンプレート。[model-manager.md](model-manager/model-manager.md)）とは別系統で、本件は変えない
- **エンドポイントとリージョン**: 公式が推奨する**ワークスペース専用ドメイン**（`{WorkspaceId}.{リージョン}.maas.aliyuncs.com`）を使う。API Reference の Wan 3.0 の URL がこの形だけで、DashScope ドメイン（`dashscope-intl.aliyuncs.com` など）は旧来のもので 2026-09-30 以降は新機能に対応しないと公式が書くため。リージョンはモデル・エンドポイント・API キーを同じにしなければ呼び出しが失敗する（リージョン違いは使えない）。**既定は Singapore（`ap-southeast-1`）** で、既定の `vendors.alibaba.base_url` は `https://{WorkspaceId}.ap-southeast-1.maas.aliyuncs.com`。`{WorkspaceId}` は利用者ごとの値なので、**API キーを `ワークスペース ID:API キー` の形で保存**し（Model Studio の Workspace Management の API Host の先頭。例の `llm-xxx.cn-beijing.maas.aliyuncs.com` なら `llm-xxx`。Kling 3.0 の `ACCESS_KEY:SECRET_KEY` と同じ考え方）、呼び出しのたびに `{WorkspaceId}` をその値に置き換える。ワークスペース ID はホスト名の 1 つのラベルに入れるので、英数字とハイフン（先頭は英数字）だけを受け付け、それ以外が入ったキーは、リクエストを送らずに拒否する（キーを送るホストを利用者の入力で別のホストに変えられないため）。`base_url` に `{WorkspaceId}` を含まない値（利用者が自分の API Host を丸ごと書いたもの）を設定したときは、保存したキーを API キーそのものとして使う。**ほかのリージョン**（China (Beijing)・US (Virginia)・Japan (Tokyo)・Germany (Frankfurt)・China (Hong Kong)）を使うには、そのリージョンのワークスペースと API キーを用意し、`models.json` の `vendors.alibaba.base_url` をそのリージョンのホスト（例 `https://{WorkspaceId}.ap-northeast-1.maas.aliyuncs.com`）にし、単価も下のとおり `models.wan-3.0.cost_per_second_usd` で変える
- **認証と作成**: `Authorization: Bearer <API キー>`、`X-DashScope-Async: enable`（必須。無いと同期呼び出しは非対応のエラーになる）、`Content-Type: application/json`。`POST {base_url}/api/v1/services/aigc/video-generation/video-synthesis`、本文 `model`・`input`（`prompt` と、画像があるときの `media[]`）・`parameters`（`resolution`: `480P` / `720P` / `1080P`（Nefos Video の識別子は小文字の `480p` / `720p` / `1080p` で、送るときに大文字にする）・`ratio`・`duration`（整数の秒）・`audio: true`）。応答は `{output: {task_id, task_status: PENDING}}`。作成の失敗は `{code, message, request_id}`（HTTP のステータスも付く。200 で `task_id` が無く `code` があるときも 422 相当の拒否にする）。**同じタスクを二重に作らず、ポーリングで結果を取る**（公式の注意。Nefos Video の二重課金回避の規則と同じ）
- **モード（混ぜない）**: テキストだけなら `media` を付けない T2V（`ratio` は Shot の縦横比 `16:9` / `9:16` / `1:1`）。First Frame は `media` の `{type: first_frame, url}`、Last Frame は `{type: last_frame, url}`（First と一緒に送る）で、縦横比は入力の画像から決めるので `ratio: adaptive` にする。参照画像は `{type: reference_image, url}`（最大 10 枚）で、`first_frame` / `last_frame` と**同じリクエストに入れない**（公式が排他と明記し、混ぜると `InvalidParameter` で失敗する。#341 の Seedance と同じ）。First Frame があれば参照画像は載せず、`Prepare` も First Frame を優先する。Reference Reinforcement のときだけ参照画像を優先し、その参照モードでは `ratio` に Shot の縦横比を送る。画像は `data:{MIME};base64,…` で `url` に入れる（公式が許す形の 1 つ。JPEG・PNG・BMP・WEBP、1 枚 20 MB 以下、各辺 240〜8000 px、縦横比 8:1 以内）。参照動画・参照音声・`file`・`link`、動画の編集・延長のモードは使わない
- **取得**: `GET {base_url}/api/v1/tasks/<task_id>`（`Authorization` のみ。`task_id` の有効期間は 24 時間）。`output.task_status` が `PENDING` / `RUNNING`（待つ。公式は 15 秒間隔などを推奨。Nefos Video は状態確認の間隔で続ける）・`SUCCEEDED`（`output.video_url` をダウンロード。MP4（H.264）で、24 時間有効なので取得後すぐ保存する）・`FAILED` / `CANCELED` / `UNKNOWN`（UNKNOWN はタスクが無い・状態が不明。`output.code`・`output.message` を理由にした 422 相当の拒否で、再提出しない）。`video_url` は OSS のバケットなど別ホストで、§9.3 の「ベンダー応答 URL の扱い」の許可リスト型（https・公開アドレスだけ）でダウンロードし、API キーは付けない
- **長さ・解像度**: 動画の入力なしで 2〜30 秒の整数（公式は `-1` でモデルが長さを選ぶとするが、`Prepare` は常に長さを決める）。解像度は `480p` / `720p` / `1080p`（公式の既定は 1080P だが、Nefos Video は常に送る）。出力は 30fps。**ネイティブ音声つき**（`audio` は公式の既定が `true`。切るか否かは料金に影響しないと公式が明記しているので、Nefos Video は `true` を明示し、`NativeAudio` を真にした。Take の音声は Audio Director のミキシングが扱う）
- **使わない項目**: `seed`（公式は `-1` か 0〜2147483647 を取るが、`SupportsSeed` は偽のまま送らない。単発生成の同じ入力の本数ぶんの呼び出しは別 Issue の話）、`prompt_extend`（公式の既定は `true` で、LLM がプロンプトを書き換える。Nefos Video は送らず公式の既定のままにする。Constraints を書き換えで失わないかは実機で見てから決める）、`watermark`（既定は付けない）、ネガティブプロンプト（欄が無く Avoid は本文へ折り込む）
- **単価**: モデルの紹介ページ（Model Studio の料金。プロモーションは含まない）の**生成した動画 1 秒あたり**の価格。**Singapore（国際）**は 480P 0.05 / 720P 0.10 / 1080P 0.20 USD で、`cost_per_second_usd` の既定は `480p: 0.05`・`720p: 0.10`・`1080p: 0.20`。**そのほかのリージョン**（China (Beijing)・Japan (Tokyo)・Germany (Frankfurt)・US (Virginia)・China (Hong Kong)）は同じページで 480P 0.041256 / 720P 0.082513 / 1080P 0.165025 USD で、`base_url` を別のリージョンにしたら `models.wan-3.0.cost_per_second_usd` をこの値に合わせる（Nefos Video は `base_url` から単価を切り替えない。見積は参考値で、請求ではない）。見積（`estimate`）・Cost Ledger の `estimated_cost` は秒数 × この単価。`actual_cost` は取らない（応答の `usage` は秒数・解像度・fps で金額ではない）。レート制限は公式で RPM 300（アカウント単位）で、同時実行の上限は書かれていないので、同時実行 3 は Nefos Video の既定（ほかのクラウド動画と同じ）
- **ルーティング**: 既定の Quality/Cost Policy・routing の候補には入れない（実機で品質と単価を見てから。公式も preview。§4）
- **未検証（実際の API キーが要る）**: ① 作成・照会の応答の形（公式の例を読んだだけ。`output.task_id`、`output.task_status`、`output.video_url`）、② ワークスペース専用ドメインと `ワークスペース ID:API キー` の形で通るか（キーが Singapore のものであること）、③ 画像を Base64 のデータ URI で入れたときの受け付けと、`first_frame` だけ・`last_frame` を伴う場合の効き方、④ 参照画像のモードで `ratio` を Shot の縦横比にする指定が通るか、⑤ 同時実行 3 とタイムアウト 1800 秒が Model Studio のレート制限・生成時間に合うか（公式の例は 5 秒の動画で約 12 分）、⑥ 出力のネイティブ音声の有無（`audio: true` で付くか）、⑦ 単価が実際の請求に合うか（preview の価格）、⑧ `prompt_extend` の既定（`true`）が Constraints を保つか

#### Luma Ray 3.2（`luma-ray-3.2`、Issue #878）

出典（2026-10-28 に取得）: 価格 <https://docs.agents.lumalabs.ai/guides/pricing/>、動画の生成 <https://docs.agents.lumalabs.ai/guides/videos/generation/>、作成 <https://docs.agents.lumalabs.ai/api/resources/generations/methods/create/>、モデル <https://docs.agents.lumalabs.ai/guides/model/>、レート制限 <https://docs.agents.lumalabs.ai/guides/rate-limits/>、エラー <https://docs.agents.lumalabs.ai/guides/error-handling/>、使用量とクレジット <https://docs.agents.lumalabs.ai/guides/usage/>。製品側の USD 目安は <https://lumalabs.ai/api>。

- **ベンダーと識別子**: 新ベンダー `luma`（`modeladapter.VendorLuma`）。`credential.Store` のキー名も `luma`。Nefos Video の識別子は `luma-ray-3.2`、API のモデル ID は `ray-3.2`（`models.luma-ray-3.2.model`）。ベース URL は `https://agents.lumalabs.ai`、認証は `Authorization: Bearer <API キー>`（公式の例の環境変数は `LUMA_AGENTS_API_KEY`）。設定画面の「Luma（Ray 3.2）」から保存・削除する。同時実行 3・タイムアウト 900 秒は Nefos Video の既定（公式の上限は契約ごと: 1 分あたりの作成数と同時実行ジョブ数で、ダッシュボードに出る。公式の例は 10 分の期限）
- **範囲**: T2V と I2V（First Frame・Last Frame）だけ。編集（`video_edit`）・reframe・extend・マルチキーフレーム（`keyframes`）・`loop`・HDR・EXR は使わない（別の料金表がある。Issue #878 の範囲）
- **作成**: `POST /v1/generations`（HTTP 201）。本文 `model: "ray-3.2"`・`type: "video"`・`prompt`（1〜6,000 文字）・`aspect_ratio`（`16:9` / `9:16` / `1:1`。公式は 3:4・4:3・21:9 も取る）・`video`: `resolution`（`360p` / `540p` / `720p` / `1080p`）・`duration`（文字列の `"5s"` / `"10s"`）。First / Last Frame があるときは `video.start_frame` / `video.end_frame`（画像は Base64 の `data` と `media_type`。公式は URL・`file_id` も取る）で、**`aspect_ratio` は送らない**（公式: 省くとプロンプトとフレームからモデルが決める）。ネガティブプロンプト・シードの欄は無い（Avoid はプロンプトへ折り込む。`SupportsSeed` は偽）
- **取得**: `GET /v1/generations/<id>`。`state` が `queued` / `processing`（待つ。公式は 2〜5 秒間隔を勧める。Nefos Video は状態確認の間隔で続ける）・`completed`（`output[]` の `type: video` の `url` をダウンロード。署名つきで **1 時間で失効**するので取得後すぐ保存する）・`failed`。`failed` の `failure_code` が `generation_failed` / `output_not_found` / `rate_limited` のときは Luma 側の失敗で課金は返金され、同じ生成を聞き直しても変わらないので、再提出せずに代替モデルへ回る（502 相当）。`content_moderated` など、それ以外は 422 相当の拒否（再提出しない）。作成の同期エラーは課金されない: 402（残高不足）・400・422 は拒否、429（RPM と同時実行ジョブ数のどちらも `Retry-After` つき）・502・503 は再試行の対象
- **長さ・解像度**: 5 秒か 10 秒（`Prepare` は要求を満たす最短を選ぶ）。**10 秒は `start_frame` / `end_frame` と一緒に送れない**（公式が拒否する）ので、`Prepare` は First / Last Frame があるときは長さを 5 秒にする（要求が 6 秒以上でも）。解像度は `360p`（ドラフト）・`540p`・`720p`・`1080p`。`NativeAudio` は偽（公式の動画のページに音声の記載が見つからない）。自由な参照画像は動画では取れない（`image_ref` は画像モデルの項目）ので `MaxReferenceImages` は 0
- **単価**: Pay-as-you-go の価格表（「`ray-3.2` — per-video pricing」の Video generation の標準ダイナミックレンジ）は、5 秒が 360p 20 / 540p 50 / 720p 100 / 1080p 400 クレジット、10 秒が 60 / 150 / 300 / 1200 クレジット。**クレジットの USD は公式が固定していない**（価格ページ: ドル価値はアカウントのプランや契約による）。そこで使用量のページ（Credits and dollars）に従い、**公式の既定のリスト価格 1 クレジット = 0.003 USD** で換算する（`lumalabs.ai/api` の USD 目安 540p $0.15・720p $0.30・1080p $1.20（5 秒）とも合う。Runway Gen-4.5 の 1 クレジット = 0.01 USD は Runway 固有で、Luma には使わない）。**10 秒は 5 秒の 3 倍**で秒に比例しないので、`cost_per_second_usd` は「5 秒の動画の 1 秒あたり」（360p 0.012 / 540p 0.03 / 720p 0.06 / 1080p 0.24 USD）とし、`Config.VideoCost` が 5 秒以下は 5 秒分、それより長いときは 5 秒分の 3 倍にする（`lumaCost`）。契約で単価が違うときは `cost_per_second_usd` を書き換える。フレームつきは 5 秒に固定されるので、ルーティングと予算の事前の見積も、First Frame が**実際に付くとき**（Shot に Keyframe があり、そのファイルが読めるとき）だけ 5 秒のクリップとして出す（`Config.ClipSeconds`。`Prepare` と同じ規則）。Keyframe の Reference があってもファイル・Asset が読めず First Frame が付かないときは、Shot の長さのクリップ（10 秒の Shot は 10 秒）を生成し、見積りも同じ長さで出す（生成・Prompt Candidates・Different Model 以外の再生成・ルーティング・予算判定のすべてで、Keyframe が読めないものは First Frame として数えない。Issue #902）。単発生成・モデル一覧の単価は 5 秒のクリップの 1 秒あたり（上の `cost_per_second_usd` そのまま。`VideoPerSecond`）で、1 秒のクリップの料金（5 秒分）ではない。HDR・EXR・延長・編集は見積に入れない。`actual_cost` は取らない（見積のみ）
- **ルーティング**: 既定の Quality/Cost Policy・routing の候補には入れない（実機で品質と単価を見てから。§4）
- **未検証（実際の API キーが要る）**: ① 作成（201）・取得の応答の形（公式の例を読んだだけ。`id`、`state`、`output[].url`）、② `start_frame` / `end_frame` を Base64 の `data` + `media_type` で送って通るか、`end_frame` だけの指定の効き方、③ `aspect_ratio` を送らないフレームつきの出力の縦横比、④ 540p・360p の出力、⑤ 出力のネイティブ音声の有無、⑥ 実際の請求がクレジット表と 1 クレジット = 0.003 USD に合うか（契約・プランで違いうる）、⑦ 同時実行 3 とタイムアウト 900 秒が契約のレート制限・生成時間に合うか

### 9.5 GPT Image 2.6 Flare / Sunburst（Issue #1096）

GPT Image 2.6 の 2 モデルを、API キーの経路とサブスクの経路の両方で選べるようにした。新規・未設定の既定は **Flare**（`new_reference`・`unified_openai` の主、`edit_reference` の代替）。従来の `gpt-image-2` は選択肢に残る。

- **出どころ（2026-11-06 に取得。いずれも OpenAI の公式）**: モデル ID は各モデルのページ（<https://developers.openai.com/api/docs/models/gpt-image-2.6-flare>、<https://developers.openai.com/api/docs/models/gpt-image-2.6-sunburst>）の `Model ID`（`gpt-image-2.6-flare` / `gpt-image-2.6-sunburst`。スナップショットは同名の 1 つだけ）と、Create image の API リファレンス（<https://developers.openai.com/api/reference/resources/images/methods/generate>）の `model` の列挙。対応する経路は同ページの Endpoints（`v1/images/generations`・`v1/images/edits` は対応、`v1/responses` は非対応）。画像生成ガイド（<https://developers.openai.com/api/docs/guides/image-generation>）の「GPT Image 2.6」は、2 モデルとも `complexity`・マークアップ（`markup`）つきの編集・SVG 出力・GIF 出力を Image API で扱うと書く
- **単価**: 料金表（<https://developers.openai.com/api/docs/pricing>、Standard）は `gpt-image-2` と同じ（画像 入力 $8.00 / 出力 $30.00、テキスト 入力 $5.00、いずれも 100 万トークンあたり）。実コスト（`actual_cost`）は §9.2 と同じく応答の `usage` にこの単価を掛けて記録する（`gptimage.TokenPriced`）
- **1 枚の見積は無い（価格不明）**: OpenAI は 2.6 の 1 枚あたりの価格表（`quality`・サイズ別）を文書で公開しておらず（ガイドの計算機はスクリプトで、トークン数は「モデルごとに違う」とだけ書く）、Nefos Video は値を推測して持たない。`cost_per_image_usd` を書かない限り見積は 0 で、単発生成の単価は「不明」（見積の合計に入れない）、予算の事前の確認は 2.6 を数えない。生成後は `actual_cost` が台帳に入る。実際の価格を `models.gpt-image-2.6-flare.cost_per_image_usd` に書けば、見積と予算の確認に使われる
- **API キーの経路**: 識別子 `gpt-image-2.6-flare` / `gpt-image-2.6-sunburst`（ベンダー `openai`・同じキー・同じブレーカー）。`gpt-image-2` と同じ `openAIImageBackend` で、リクエストの形は §9.1 のとおり（`model` は設定の API モデル ID）。`quality` は `low` / `medium` / `high`（既定 `medium`、`models.<識別子>.quality`）。公式は 2.6 の `quality` に `xhigh`・`max` も挙げるが、リファレンスの `quality` の説明が 2.5 だけに挙げており食い違うので、Nefos Video は 3 モデルに共通の 3 つだけを許す
- **サブスクの経路（非公式）**: 識別子 `gpt-image-2.6-flare:chatgpt-subscription` / `gpt-image-2.6-sunburst:chatgpt-subscription`（表示名「GPT Image 2.6 Flare / Sunburst (ChatGPT サブスク)」）。Codex の `image_generation` ツールの `model` に、各モデルの API モデル ID をそのまま入れる（`gpt-image-2:chatgpt-subscription` と同じ backend・同じ ON/OFF・同じベンダー `chatgpt-subscription`）。選べるのは ChatGPT の画像生成を ON にしているあいだだけ。**未検証**: Codex のエンドポイントが 2.6 のモデル ID を受け付けるか（公式の文書は ChatGPT と Codex で Images 2.6 が使えると告知するが、この非公式の経路が使うツールの `model` に 2.6 の ID を許す根拠は文書に無い。実際のログインでの確認が要る）。受け付けなければエンドポイントのエラーがそのまま利用者に返り、別のモデル（`gpt-image-2` など）に黙って差し替えない（ドライバーの自動選択は Codex の**ドライバー**のモデルだけを入れ替え、画像モデルは動かさない）
- **保存済みの設定**: 利用者が `models.json` に保存した割り当てはそのまま使う（書き換えない）。ただし Nefos Video は既定と同じ割り当てをファイルに書かない（§9.2）ので、既定だった `gpt-image-2` を選び直して保存していた利用者は、ファイルに記録が無く、新しい既定（Flare）に変わる。`gpt-image-2` を使い続けるには、割り当ての画面で選び直して保存する（既定と違うので記録される）
- **GPT Image 2.6 の項目と公式の確認結果（2026-11-06。Nefos Video は黙って捨てない・別モデルに替えない・成功に偽装しない。対応しないものは UI / API / MCP で理由つきで断る）**:

|項目|公式（出典）|確認結果|Nefos Video の扱いと制限|
|---|---|---|---|
|`complexity`（`low` / `medium` / `high`）|https://developers.openai.com/api/docs/guides/image-generation「Set image complexity」。API リファレンス <https://developers.openai.com/api/reference/resources/images/methods/generate>・<https://developers.openai.com/api/reference/resources/images/methods/edit>|Sunburst・Flare の両方で対応。省くと `high`。追加料金なし。生成・編集のどちらでも使える|API キー経由の 2.6 だけ。リクエスト（`gpt_image.complexity`）・画面の「GPT Image 2.6 の設定」・MCP で指定できる。未指定なら送らない（OpenAI の既定）|
|`markup`（編集）|https://developers.openai.com/api/docs/guides/image-generation「Guide an edit with markup」。edit のリファレンスの `markup`|ガイドは 2.5 と 2.6 の対応、リファレンスの `markup` の説明は 2.5 だけを挙げる（2 つの文書が食い違う。ガイドの例は `gpt-image-2.6-flare`）。編集のエンドポイント専用、先頭の入力画像に重ねる透明な PNG（同じ寸法、透明なピクセルを持つ、各 16,777,216 ピクセル以下、注釈ファイル 50 MB 以下）、`mask` とは併用不可|入力画像の役割 `markup`（`gentest_input.role`）。API キー経由の 2.6 だけ。PNG・透明ピクセル・寸法（向きを補正）・ピクセル数・サイズを送る前に検査し、`mask`・SVG と組み合わせず、編集対象の入力画像が無いものは断る。API が 2.6 を拒んだら、その応答を表示する（別モデルへは替えない）|
|SVG 出力（`output_format: svg`）|https://developers.openai.com/api/docs/guides/image-generation「Generate SVG output」|生成のエンドポイントだけ（編集は SVG 出力に対応しない。SVG は編集の入力にもできない）。`n = 1`。参照画像用のトークンと SVG を書くモデルのトークンの両方に課金され、後者の単価は公開されていない。リファレンスは「SVG 出力にはプロジェクトの利用権限が要る」と書く|API キー経由の 2.6 の新規の生成だけ（入力画像・マークアップがあると断る）。**費用は不明**（見積に入れず、実コストは `null`。参照画像の分だけを実コストとして記録しない）。結果は `image/svg+xml` で保存し、入力画像・拡大・一部描き直し・顔の入れ替え・プロジェクトへの取り込みには使えない（理由を表示）。権限が無いアカウントは OpenAI のエラーをそのまま表示|
|GIF 出力（`output_format: gif`、`frame_count` 2〜16・`frame_duration_ms` 20〜2000）|https://developers.openai.com/api/docs/guides/image-generation「Generate animated GIF output」。リファレンスの `frame_count`・`frame_duration_ms`|生成と編集の両方。`size` は `auto` か 16 の倍数の `幅x高さ`。モデルのサイズの上限と全体の画素数の予算があり、超えると OpenAI が断る。リファレンスは「そのモデルの GIF プレビューを使えるアカウントが要る」と書く|API キー経由の 2.6 だけ。`frame_count`・`frame_duration_ms` は GIF のときだけ（範囲外は送る前に断る）。Nefos Video が送る `size` は `aspectsize.OpenAI` のもの（16 の倍数）で、上限を超えたときは OpenAI のエラーを表示する。結果は `image/gif` で保存し（返ってきたバイト列が `GIF8` で始まらなければ失敗にする。SVG も `<svg` を含まなければ失敗）、入力画像などには使えない。実コストは応答の `usage` のトークン単価（SVG と違い、画像のトークンだけ）|
|`quality` の `xhigh` / `max`|https://developers.openai.com/api/docs/guides/image-generation「Calculating costs」: 「2.6 と 2.5 の Sunburst・Flare の品質は low / medium / high / xhigh / max」。リファレンスの `quality` の説明は 2.5 だけに `xhigh` / `max` を挙げる|2 つの文書が食い違う（ガイドは 2.6 を挙げ、リファレンスは挙げない）。`gpt-image-2` は low / medium / high だけ|`models.gpt-image-2.6-flare.quality` / `models.gpt-image-2.6-sunburst.quality` に `xhigh` / `max` を書ける（`gpt-image-2` は不可）。設定のとおりに送り、API が 2.6 で拒んだらその応答を表示する（別の品質へは替えない）|
|Responses API|各モデルのページの Endpoints: `v1/responses` は Not supported。Responses のリファレンスの `image_generation` ツールの `model` には 2.6 の ID が並び、`complexity`・`frame_count`・`output_format: gif / svg` を持つが `markup` は無い|画像のツール経由で 2.6 を指定できる。ただしこれは公式の API の話|Nefos Video の API キー経路は Image API だけを使う（上の表のとおり）|
|ChatGPT サブスク経路（非公式の Codex）|OpenAI の文書に、この経路（`chatgpt.com/backend-api/codex/responses`）の記載は無い。告知（<https://x.com/OpenAI/status/2118124966055223755>）は ChatGPT と Codex で Images 2.6 が使えるとだけ書く|2.6 の ID・`complexity`・GIF・SVG を受け付けるかは文書で確認できない。`markup` は Responses の画像ツールに無い|**複雑さ・GIF・SVG・マークアップは断る**（`gptimage.SubscriptionRefusal`。画面・MCP・結果の失敗に理由を出す）。モデルの選択と素の生成・参照画像つきの編集は、ID を各モデル自身のものにして送り、拒否されたらそのエラーを返す（実アカウントでは未確認）|
|1 枚あたりの価格|https://developers.openai.com/api/docs/guides/image-generation「GPT Image 2.6 costs」・料金表 <https://developers.openai.com/api/docs/pricing>|トークン単価だけ（画像 入力 $8 / 出力 $30、テキスト 入力 $5。100 万トークン）。1 枚あたりの表は無い。「複雑さの調整に追加料金は無い」「マークアップの編集は他の編集と同じ単価で追加料金は無い」|見積は不明のまま（`gpt-image-2` の表も 0 円も当てはめない。見積の合計に入れない）。実コストは `usage` × 上の単価（SVG は不明）|

- **GIF のプレビュー権限・SVG の権限・サブスク経路での 2.6 の ID は、実際のアカウントでの確認が要る**（認証と課金が要るので、承認なしにはしていない）。画面・MCP のテストは、送るリクエストと断る理由を偽の接続先で確かめている

### 9.6 API プロバイダーの選択（公式 / OpenRouter / fal.ai / Replicate。Issue #1136）

Kling 公式の API は秒単価のほかに、本契約の最低前払い（二次ソース: Flagship $500〜 / General $700〜、180 日で失効）が重い。**API 統合サービスは従量のクレジットで使える**ので、クラウド動画モデル（まず Kling）を呼ぶ先を **API プロバイダー**として選べるようにした。選ぶ先は 1 つで、設定は **全体で 1 つ**（モデルごとには選ばない）。

- **選択肢と保存**: `official`（既定。各社の公式 API。これまでと同じ）・`openrouter`・`fal`・`replicate`。`models.json` のキー `video_provider`（`official` は書かない〔既定〕。ほかのキーは触らない。`--model-config` で固定されているときは画面・MCP とも変更を断る）。保存すると `localmodels.Service.Reload` が走り、**再起動なしで次の見積りと生成から**効く。`modeladapter.Config.VideoProvider`（型 `viaprovider.Provider`）に入り、`configcheck.Validate` が選択肢以外を拒む。
- **キー**: 新しいベンダー `openrouter`・`fal`・`replicate`（`credential.Store` のキーと Adapter のベンダー〔ブレーカー・同時実行の単位〕を兼ねる。ベース URL は `https://openrouter.ai/api/v1`・`https://queue.fal.run`・`https://api.replicate.com/v1`、同時実行 3、900 秒）。どれもキー 1 つで、`Authorization` のヘッダーにだけ載せる（OpenRouter と Replicate は `Bearer`、fal は `Key`）。結果の動画の URL へは、OpenRouter の `/videos/{id}/content`（署名のない URL なのでキーが要る）以外にはキーを付けない。プロバイダーを選んだ Kling は**そのプロバイダーのキーだけ**を使い、公式の `kling`・`kling4` のキーが保存されていても使わない（別の課金先へ黙って流さない）。接続テスト（設定の「接続テスト」）は OpenRouter（`GET /api/v1/key`）と Replicate（`GET /v1/account`）にあり、fal には無い（読むだけの無料の呼び出しが文書にない）。
- **提供状況と単価**（2026-11-10 に各社の公開ページで確認。単価は音声なし〔Nefos Video は音声を求めない〕の 1 秒あたり USD、参考値。**fal の一覧と個別ページで価格表記が違うものは個別モデルのページを正とした**）:

| プロバイダー | Kling 3.0（`kling-3.0`。720p = standard / 1080p = pro） | Kling 4.0（`kling-4.0`） |
|---|---|---|
| OpenRouter | `kwaivgi/kling-v3.0-std` $0.084 / `kwaivgi/kling-v3.0-pro` $0.112（`POST /videos`） | **提供なし**（Kling は v3.0 Pro / Standard と O1 のみ。elements も無い） |
| fal.ai | `fal-ai/kling-video/v3/standard` $0.084 / `.../v3/pro` $0.112（`/text-to-video`・`/image-to-video`） | `kling/v4`（`/text-to-video`・`/image-to-video`）720p $0.157 / 1080p $0.235 |
| Replicate | `kwaivgi/kling-v3-video`（`mode` = `standard` / `pro`）$0.168 / $0.224 | `kwaivgi/kling-v4.0`（`resolution`）720p $0.157 / 1080p $0.235 |

  表は `agent/modeladapter/viaprovider`（データだけ。HTTP は持たない）が持つ。**見積り・コストは選んだプロバイダーの単価**で出る（`Config.VideoPerSecond` / `VideoCost`。画面の価格・見積り・Take のコスト・予算の確認が同じ値を読む）。長さと解像度も選んだプロバイダーのもの（Kling 3.0 は公式が 5 / 10 秒だけ、プロバイダー経由は 3〜15 秒の整数秒。`Config.VideoCaps` → `Prepare`）。
- **単価の上書きと、提供しないモデルの単価**: `models.<id>.cost_per_second_usd` は**公式 API の見積だけ**を決める。選んだプロバイダーが提供するモデルは、利用者の上書きがあってもプロバイダーの単価（上の表）を使う（設定の読み込みが既定値と上書きを解像度ごとに統合するので、読み込んだあとでは既定の公式単価と上書きの区別がつかず、「0 でなければ上書きを優先」にすると常に公式単価が勝って、プロバイダーの単価が使われなくなるため）。プロバイダーの単価を直したいときは `viaprovider` の表を直す。提供しないモデル（OpenRouter の Kling 4.0）は `Config.VideoPerSecond` / `VideoCost` が**公式の単価を返し続ける**（画面の単価だけは「不明」にする）。0 を返すと予算の確認（`affordable`）が「無料」と見て上限なしに通してしまうため。そのモデルは `Adapter.Unavailable` が除外し、呼び出しは `provider_unsupported` で断られるので、課金は発生しない
- **提供しないモデル・機能は理由つきで断る**: 選んだプロバイダーが提供しないモデル（OpenRouter の Kling 4.0）は、`Adapter.Unavailable` が `provider_unsupported`（`domain.ExcludedProvider`）を返し、選択肢の一覧・Settings・見積り・MCP に **`unavailable_message`「OpenRouter は Kling 4.0 を提供していません（…）。fal.ai・Replicate・公式のどれかを選ぶと使えます」と `settings_route`（`/settings/api-keys`。選択はその先頭）**が付く。生成の割り当てがそのモデルを指していても、公式の課金先へは流さず、バックエンドは同じ理由で断る（`422`。代替モデルへ切り替わる）。使うプロバイダーのキーが無いときは `no_backend` で「OpenRouter の API キーが登録されていません（設定の「API キー」）」と、プロバイダー名つきで言う。**対応しない機能**: 自由な参照画像・elements・中間キーフレーム・参照動画・マルチショット・音声は、公式と同じく Nefos Video が使わない（Kling 3.0 の first / last フレームと Kling 4.0 の first / last フレームだけ）。elements（fal の Kling 3.0）と参照画像・参照動画（fal・Replicate の Kling 4.0）は各社に**ある**が Nefos Video の対象外で、OpenRouter にはそもそも無い。
- **呼び方**（`agent/modeladapter/providerbackends`。`localbackends.Build` が選んだプロバイダーの分の `VideoBackend` に差し替える。どれも 提出 → 状態の確認（`pollEvery`）→ ダウンロードで、確認とダウンロードの失敗は `ErrAfterSubmit`〔二重課金を避けて再提出しない〕）:
  - **OpenRouter**（<https://openrouter.ai/docs/guides/overview/multimodal/video-generation>）: `POST /videos` に `model`（上の slug。階層は slug が決める）・`prompt`（否定は `Avoid:` として本文に畳む。OpenRouter 経由の Kling 3.0 の `Prepare` は否定を別欄に分けず、Constraints と Avoid を残して本文を削り、畳んだあとで 2400 文字に収める〔`Route.FoldsNegative`〕）・`duration`・`generate_audio: false`・`aspect_ratio`（フレームがないときだけ）・`frame_images[]`（`{type: image_url, image_url: {url: data URI}, frame_type: first_frame | last_frame}`）。202 の `id` を `GET /videos/{id}` で `completed` まで待ち（`failed`・`cancelled`・`expired` は `error` を理由に断る）、`GET /videos/{id}/content?index=0`（キーつき）で保存する。
  - **fal.ai**（<https://fal.ai/docs/documentation/model-apis/overview>。キューの API）: `POST {queue}/{endpoint}/text-to-video`（先頭フレームがあれば `/image-to-video`）に入力を送る。Kling 3.0 は `duration`（**文字列**）・`generate_audio: false`・`negative_prompt`・`aspect_ratio`、フレームは `start_image_url`・`end_image_url`。Kling 4.0 は `duration`（整数）・`resolution`・`aspect_ratio`（否定は `Avoid:` として本文）。`request_id` を `GET /{owner}/{app}/requests/{id}/status` で `COMPLETED` まで待ち、`GET /{owner}/{app}/requests/{id}` の `video.url` を保存する（失敗したジョブはこの結果の呼び出しがエラーの状態で返る。4xx は即座に断り、5xx は 3 回まで取り直して、それでも 5xx なら失敗したジョブとして断る。期限まで取り直し続けない）。
  - **Replicate**（<https://replicate.com/docs/reference/http>。予測の API）: `POST /models/{owner}/{name}/predictions` に `{"input": ...}`。Kling 3.0 は `mode`・`duration`・`generate_audio: false`・`negative_prompt`・`aspect_ratio`・`start_image`・`end_image`。Kling 4.0 は `resolution`・`duration`・`aspect_ratio`・`start_image`・`end_image`。`GET /predictions/{id}` を `succeeded` まで待ち（`failed`・`canceled`・`aborted`〔開始前に期限が過ぎた。課金されない〕は `error` で断る）、`output`（文字列か配列）の URL を保存する。
- **共有するもの**: `localbackends.Build` は公式のバックエンドとプロバイダーのバックエンドに**同じ HTTP クライアント**（`modeladapter.APIs` の結果。接続プールは 1 組）を渡す。`viaprovider` の表（プロバイダー・モデル・経路）はパッケージの変数に一度だけ作り、呼び出しごとには作らない（返す値は共有なので書き換えない）。
- **単発生成のネガティブ**（[gentest-adapter.md](gentest/gentest-adapter.md)）: OpenRouter 経由の Kling 3.0 はネガティブの欄が無い（`Route.FoldsNegative`）ので、`direct.NegativeField` は偽を返す。単発生成は「Avoid: …」を本文に書き足して送り、`negative_mode=folded`・`sent_prompt` に送った文を残す（実際に送った内容と記録が合う）。公式・fal.ai・Replicate の Kling 3.0 は欄に送り `field`。Kling 4.0 はどのプロバイダーでも欄が無い。単発生成の入力に長さの枠を足すことはしない（プロンプトは全モデル共通で 4000 文字まで。上限を超える長さは、公式を選んだときと同じく提供元が断る）。
- **画面**（[settings-screen-categories.md](../components/settings-screen-categories.md) §1.1）: 「API キーとログイン」の**先頭**に「動画モデルの API プロバイダー」の選択（ラジオ）。選ぶと保存され、その下のキー欄が選択に追従する（公式: これまでのベンダーごとのキー欄。それ以外: そのプロバイダーのキー欄を先頭に、`kling`・`kling4` のキー欄は隠す〔保存したキーは残る〕）。選択の下に、モデルごとに「使えます」＋単価＋キーの有無、または「このプロバイダーでは使えません」＋理由を出す。MCP は `get_video_provider`・`set_video_provider`（[mcp-tools-settings-policy.md](../api/mcp-tools-settings-policy.md)）。
- **未確認（承認なしに有料の呼び出しをしないため）**: 3 社の API は**本物のキーでは呼んでいない**（リクエストとレスポンスの形は各社の公開ドキュメントと、偽の接続先〔httptest〕で確認した）。OpenRouter の動画 API は新しく、`resolution` を送らず slug に階層を任せる（モデルページは 720p だけを載せ、料金表は解像度で同額）。1080p = pro の対応と、fal の Kling 4.0 の API 提供（fal の記事は「API は近日」とも書く）は、実際のアカウントでの確認が要る。どれも Kling の再販・パートナー提供で、**商用利用は Kuaishou / Kling 側の規約も前提**（本番の前に確認する）。

## 10. AI Video Judge と Face Identity Similarity の実装（`internal/agent/judge`、`internal/facesim`）

M1 Issue #9（F-13）の実装仕様。

### 10.1 モデルと推論ランタイムの検証結果

| 項目 | 採用 | ライセンス | 検証 |
|---|---|---|---|
| 顔検出 | YuNet（`face_detection_yunet_2023mar.onnx`、OpenCV Zoo）。5 点ランドマーク付き | MIT | 本リポジトリの Go 実装の出力が OpenCV `FaceDetectorYN` の出力と一致（同一画像で検出枠・スコアが一致）することを確認 |
| 顔埋め込み | SFace（`face_recognition_sface_2021dec.onnx`、OpenCV Zoo）。112×112 の整列顔から 128 次元、コサイン類似度で照合 | Apache-2.0（重み。学習データの権利は §8） | 同一人物（縮小・明度変更）0.93、別人物 −0.03（各 1 例。閾値は実測で決める） |
| 推論ランタイム | ONNX Runtime 1.23.x の共有ライブラリ（`libonnxruntime.so` / `.dylib` / `onnxruntime.dll`）を `github.com/shota3506/onnxruntime-purego`（MIT、purego 経由）で実行時にロード。Windows は `onnxruntime.dll` を `syscall.LoadLibrary` で読み込み（モデルのパスは UTF-16。下の「Windows の推論ランタイム」） | MIT（ONNX Runtime 本体、バインディングとも） | `CGO_ENABLED=0` のバイナリのまま推論できることを確認（macOS / Linux。Windows は CI の `windows` ジョブが実物の DLL で確かめる）。cgo バインディング（`yalue/onnxruntime_go`）は単一バイナリ・クロスコンパイル（`make build`、Windows 版の `CGO_ENABLED=0`）と両立しないため不採用 |

- **モデルは同梱しない。ONNX Runtime は Windows のインストーラーだけが同梱する**: モデルファイル（約 39 MB）はバイナリにもインストーラーにも同梱しない。利用者は、モデルマネージャーの「顔チェック用モデル」からボタン 1 つで導入するか（Issue #1026。[model-manager/model-manager.md](model-manager/model-manager.md) §5.4。導入後の再起動は要らない）、自分で配置する（`--face-model-dir`（`MAM_FACE_MODEL_DIR`、既定 `<data-dir>/models`）にモデル 2 ファイル）。ランタイムは `--onnxruntime-lib`（`MAM_ONNXRUNTIME_LIB`）で指す。空のとき、Windows は `mam.exe` と同じディレクトリの `onnxruntime.dll`（インストーラーが置く。Windows の DLL 検索順は使わない。次の項）、macOS / Linux はシステムの標準ライブラリ検索（`backend/internal/facesim` の `RuntimeLibraryPath`）。`scripts/fetch-face-models.sh` がモデルを取得し SHA-256 を検証する（取得元は OpenCV Zoo のコミットに固定、`sha256sum` または `shasum` で検証、https のみ・タイムアウトと再試行あり、失敗時に一時ファイルを残さない。配置先は引数、`MAM_FACE_MODEL_DIR`、`MAM_DATA_DIR/models`、ユーザー設定ディレクトリ配下 `mam/models`（macOS は `~/Library/Application Support/mam/models`、それ以外は `${XDG_CONFIG_HOME:-~/.config}/mam/models`）の順で決まる。最後の既定値はサーバーの `--data-dir` の既定値（`os.UserConfigDir()/mam`）の `models` と一致するが、スクリプトは `--data-dir` / `--face-model-dir` のフラグを読まないため、サーバーをそれらで起動しているときは、同じディレクトリを引数か環境変数で渡す）
- **Windows の推論ランタイム（Issue #910）**: Windows 版のインストーラー（`mam-<version>-windows-amd64-setup.exe`）は、ONNX Runtime **1.23.2** の `onnxruntime.dll` と `onnxruntime_providers_shared.dll`（MIT、Microsoft）を `mam.exe` の隣（`%LOCALAPPDATA%\Programs\MAM`）に置く。実行時にダウンロードはしない（オフラインでも動く）。ポータブル版（`mam-<version>-windows-amd64.exe`）は 1 ファイルのままで DLL を含まない（`onnxruntime.dll` を `mam.exe` の隣に置くか `--onnxruntime-lib` で指すと動く）。インストーラーの DLL を `mam.exe` の隣に置くのは、自動更新（`setup.exe /S` が `$INSTDIR` を上書きする）とアンインストール（`RMDir /r $INSTDIR`）が一緒に扱え、更新で版が `go.mod` のバインディングとずれないため。
  - **ポータブル版の DLL は同梱もアプリ内取得もしない（Issue #1066 の判断。現状維持）**: bash が要るのは `scripts/fetch-*.sh` だけで、利用者の手順は bash なしで済む。(1) **モデル（約 39 MB）**: モデルマネージャーの「顔チェック用モデル」のボタンで入れる（Issue #1026）。bash も PowerShell も要らず、再起動も要らない。(2) **`onnxruntime.dll`**: ポータブル版は「1 ファイル」を守るので同梱しない（Issue #910 の判断のまま）。入れるときは、https://www.nuget.org/packages/Microsoft.ML.OnnxRuntime/1.23.2 の「Download package」で公式の NuGet パッケージ Microsoft.ML.OnnxRuntime 1.23.2（`.nupkg`、123,371,574 バイト）を取り、拡張子を `.zip` に変えて開き、`runtimes\win-x64\native\onnxruntime.dll` を `mam.exe` の隣へコピーする（コマンドは要らない。置いたあとは再起動なしで次の単発生成から測れる）。`--onnxruntime-lib` で別の場所を指してもよい。顔がオフのとき、画面と MCP の理由（`face_runtime_missing`）がこの手順を言う。インストーラー版は DLL を最初から置く。**アプリ内の取得ボタンにしない理由**: ボタンにすると、約 123 MB のパッケージの固定（SHA-256・サイズ）と更新、`mam.exe` の隣への書き込み（書き込めない場所に置いたポータブル版）、Windows 以外では出さない分岐を持つことになる。一方で数値の顔判定は、DLL が無くても定性評価で動く任意の機能で、利用者の手順は DLL 1 個のコピーに収まる。取得・展開・配置を Windows の実機で確かめられないまま出さない。PowerShell 版のスクリプトにしないのは、ポータブル版の利用者はリポジトリを持たず、スクリプトだけを別に取る手間が DLL のコピーより大きいため。ボタンにする判断は、Windows の実機で DLL の読み込みを確かめられるようになったときに、この項を改める。
  - **版の固定と検証**: `scripts/fetch-onnxruntime.sh` が版（1.23.2。バインディングが話す C API は 23 = 1.23.x）と、取得元の公式 NuGet パッケージ Microsoft.ML.OnnxRuntime 1.23.2（nuget.org の `https://api.nuget.org/v3-flatcontainer/microsoft.ml.onnxruntime/1.23.2/microsoft.ml.onnxruntime.1.23.2.nupkg`、123,371,574 バイト。zip 形式で、DLL は `runtimes/win-x64/native` にある）の SHA-256（`25fe172f…c4e4a`）、2 つの DLL の SHA-256 を固定する（Issue #1173: GitHub Releases の `onnxruntime-win-x64-1.23.2.zip` が 404 になったため、取得元を NuGet に改めた。DLL の SHA-256 と `LICENSE`・`ThirdPartyNotices.txt` は、改める前の zip のものと同じ）。https のみ・タイムアウトと再試行あり、パッケージが一致しなければ何も置かずに失敗する。`scripts/package-windows.sh` が `build/windows/nsis/onnxruntime/`（Git 管理外）へ取得し、`build/windows/nsis/project.nsi` の `File` が `$INSTDIR` に置く（無いと `makensis` が失敗する）。パッケージの `LICENSE` と `ThirdPartyNotices.txt` は `build/windows/onnxruntime/` に写しをコミットしてあり、取得したパッケージのものと違うと取得スクリプトが失敗する（版を上げるときに写しを替え忘れない）。インストーラーは約 7 MB 大きくなる。
  - **ライセンス表記**: ONNX Runtime の `LICENSE`（MIT）と Microsoft の `ThirdPartyNotices.txt`（ONNX Runtime が含む第三者のコードの表記）の全文を `THIRD_PARTY_NOTICES.md`（`scripts/third-party-notices.sh` が生成。インストーラーが `LICENSE` と一緒にインストール先へ置く。アプリ内に専用の表示画面は無く、これが既存の仕組み）に載せる。バインディング（`onnxruntime-purego`、MIT）とその下の `ebitengine/purego`（Apache-2.0）は Go モジュールとして同じ生成の対象になる。
  - **バインディングの選定**: 条件は、Windows 版を `CGO_ENABLED=0` のままクロスビルドできる（CI の `GOOS=windows CGO_ENABLED=0 go build / vet / golangci-lint ./backend/...` と `release.yml` が Linux で Windows 版を作る）、ONNX Runtime 1.23.x を話す、既存の呼び出し（`facesim/onnx.go`）を大きく変えない、の 3 つ。(a) `yalue/onnxruntime_go`（MIT）: README が cgo を要すると書く（Windows では MinGW）ため、`CGO_ENABLED=0` のクロスビルドと両立せず不採用（macOS / Linux で不採用にした理由と同じ）。(b) `amikos-tech/pure-onnx`（MIT、purego、Windows 対応済み）: API が違い（`NewAdvancedSession` に入出力の名前と事前確保のテンソルを渡す形）`facesim/onnx.go` を書き直す必要があり、ライブラリ自身の取得機能の既定の版が 1.24.1 で、話す C API の版（`ORT_API_VERSION`）は 22 で、`ortAPIVersion = 23`（1.23.x）と合わないため不採用。(c) `getcharzp/onnxruntime_purego`（MIT、purego、Windows 対応済み。v1.23.0 が 1.23 のヘッダ）: API が違い（`facesim/onnx.go` の書き直しが要る）、実装の中心が最新の ONNX Runtime（1.28）に合わせてあり、1.23 は旧版の `v1.23.0` タグを使う形で、`up-zero/gotool`（汎用ユーティリティ）への依存が増えるため不採用。(d) **採用**: 既存の `shota3506/onnxruntime-purego` に、Windows 対応の 1 コミット（PR #17。`purego.Dlopen` は Unix 専用なので `syscall.LoadLibrary` に、Windows の `ORTCHAR_T` は UTF-16 なのでモデルのパスを UTF-16 に）を足したものを、`go.mod` の `replace`（`github.com/aubs3993/onnxruntime-purego` のそのコミット）で使う。呼び出しコードは変わらず、PR の作者は Windows 11 で `onnxruntime.dll` 1.23.0 を使い推論まで確かめている（同じ修正の PR #14 もある）。上流がまだマージしていないため fork を指す。**上流が Windows 対応を出したら `replace` を外す**。
  - **バインディングの取り込み方（Issue #949）**: 上の (d) の `go.mod` の `replace` は、個人フォークの `github.com/aubs3993/onnxruntime-purego`（`9c3f4286f91e`）ではなく、リポジトリ内のコピー `third_party/onnxruntime-purego` を指す（`replace github.com/shota3506/onnxruntime-purego => ./third_party/onnxruntime-purego`。組織のフォークは作らない）。中身は上流の `8db8bd7424b2` に PR #17 の変更を足したもので、Nefos Video が使う `onnxruntime` パッケージの非テストファイル・`LICENSE`・`go.mod` を、フォークのファイルからバイト単位で写した（由来は `third_party/onnxruntime-purego/VENDORED.md`）。個人のリポジトリが消えても・書き換わってもビルドは変わらない。`go.mod` の require は元の上流の版（`v0.0.0-20260315223538-8db8bd7424b2`）のままで、`THIRD_PARTY_NOTICES.md` の版表記もこれになる。`third_party/` は外部コードなので Linterly の行数チェックから除外する（`.linterly.yml`）。上流が Windows 対応を出したら、`replace` とこのディレクトリを外して、その版を require する。
  - **Windows 実機で確かめていないこと**: 開発環境は Linux で、Windows の DLL はここでは動かせない。クロスコンパイル・vet・lint と、DLL の置き場所の解決（`RuntimeLibraryPath`）の単体テストは Linux で通る。DLL を実際に読み込み、2 つのモデルを動かすのは、CI の `windows` ジョブ（`windows-latest`）が確かめる。DLL が `mam.exe` の隣にあるインストール後の実機の動作（Visual C++ 再頒布可能パッケージが無い PC を含む）は未確認で、リリース前に実機で確かめる。
- **単発生成の「顔だけ」の参照の切り出し（Issue #960）**: 同じ YuNet の検出器を、単発生成の役割「顔だけ」の参照を顔のまわりに切る（`facesim.CropFace`。[local-models.md](local-models.md) §4.5）のにも使う。検出器が使えない（モデルまたは ONNX Runtime が無い）ときは切らずに元の画像を渡す。この経路に InsightFace の重み（非商用）は使わない。実モデルで確かめる手動のテストは、`TestONNX_CropFaceKeepsTheFace`（切り出しに顔が残り、元の写真と同じ人物の類似度 > 0.7）と `TestONNX_FaceLockPairs`（`MAM_FACESIM_PAIRS` のペアで、SFace の類似度を旧指標の値と併記した表を出す。何も assert しない）。どちらも上と同じ環境変数で動き、無ければ Skip する。
- **単発生成の結果ごとの顔の類似度（Issue #998）**: 同じ `facesim.Engine`（YuNet + SFace）を、単発生成の役割 `face` の参照があった結果ごとの計測（`facesim.Compare`。参照の顔と出力の顔のコサイン類似度、目安の閾値 0.363）にも使う。新しい重みは足さず、配布は上のとおり（`scripts/fetch-face-models.sh`）のまま。定義・記録・ライセンスの再確認（2026-11-03）は [local-models.md](local-models.md) §4.9。実モデルの手動テスト `TestONNX_CompareOfFilesSeparatesTheSamePersonFromAnotherAndNamesNoFace` は `TestONNX_SamePersonIsCloserThanAnotherPerson` と同じ環境変数（`MAM_FACESIM_MODEL_DIR`・`MAM_FACESIM_PHOTOS`）が無いと Skip する。
- **実モデルのテスト（手動。CI で動かすのは Windows の `windows` ジョブだけ）**: 上の「検証」欄の値（OpenCV `FaceDetectorYN` との出力一致、類似度 0.93 / −0.03、`CGO_ENABLED=0` での推論）は開発時に手元で一度だけ測った記録で、自動テストが毎回確かめているわけではない。`backend/internal/facesim/onnx_test.go` の `TestONNX_SamePersonIsCloserThanAnotherPerson`（同一人物の類似度が別人より高い。同一人物 > 0.7、別人物 < 0.3、自己類似度 1.0）と `TestONNX_ImageWithoutFaceHasNoFaces`（顔のない画像は顔 0 件）は、実モデルを使うため、環境変数が未設定だと `t.Skip` する。CI（`.github/workflows/ci.yml`）の `ci` ジョブも `make test` もこれらを設定しないので、これらは `ci` ジョブでも pre-push でも常に Skip され、`align.go` / `detect.go` / `imaging.go` の変更で埋め込みの出力が崩れても検知しない（純 Go の単体テスト `facesim_test.go` は実モデルを使わない）。**例外が Windows の CI**: `ci.yml` の `windows` ジョブ（`windows-latest`、このリポジトリのブランチの PR と `main` への push だけ）は、固定した ONNX Runtime の DLL（`scripts/fetch-onnxruntime.sh`）とモデル（`scripts/fetch-face-models.sh`）を取得して `MAM_FACESIM_MODEL_DIR` と `MAM_FACESIM_RUNTIME_LIB` を設定し、写真の要らない実モデルのテスト（`TestONNX_SyntheticImageRunsOnTheRealRuntime`: 作り物の画像を YuNet に通す、`TestONNX_EmbedRunsOnTheRealRuntime`: 作り物の検出を SFace に通し 128 次元の正規化済み埋め込みを得る、`TestONNX_NonASCIIModelPathLoads`: 非 ASCII のパスのモデルを読む、`TestNewONNX_LoadsTheDLLNextToTheExecutableOnWindows`: DLL を 2 つ `mam.exe` の隣の配置にして `RuntimeLibraryPath` が指す先から読む、`TestNewONNX_FileThatIsNotALibraryIsUnavailable`: DLL でないファイルは `ErrUnavailable`）を動かす。写真が要るもの（`TestONNX_SamePersonIsCloserThanAnotherPerson`・`TestONNX_ImageWithoutFaceHasNoFaces`）はここでも Skip する。変更したときは手元で次を実行して Skip が出ないことを確かめる。理由は、写真（同一人物 2 枚・別人 1 枚・顔なし 1 枚）が権利上リポジトリに置けず、約 39 MB のモデルと ONNX Runtime を毎回取得するコストに見合わないため
  1. `scripts/fetch-face-models.sh <DIR>` でモデルを `<DIR>` に取得する（SHA-256 検証付き）。ONNX Runtime 1.23.x の共有ライブラリは、Windows なら `scripts/fetch-onnxruntime.sh <DIR>`（固定した版、SHA-256 検証付き）で `onnxruntime.dll` を取得し、macOS / Linux は NuGet パッケージ Microsoft.ML.OnnxRuntime 1.23.2（nuget.org。zip 形式で、`runtimes/<os>-<arch>/native` にライブラリがある）から別に取得する
  2. 写真ディレクトリに `a.jpg`（人物 A）、`a_small.jpg`（人物 A を別のサイズ・明るさで）、`b.jpg`（人物 B）、`none.jpg`（顔のない画像）を置く
  3. `MAM_FACESIM_MODEL_DIR=<DIR> MAM_FACESIM_RUNTIME_LIB=<libonnxruntime のパス> MAM_FACESIM_PHOTOS=<写真ディレクトリ> go test -v -run TestONNX ./backend/internal/facesim/`（`MAM_FACESIM_RUNTIME_LIB` が空ならシステムの標準ライブラリ検索）

  `MAM_FACESIM_MODEL_DIR` と `MAM_FACESIM_PHOTOS` のどちらかが空だとこの 2 つのテストは Skip する。`TestNewONNX_MissingModelsIsUnavailable`（モデル未配置は `ErrUnavailable`）と `TestNewONNX_ALibraryThatIsNotONNXRuntimeIsUnavailableNotAPanic`（OS にあるが ONNX Runtime ではない共有ライブラリを渡しても、バインディングの panic を `ErrUnavailable` に変えて返し、アプリは落ちない。Issue #1073）は環境変数なしで常に動く。`app/facewire` のテストは、Windows で `mam.exe` の場所が分からないとき・DLL がないときも、エンジンが `ErrUnavailable` を返し Judge が定性評価へ落ちることを確かめる
- **未配置でも動く**: モデルまたはランタイム（Windows は `mam.exe` の隣の `onnxruntime.dll`）が無い、読み込めないとき、起動時に警告ログ（`face identity similarity is off`。`err` に理由: 無いファイルの名前、Windows で読み込めないときは Visual C++ 2015-2022 再頒布可能パッケージが要ること）を残し Face Identity Similarity を無効にする。Take は定性評価のみで判定し、Judge Result の `metrics.face_identity_status` は `unavailable` になる（チャットにも明記する）
- **ローカル実行**: 顔検出・埋め込みはプロセス内で実行し、顔画像はネットワークに出さない。Reasoning LLM（Gemini）には定性評価用のフレームと Reference Pack を送る（`non-functional.md` §5 の外部送信方針の対象。顔の数値化そのものは送らない）

### 10.2 動作

- **フレームサンプリング**: `ffmpeg` / `ffprobe`（探し方は [ffmpeg-lookup.md](ffmpeg-lookup.md)）でフレームを抜き出す。数値評価用は `face_sample_fps`（既定 4 fps）で最大 `max_face_frames`（48）枚（長い Take は間引く）、定性評価用は等間隔に最大 `review_frames`（12）枚（`face_sample_fps` で頭打ちになるため、3 秒未満の Take は 12 枚に満たない）。抽出するフレームは幅を数値評価用が `face_max_width`（既定 1280 px）、定性評価用が `review_max_width`（既定 768 px）に収める（超える分は縮小する）。ffmpeg が無いと Judge 自体が無効になる（起動時に警告）
- **顔照合**: 各フレームで顔検出 → 埋め込み → Character の参照顔とのコサイン類似度。1 フレームに複数の顔があるときは、全ペアの類似度が高い順に「1 顔 = 1 Character」で割り当てる。参照顔は、Episode の Character が Series 正本から作られたもの（`origin_id`）ならその正本の `face_reference_asset_id`（F-29。Episode をまたいで同じ顔を基準にする）、Character 自身の `face_reference_asset_id`、Reference Pack の Character 画像のうち名前が一致するもの（同じファイルは 1 枚に数える）。検出できない参照画像は使わず、どの参照画像にも顔が無い Character は測定対象から外す（`face_identity_status = not_applicable`）
- **欠測**: 顔を検出できない（または割り当てられなかった）フレームは `undetected_ratio` にだけ数え、類似度の平均・最小・drift 判定・FAIL 判定に含めない。`undetected_ratio` が `max_undetected_ratio`（0.5）を超える、または検出フレームが `min_detected_frames`（3）未満なら `evaluated = false` とし、その Take は定性評価だけで判定する（`face_identity_drift` は出さない）
- **閾値**: 警告 `warn` と FAIL `fail` は、その Character の参照画像同士の類似度分布から決める（ソースの固定類似度は持たない）。顔が取れた参照が 2 枚以上あり、参照同士の平均類似度 $m$ が `min_calibration_similarity`（0.4）以上のとき、`warn = calibration_warn_scale × m`（既定 0.85）、`fail = calibration_fail_scale × m`（既定 0.65）とし `calibrated = true` にする。適用した閾値は `metrics.face_identity[].warn_threshold` / `fail_threshold` に記録する。参照が 1 枚、または平均が下限未満のときは数値の警告 / FAIL を出さない（`calibrated = false`、`evaluated = false`、閾値は 0）。類似度は記録し、合否は定性評価に任せる。スケールと下限は `--judge-config`（`MAM_JUDGE_CONFIG`、JSON、未知のキーはエラー）で上書きできる。キーは `frames` と `face` の入れ子で、これらは `face` の下に置く（例: `{"face":{"calibration_warn_scale":0.8,"calibration_fail_scale":0.6,"min_calibration_similarity":0.4}}`）。フラットに書くと未知のキーとして起動に失敗する
- **drift Issue**: 連続する `min_run_frames`（2）フレーム以上が `warn` を下回った区間を `face_identity_drift` Issue にする（`time_range`・`frames` 付き、`dimension = character_identity`）。区間内に `min_run_frames` フレーム連続で `fail` を下回る箇所があれば `severity = high`、なければ `medium`（警告）。顔が検出できないフレームは区間を切る
- **定性評価**: Reasoning LLM（`AgentVideoJudge`、既定 Gemini → GPT）に、Canonical Shot Spec・前後 Shot の Spec・LOCK 中の評価軸・Reference Pack（`max_reference_images`（既定 4）枚まで）・サンプルフレームを渡し、`spec/spec.md` §12.2 の評価軸（識別子は `domain.JudgeDimensions`）で JSON を返させる。数値評価が成立している Character については、モデル自身の `face_identity_drift` は採用しない（数値が正本）。`time_range` は Take の長さに収め、ソースのフレーム番号（`frames`）を付ける。時間範囲を読めない Issue は範囲なしで残す
- **判定（決定的ルール、`judge.Decide`）**: (1) LOCK 違反（LOCK 中の評価軸の medium 以上の Issue、または Character Identity が LOCK のときの FAIL 閾値割れ = high の `face_identity_drift`）があれば、モデルの判定・信頼度に関係なく FAIL（`spec/spec.md` §13）。(2) それ以外は、モデルが fail を返す、または severity `high` の Issue があれば FAIL、なければ PASS。警告（medium）だけでは FAIL にしない。`overall_confidence` はモデルの値をそのまま保存する
- **LOCK の解決**: Shot Spec の `character.identity` / `product.geometry` が `locked`、または `lock` テーブルの `(character, <id>, identity)`・`(product, <id>, geometry|label)` が `mode = lock` のとき、Character Identity + Face / Product Geometry / Logo・Text Accuracy が LOCK 扱い
- **Repair Strategy**: モデルの `repair_strategy`（`action` は `spec/spec.md` §13 の 6 種）を保存する。high の `face_identity_drift` があるとき、`action` が無い・`prompt_repair` なら `reference_reinforcement` に置き換え、`increase_face_reference_strength` を `instructions` に足す（`spec/spec.md` §12.4）。PASS で戦略が無い Take は `repair_strategy` なし
- **ジョブ**: Take を作るたびに `job.kind = judge` のジョブを起動する（`payload = {take_id, shot_id}`）。再開可能ジョブ（低コストで再実行できるため、異常終了後は再実行する。再実行できない場合 —— 試行回数が上限、または Judge が構成されていない —— はジョブを失敗にし、その Shot の `JUDGING` を起動時に `PLANNING` へ戻す）。実行中は Shot を `JUDGING` にし（GENERATING 中の Shot の状態は変えない）、`/ws/shots/:id` に `action = judge` の `queued` / `judging` / `done` / `failed` を流す。結果は `judge_result` に追記し（上書きしない）、チャットに PASS/FAIL・Issue・LOCK 違反・数値評価が使えなかった理由を投稿する。同じ Take の Judge が queued/running なら `POST /takes/:id/judge` は 409
- **エラー**: ffmpeg 未導入は「ffmpeg / ffprobe が見つかりません」、API キー未設定・レート制限・タイムアウト・AI 出力不正は生成と同じ分類（`generation.FailureReason`）で通知する（ffmpeg / ffprobe の上限時間超過 `media.ErrTimeout` も同じ分類で、「動画・音声の処理（ffmpeg）が制限時間を超えました」と通知する。上限は `spec/requirements/non-functional.md` §3）。顔モデルの推論エラーは Judge を失敗させず、その Take を定性評価のみで判定する（`face_identity_status = unavailable`）

## 11. Repair Agent と Jev のシャドー実行の実装（`internal/agent/repair`、`internal/agent/jev`）

M1（F-14、Issue #10）で実装する Repair / Retake Loop の判断部分。§4.5 の導入手順に従い、前段選別は有効にせず Jev はシャドー実行のみ行う。

### 11.1 戦略の選択

- **決定的ルール（Jev を経由しない）**: (1) Retry Policy の上限判定（Max retries per Shot・Max cost per Shot・Project 予算。`domain.EffectivePolicy.CanRetry`）、(2) LOCK 違反・Critical constraints（LOCK 違反のある Take は点数に関係なく不合格。`JudgeResult.Accepted`）、(3) 実行できない戦略の除外（`repair.Candidates`: Prompt が LOCK なら Prompt Repair / Partial Regeneration は除外、Reference が無ければ Reference Reinforcement、別モデルが無ければ Different Model、時間範囲を切れない Issue・high の Issue・LOCK 違反があれば Edit-Level Repair を除外。すでに試した戦略は繰り返さないが Full Retake は毎回新しい生成なので残す）、(4) `face_identity_drift` があり Reference Reinforcement が候補にあれば、それを選ぶ（`repair.Rule`）。候補が 1 つのときもルールで決める
- **Repair Agent（Reasoning LLM、`llm.AgentRepair`）**: ルールで決まらないときだけ、残った候補の中から選ぶ。候補外の答えは採用しない。LLM が答えられないとき（キー無し・レート制限・不正な出力）は、Judge の `repair_strategy` が候補にあればそれを、無ければ Full Retake を使う。誰が決めたかは `repair_action.instructions.decided_by`（`rule` / `llm`）に残す
- **不合格の判定**: Judge の結果が `fail`、LOCK 違反あり、または Judge が点数（`judge_result.scores`）を付けていて Minimum acceptance score（総合。Production Template の重みで軸別点数を平均）か軸別の最低点（Production Template の各軸）に届かないときに Repair の対象になる

`repair_router`（§4.6）に割り当てがあるときは、決定的ルールより前にそのモデルへ候補を渡し、confidence が 0.6 以上なら採用する（`repair_action.instructions.decided_by` は `router`）。送るのは Issue の構造化された項目と、支給写真があるときは支給写真と Keyframe。低い・失敗は従来どおり。割り当てがあり Reference Pack がある Shot は、候補に **Reference Rebuild（`reference_rebuild`、参照の作り直し）** が加わる: 支給写真・利用者が固定した Library の画像（開始フレームを含む）・利用者が選んだ終了フレーム・World State に割り当てた画像以外の Reference Pack を作り直し（生成した終了フレームは新しい開始フレームから作り直す）てから、同じ Shot Spec で Take を作る。

### 11.2 Retry Policy と Escalation

- Max retries は「新しい Take を作った再生成系の Repair の数」に、Prompt Candidate Generation が Shot で作った Take の数から最初の 1 本を除いた数を足して数える（失敗して Take を作らなかった Repair と Edit-Level Repair は数えない）。候補生成も Repair も同じ上限を使うので、候補生成が上限まで Take を作った後の自動ループは Take を作らず Escalation に進む。次の再生成の見積りコストは、Shot の累計コスト（台帳）に足した額を Max cost per Shot（`project.shot_budget_ceiling`）に対して、Project の累計に足した額を Project の予算上限に対して検査する。Different Model は別モデルの見積りで検査し直す
- 上限に達したら Take を作らず、チャットに Escalation カードを出して人間に判断を求める（Confirmation Level に関係なく出す）。AUTO MODE の自動ループは同じ Judge 結果について 1 度だけ尋ねる。手動の Repair は毎回尋ねる
- **AUTO MODE**: Take の生成・Judge・Repair のジョブが成功するたびに Shot を見て、Shot のすべての Take が Judge 済みで 1 つも合格していなければ、最良の Take（LOCK 違反なし → 総合点が高い → high の Issue が少ない → 新しい方）から Repair を始める。合格した Take が 1 つでもあれば止まる。DIRECTOR MODE では自動で始めず、ユーザーが `POST /takes/:id/repair` を呼ぶ

### 11.3 戦略ごとの再生成

いずれも新しい `take` 行を作り（既存 Take は変えない）、作った Take を Judge する。Shot は再生成中 `REPAIRING` になり、GENERATING / REPAIRING の Shot は二重に始められない。

| 戦略 | 実装 |
|------|------|
| Prompt Repair | Prompt Planner が Issue と修復指示に沿って Shot Spec を修正して再生成する。LOCK された部分は変えない（Prompt が LOCK なら選べない） |
| Partial Regeneration | Prompt Repair に加え、Judge の `preserve`（良かった部分）を保つ。新しい Take は Shot 全体を作り直す（M1）。**M2**: Judge のすべての Issue が `time_range` を持ち、ffmpeg があるときは、それに加えて修復元の Take の問題区間（前後 0.2 秒を足し、0.3 秒未満は広げる）だけを新しい Take の同じ区間に差し替えた Take（`repair.Splicer` = `TakeService.SpliceRegenerated`、`media.Compose` でクロスフェード）を候補として 1 本足し、Judge する。区間の決め方と足さない条件は `spec/spec.md` §13 の「Partial Regeneration の範囲（M1 と M2）」が正 |
| Full Retake | 同じ Shot Spec で新しく生成し直す |
| Different Model | Quality Policy の primary / fallback の**もう一方**のモデルで生成する（既定では FAST は Kling 3.0 ↔ Seedance 2.0、BALANCED は Seedance 2.0 ↔ Kling 3.0、MAX QUALITY は Runway Gen-4.5 ↔ Kling 3.0 の自動フォールバック、§4。Multi-model routing 有効時は `model-adapters-m3.md` §13.4 のとおり）。ユーザーが Video Model を固定していたとき（AUTO 以外）は選べない。再生成の見積り（長さ・単価）は `Prepare` が要求するクリップと同じ規則（`Config.ClipSeconds`）で出す。Luma Ray 3.2 は First Frame（Keyframe）が**実際に読めて付くとき**だけ 5 秒基準で、Keyframe のファイルが読めず付かないときは Shot の長さのまま（10 秒の Shot は 10 秒基準）で見積る。見積りと送るクリップの長さは常に一致する |
| Reference Reinforcement | Reference に基づく制約を Shot Spec に足し、失敗した種類の Reference を先頭にする。自由な Reference 画像を受け取れるモデルでは、Keyframe の代わりにそれを使う（API が First Frame と参照画像の混在を認めないため、どちらか一方だけを送る） |
| Edit-Level Repair | 動画モデルを呼ばない。該当区間をチャットで知らせ、編集で直すことにする（Take は作らず、Retry の回数にも数えない）。AUTO MODE で Shot の Take Selection が AUTO かつ Selected Take が無いときは、直す対象の Take を Selected Take にして Rough Cut に載せる（AUTO の編集チェーンが止まらないようにする）。DIRECTOR MODE ではユーザーが Take を選ぶ |

### 11.4 Jev のシャドー実行

- **対象**: Repair Agent（LLM）が戦略を選んだときだけ、同じ質問（候補から 1 つを選ぶ Choice）を Jev にも投げる。ルールや LOCK・Retry Policy で決めたときは呼ばない。Jev の答えは記録するだけで、Repair には使わない。Jev の失敗・タイムアウトも Repair に影響しない
- **送るもの**: Issue の構造化フィールド（`type` / `severity` / `dimension` / `time_range`）と候補の識別子のみ。日本語の自由記述・Character ID・フレーム番号・Brief・画像は送らない
- **バージョン固定**: 既定は `jev-1.13.0`。`jev-latest` などの別名は起動時に拒否する（`jev-<major>.<minor>.<patch>` のみ）。`--jev-config`（`MAM_JEV_CONFIG`）の JSON ファイル（`base_url` / `model` / `timeout_seconds` / `input_cost_per_million_usd`）で上書きできる。未知のキーはエラー。既定値は `base_url` が `https://api.typesafe.ai`、`timeout_seconds` が 10（1 回の呼び出しの上限秒数）、`input_cost_per_million_usd` が 0.042（入力 100 万トークンあたりの USD。出力は無料。下の `repair_shadow` のコストはこの単価で計算するので、合計コストの前提になる）。応答の本文は 1 MiB までしか読まない
- **API キー**: `internal/credential` のプロバイダー `typesafe` に保存する。キーが無いときは呼ばず、何も記録しない
- **記録**: `repair_shadow`（`spec/architecture/er.md`）に、Jev の選択・確率・confidence・Repair Agent の選択・一致の有無・遅延・トークン数・コスト（入力トークン × 単価）・失敗時の理由を 1 呼び出し 1 行で残す。集計（`RepairRepository.ShadowReport`）は一致率（失敗を除く）・confidence の平均と 10 区間の分布（各区間での一致数つき）・平均遅延（失敗を除く）・合計コストを返す。前段選別を有効にするかどうかは、この集計を見て §4.5 の導入手順に従って決める

## 12. 音声（M1 簡易版）の実装（`internal/agent/audiodirector`）

M1 は §5 のうち ElevenLabs の TTS（Dialogue / Narration）とローカル DSP（ffmpeg）のみを実装した。BGM・SE・Foley・Ambience・Lip Sync・音声クローンは M3 で追加した（`model-adapters-m3.md` §14）。M1 の簡易音声から M3 の Audio Director への移行は `model-adapters-m3.md` §14.6。

- **認証**: 設定画面の API キー（`credential.Store` のプロバイダー名 `elevenlabs`）。ヘッダー `xi-api-key`。キーがなければ、台詞行があるときの音声生成は 502（「ElevenLabs の API キーが設定されていません」。Planner の前に確認する）。台詞行が無いときは確認せず、キーが要る層を skip（`SkipError`）して Audio Timeline を保存し 200 を返す
- **TTS**: `POST {base}/v1/text-to-speech/{voice_id}`（既定 base `https://api.elevenlabs.io`、モデル `eleven_multilingual_v2`、日本語対応）。Dialogue と Narration はそれぞれ別の voice ID（既定は ElevenLabs の premade voice）。応答の音声（mp3）をそのままファイルにし、ffmpeg で扱う。429 はレート制限として利用者に伝え、リトライは行わない
- **ミキシング・ラウドネス正規化**: すべてローカルの ffmpeg（外部 API を呼ばない）。TTS の行を `adelay` で Scene の開始時刻に置き、Take 自体の音声と `amix` で 1 本にし、`loudnorm` を 2 パス（測定 → 測定値を渡して線形補正）で −14 LUFS / −1.5 dBTP に揃える。測定値を Audio Timeline に保存する
- **コスト**: M3 以降は Audio Director が TTS を含む音声の呼び出しを見積額で `cost_ledger_entry` に記録する（`model-adapters-m3.md` §14.5）

## 13. Multi-model routing / 14. Audio Director（M3）の実装

M3 の Multi-model routing（§13）と Audio Director の実装（§14）は [model-adapters-m3.md](model-adapters-m3.md) に分けた。

## 改訂履歴

[model-adapters.changelog.md](model-adapters.changelog.md) を参照（本文の行数を増やさないよう別ファイルに分けている。環境構築 spec の Linterly 節）。

## 15. Topaz Video API の実装（動画のアップスケール・フレーム補間。`internal/agent/topaz`、Issue #1031）

単発生成の動画の結果を、有料クラウドの Topaz Video API で大きくする（アップスケール）・滑らかにする（フレーム補間）。ローカル（SeedVR2・RIFE）とは別のプロバイダーで、`cloudenhance.Cloud`（`agent/cloudenhance`）を実装する。Topaz は `domain.Model` ではない（モデルの識別子は Topaz の文字列）。公式: <https://developer.topazlabs.com>。**実機（実キー・実 API）では一度も呼んでいない（未確認）**。

### 15.1 API キーとプロバイダー

- credential の provider 名は `topaz`（設定画面の API キーのカード。キーの取り方は <https://account.topazlabs.com/manage-api>）。キーは `credential.Store` からだけ読み、エラー・ログ・結果に出さない（応答の本文に混ざった分は `logging.Redact` に、通信エラーの URL は `httpclient.RedactURL` に通す）。
- 接続テスト: `GET https://api.topazlabs.com/account/v1/credits/balance`（`X-API-Key`。公式の FAQ に「通常のキーでクレジット残高を返す」とある。クレジットは減らない）。実キーでは未検証。
- キーが無いと `Configured()` は false で、画面は Topaz のモデルを出さない（#1013 の標準の文言）。キーの値を返すメソッドは無い。

### 15.2 流れ（1 つの処理）

| 段階 | 呼び出し | 課金 | 失敗したときの繰り返し |
|------|----------|------|------------------------|
| 見積り | `POST /video/`（本文は 15.4）→ `requestId` と見積り | なし | しない（呼び出し側がもう一度見積りを取る） |
| 確認 | 利用者が見積りのクレジットを確認する（Nefos Video の見積り ID で。有効期限あり） | — | — |
| 受理 | `PATCH /video/{id}/accept` → `urls[]` | **クレジットを確保**（ここで 402 になりうる）。受理の**前**に元動画のファイル（通常のファイル・0 バイトでない）を確かめ、無ければ何も送らず `INVALID_INPUT`（元の動画を処理できない）で止める | しない。4xx は「何も確保していない」、そのほか（通信の失敗・5xx・時間切れ）は確保したかもしれないので `ErrAfterSubmit` を付ける |
| 送信 | 元の動画ファイルを `urls[0]` へ `PUT`（`Content-Type: video/mp4`、`Content-Length` つきでファイルから流す。応答の `ETag` を控える） | — | 同じ内容の PUT なので、通信の失敗・5xx は繰り返す（`resilience.Repeat`。ジョブの時間の上限まで） |
| 開始 | `PATCH /video/{id}/complete-upload/`、本文 `{"uploadResults":[{"partNum":1,"eTag":"…"}]}` | — | しない（`ErrAfterSubmit`） |
| 待つ | `GET /video/{id}/status` を `PollInterval`（既定 5 秒）ごと。`status` を小文字にし、`complete` → `download.url`、`failed`・`canceled`・`cancelled` → 失敗（`errorCode`・`message`） | — | GET なので、通信の失敗・5xx・429 は待ち直す（Retry-After を守る） |
| 受け取り | `download.url` を `DestPath` へ（`MaxDownloadBytes` まで。既定 2 GiB）。**0 バイトで終わったときは成功にせず**転送の失敗（`topaz_transfer_failed`）にし、ファイルを消す | — | GET なので繰り返す。部分的なファイルは消す |

- 受理のあとの失敗はすべて `modeladapter.AfterSubmit` を付ける。**自動で受理からやり直さない**（二重に課金されるため）。全体の上限（`Timeout`。既定 3 時間）を過ぎたら `modeladapter.ErrTimeout`（`errmap` は `timeout`）。呼び出し側のキャンセルはそのまま返す。
- 元の動画のアップロード先は 1 つの URL だけを使う（公式の例は小さいファイルを 1 つの URL へ送る。大きいファイルの分割の仕方は公式に書かれていないので、URL が 1 つでないときは推測せず、「Topaz の答えに必要な情報がない」（`upstream_failed`）で止める。Topaz 側は `TIMEOUT_UPLOAD_SOURCE` で返金する）。
- **`X-API-Key` を送るのは `api.topazlabs.com`（設定の `BaseURL`）だけ**。アップロード先・ダウンロード先は署名つきの URL なので、鍵を付けず、https かつ公開ホストの URL だけを使う（`safefetch.CheckURL`。接続時にも非公開アドレスを拒否する `safefetch.NewClient`）。アップロード・ダウンロードの本番のクライアント（`safefetch.NewClient`）は、リダイレクトを最大 5 回まで追う。追う先は 1 回ごとに https かつ公開ホストの URL か確かめ直し（`safefetch.CheckURL`）、そうでなければ止める。API キーはこれらのホストに送らない（そもそも付けない）。API を呼ぶクライアント（`httpclient.New`）は別ホストへのリダイレクトを追わない（キーを付けて送るため）。`User-Agent` は `mam (https://github.com/ousiassllc/mam)`（公式の 403 の項: 既定のライブラリの名前は Cloudflare に止められる）。

### 15.3 見積り（クレジット）

- 見積りの応答のうち、公式に載っているのは `requestId` を返すことだけで、**見積りの JSON の形（`estimates.cost` の型・単位）は公式に未掲載（実機未確認）**。そこで `estimates.cost` を、数・`[最小, 最大]`・`{"min":…,"max":…}` のどれでも読む。`CloudEstimate.Credits` は上限（確認する額）、`CreditsMin` は下限（数が 1 つなら同じ）。クレジット数が読めない・負・NaN／無限大・**上限が 0 以下（`0`・`[0,0]`・`{"min":0,"max":0}` も使える数ではない）**・`requestId` が無いときは**見積りの失敗**（何も実行しない）にする。
- クレジットの単価は契約のプランで決まるので、ドルに換算しない。Topaz の画面にはクレジットで出す。
- 見積りに載せる大きさ・フレームレートは、実際に作る値（`CloudEstimate.Width/Height/FPS`）を返す。

### 15.4 リクエストの本文（`POST /video/`。<https://developer.topazlabs.com/getting-started/request-parameters/video>）

- `source`: `container`（小文字の拡張子。既定 `mp4`）・`size`（ファイルのバイト数）・`duration`・`frameCount`・`frameRate`・`resolution{width,height}`。**元の動画の ffprobe の値**（生成時の設定ではない）。`duration` は映像のストリームの長さ（`VideoDuration`。無ければ形式全体の長さ。`frameCount` と同じ根拠で、音声のほうが長いファイルでも映像の長さと合わせる）。1 つでも読めなければ、何も送らずに「ffmpeg（ffprobe）が動いているか確かめてください」で止める。値が実際とずれると `CREDIT_DIFFERENCE` で止まる。
- `filters`: 1 つだけ（処理は 1 回に 1 つ。つなげるときは結果にもう一度かける）。`{"model": "<id>"}`、Proteus・Iris は公式のクイックスタートに合わせて `"auto": "Auto"` も付ける。ほかのパラメーターは付けない（既定のまま）。
- `output`: `resolution`（アップスケールのとき = 倍率または短い辺から、4 の倍数に切り上げた大きさ。補間のときは元の大きさ）、`frameRate`（補間のとき = 元 × 倍数または目標。15〜240 fps 以外は拒否。アップスケールのときは元のまま）、`audioTransfer`/`audioCodec`（元に音声があれば `Convert`＋`AAC`、無ければ `None`。`Copy` は元の音声がすでに AAC のときしか使えないので、どの音声でも受ける `Convert` にする。値は公式の request-parameters/video の表のとおり）、`videoEncoder: "H264"`（H.265 が既定だが、H.264 のほうが広く再生でき、上限 4096×4096 に収まる範囲でだけ使うため。上限を超える大きさは何も送らずに拒否）、`dynamicCompressionLevel: "High"`、`container: "mp4"`。`slowmo` は使わない（目標のフレームレートへ合わせるだけ。`output.frameRate` で指定）。
- `destination`・`notifications`（Webhook）は使わない。

### 15.5 モデルと識別子

| 種類 | 識別子 | 名前（画面） | 公式のページ（パラメーターと料金） |
|------|--------|--------------|------------------------------------|
| アップスケール | `prob-4` | Proteus（標準） | <https://developer.topazlabs.com/video-models/upscaling-and-enhancement/precision/proteus> |
| アップスケール | `iris-3` | Iris（低画質の顔向け。Low Quality のページの識別子。Medium Quality の `iris-2` は使わない） | <https://developer.topazlabs.com/video-models/upscaling-and-enhancement/precision/iris-low-quality> |
| アップスケール | `slp-2.6` | Starlight Precise 2.6（高品質・生成型） | <https://developer.topazlabs.com/video-models/upscaling-and-enhancement/generative/starlight-precise-2.6> |
| アップスケール | `slf-3` | Starlight Fast 3（高速・生成型） | <https://developer.topazlabs.com/video-models/upscaling-and-enhancement/generative/starlight-fast-3> |
| フレーム補間 | `apo-8` | Apollo（なめらか・精密） | <https://developer.topazlabs.com/video-models/frame-interpolation/apollo> |
| フレーム補間 | `chr-2` | Chronos（自然な動き） | <https://developer.topazlabs.com/video-models/frame-interpolation/chronos> |

- ライセンスは `cloudenhance.CloudModel.License`（`modellicense.Info`）で持つ。商用利用は `unknown`（公式の FAQ に、出力した動画の権利・商用利用の可否の記載が見つからない）、利用規約の名前「Topaz Labs API 利用規約（出力の権利は公式ドキュメントに記載なし）」、出典 <https://developer.topazlabs.com/getting-started/faqs>、確認日 2026-11-04。注意に、商用の前に利用規約で確かめること、**「Powered by Topaz Labs」のようなモデルの出典の表示が求められ、提携・推奨・共同所有を思わせる表現は使えないこと**、処理は米国、元の動画と結果は Topaz に 7 日間保管されることを書く。
- 出典の表示（`Powered by Topaz Labs`）は、Topaz を出す所（MCP の一覧・見積り・結果、画面の枠、結果の詳細）に付ける（呼び出し側の仕事）。

### 15.6 エラーの対応（`errmap`・`apperr`）

どれも、日本語の原因と直し方（#1010）。Topaz の応答の `errorCode` は [公式のエラーの頁](https://developer.topazlabs.com/getting-started/errors) による。

| 起きたこと | 型 | `apperr` のコード（HTTP の分類） |
|------------|----|----------------------------------|
| 401・403（キーが違う・取り消された・権限がない） | `*modeladapter.ProviderError` | `auth_failed` |
| 402 `INSUFFICIENT_CREDITS`（受理でクレジットを確保できない。ほかのベンダーの 402 も同じ） | 同上 | **`credits_insufficient`**（新規） |
| 429（Retry-After を `ProviderError.RetryAfter` に保つ） | 同上 | `rate_limited` |
| 503 `SERVER_MAINTENANCE` | `*topaz.Error`（`Status` 付き） | **`topaz_maintenance`**（新規。それ以外の 5xx は `server_error`） |
| 400 `INVALID_INPUT`（エンコーダーと解像度の組み合わせなど） | `*modeladapter.ProviderError` | `request_rejected`（詳細に Topaz の `errors[]`） |
| 受理のあとの失敗 `CREDIT_DIFFERENCE` | `*topaz.Error` | **`topaz_credit_difference`**（新規） |
| `TIMEOUT_UPLOAD_SOURCE`・`TIMEOUT_QUEUE`・`TIMEOUT_PROCESSING` | 同上 | **`topaz_job_timeout`**（新規） |
| `PROCESSING_FAILURE`・`HARDWARE_FAILURE`・`UNKNOWN`・`SERVER_ERROR`・取り消し（`errorCode` なし） | 同上 | **`topaz_job_failed`**（新規） |
| 受理のあとの `INVALID_INPUT`（元の動画を処理できない） | 同上 | **`topaz_source_invalid`**（新規） |
| 受理のあとの `INSUFFICIENT_CREDITS` / `UNAUTHORIZED` / `FORBIDDEN` | 同上 | `credits_insufficient` / `auth_failed` |
| 元の動画のアップロード・結果のダウンロードの失敗（署名つき URL の 403 など。URL が https・公開ホストでない、サイズ超過、0 バイトの結果、リダイレクトを含む） | `*topaz.Error`（`CodeTransferFailed`） | **`topaz_transfer_failed`**（新規。ストレージの 403 を「API キーが違う」と読ませない） |
| 受理のあとに Nefos Video が止まった・ジョブを止めた（呼び出しの context が終わった） | `modeladapter.ErrAfterSubmit` つきの失敗を `runner.enhanceInCloud` が包む | **`topaz_job_interrupted`**（新規。Topaz 側は続いている可能性とクレジットが引かれる可能性、リクエスト ID、取り消しは未実装なので Topaz のアカウントで確かめることを日本語で伝える） |
| 通信できない | `*modeladapter.ProviderError`（`Status` 0） | `connection_failed` |
| 答えに必要な情報が無い（見積りにクレジットが無い・`requestId` が無い・アップロード先が 1 つでない・`download.url` が無い） | `apperr` の `upstream_failed`（原因は日本語で固定） | `upstream_failed` |
| 全体の時間切れ | `modeladapter.ErrTimeout` | `timeout` |
| キーが無い | `topaz.ErrNoAPIKey` | `key_missing`（「Topaz Labs の API キー」） |
| Topaz で作れない指定（上限を超える大きさ・15〜240 fps の外・倍率 1 以下・不明なモデル） | `apperr` の `invalid_input` | `invalid_input`（日本語の原因つき。何も送らない） |

- 受理のあとの失敗の文には「クレジットは返金される」「自動でやり直さない」を入れる（公式: サービス側の失敗は全額返金。同期の 4xx は課金されない）。詳細に `requestId`（サポートへ連絡するときに使う）を残す。キーは入らない。
- 受理後に Nefos Video を止める（キャンセル）と、Topaz 側のジョブは残る（`GET /video/{id}/cancel-estimate` で取り消しの内訳を見られるが、取り消しの呼び出しは実装していない。未実装）。このときの結果は汎用の「Nefos Video が停止したため中断されました」ではなく `topaz_job_interrupted` で、Topaz のリクエスト ID（`record.TopazRun.RequestID`）を入れた日本語の文にする。

### 15.7 未確認・既知の限界

- **実機（実キー・実 API）では一度も呼んでいない**。上の流れは公式のクイックスタート・エラーの頁・モデルの頁の記載に合わせたもので、テストは `httptest` の偽の Topaz（`internal/agent/topaz`）。
- 見積りの JSON の形（`estimates.cost`）・状態の応答の `progress` の型（**実機未確認（progress の単位が公式に未掲載）**。数なら 0〜100 に切り詰めて百分率として扱う。1 が 1% か 100% かは分からないので、小数を割合とは読まない）・`urls[]` が複数になる条件（大きいファイルの分割）は公式に未掲載。読めない形は失敗にする（15.3）。
- 大きいファイル（複数のアップロード URL）、`source.external`（自分の S3）、`/video/express`、Webhook、取り消しは使わない。
- 料金は公式のページの「推定」で、見積りの `POST /video/` の値が正（クレジットの単価は契約のプラン次第）。
