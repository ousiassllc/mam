# Nefos Video

AI Video Production Agent。企画・脚本・演出・撮影・品質判定・撮り直し・編集・音声・最終 QC までを AI が自律的に進める、ローカル動作の AI Production Studio です。サーバーは自分の PC の `127.0.0.1` だけで待ち受け、画面は既定ブラウザ、または Windows・macOS（Apple Silicon）ではネイティブウィンドウで開きます。

仕様は [`spec/`](spec/overview.md) にあります。

## 声と口パクをローカルで作る（任意）

声（セリフ・ナレーション）と口パクは、既定ではクラウド（ElevenLabs・Sync Labs）で作ります。声は、動画生成で登録した fal.ai・Replicate・OpenRouter の API キーをそのまま使って、経由先の ElevenLabs でも作れます（設定の「音声・口パク」。BGM・効果音と口パクは ElevenLabs・Sync Labs のキーが要り、無ければ省いて書き出します）。**Windows + NVIDIA の GPU** の PC では、API 費用なしで、この PC のローカルモデルでも作れます。

| 用途 | ローカルのモデル | 入手元 | ライセンス |
|---|---|---|---|
| 声（TTS・参照音声からの声の再現） | GPT-SoVITS | [RVC-Boss/GPT-SoVITS](https://github.com/RVC-Boss/GPT-SoVITS)（重みは [lj1995/GPT-SoVITS](https://huggingface.co/lj1995/GPT-SoVITS)） | コード・重みとも MIT。ただし依存の一部（g2pW など）は商用利用がはっきりしません |
| 声（日本語専用。参照音声からの声の再現・キャプションでの声質や感情の指定） | Irodori-TTS | [Aratako/Irodori-TTS-Server](https://github.com/Aratako/Irodori-TTS-Server)・[Aratako/Irodori-TTS](https://github.com/Aratako/Irodori-TTS)（重みは [Aratako の Hugging Face](https://huggingface.co/Aratako)） | コードは MIT。モデルは v4.1-Small・v4.1-Small-MF が MIT、v4-Large 系が Gemma Terms of Use（商用可。禁止用途ポリシーに従う。選ぶときに同意が要る） |
| 口パク | MuseTalk 1.5 | [TMElyralab/MuseTalk](https://github.com/TMElyralab/MuseTalk)（重みは [TMElyralab/MuseTalk](https://huggingface.co/TMElyralab/MuseTalk)） | コード MIT。モデルは商用を含む利用が可と README にあります。ただし依存の重みの一部は商用利用がはっきりしません。RTX 50 シリーズは非対応です |

- 実行環境（Python 環境）と重みは**インストーラーに含まれません**。モデルマネージャー（`/model-manager`）の「ローカル音声・口パク」から、Nefos Video が取得して導入・起動・停止します（固定した URL と SHA-256 を確かめます）。重み・依存ファイル（whisper・sd-vae・DWPose・face-parse-bisent など）の出典とライセンスは、そこと、設定の「音声・口パク」に出ます。**商用利用がはっきりしないものは、画面に目立つ注記が出ます。商用の動画に使う前に確認してください。**
- 設定の「API キー」（`/settings/api-keys`）の先頭で、Kling などのクラウド動画モデルを呼ぶ **API プロバイダー**（公式・OpenRouter・fal.ai・Replicate）を選べます。公式の API は、二次ソースによると最低前払い（Flagship $500〜 / General $700〜、180 日で失効）が重いとされます。公式の価格は未確認なので、契約前に公式で確認してください。従量のクレジットで使える OpenRouter・fal.ai・Replicate 経由にもできます（見積りと費用は選んだ先の単価で出ます。選んだ先が提供しないモデル〔OpenRouter の Kling 4.0 など〕は理由つきで使えない表示になります。MCP の `get_video_provider`・`set_video_provider` でも同じです）。
- 設定の「音声・口パク」（`/settings/audio`）で、声と口パクをそれぞれクラウドかローカルかで選びます（MCP の `get_audio_providers`・`set_audio_providers` でも同じです）。**選ばないときはクラウド**です。保存した選択は、次の音声作成から使われます。
- 声は、Character（Series のキャラは正本）に設定した**参照音声**（約 3〜10 秒）で話すので、毎回同じ声になります。Irodori-TTS は参照音声が合計 120 秒までで、Character の性格とシーンの感情から声の調子を指定し、台本の「（笑）」「（ため息）」などを絵文字に直して感情を出します。生成した音声には SilentCipher の見えない透かしが自動で入ります。**声のコピーには、声の持ち主本人の同意を得た音声だけを使ってください。**本人の同意なしに実在の人（声優・有名人など）の声をコピーしたり、なりすましや人をだます合成音声・ディープフェイクに使ったりすることは、Irodori-TTS のモデルカードで禁じられています。
- Irodori-TTS は、使うモデル（v4.1-Small が既定。v4-Large 系は大きいので、ビデオメモリが 16 GB の GPU では ComfyUI と同時に動かせず、量子化版〔int8・int4・fp8〕を勧めます）をモデルマネージャーの「ローカル音声・口パク」で選びます。v4-Large 系は Gemma Terms of Use に同意するまで選べません。Irodori-TTS と同梱の ComfyUI は同時には動かしません（ComfyUI が生成中なら声は待たされ、止まっていれば ComfyUI のモデルをビデオメモリから降ろしてから起動します）。
- この PC で動かせないとき（macOS・NVIDIA の GPU が無い・ビデオメモリが足りない）と、未導入・重みが未取得のときは、理由と直し方が画面・チャット・MCP に同じ文で出ます。「ローカルが使えないときはクラウドに切り替える」（既定はオフ）をオンにすると、実行を始める前の検査で使えないと分かったときだけ、その実行の全体をクラウドで作ります（API 費用が出ます。キーが無ければ、キーの登録の案内が出ます）。オフのときは、クラウドを使わずに止まります。
- **未確認**: 実機での導入・起動、日本語の質（ElevenLabs・Sync Labs との聞き比べ）、生成にかかる時間は、まだ実機で確かめていません（[`spec/architecture/model-adapters-m3.md`](spec/architecture/model-adapters-m3.md) §14.10 の表）。

### ローカル LLM（llama.cpp）

LLM（企画・脚本・Shot 計画など）も、この PC のローカルモデルで動かせます（API キー不要・オフライン）。**Windows + NVIDIA の GPU** の PC では、モデルマネージャー（`/model-manager`）の「ローカル音声・口パク・LLM」の llama.cpp（[ggml-org/llama.cpp](https://github.com/ggml-org/llama.cpp)。MIT）から、`llama-server` と GGUF の重みを Nefos Video が取得して導入・起動・停止します（固定した URL と SHA-256 を確かめます。インストーラーには含まれません）。起動の引数は Nefos Video が決める固定の組み合わせだけで、利用者がコマンドラインを指定することはできません（`127.0.0.1` だけで待ち受け、起動のたびの合言葉つき）。

| 系統 | 純正 | 非検閲（abliterated。成人向け相当） | ライセンス |
|---|---|---|---|
| Gemma 4 12B（約 7 GiB。ComfyUI と同居しやすい。標準） | [google/gemma-4-12B-it](https://huggingface.co/google/gemma-4-12B-it) の GGUF（Q4_K_M） | [huihui-ai/Huihui-gemma-4-12B-it-abliterated](https://huggingface.co/huihui-ai/Huihui-gemma-4-12B-it-abliterated) の GGUF | Apache-2.0（商用可） |
| Qwen3.8-27B（IQ4_XS 14.36 GiB が標準、Q3_K_M 12.57 GiB が軽量版。16 GB の GPU でも ComfyUI とは同居できません） | [Qwen/Qwen3.8-27B](https://huggingface.co/Qwen/Qwen3.8-27B) の GGUF | [huihui-ai/Huihui-Qwen3.8-27B-abliterated](https://huggingface.co/huihui-ai/Huihui-Qwen3.8-27B-abliterated) の GGUF | Apache-2.0（商用可） |
| DeepSeek-R1-Distill-Qwen-14B（約 8.4 GiB。常に考える過程が出るので、Nefos Video が取り除いて読みます） | [deepseek-ai/DeepSeek-R1-Distill-Qwen-14B](https://huggingface.co/deepseek-ai/DeepSeek-R1-Distill-Qwen-14B) の GGUF | [huihui-ai/DeepSeek-R1-Distill-Qwen-14B-abliterated-v2](https://huggingface.co/huihui-ai/DeepSeek-R1-Distill-Qwen-14B-abliterated-v2) の GGUF | 純正は MIT（商用可）。**非検閲版は派生側にライセンスの表示が無く、商用不明**です |

- GGUF は [mradermacher](https://huggingface.co/mradermacher) が変換したもの（コミット固定。2026-11-03 に Hugging Face の API で確認。gated ではなく、利用規約への同意は要りません）。使うモデルは、モデルマネージャーの llama.cpp のカードの「使うモデルの選択」で 1 つ選びます（選んだものだけ取得します。非検閲のモデルには「成人向け相当」の注記が出ます）。
- モデルマネージャーの「ローカル LLM」で、llama.cpp を導入して「使うサーバー」に「この PC の llama.cpp」を選ぶと、導入した llama.cpp が自動でその LLM プロバイダー `local` になります（起動中はそのポートを自動で使います。モデルの id〔例 `gemma-4-12b-it`〕を「LLM の割り当て」の model に指定します）。Ollama・LM Studio など別のサーバーにも、同じページの「別のサーバーにつなぐ」でベース URL を指定して接続できます（設定の「ローカル LLM サーバー」のカードは、このページへのリンクです）。
- ComfyUI と同じ GPU で動かすときは、画像・動画を作る前に llama.cpp を止めて VRAM を空け、LLM を起動するときに ComfyUI が生成中なら待ちます（15 分使わないと llama-server がモデルを降ろします）。
- この PC で動かせないとき（macOS〔Apple Silicon は対応外〕・NVIDIA の GPU が無い・ビデオメモリが足りない）は、理由と代わりの案内（Ollama・LM Studio に接続する、またはクラウドの LLM）が出ます。
- **未確認**: 実機（Windows + NVIDIA）での導入・起動・推論、ComfyUI との同居、各モデルの質は、まだ確かめていません（[`spec/architecture/model-manager/local-runtime.md`](spec/architecture/model-manager/local-runtime.md) §17.7）。

### ローカル LLM（Ollama）

llama.cpp のほかに、モデルマネージャーの「ローカル LLM」から Ollama（[ollama/ollama](https://github.com/ollama/ollama)。MIT。固定版 v0.40.15）も導入・起動・停止できます（Windows。NVIDIA の GPU・Intel の GPU・GPU なしで導入できます。AMD の GPU だけの PC は、別のサーバーにつなぎます）。公式の GitHub リリースの zip を、固定した SHA-256 を確かめて取得します（`localai\ollama` に展開。`127.0.0.1` だけで待ち受け、Ollama のクラウド機能は無効にします）。

- モデルは、同じページの「Ollama のモデル」から、次の 6 つだけを Ollama 自身で取得します（純正の `gemma4:12b`・`qwen3.8:27b`・`deepseek-r1:14b` と、Huihui の非検閲〔abliterated。成人向け相当〕の `huihui_ai/gemma-4-abliterated:12b`・`huihui_ai/qwen3.8-abliterated:27b`・`huihui_ai/deepseek-r1-abliterated:14b`。DeepSeek の非検閲は商用可否が不明です。cloud のモデルや、一覧にない名前は取得できません）。

| モデル（Ollama のタグ） | 取得量 | 出典 | ライセンス |
|---|---|---|---|
| Gemma 4 12B（`gemma4:12b`） | 約 7.5 GiB | [ollama.com/library/gemma4](https://ollama.com/library/gemma4) | Apache-2.0（商用可） |
| Qwen3.8 27B（`qwen3.8:27b`） | 約 16.5 GiB | [ollama.com/library/qwen3.8](https://ollama.com/library/qwen3.8) | Apache-2.0（商用可） |
| DeepSeek-R1 14B（`deepseek-r1:14b`） | 約 8.4 GiB | [ollama.com/library/deepseek-r1](https://ollama.com/library/deepseek-r1) | MIT（商用可） |

- Ollama のタグは書き換えられるため、取得する内容は固定できません（llama.cpp の GGUF はコミットと SHA-256 を固定します）。取得のあとで、Ollama が書いた重みの層の SHA-256 を、確認した時点の記録と比べ、違えば「上流で更新されています」と知らせます（そのまま使えます）。
- 「使うサーバー」に「この PC の Ollama」を選ぶと、取得したモデルを「LLM の割り当て」の model に指定できます。LLM の割り当てが使っているモデルは削除できません。
- **Ollama には認証がありません。** 信用できないソフトを同じ PC で動かさないでください（待ち受けは `127.0.0.1` だけです）。
- **未確認**: 実機での Ollama の起動・モデルの取得（`/api/pull`）・`USERPROFILE` の付け替えと `server.json`（クラウド機能の無効化）の効き・VRAM（ComfyUI との同居）は、まだ確かめていません（[`spec/architecture/model-manager/local-runtime.md`](spec/architecture/model-manager/local-runtime.md) §19）。

## Windows でインストールする

[GitHub Releases](https://github.com/ousiassllc/mam/releases) の最新版から、次のどちらかをダウンロードします（Windows 10 / 11、x64）。

| ファイル | 内容 |
|---|---|
| `mam-<version>-windows-amd64-setup.exe` | インストーラー。Start メニューとデスクトップにショートカットを作ります。アンインストールは「設定 > アプリ」から行います |
| `mam-<version>-windows-amd64.exe` | ポータブル版。インストール不要で、置いた場所からそのまま起動できます |

インストーラーはユーザー単位のインストールです。`%LocalAppData%\Programs\MAM` に入れるため、管理者権限の確認（UAC）は出ません。WebView2 ランタイムが無い Windows 10 では、インストール中にダウンロードします（インターネット接続が必要）。ポータブル版も WebView2 ランタイムを使います（Windows 11 と最近の Windows 10 には入っています）。

AI Video Judge の顔の一致度（Face Identity Similarity）を数値で出すための ONNX Runtime の DLL（`onnxruntime.dll`、MIT）は、インストーラーが `mam.exe` の隣に置きます（実行時のダウンロードはしません）。顔検出・埋め込みのモデル（約 39 MB）は同梱しないので、モデルマネージャー（`/model-manager`）の「顔チェック用モデル」のボタンで `%AppData%\mam\models` に導入してください（導入後の再起動は要りません。`scripts/fetch-face-models.sh`〔Git Bash など〕で取得することもできます）。**ポータブル版は DLL を含みません**。bash は要らず、次の手順で入れます。Microsoft の公式 NuGet パッケージ [Microsoft.ML.OnnxRuntime 1.23.2](https://www.nuget.org/packages/Microsoft.ML.OnnxRuntime/1.23.2)（ページ右の「Download package」。約 123 MB の `.nupkg`）をダウンロードし、拡張子を `.zip` に変えて開き、`runtimes\win-x64\native` フォルダの `onnxruntime.dll` を `mam.exe` と同じフォルダへコピーします（再起動は要りません。次の単発生成から数値で測れます。別の場所に置くときは起動オプション `--onnxruntime-lib` で指します。Git Bash などがあれば `scripts/fetch-onnxruntime.sh <DIR>` で、インストーラーと同じ固定した版を SHA-256 を検証して取得することもできます）。DLL かモデルが無いときは、定性評価だけで判定し、その理由は起動ログの警告と、単発生成の結果・MCP に出ます。

インストーラー版は自動で更新されます。起動時と 6 時間ごとに、この [GitHub Releases](https://github.com/ousiassllc/mam/releases) に新しい版が無いか確認し、見つかるとダウンロードして検証し（SHA-256 と、リリースに添えた ed25519 署名 `checksums.txt.sig`）、アプリを終了してインストーラーを静かに実行し、更新後に自動で起動し直します。この ed25519 署名は更新の改ざんを検出するためのもので、Authenticode のコード署名ではありません（下の SmartScreen の警告は出ます）。ポータブル版も同じように更新を確認し、新しい版が見つかると、ユーザー単位のインストール版に切り替わります（ポータブルの exe 自体は書き換えません）。v0.1.0・v0.1.1 は自動更新を持たず、チェックサムも署名も付いていないので、自動では更新されません。署名付きの最初のリリースを手動でインストールしてください（以後は自動で更新されます）。v0.1.x の管理者権限のインストール（`C:\Program Files\MAM`）は自動更新に移行しません。「設定 > アプリ」からアンインストールしてから、新しいインストーラーを入れてください。

起動するとウィンドウが開きます。ウィンドウを閉じるとアプリ全体が終了します。すでに起動中のときは、新しいウィンドウは開かず、先のウィンドウが前面に出ます。

プロジェクト・設定・生成物は `%AppData%\mam` に保存します。アンインストールしても消えません。外部モデルの API キーは、プロジェクト一覧の「設定」カードから登録します（OS のセキュアストレージに保存され、`%AppData%\mam` には書きません）。

### SmartScreen の警告が出たとき

配布物には Authenticode のコード署名をしていないため、初めて実行すると Windows SmartScreen が「Windows によって PC が保護されました」と警告することがあります。

1. 警告の画面で「詳細情報」をクリックします
2. 「実行」をクリックします

ダウンロードしたファイルが Releases のものか不安なときは、実行前にファイルを右クリックして「プロパティ」を開き、全般タブ下部の「許可する」にチェックを入れて「OK」を押しても、警告は出なくなります。

### ChatGPT でログインすると「あなたの組織では、このアプリによるアクセスが許可されていません」と出るとき

ChatGPT Business / Enterprise / Edu のワークスペースアカウントでは、「Sign in with ChatGPT」で他のアプリからプランを使えません（OpenAI の仕様で、プランを使えるのは個人の Go / Plus / Pro だけです）。組織の Admin Console の「外部アクセス」にも、これを許可する設定はありません。

1. 設定画面の「ChatGPT でログイン」で、方式を「Codex 経由」に切り替えます
2. 初回は Codex の実行ファイルをダウンロードします（約 80〜90 MB。Windows 版は `mam.exe` と同じ場所の `codex` フォルダに、macOS 版（Apple Silicon）はデータディレクトリ（既定は `~/Library/Application Support/mam`。`--data-dir` や `MAM_DATA_DIR` で変えたときはそこ）の `codex` フォルダに置きます。`MAM.app` の中には置かないので、自動更新で消えません。Windows 版と macOS 版だけです。ほかの環境では自分で入れた `codex` のパスを指定します）
3. 「ブラウザでログイン」か「デバイスコードでログイン」で、組織のアカウントにログインします
4. 「LLM の割り当て」で、使う Agent のプロバイダーを `chatgpt-codex` にします

使うには、ワークスペースの所有者が「Codex をローカルで使う」権限（Codex Local）をメンバーに許可している必要があります。デバイスコードでログインするには、デバイスコードのログインも許可されている必要があります。この方式はワークスペースの Codex の利用上限を使います。また、ローカル・オープンソースでの利用のためのもので、Nefos Video をサーバーで動かして他の人に提供する用途には使えません。テキスト生成だけで、画像・動画・音声の生成には使いません。

Codex のログイン情報は、Nefos Video 専用の `CODEX_HOME`（Windows は `%AppData%\mam\codex-home`、macOS は `~/Library/Application Support/mam/codex-home`。あなたの `~/.codex` とは混ざりません）と、OS の資格情報の保管庫（Windows の資格情報マネージャー、macOS のキーチェーン）に Codex が保存します。Nefos Video は読みません。アンインストールしても、`%AppData%\mam` と資格情報マネージャーの項目は残る場合があります（アンインストールの動作は Windows 実機では未確認です）。アンインストールの前に、設定画面で「ログアウト」（「取得した Codex 本体と Nefos Video 専用の CODEX_HOME も削除する」にチェック）をしてください。

### ffmpeg を入れる

ffmpeg は同梱していません。無くても起動はできますが、Judge（品質判定）、動画のプレビュー、部分採用の合成、Export は ffmpeg と ffprobe を使うので、使うなら入れてください。**Nefos Video がボタン 1 つでダウンロードして入れられます**。

1. Nefos Video のモデルマネージャーの「付随ソフト」（初回ガイドの「ffmpeg の確認」でも同じです）で「ffmpeg をダウンロードして入れる」を押します。約 110 MB（展開後は約 200 MB）を、配布元の [gyan.dev](https://www.gyan.dev/ffmpeg/builds/) のビルド（GitHub Releases の固定の版。Nefos Video が決めた SHA-256 と一致したものだけを使い、一致しなければ削除します）から取得し、`mam.exe` と同じ場所の `ffmpeg` フォルダに置きます（アンインストールで消えます）。ボタンを押したときだけ通信し、自動の更新確認はしません。ライセンスは GPL v3 です（ソースは配布元にあります。[`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md) も見てください）
2. 「ffmpeg と ffprobe を入れました。すぐに使えます」と出たら、そのまま使えます（Nefos Video の再起動は要りません）
3. 確認: モデルマネージャーの「付随ソフト」の ffmpeg に「使えます」と場所が出れば使えます

自分で入れたい人は、これまでどおりにできます。PowerShell で `winget install Gyan.FFmpeg` を実行する（または [ffmpeg.org](https://ffmpeg.org/download.html) から Windows ビルドを展開して、`ffmpeg.exe` と `ffprobe.exe` があるフォルダを環境変数 `PATH` に追加する）か、設定画面の「ffmpeg」でパスを指定します。**自分で入れた ffmpeg（設定したパス・`PATH`）は、Nefos Video がダウンロードしたものより優先して使います。** Nefos Video がダウンロードしたものは、ほかに見つからないときに使います。

## macOS（Apple Silicon）でインストールする

[GitHub Releases](https://github.com/ousiassllc/mam/releases) の最新版から `mam-<version>-darwin-arm64.dmg` をダウンロードします（macOS 12 以降、Apple Silicon（M1 以降）だけ。Intel Mac 用はありません）。

1. dmg を開き、`MAM.app` を `/Applications` にドラッグします。**`/Applications` に置いてください**（ディスクイメージの中や「ダウンロード」フォルダのままでは、自動更新が働きません）
2. 初回だけ、Gatekeeper が止めます。Nefos Video は Apple の Developer ID による署名・公証をしていないためです。`/Applications` の `MAM.app` を**右クリック（control + クリック）→「開く」**を選び、確認のダイアログで「開く」を押します（2 回目以降は普通に開けます）。macOS 15 以降で「開く」が出ないときは、いったん開こうとしてから「システム設定 > プライバシーとセキュリティ」の「このまま開く」を押します
3. ターミナルで済ませるときは、隔離属性を外します: `xattr -dr com.apple.quarantine /Applications/MAM.app`

起動するとウィンドウが開き、ウィンドウを閉じるとアプリ全体が終了します。プロジェクト・設定・生成物は `~/Library/Application Support/mam` に保存します（アプリを消しても残ります）。

自動更新は Windows 版と同じです（起動時と 6 時間ごとに確認し、SHA-256 と ed25519 署名を検証し、作業中でないときにアプリを終了して `MAM.app` を入れ替え、新しい版で起動し直します）。`/Applications` など自分が書き込めるフォルダにある `MAM.app` だけが更新されます。

同梱の ComfyUI エンジンは、Apple Silicon の Mac（macOS 14 以降）で導入・起動できます（MPS での生成は実機で確かめていません）。Intel の Mac や macOS 13 以前では、別に動かしている ComfyUI の URL を設定すれば使えます。

macOS 版でまだ使えないもの:

- **ローカルの声（GPT-SoVITS・Irodori-TTS）とローカルの口パク（MuseTalk 1.5）**。Nefos Video が自動で導入するのは Windows + NVIDIA の GPU の組み合わせだけです。macOS では、声（GPT-SoVITS・Irodori-TTS）は公式が macOS の MPS / CPU での推論に対応しているものの Nefos Video は自動導入せず（GPT-SoVITS は、Apple Silicon 向けの部品だけでは起動に必須の `pyopenjtalk`・`jieba_fast`・`jieba` が揃わないためです。公式のソース配布（[pyopenjtalk](https://pypi.org/project/pyopenjtalk/0.4.1/)・[jieba_fast](https://pypi.org/project/jieba_fast/0.53/)・[jieba](https://pypi.org/project/jieba/0.42.1/)。いずれも MIT。`pyopenjtalk` の同梱物は BSD 形式と CC BY 3.0）から wheel を自前ビルドする方式を準備中で、まだ配布も自動導入もしていません。[仕様](spec/architecture/model-manager/local-runtime.md) §16.2）、口パクは公式の PyTorch 版が macOS（Apple Silicon）の GPU に対応していません（第三者の MLX 版 `mlx-community/MuseTalk-1.5-q4`（MIT）は、顔の検出・貼り戻しを含む起動できるサーバーが無いため、Nefos Video の対象外です）。どちらも実機の Mac では確かめていません（調べた内容は `spec/architecture/model-manager/local-runtime.md` §16）。設定の「音声・口パク」では、macOS だとローカルを選べず、その理由が出ます。**クラウドの ElevenLabs（声）と Sync Labs（口パク）は macOS でもそのまま使えます**（設定の「API キーとログイン」で `elevenlabs`・`synclabs` のキーを登録します。何も選ばないときの既定はクラウドです）。
  - **声の学習（fine-tune。GPT-SoVITS のみ・Windows + NVIDIA）**: 登場人物の参照音声の欄の下で、書き起こしつきの録音（合計 1〜30 分）から声を学習し、その登場人物の声の合成に使えます。数十分かかり、学習中は GPU を使います。声のコピーには声の持ち主本人の同意が必要です（実在の人の声を同意なしに学習したり、なりすましに使ったりしないでください）。学習した声は書き出し（プロジェクトバンドル）には入りません。実物の GPU・重みでの動作は未確認です（[仕様](spec/architecture/model-manager/local-runtime.md) §18）。

ffmpeg は同梱していません（次の節）。

### macOS で ffmpeg を入れる

ffmpeg は同梱していません。無くても起動はできますが、Judge（品質判定）、動画のプレビュー、部分採用の合成、Export は ffmpeg と ffprobe を使うので、使うなら入れてください。**Nefos Video がボタン 1 つでダウンロードして入れられます**（Apple Silicon のみ）。

1. Nefos Video のモデルマネージャーの「付随ソフト」（初回ガイドの「ffmpeg の確認」でも同じです）で「ffmpeg をダウンロードして入れる」を押します。約 54 MB（展開後は約 126 MB）を、配布元の [martin-riedl.de](https://ffmpeg.martin-riedl.de/) のビルド（Developer ID で署名された固定の版。Nefos Video が決めた SHA-256 と一致したものだけを使い、一致しなければ削除します）から取得し、データディレクトリ（既定は `~/Library/Application Support/mam`。`--data-dir` や `MAM_DATA_DIR` で変えたときはそこ）の `ffmpeg` フォルダに置きます（`MAM.app` の中には置かないので、自動更新で消えません）。ボタンを押したときだけ通信し、自動の更新確認はしません。ライセンスは GPL v3 です（ソースは配布元にあります。[`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md) も見てください）
2. 「ffmpeg と ffprobe を入れました。すぐに使えます」と出たら、そのまま使えます（Nefos Video の再起動は要りません）
3. 確認: モデルマネージャーの「付随ソフト」の ffmpeg に「使えます」と場所が出れば使えます

自分で入れたい人は、ターミナルで `brew install ffmpeg` を実行します（[Homebrew](https://brew.sh) が無いときは先に入れます。ffprobe も一緒に入ります）。Finder や Dock から起動した Nefos Video は、ターミナルの `PATH` を引き継ぎません。そのため Nefos Video は `PATH` に加えて、Homebrew の既定の場所（Apple Silicon は `/opt/homebrew/bin`、Intel は `/usr/local/bin`）も探します。ほかの場所（MacPorts など）に入れたときは、設定画面の「ffmpeg」で ffmpeg と ffprobe のパスを指定してください。ログインシェルの `PATH` は読みません。**自分で入れた ffmpeg は、Nefos Video がダウンロードしたものより優先して使います。**

## Linux、ブラウザで使う

Linux、および Windows・macOS でもブラウザで使いたいときは、ソースからビルドします（Go と Node.js 24 が要ります）。

```sh
make tools    # templ・air・golangci-lint・linterly・govulncheck と npm 依存を入れる
make build    # bin/mam を作る
bin/mam       # サーバーを起動して既定ブラウザを開く
```

`bin/mam --help` で `--data-dir`・`--port`・`--no-browser` などの設定を表示します（それぞれ `MAM_DATA_DIR` などの環境変数でも指定できます）。`make build-all` は Windows / macOS / Linux × amd64 / arm64 の 6 構成を `bin/` に作ります（これはブラウザ版のサーバーで、ネイティブウィンドウ版ではありません）。

## 開発

```sh
make dev          # air + templ --watch + esbuild/tailwind --watch
make test         # Go・front-end・スクリプトのテスト
make stress PKG=./backend/internal/router RUN=TestX COUNT=200   # Go のテストを -race で繰り返す（負荷テストの入口。JOBS 既定 2・上限 4。CPUS=0 で CPU を絞る）
make lint         # golangci-lint・tsc・Biome lint
make lint-lines   # 行数上限の超過が .linterly-baseline より悪化していないか
make vuln         # govulncheck: 到達できる既知の脆弱性（標準ライブラリ・依存）が無いか（Linux と Windows の両ターゲット）
make fmt          # 整形（Go・templ・TypeScript）
```

`make stress` は、たまにだけ落ちるテスト（flake）を追うときに、1 つのテストバイナリを `-race` で何度も回します（`scripts/stress-test.sh`）。`PKG`（対象パッケージ）は必須で、`RUN`（`go test -run` の正規表現）・`COUNT`（合計の実行回数。既定 20）・`JOBS`（同時に動かすプロセス数。**既定 2・上限 4**。上限を超える指定は丸めずにエラーにします）・`CPUS`（`taskset -c` で固定する CPU。`0` など。プロセスを増やさず CPU を絞って負荷を再現します）を指定できます。共有のホストを重くしないため、プロセス数は上限までです。

macOS 版（Apple Silicon・署名なし）は、Apple Silicon の Mac で `scripts/package-macos.sh <version>`（`X.Y.Z`）で作ります（Xcode コマンドラインツール・Go・Node.js が要り、`bin/mam-<version>-darwin-arm64.dmg` ができます。リリースでは GitHub-hosted の `macos-latest`（Apple Silicon の Mac）が作ります）。

Windows 版（Wails ウィンドウ + ユーザー単位の NSIS インストーラー）は `scripts/package-windows.sh <version>`（`X.Y.Z`）で作ります。`wails3`（`go.mod` の `github.com/wailsapp/wails/v3` と同じ版）と NSIS（`makensis`）と `jq` が要ります。環境変数 `RELEASE_SIGNING_PUBLIC_KEY`（更新の署名検証用の公開鍵。base64）を渡すとバイナリに埋め込みます（空なら警告して埋め込まず、アプリは署名検証を省きます）。リリースは、`main` への push で CI が成功すると GitHub Actions（`.github/workflows/release.yml`）が最新タグの patch を 1 つ上げた版で自動で作ります。Windows のインストーラーと macOS の dmg の `checksums.txt` に署名（シークレット `RELEASE_SIGNING_KEY`）して、このリポジトリの Releases に載せます（`GITHUB_TOKEN` だけを使います。アプリの自動更新もこの Releases を確認します）。Authenticode のコード署名と、Apple の Developer ID 署名・公証はしません。minor・major を上げるときだけ `v<version>` タグを手で push します。詳しくは [`spec/architecture/desktop.md`](spec/architecture/desktop.md) と [`spec/environment/setup.md`](spec/environment/setup.md) を参照してください。

## ライセンス

Nefos Video は [GNU Affero General Public License v3.0](LICENSE)（AGPL-3.0）で公開しています。Copyright (C) 2026 Ousiass合同会社。改変した Nefos Video をネットワーク越しに利用させるときも、その利用者にソースコードを提供する義務があります（AGPL-3.0 第 13 条）。

Windows 版が使うサードパーティのソフトウェアのライセンス表記は [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md) にあります。インストーラーは `LICENSE` とこのファイル（同梱する ONNX Runtime の MIT ライセンスと Microsoft の第三者の通知を含みます）をインストール先に置きます。同じ内容は、Nefos Video の設定画面の「第三者のライセンス」からも読めます（このファイルをバイナリに埋め込んで、項目ごとに出します）。`go.mod` や `static/package-lock.json` の依存を変えたら、`scripts/third-party-notices.sh` で作り直します。画面のアイコンは [Lucide](https://lucide.dev)（ISC。Feather 由来のものは MIT）の SVG をソースにコピーしたもので、取り込んだ版のライセンス文は [`backend/internal/web/atoms/icons/LICENSE`](backend/internal/web/atoms/icons/LICENSE) にあり、`THIRD_PARTY_NOTICES.md` にも載ります。
