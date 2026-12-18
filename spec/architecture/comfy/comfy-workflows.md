# ComfyUI ワークフローの保存・版・生成

ComfyUI のノード画面（[comfy-embedding.md](comfy-embedding.md)）で作ったワークフローを Nefos Video に保存し、画像・動画のモデル（Shot の生成方法）として使う（Issue #834）。実装は `backend/internal/repository/comfywf`（保存）・`service/workflows`（サービス）・`mcp/tools/workflows`（MCP）・`web/handler/workflows`＋`web/organisms/workflows`（画面）。テーブルは [er-comfy-workflows.md](er-comfy-workflows.md)。改訂履歴は [comfy-workflows.changelog.md](comfy-workflows.changelog.md)。

## 1. 持ち方

- **ワークフローはプロジェクトをまたぐ 1 つの表**（`comfy_workflow`）。プロジェクトごとには持たない。Shot・用途・Quality Policy は ID と版で参照する。
- 1 行が持つもの: 名前（大文字小文字を区別せず一意）、種類（`image` / `video`）、**接続先**（登録した ComfyUI。既定は同梱版 `bundled-comfyui`）、**画面の形式**（`ui_json`: ノード画面で開き直すため）、**API の形式**（`api_json`: 実行するため）、**割り当て**（`assignment_json`: [local-models.md](../local-models.md) §4 の入力の割り当て表、出力のノード、fps・フレームの刻み・倍数、動画は長さと解像度）、版、時刻。
- **版**は整数。**グラフ（`api_json`）か割り当てが変わる保存**で 1 つ上がる（名前の変更・接続先の変更・同じ内容の保存では上がらない）。実行できない下書き（割り当てが足りない）のあいだは、Take が名指しできないので版を上げず、その版を書き換える。上がるたびに、その版の `api_json` と `assignment_json` を `comfy_workflow_version` に残す（古い Take の版を追え、古い版を実行できるようにするための最小の記録）。
- **削除**は、画像の用途・Quality Policy が選んでいるワークフローは拒否する（`validation`）。Shot の Video Model の固定（LOCK）が指すワークフローは削除でき、Take には識別子が残る。固定の値は未知のモデルとして無視され、その Shot は AUTO と同じ経路で選ばれる（`generation.FixedModel`）。

## 2. モデルとしての公開（開いた集合）

保存したワークフローの**各版**は `comfy:<ワークフロー ID>@v<版>` というモデルになる（`modelreg.WorkflowID`）。

- 識別子は `take.model_name`・`cost_ledger_entry.provider`・Shot の `video_model` の LOCK 値に入る。`@v<N>` を持つので、編集して版が上がっても過去の Take は元の版の識別子のまま。
- **選択肢に出るのは現在の版だけ**: 画像の用途（`images.<purpose>`）の primary / fallback、Quality Policy の primary / fallback、Shot の Video Model（動画のワークフローのみ。画像のワークフローは出ない）。設定が保存した識別子は**最新の版に読み替えて**使う（`localcfg.Latest`。「このワークフローを使う」の意味なので、編集に追従する）。
- **古い版も動く**: スナップショットがある版は、実行できる（`run_workflow` の `version`、Shot の LOCK）。Shot が古い版に固定されているあいだ（`lock` の `video_model` がその識別子）、その版は Video Model の選択肢に残り、LOCK の検査を通る。固定する人がいなくなれば選択肢から消える。新しく固定できるのは現在の版だけ（`set_shot_workflow` の `version` は現在の版のみ。古い版は `validation`）。
- 公開は `service/workflows.Publish`（起動時にモデル設定の前、変更のたびに `localmodels.Reload` の前）が `localcfg.PublishWorkflows` へ入れ、`configcheck.Load` が `Config.Workflows` に付け、`localbackends` が版ごとのバックエンド（`comfyui.Backend` に保存したグラフと割り当てを渡したもの）を作り、`modelreg`（選択肢・表示名）と `modeladapter` の能力・プロンプト変換に出す。
- 見積コストは 0 USD（実行は自分の GPU）。**Cost Ledger の行は 0 USD でも必ず書く**（#831 と同じ）。
- 実行先は同梱版なら `modelmanager.Prepare`（止まっていれば起動。起動前のポート違いは `ErrEndpointMoved` で 1 回やり直し）、外部の接続先ならその接続先。ブレーカー・同時実行数は接続先ごと（`endpoint:<名前>`）で、通常の ComfyUI のモデルと共有する。
- **Shot への固定は既存の LOCK（`video_model`）**: `domain/lock.go` の検査（`ParamVideoModel` の値は `domain.VideoModels()` に含まれること）は、公開した版（上記）を含むので変えない。固定されていれば Different Model は掛からない（`model-adapters.md` §11.3）。ビルトインのモデルの扱いは変わらない。

## 3. 保存と取り込み

|入口|内容|
|---|---|
|貼り付け・ファイル（画面 `POST /workflows/import`）、MCP `import_workflow_json`|API 形式の JSON（`{"prompt": …}` も可）。エディタ形式（`nodes`/`links`）は拒否してヒントを返す。割り当ては、省略すると一般的なノード（CLIPTextEncode・KSampler・Empty*Latent・Save*）から推測し、足りなければ下書き|
|ComfyUI から取り込む（画面 `POST /workflows/import/comfyui`、MCP `list_comfyui_workflows`・`import_workflow_from_comfyui`）|対象は同梱版（既定）か選んだ外部の接続先。一覧は `GET /userdata?dir=workflows`、画面の形式は `GET /userdata/workflows/<path>`、API の形式は `GET /history` の**最後の実行**（`prompt` ＋ `extra_data.extra_pnginfo.workflow`）のうち、画面の形式の `id` が一致するもの。一致する実行が無ければ、先に ComfyUI で 1 回実行するよう案内する（保存しない）|
|再取り込み（`replace`）|既存のワークフローのグラフと画面の形式を入れ替える。変わっていれば版が上がる|
|ノード画面で開く（画面 `POST /workflows/:id/open`）|画面の形式を ComfyUI のユーザーデータ（`workflows/mam/<名前>.json`）へ書き、ノード画面へ移る（左の「ワークフロー」から開く）。API 形式だけで取り込んだものは開けない（理由を表示）|

単発生成の「今の設定を ComfyUI で開く」（Issue #977。[../../components/gentest-tiers.md](../../components/gentest-tiers.md) §10.1）も、同じ「ComfyUI のユーザーデータ `workflows/mam/<名前>.json` へ置く」流れ（`Service.OpenUI`）を使う。保存したワークフローではなく、フォームの値を入れたグラフ（`comfyui.GraphFor`）を `graphui.Convert` で画面の形式にして置く。ワークフローの `exposed_inputs`（画面に出す値）は割り当て（`assignment_json`）と同じ JSON に持つ（[../local-models.md](../local-models.md) §4.8）。

カスタムノードやフロントエンドの拡張は入れない（`postMessage` で渡す方式は採らない。ComfyUI のフロントエンドにその口が無く、同梱版は `--disable-all-custom-nodes` のため。許可リストの追加ノードだけは `--whitelist-custom-nodes` で読み込める: [../model-manager/custom-nodes.md](../model-manager/custom-nodes.md)）。

## 4. 割り当ての編集と警告

- 割り当ての編集は、グラフのノードと入力の一覧から選ぶ（ほかのノードがつないでいる入力は選べない）。`GET /object_info` で入力の型（数値・文字・選択肢）を取り、値の入力に合う候補だけを出す（取れなければ全部）。
- **警告（保存時と実行前）**: 保存した（取り込み・割り当て変更・再取り込み）とき、実行を始めるとき（`run_workflow`・画面の実行）に、つないでいる ComfyUI を `GET /object_info`（ノードの有無）と `GET /models/<folder>`（ローダーが指すファイルの有無、選択肢の値）で照合し、足りないものを警告として返す（種類 `node` / `model` / `choice`）。**警告は保存も実行も止めない**（サーバーにあとからノードやファイルが入ることがある）。ComfyUI に問い合わせられないときだけ、「つながらない」理由を返す（`reachable: false`）。同梱版が止まっているときは、保存時は「止まっている」と案内し、実行は起動してから進める。`POST /workflows/:id/check`・MCP `check_workflow` はいつでも照合できる。

## 5. 実行（`run_workflow`・画面なしの試し実行）

保存したグラフと割り当てを、Shot と同じ `comfyui.Backend` で実行する。入力: プロンプト・ネガティブ・縦横比・（動画）解像度と長さ（ワークフローが作れる長さに丸める）・参照画像／最初と最後のフレーム（Project の素材）・音声ファイル。Project には何も書かず、Cost Ledger の行も作らない（ワークフロー単体の試し）。結果は `<data-dir>/workflow-runs/<run id>/` に置き、7 日で消す。MCP は `job_id` を返し、`get_job` が進捗と結果（トークン付きのダウンロード URL）を返す。Nefos Video の再起動で止まった実行は失敗として扱う。**音声（Issue #1153）**: 音声の割り当て（`audio`。`LoadAudio` の `audio`。[../local-models.md](../local-models.md) §4.11）を持つ保存・取り込みのワークフローは、音声ファイルを渡して実行する。MCP の `run_workflow` は `audio_id`（`create_upload_ticket` の purpose `gentest_audio` で上げたファイルの ID。単発生成と同じ置き場・同じ形式 WAV・MP3・FLAC・OGG・M4A・50 MiB まで。[../gentest/gentest.md](../gentest/gentest.md) §6.1）を受け、`workflows.Service.StartRun` の `RunInput.Audio`（バイト列）がそれを `VideoRequest.Audio` に入れる。種類はバイト列から読む。**音声が要るのに無い**（`audio` の割り当てがあるのに `audio_id` が無い）と**音声を使わないのに渡した**（割り当てが無い・画像のワークフロー）は、実行を始める前に `*InvalidError`（「音声ファイルが要ります」「このワークフローは音声ファイルを使いません」）で断り、黙って捨てない（断ったとき、上げたファイルは残るので呼び直せる。実行が始まるとファイルは使い切りで消える）。長さは単発生成と同じ規則で、`audio_chunks` のワークフローは音声の長さ（`audiolength.Apply`。読めない・`gentest.max_audio_seconds` を超えると断る）が動画の長さになり、そうでないワークフローは `duration_seconds`（丸め）のまま。取り込んだグラフに `LoadAudio` があれば、割り当て（動画の `audio`）は推測される（`Suggest`）。ワークフローの画面（`GET /workflows`）に実行の欄は無く（実行は MCP と単発生成から）、画面の「割り当て」の表で `audio` の行（動画だけ）を選べる。

## 6. プロジェクトバンドル

ワークフローは全体で持つので**バンドルに含めない**（`bundle` の `unbundledTables` に理由つきで載せる）。バンドルを取り込んだとき、その Project の Take（`model_name`）と Video Model の LOCK が指す `comfy:<id>@v<N>` のうち、この Nefos Video に無いワークフロー（または版）があれば、**取り込みは成功させ**、その Project のチャットに「見つからない」と一覧を出して警告する（`repository/bundle.MissingWorkflows`）。該当の Shot は、ワークフローを取り込むか別のモデルを選び直すまで、固定が無視されて AUTO と同じ経路で選ばれる。

**アップスケールのワークフロー（Issue #975）**: 画像を大きくするワークフロー（`upscale` の印。[../local-models.md](../local-models.md) §4.5）は、モデルマネージャーのカタログ（`kind: upscale`）が同梱エンジンに作る。保存したワークフロー（この表）には、印はまだ持てない（保存の画面は `upscale` を編集しない）。印のある同梱のワークフローは、保存したワークフローの「モデルとしての公開」（§2）と同じ「プロンプトを渡すモデル」の一覧には出ない。

**動画を大きくする・滑らかにするワークフロー（Issue #1031）**: 動画のアップスケール（SeedVR2）とコマ補間（RIFE）のワークフロー（`video_enhance` の印。[../local-models.md](../local-models.md) §4.10）も、カタログ（`kind: video_upscale` / `video_interpolate`）が同梱エンジンに作る。保存したワークフローには印をまだ持てず、印のある同梱のワークフローは「プロンプトを渡すモデル」の一覧に出ない（上と同じ）。実機の ComfyUI・GPU では動かしていない（実機未確認）。

## 7. 検証できていないこと

実機の ComfyUI と GPU では実行していない（偽の ComfyUI `comfyuitest` が `/object_info`・`/userdata`・`/history`・`/models/<folder>` と実行を再現する）。一部だけ描き直す（#974。`inpaint-sdxl`・`inpaint-flux-dev`）も同じで、マスクの外が元の画素のままかはグラフの `ImageCompositeMasked` のリンクまでを確かめ、画素の比較はしていない。`/history` の記録の形（`prompt` タプルと `extra_data.extra_pnginfo.workflow`）は ComfyUI のソースから読んだもので、実機での確認が残っている。

## 8. 音声の割り当て（Issue #1153）

動画のワークフローの割り当てに、音声ファイルの `audio`（`LoadAudio` の `audio` 入力）を足した。mam が ComfyUI の `POST /upload/image` で音声を上げ、返ったファイル名をこの入力に入れる（画像と同じ送り方）。ComfyUI は `input` ディレクトリのファイルを拡張子から種類を決めて `LoadAudio` の一覧に出すので、ファイル名の拡張子は音声の種類のもの（`.wav` / `.mp3` / `.flac` / `.ogg` / `.m4a`）にして上げる（Python の mimetypes は `.flac`・`.ogg`・`.m4a` も `audio/*` にする。FLAC・OGG・M4A を実機の ComfyUI で読ませたことは**未確認**）。ノード側の警告（§4）は `AudioEncoderLoader` の `audio_encoder_name` を `GET /models/audio_encoders` で照合する。`audio` の割り当てがあるワークフローは**音声が必須**（公開したモデルの `requires_inputs` に `audio`・`video.audio_input` が true）。音声の長さは測らない（切り詰めもしない）。実機の ComfyUI では確かめていない。

### 8.1 音声の長さに合わせる動画（`audio_chunks`。Extend。Issue #1153）

ワークフローの `audio_chunks`（`localcfg.Workflow.AudioChunks`。型は `localcfg/audiochunks.Spec`）は、**動画の長さが音声の長さで決まる**ワークフロー（Wan 2.2 S2V）の印。グラフには最初の 1 チャンクだけを書き、足りない分は実行のたびに mam が公式テンプレート `video_wan2_2_14B_s2v` の「Extend」（`WanSoundImageToVideoExtend` → `KSampler` → `LatentConcat`）を 1 チャンクずつつなぎ足す。このワークフローは `VideoCapabilities.AudioLength`（`localcfg.Caps.AudioLength`）が true になり、`video.durations` は目安にすぎず（長さの丸め `SnapDuration` は秒数をそのまま返す）、長さは音声から決まる（長さを読む・上限は [../gentest/gentest.md](../gentest/gentest.md) §6.1 と `direct.Video`）。

| キー | 意味 |
|---|---|
| `chunk_length` | 1 チャンクの `length`（フレーム）。Wan の決まりで **4n+1 かつ 73 以上**（公式は 77。20 の潜在フレーム＝音声の窓 80 フレーム＝16 fps で 5 秒）。最初のチャンクの `frames` の割り当ては、動画の長さに関係なく常にこの値を入れる |
| `start` | 最初のチャンクの潜在（出力 0）を出すノード（KSampler）。これを読んでいた入力（`VAEDecode` の `samples`）は、最後の Extend の出力へつけ替える |
| `sampler` | seed・steps・cfg・`sampler_name`・scheduler を、Extend の KSampler にそのまま写すもとのノード（割り当てが値を入れたあとの値） |
| `trim` | `VAEDecode` と `CreateVideo` の間の `ImageFromBatch`（`batch_index` 0）。`length` に要るフレーム数を mam が入れ、最後のチャンクの余りを切る |
| `extension` | 足す 1 チャンク分のノード（`{id: {class_type, inputs}}`。id はこの中だけの名前）。入力の値が文字列 `"$prev"` なら「前までの全体の潜在」。この中のノードへのリンクは中に閉じ、ほかのリンクはグラフのノードへ（条件づけ・モデル・音声の符号化・参照画像） |
| `output` | `extension` の中で、新しいチャンクまで含めた全体の潜在（出力 0）を出すノード（`LatentConcat`） |

**足し方**（`comfyui/extend.Apply`。割り当て・速さのモードを入れたあと、LoRA を挿す前に呼ぶ）: ① チャンク数 `n` は、要るフレーム数 `f`（音声の秒数 × fps を切り上げ。fps はワークフローの `fps`）に、`n` チャンクを復号したフレーム数 `4×(L×n−1)+1`（L は 1 チャンクの潜在フレーム数 `(chunk_length−1)/4+1`）が届く最小の `n`（1 以上）。77 なら `80n−3 ≥ f`、つまり `n = max(1, ceil((f+3)/80))`。② `start` の出力 0 を読む入力をすべて、最後の Extend の `output` につけ替える（Extend のノードを足す**前**に行うので、足したノード自身はつけ替えない）。③ k = 1…n−1 について `extension` を `x<k>_` を頭につけた id で写す（`"$prev"` は k=1 なら `start`、以降は前の `x<k−1>_<output>`）。④ Extend の KSampler の seed・steps・cfg・sampler_name・scheduler に `sampler` の値を写す（denoise は 1 のまま）。⑤ `trim` の `length` に `f` を入れる（`ImageFromBatch` は実際のフレーム数を超える指定を切り詰める）。`f` が 4096（`ImageFromBatch` の上限）を超えるときは `trim` を外し、余り（最後のチャンクの 80 フレーム未満）は切らない。LoRA は挿すときに Extend の KSampler も含めて直す。フレーム数の式は ComfyUI の `nodes_wan.py`（`wan_sound_to_video`）の読みで、**実機で通したものではない**。

**検査**（`validateWorkflow`。保存・取り込み・テンプレートの検査で共通）: 動画のワークフローだけ・`audio` の割り当てが要る・`chunk_length` が 4n+1 かつ 73 以上・`start`・`sampler`（KSampler）・`trim`（`ImageFromBatch`。`length` はリテラル・`image` はリンク）がグラフにある・`extension` に `output` のノードがある・`extension` の id がグラフの id と重ならない・リンクの先が `extension` かグラフにある・どこかの入力が `"$prev"`・`WanSoundImageToVideoExtend` の `length` が `chunk_length` と等しい・`start` の出力を読むノードがグラフにある。`requires_nodes` と許可リスト（コアノードの検査・`nodecat`）は、グラフに加えて `extension` のノードの `class_type` も数える。

公式テンプレートの「先頭フレームを 2 重にして切る」処理は入れない。
