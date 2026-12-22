# 非機能要件

`spec/overview.md` のスコープ（ローカル起動型 Web アプリ、シングルユーザー前提。Windows 版は Wails ウィンドウで同じサーバーを開く）に基づく非機能要件。

## 1. 実行環境 / 互換性

| 項目 | 要件 |
|------|------|
| OS | Windows 10 以降 / macOS 12 以降 / Ubuntu 22.04 以降（Go バイナリの対応OS） |
| ブラウザ | 各ブラウザ（Chrome/Edge/Firefox/Safari）の安定版最新2バージョンをサポート対象とする。HALT の HTMX + Lit（ES2022, Custom Elements v1。Lit コンポーネントは Shadow DOM を使わず Light DOM に描画する）が動作すること。Windows の Wails ウィンドウ版は WebView2（Evergreen。Chromium 系で Edge と同じエンジン）で表示し、同じ要件を満たすこと |
| アーキテクチャ | x64 / arm64。`make build-all`（`scripts/build.sh --all`）が Windows・macOS・Linux × x64・arm64 の 6 構成のブラウザ版を `bin/mam-<os>-<arch>[.exe]` に生成する（単一バイナリは `make build`）。顔同一性の定量評価（Face Identity Similarity）は、Windows のインストーラーが ONNX Runtime の DLL を同梱するので、モデルを置けば Windows でも動く（ポータブル版と macOS / Linux は DLL を自分で用意する。DLL かモデルが無いときは AI Video Judge が定性評価にフォールバックする）。実行時にダウンロードはしない |
| 配布 | GitHub Releases に Windows x64 と macOS（Apple Silicon・arm64）の成果物を載せる。Windows x64: ① NSIS インストーラー exe（`mam-<version>-windows-amd64-setup.exe`。ユーザー単位のインストールで管理者権限は要らない。`$LOCALAPPDATA\Programs\MAM`）、② Wails ウィンドウ版のポータブル `mam.exe`（`mam-<version>-windows-amd64.exe`）、macOS: ③ ディスクイメージ（`mam-<version>-darwin-arm64.dmg`。`MAM.app` を入れる。Apple の署名・公証なし）。共通: ④⑤ 自動更新が検証する `checksums.txt`（2 つのインストーラー（setup exe と dmg）の SHA-256）と `checksums.txt.sig`（その ed25519 署名）。この 5 ファイルは Nefos Video 自身のリポジトリ `ousiassllc/mam` の Releases に載せ、アプリもそこを見て更新を確認する（別のリポジトリへは載せない。リポジトリが非公開の間は、アプリから見える Release は無く「リリースなし」になる）。GitHub Actions（`.github/workflows/release.yml`）が自動で作る（`main` の CI 成功後、または `v*` タグの push）。Authenticode のコード署名と、Apple の Developer ID 署名・公証はしない（Windows は SmartScreen の警告、macOS は Gatekeeper の確認が出る。README とリリースノートに手順を書く）。macOS の Intel 版・ユニバーサル版、Linux・Windows arm64 の成果物は載せない。macOS 版は GitHub-hosted の `macos-latest`（Apple Silicon）でビルドする（`spec/environment/setup.md`）。インストーラーは WebView2 ブートストラッパーを含み、WebView2 が無い Windows 10 では取得して入れる（インターネット接続が必要。ポータブル版は含まないため、WebView2 が無い環境ではインストーラー版を使う）。ffmpeg は同梱せず（実行時に任意）、アプリ内のボタンで固定した版をダウンロードして入れられる（Windows x64・macOS arm64。利用者が押したときだけ通信し、SHA-256 を確かめる。[ffmpeg-download.md](../architecture/ffmpeg-download.md)）。自分で入れた ffmpeg（`PATH`・macOS は Homebrew の場所・設定画面で指定したパス）も使え、探す順は設定したパス ＞ `PATH` ＞ Homebrew の場所 ＞ ダウンロードして入れたもの（[ffmpeg-lookup.md](../architecture/ffmpeg-lookup.md)）。README とインストーラー完了画面でこの 2 つの入れ方を案内する。アンインストールではデータディレクトリ（既定: `%AppData%\mam`）を削除しない。配布物と署名の詳細は `spec/environment/setup.md` の「自動更新の配布物と署名」。ライセンスは AGPL-3.0（リポジトリ直下の `LICENSE`）で、サードパーティのライセンス表記は `THIRD_PARTY_NOTICES.md`（`scripts/third-party-notices.sh` が生成）にある。インストーラーは `LICENSE` とこのファイルをインストール先に置く |
| ネットワーク | 外部生成モデル API 呼び出しにはインターネット接続が必須。ブラウザ／Wails ウィンドウ（WebView） ↔ バックエンド通信はローカルループバック（127.0.0.1）のみで完結し、オフラインでも UI 操作・既存プロジェクト閲覧は可能。例外はインストール時の WebView2 ブートストラッパーの取得と、Windows 版の自動更新の確認・取得（Nefos Video 自身のリポジトリ `ousiassllc/mam` の Releases。オフラインなら更新しないだけで、他の操作に影響しない）のみ |

## 2. 性能

| 項目 | 要件 |
|------|------|
| UI 応答性 | HTMX フラグメント swap のループバック往復（サーバー処理時間）は 100ms 以内を目標（DB問い合わせのみのアクション） |
| 生成ジョブの非同期性 | 画像/動画生成・Judge・Repair はすべてバックグラウンドジョブとして実行し、UI スレッド（HTTPリクエスト処理）をブロックしない。ジョブ（生成・Judge・Repair・AUTO パイプラインの `plan`）を同時に実行するワーカーは 4 本で、これを超えたジョブは `queued` のまま順番を待つ |
| 進捗通知 | 生成中の Take/Shot の進捗は WebSocket 経由でリアルタイムに UI へ反映する（ポーリング禁止） |
| プレビュー再生 | 1080p 動画のプレビュー再生はコマ落ちなく再生できること。4K アセットはサムネイル/プロキシ生成で代替表示を許容する。プロキシを作れなかったとき（ffmpeg が無い・失敗・上限時間切れ）は原本で代替し（コマ落ちしうる）、失敗は 10 分間覚えて再試行しない。変換はクライアントの切断では止めず、同じファイルにつき 1 回だけ走る |
| 起動時間 | プロジェクトを開いた際の Chat Workspace（`GET /projects/:id`）の初期表示は 3 秒以内（ローカル SQLite 読み込みのみの場合）。テスト（`TestWorkspace_InitialDisplayOfALongThreadIsFast`）は、CPU 時間（3 秒。負荷で伸びない）と時計（3 秒に、そのときのマシンの飢餓倍率〔`testenv.Starvation()`。空いていれば 1〕を掛けたもの。ロックや I/O の待ちは許さない）の両方で確かめる |

## 3. 可用性 / 復旧性

| 項目 | 要件 |
|------|------|
| SLA | 単一ユーザー・ローカル実行のためサーバー稼働率 SLA は定義しない |
| クラッシュ復旧 | アプリ異常終了後の再起動時、実行中だった生成ジョブのステータスを検出し、未完了ジョブを再開または安全に失敗として扱う（中途半端な Take/State を残さない） |
| 自動更新 | Windows 版は新しいリリースを自分で確認し（起動の 1 分後と 6 時間ごと）、検証したインストーラーで入れ替える。**作業中は再起動しない**: 実行中・待機中のジョブ、編集の工程・AUTO の連鎖、動いている ffmpeg のいずれかがあれば更新を待ち、取得の直後にも確かめ直す（`spec/architecture/desktop.md` §6.2）。更新は SHA-256 と ed25519 署名の両方が通らなければ入れない |
| オートセーブ | Shot/Take/World State の変更は都度 SQLite にコミットする（明示的な保存操作を必須としない） |
| 外部プロセスのハング | ffmpeg / ffprobe は上限時間付きで実行し、超えたら強制終了して失敗（`media.ErrTimeout`）にする。ハングしたプロセスがジョブワーカー・プレビューのロック・リクエストを握り続けないための安全策。上限は固定値で設定画面からは変えられない: プローブ 30 秒、ラウドネス測定 10 分、エンコード・デコードは 2 分 + 5 秒 × 素材の秒数（長い素材ほど長く待つ）。強制終了後も出力パイプは 5 秒で閉じる。呼び出し側のキャンセルは上限超過とは区別する（`ctx.Err()`）。生成ジョブでは `generation.FailureReason` が「動画・音声の処理（ffmpeg）が制限時間を超えました」と利用者へ通知する |
| サーバーの時間制約 | HTTP サーバー（`app/http.go` の `runHTTP`）の時間は固定値で設定画面からは変えられない: リクエストヘッダーの読み取り 10 秒、アップロード以外のリクエスト本文の読み取り 5 分、Keep-Alive の待機 2 分。書き込み（応答）には上限を付けない（動画などのメディアは配信に何分かかっても時間では切らない）。アップロード（`readMultipart` を呼ぶルート。`POST /projects/import` の 8 GB など）は全体の所要時間に上限が無く、読み取りが 1 分間止まったとき（無通信）だけ打ち切る。遅い回線・ディスクでも、データが流れ続ける限り 8 GB のバンドルを取り込める。打ち切られると読み取りエラーで、途中で切断されたときと同じ 400「送信内容の形式が正しくありません」（`spec/api/endpoints.md` §0） |
| データ整合性 | SQLite は WAL モードで運用し、Orchestrator からの書き込みはシングルライター（内部キューでシリアライズ）とする。生成物ファイル（動画/画像）の書き込みは一時ファイル→リネームによるアトミック書き込みとする |

## 4. スケーラビリティ

| 項目 | 要件 |
|------|------|
| プロジェクト規模 | 1プロジェクトあたり Scene/Shot/Take 数百件、Take あたり複数バージョンのファイル資産を保持していても、一覧表示の初期表示が 2 秒以内、検索結果表示が 1 秒以内で返ること（一覧・チャット履歴はページングせず全件を 1 回の問い合わせで取得して描画し、画像・動画のサムネイルだけを `loading="lazy"` で遅延読み込みする。ローカルの SQLite では、job を持つ進捗カード 1,000 件のチャット履歴の取得・整形が約 16 ms、Project 一覧が 1 ms 未満であり、この規模では全件描画で目標を満たす。N+1 クエリを避けるため、履歴の整形は job・返信先・添付を一括取得する） |
| ディスク容量 | 生成前に空き容量を見積もり、不足時は警告してから生成を開始する。見積もりは Take 1 秒あたり 2 MiB（約 16 Mbit/s の概算）× Take 数 × Shot の長さで、空きがそれ未満なら Shot ごとにチャットへ警告する（実際の動画がこれより大きい・小さいときは警告に誤差が出る）。不要 Take のアーカイブ/削除機能を提供する。Take のプロキシ・サムネイルと Rough Cut のプレビューは `assets/.previews` に必要になった時点で作るキャッシュで、Take のアーカイブで当該 Take の分を削除し、合計が 4 GiB を超えたら最後に使われた（再生・要求された）のが古いものから削除する（LRU。作ってから古いものではない）。Storage 画面に合計サイズを表示する。強制終了で残った変換の一時ファイル（`assets/.previews/.<名前>.ffmpeg.tmp`）は起動時に削除する |
| 同時実行 | 同一プロジェクト内で複数 Shot の並列生成（Prompt Candidate Generation の Quality Mode 等）を許容する。外部モデル API のレート制限に応じて同時実行数を Model Adapter 側で制御する |
| マルチプロジェクト | 複数プロジェクトの並行オープンはサポートしない（M1〜M2）。将来的な複数プロジェクト同時操作は本要件の対象外とする |

## 5. セキュリティ

| 項目 | 要件 |
|------|------|
| ローカルサーバー公開範囲 | Go バックエンド（Gin/Huma）は `127.0.0.1` のみにバインドし、外部ネットワークからアクセス不可とする（MCP サーバーだけは別の行の規則で、設定により tailnet の IP にも待ち受ける。画面と `/api/v1` は常に `127.0.0.1`） |
| MCP サーバーの公開 | MCP サーバー（`spec/architecture/mcp.md`）は画面のサーバーとは**別のリスナー**で、パスは `/mcp` と `/mcp-files/` だけ。既定は `127.0.0.1`。待ち受け先は設定（`mcp.json`）で変えられるが、**このマシンのインターフェースにある IP で、ループバックか tailnet（`100.64.0.0/10`）のものだけ**を許し、`0.0.0.0`・LAN・グローバルのアドレス・ホスト名は拒否する。どの待ち受け先でも全リクエストにベアラートークンが要り、ないもの・未知・失効済みは 401（セッションを作らない）。トークンは設定画面で複数発行・個別失効でき、DB には SHA-256 だけを保存して値は発行時に一度しか見せない。`Origin` がリクエストの `Host` と違うものは 403（DNS リバインディング対策）。ファイルの受け渡しは 15 分・単一リソース・方向つき（アップロードは 1 回限り）のメモリ上のチケットで、発行したトークンの失効で無効になる。API キーの値は MCP からも返さない（設定済みかと末尾 4 文字まで） |
| API キー管理 | 外部生成モデル API のキーは OS のセキュアストレージ（Windows Credential Manager / macOS Keychain / Linux Secret Service）に保存し、平文設定ファイルに書かない。キーは Project に属さないので、全体の設定画面（`/settings`、プロジェクト一覧から開く）で登録する |
| ChatGPT ログインのトークン | 「ChatGPT でログイン」のアクセス・リフレッシュ・ID トークンは OS のセキュアストレージに項目ごとの別エントリで保存する（Windows の 1 件 2560 バイトを超える項目は断片に分けて保存。1 つの JSON にしない）。データディレクトリ・設定ファイル・ログ・画面・API・MCP の応答・エラーに値を出さず、`service.CredentialProviders`（キー画面）にも載せない。更新は期限の 5 分前から、同一プロセスは排他、プロセス間はブロックするロックファイル（`os.UserConfigDir()/mam/.auth-refresh.lock`）で直列にし、ネットワーク・5xx の失敗ではトークンを消さず、拒否されたとき（`invalid_grant` など）は「再ログインが必要」と表示する。ログアウトは失効を要求してから、失効を確認できなくてもローカルのトークンを消す。非公式の画像生成（`chatgpt.com/backend-api/codex`）は既定 OFF で、OFF のあいだは呼ばず、ON にするときにリスクを確認する（`architecture/chatgpt-signin.md`） |
| Codex 経由のログイン（Codex の app-server） | Codex のトークンは **Nefos Video は読まない・保存しない・ログや応答に出さない**（プロトコルの型にトークンの項目を持たず、`account/read` は更新を頼まず、ログインは app-server が自分でブラウザ／デバイスコードで行う。`chatgptAuthTokens` と `CODEX_ACCESS_TOKEN` は使わない）。Codex は Nefos Video 専用の `CODEX_HOME`（データディレクトリの `codex-home`）で動かし、利用者の `~/.codex` や環境の `CODEX_HOME`・`OPENAI_API_KEY`・`CODEX_API_KEY` は子プロセスに渡さない。保存先は OS の資格情報ストア（`cli_auth_credentials_store=keyring`。使えなければ `auto`）。エンジンは公式の GitHub リリースの固定した版を SHA-256 とサイズで検証して取得し、`mam.exe` と同じ場所の `codex` ディレクトリに置く。子プロセスは Codex の道具（シェル・ファイル編集・Web 検索など）を切り、すべてのサーバーからの承認要求を拒否する。ローカル・オープンソースでの利用に限る（商用・ホスティングは不可） |
| CSRF | ループバック限定であっても HALT 標準の CSRF トークン付与（meta タグ + 全リクエストへの付与）は維持する |
| コンテンツセキュリティ | 全応答に `Content-Security-Policy`（スクリプトは自前の `/static/app.js` のみ、フレーム埋め込み禁止）と `X-Content-Type-Options: nosniff` を付け、htmx・Lit が「他のスクリプトを実行しない」前提をブラウザ側でも強制する（詳細は `architecture/overview.md` §6） |
| 入力検証 | ユーザーアップロード画像/参照動画/音声は、サービス層（`service/upload.go`）で拡張子・ファイル内容の署名（先頭バイト。MIME は拡張子から決める。音声は `audiofile.Sniff` が中身から WAV・MP3・FLAC・OGG・M4A を読み、拡張子の種類と一致しなければ拒否する。デコードはしない。Issue #1153）・サイズ・件数を検証し、違反は 422 で拒否する。上限は画像 20 MB・動画 300 MB・音声（wav/mp3/flac/ogg/m4a）50 MB・一度の添付 8 件。アップロードは Gin の multipart ハンドラ（`POST /projects/:id/references` など）で受け、Huma（`/api/v1`）の Input バリデーションは通らない。サーバーの `ReadTimeout`（5 分）は絶対期限で 8 GiB のバンドルが遅い回線・ディスクで収まらないため、アップロードの本文は 1 回の読み取りごとに 1 分のアイドル期限へ延ばす（受信が続く限り打ち切らない） |
| Brand/Safety 制約 | Safety and Brand Constraints（禁止表現・権利メタデータ等）は Prompt 生成・AI Video Judge・Final QC の全段階で強制適用し、LOCK 違反はスコアに関係なく FAIL とする（F-23 と対応） |
| ローカル・代替モデルの接続先 | 利用者が登録した ComfyUI・OpenAI 互換サーバー（`architecture/local-models.md`）は、http・`localhost`・LAN・tailnet（`100.64.0.0/10`）でもよい。ゆるめるのは登録した接続先の同じスキーム・ホスト・ポートへの接続だけで、第三者ベンダーの応答 URL・リダイレクト先は従来どおり公開アドレスのみ。リンクローカル（`169.254.0.0/16`）は常に拒否（接続時の IP で判定）。接続先の API キー（任意）は他のキーと同じく `credential.Store` に保存し、その `base_url` 配下にだけ送る |
| ComfyUI エンジン・モデルの取得先 | 同梱 ComfyUI とカタログのモデル（`architecture/model-manager/model-manager.md`）の取得は、利用者が操作したときだけ行い、接続先は `github.com`（Releases のアセット。`objects.githubusercontent.com` へリダイレクト）と `huggingface.co`（モデルのファイル。`cdn-lfs*.hf.co` などの CDN へリダイレクト）に限る。許可するホストは `huggingface.co`・`hf.co`・`github.com`・`githubusercontent.com` で、リダイレクト先も同じ規則で調べる。取得物はコミットまたはタグ・SHA-256・サイズをカタログに固定し、一致しないものは使わず消す。Hugging Face のトークン（任意）は `huggingface.co` にだけ送る。ComfyUI の子プロセスは `127.0.0.1` だけで待ち受け、`--disable-all-custom-nodes` で起動する カタログの URL が Civitai のファイル（Issue #1282）は、`civitai.com`（とそのサブドメイン）と Civitai の配信先の `5ac0637cfd0766c97916cefa3764fbdf.r2.cloudflarestorage.com`（とそのサブドメイン）にも接続する（他のファイルの取得はここへ届かない）。Civitai のトークン（任意）は `civitai.com` にだけ `Authorization` ヘッダーで送る（[model-manager-civitai.md](../architecture/model-manager/model-manager-civitai.md) §4）。 |
| テレメトリ | デフォルトで外部への利用状況送信は行わない。診断ログはローカルファイルにのみ出力する |
| チーム共有物の漏えい防止 | 他のメンバーに渡すもの（Review Package・Review Response、F-32）には、外部モデル API キー・認証情報、顔データ（Character / Series の顔基準画像・参照画像・アップロード素材・顔同一性指標）、Brief・チャット・Notes・World State・Prompt・Brand Constraints・コスト・Project ID・絶対パスを含めない。渡すのは allowlist の項目（Project 名・オーナーのメモ・レビュー対象の Final Export 1 本、レビュアーの表示名・判定・コメント）だけで、固定の構造体から組み立てる。読み込み側は allowlist 外のエントリ・サイズ超過・署名不一致を拒否する（`spec/spec.md` §27.1） |
| チーム利用の認証 | アカウント・ログイン・サーバーを持たない。レビュアーは自己申告の表示名で識別し、検証しない。ファイルの受け渡し経路の秘匿は利用者が担う。ローカルサーバーの `127.0.0.1` 限定と CSRF は変えない |

## 6. コスト制御

| 項目 | 要件 |
|------|------|
| 予算上限 | Project budget ceiling / Shot budget ceiling をユーザー設定可能とし、超過が見込まれる生成はブロックまたは警告する |
| リトライ制御 | Max retries per Shot / Max cost per Shot / Minimum acceptance score を Repair/Retake Loop に適用し、無限再生成を防止する |
| モデル呼び出し耐性 | 外部 API の 429（レート制限）・5xx・ネットワーク断に対し指数バックオフで再試行し（LLM はタイムアウトも再試行する。課金を伴う画像・動画生成ではタイムアウトを再試行せず、二重課金を避けて代替モデルへフェイルオーバーする）、プロバイダ単位でサーキットブレーカーを設ける。M3 の Multi-model routing（`architecture/model-adapters-m3.md` §13）は使うモデルの順序（プライマリ/代替）だけを決め、OPEN のベンダーのモデルを先頭に選ばない。再試行・フェイルオーバー・同時実行数の制御は変えない |
| コスト可視化 | Shot/Scene/Project 単位の推定コストと実コストを UI に表示する |

## 7. 可観測性 / トレーサビリティ

| 項目 | 要件 |
|------|------|
| 生成トレース | 各 Take について Source Shot Spec / World State version / Prompt version / Model / Model parameters / Model routing（選択理由、M3） / References / Output / Judge result / Repair history を保存する（F-27） |
| ログ | Go バックエンドは構造化ログ（レベル別）をローカルファイル（`<ログのディレクトリ>/mam.log`。JSON、10 MB ごとに最大 5 世代、30 日、古い世代は gzip）にローテーション出力する。外部へは送らない（§5）。**MCP から読める**: `get_app_logs`（[mcp-tools.md](../api/mcp-tools.md)）が `mam.log` とローテーション済みの世代（圧縮されたものも）を読み、レベル・時刻・件数・キーワード・属性（`project_id`・`shot_id`・`job_id`・`error_id` など）で絞って新しい順に返す。読み取りだけで、1 回の応答は件数（最大 500）とサイズ（約 200 KB）で頭打ちにする。**秘密はログに書かない**（API キー・MCP トークン・Hugging Face トークン・ChatGPT / Codex のトークンはロガーに渡さない。テストで確かめる）うえで、読み取りも多重に防ぐ: 既知の形（MCP トークン・`hf_`・ベンダーのキー・Bearer・JWT・`key=` や `api_key` 風のフィールド、署名付き URL の署名 `Signature=`・`X-Amz-Signature=` の値（同じ URL のほかのクエリは残す））と、キーストアにある API キー・Hugging Face トークンの値そのものを `[redacted]` に置き換えてから、絞り込みと返却を行う（絞り込みで秘密の有無を探れない）。保存期間の 30 日は、ジョブの履歴（`mcp_job_history`）と揃えている |
| バージョン復元 | Shot / Take / Branch / World State の主要変更を Version 化し、以前の状態へ復元できる（F-28）。復元は指定バージョンの内容を新バージョンとして追記する（履歴を消さない）。LOCK 中の項目を変える復元は行わない |
| 制作指標（Production Analytics） | MVP Success Metrics（`spec/spec.md` §28）はローカルの SQLite（Take / Judge Result / Repair Action / Cost Ledger / Export / Edit Timeline / `human_intervention`）だけから集計し、外部へ送信しない（§5）。人間の介入・上書きの記録も同じ DB に追記する。`GET /projects/:id/analytics`・`GET /analytics` で表示する |

## 8. データポータビリティ

| 項目 | 要件 |
|------|------|
| エクスポート/インポート | プロジェクト全体（Project Data Model + アセット参照）をポータブルなバンドル（アーカイブファイル）としてエクスポート/インポートできる。クラウド同期基盤は前提としない。バンドルは ZIP（`manifest.json`・`data.json`・`assets/`）で、インポートは同じ ID の Project が無い環境へ ID とファイルパスを保ったまま復元する。取り込める Project ID と全テーブルの行 ID は `[A-Za-z0-9_-]{1,64}`（UUID を含む）に限り、サーバーが `assets/` 直下で使う `reviews`（Review Package の動画置き場 `assets/reviews/`）と Windows の予約デバイス名（`CON`・`PRN`・`AUX`・`NUL`・`COM1`〜`COM9`・`LPT1`〜`LPT9`）は、大文字小文字を区別せず使えない（Windows・macOS の既定のファイルシステムは大文字小文字を区別せず、`Reviews` が `reviews` と同じディレクトリになるため）。ファイルパス（`file_path`・Audio Timeline が指すパス）は `<project_id>/` の下で、Project ディレクトリの外へ出ず、`\`・`:`・NUL・`..` を含まず、`/` で区切った各要素が Windows で作れる名前であること（`CON`・`PRN`・`AUX`・`NUL`・`COM1`〜`COM9`・`LPT1`〜`LPT9`・上付き数字の `COM¹`〜`COM³`・`LPT¹`〜`LPT³` は拡張子付き〔`NUL.mp4`〕も含め大文字小文字を区別せず、`*`・`?`・`"`・`<`・`>`・`|`・制御文字を含まず、末尾が `.` や空白でない。末尾の `.`・空白は Windows が落とすため `a.` と `a` が同じファイルになる。取り込む全ファイルのパスの間でも、大文字小文字だけが違う 2 本（`x.mp4` と `X.mp4`）と、ファイルとディレクトリが同名になる 2 本（`x` と `x/y.mp4`）は取り込めない（`bundlepath.Conflict`。Windows・macOS では後に書いた方が先の方を黙って上書きする）。`bundlepath.ValidFilePath`）。中断したインポートの展開先（`assets/.import-*`）は起動時に削除する 保存した ComfyUI ワークフロー（全体で持つ）はバンドルに含めない。取り込んだ Project の Take と Video Model の LOCK が指すワークフロー（版）がこの環境に無いときは、失敗にせず、その Project のチャットに警告を出す（[comfy-workflows.md](../architecture/comfy/comfy-workflows.md) §6）。AUTO は、選んだ環境での有料の生成への同意（`spec/spec.md` §4.3）なので、バンドルの AUTO は引き継がない: インポートは `mode = auto` の Project を DIRECTOR として作り、その旨をチャットに書く（ほかの列はバンドルのまま。この環境で AUTO を選び直すと、それがこの環境での同意になる）。自分のバックアップを取り込み直した Project も DIRECTOR で戻る。 |
| チーム共有（レビュー） | プロジェクトバンドルは自分の端末間の移行・バックアップ用で、顔基準画像などを含むため他人に渡すものではない。チームでの共有は、動画 1 本とメモだけの Review Package（F-32、`spec/spec.md` §27.1）で行い、クラウド同期基盤は前提としない |
| 最終成果物書き出し | Final Export は指定 Aspect Ratio / 解像度 / コーデックで動画ファイルをローカルへ書き出す |

## 9. 国際化

| 項目 | 要件 |
|------|------|
| UI 言語 | UI 表示は日本語を一次言語とする |
| モデル向けプロンプト | Canonical Shot Spec / Model Adapter が生成するモデル向けプロンプトは英語を基本とする（生成モデルの学習分布に合わせるため） |

## 改訂履歴

| 版 | 日付 | 変更内容 | 変更理由 |
|----|------|---------|---------|
| 1.0 | 2026-09-28 | 新規作成 | Wails デスクトップアプリ・シングルユーザー前提での非機能要件を新規定義 |
| 1.1 | 2026-09-28 | 実行環境要件を Wails/WebView 前提からブラウザ前提へ変更 | ユーザー指示により、Wails統合は現段階のスコープ外とし将来拡張に切り出す |
| 1.2 | 2026-09-28 | ブラウザ互換性要件の「最新2バージョン程度」を「安定版最新2バージョンをサポート対象とする」へ修正 | 「程度」という曖昧語が検証可能な互換性基準を欠いていたため（品質レビュー指摘） |
| 1.3 | 2026-09-28 | プロジェクト規模要件の「一覧表示・検索が実用速度で動作」を「一覧表示の初期表示が2秒以内、検索結果表示が1秒以内」へ数値化 | 「実用速度」という曖昧語が、他の性能要件（§2）と異なり検証可能な数値基準を欠いていたため（品質レビュー指摘） |
| 1.4 | 2026-09-30 | §7・§8 に実装方式を追記（Take の Generation Trace、追記のみのバージョン復元、ZIP バンドル） | Issue #20 で実装した仕様の所在を要件側にも残すため |
| 1.5 | 2026-09-30 | §7 に制作指標（Production Analytics）を追加 | M3「Production Analytics」（Issue #29）。指標の集計がローカル完結であることを明記するため |
| 1.6 | 2026-09-30 | §5 にチーム共有物の漏えい防止とチーム利用の認証、§8 にプロジェクトバンドルとレビュー共有の使い分けを追加 | M3「Team Collaboration」（Issue #28）。共有相手に API キー・顔データ等が漏れないことを要件として明記するため |
| 1.7 | 2026-10-01 | §6 のモデル呼び出し耐性の再試行対象を実装に合わせ、画像・動画生成ではタイムアウトを再試行しないことを明記 | 実装はタイムアウト後の再提出による二重課金を避けるため再試行しておらず、仕様と乖離していたため（Issue #32） |
| 1.8 | 2026-10-01 | §4 プロジェクト規模の「ページネーション/遅延読み込みを UI に適用」を、全件描画＋画像の遅延読み込みという実装の現状と計測結果に改めた | 一覧系クエリにページングは無く、ローカル SQLite で 1,000 件規模でも目標を大きく下回るため、ページングは不要と判断（Issue #91） |
| 1.9 | 2026-10-01 | §1 の「x64 / arm64」に、6 構成を一括ビルドする `make build-all` と出力名、自動リリースが無いこと、Windows では顔同一性の定量評価が使えないことを明記 | ビルド手段が実行ホスト向けの 1 個だけで、Windows 向けは ONNX Runtime バインディングがビルドできなかったため、build-all と Windows 用のフォールバックを実装した（Issue #93） |
| 1.10 | 2026-10-01 | §2 の起動時間の対象を、存在しない Main Workspace から標準画面の Chat Workspace（`GET /projects/:id`）に改めた | 標準画面は Chat Workspace に変わったが、起動時間だけが古い画面名のままだったため（Issue #137） |
| 1.11 | 2026-10-01 | §5 入力検証を、サービス層（`service/upload.go`）での拡張子・内容の署名・サイズ・件数の検証と 422 に直し、上限（画像 20 MB・動画 300 MB・8 件）を明記 | アップロードは Gin の multipart ハンドラ経由で Huma を通らず、「Huma の Input バリデーションで拒否する」は実装と乖離していたため（Issue #175） |
| 1.12 | 2026-10-02 | §8 のエクスポート/インポートで ID の制限を「Project ID」から「Project ID と全テーブルの行 ID」に広げた | 実装（`checkBundle` の `ValidBundleID`）は全テーブルの行 `id` を `[A-Za-z0-9_-]{1,64}` に限るため（Issue #252） |
| 1.13 | 2026-10-03 | §1 に配布の行を追加（Windows x64 のインストーラー exe とポータブル `mam.exe` を GitHub Releases へ、`v*` タグで自動、署名なし、ffmpeg 非同梱、データディレクトリ保持）。ブラウザ行に Wails ウィンドウ版（WebView2）を追記。アーキテクチャ行から「配布用の自動リリース（CI）は持たない」を削除。冒頭のスコープ文から「Wails 等は対象外」を外した | Issue #480。Windows 向けの配布手段（インストーラー）の要望に応える。従来は自動リリースを持たなかった |
| 1.14 | 2026-10-03 | §1 のネットワーク行を Wails ウィンドウ（WebView）にも当てはまる表現にし、例外としてインストール時の WebView2 ブートストラッパーの取得を明記 | Issue #480。WebView ↔ バックエンドもループバックのみで完結することと、インストーラーだけが外部取得を行うことを要件に残すため |
| 1.15 | 2026-10-11 | §5 にコンテンツセキュリティ（全応答の CSP・`X-Content-Type-Options`）の行を追加 | Issue #509。htmx・Lit が他のスクリプトを実行しない前提を、ブラウザ側でも強制するため |
| 1.16 | 2026-10-12 | §3 に外部プロセスのハングの行を追加（ffmpeg / ffprobe の上限時間: プローブ 30 秒・ラウドネス 10 分・エンコード/デコード 2 分 + 5 秒 × 素材の秒数、超えたら強制終了して `media.ErrTimeout`、キャンセルとは区別、固定値） | Issue #575 / #583 / #585 / #586。#571 が実装した上限時間が仕様書に無かった |
| 1.17 | 2026-10-12 | §2 のプレビュー再生に、プロキシを作れなかったときは原本で代替すること、失敗は 10 分間覚えて再試行しないこと、変換はクライアントの切断では止めず同じファイルにつき 1 回だけ走ることを足した | Issue #595。#576 の `previewcache` の振る舞いが要件に無かった |
| 1.18 | 2026-10-12 | §3 に「サーバーの時間制約」の行を追加（リクエストヘッダー 10 秒・本文 5 分・Keep-Alive 2 分・書き込みに上限なし・アップロードは全体の上限なしで読み取りが 1 分止まると打ち切り） | Issue #607。`runHTTP` の時間設定と、#325 が絶対期限を無通信期限に置き換えたアップロードの打ち切り条件が仕様書に無く、「8 GB が 5 分で打ち切られる」旧挙動が仕様に見えた |
| 1.19 | 2026-10-12 | §4 のディスク容量に、Take のプロキシ・サムネイルと Rough Cut のプレビューが `assets/.previews` に必要になった時点で作るキャッシュであること、Take のアーカイブで当該 Take の分を削除すること、合計が 4 GiB を超えたら古いものから削除すること、Storage 画面に合計サイズを表示することを足したことを記録した（本文は 87c48ed で更新済み） | Issue #627。#613 #614 #615 の `previewcache`（`wiring.go` の `previewcache.New(..., 4<<30)`・`policy.go` の `removeFiles` と `PreviewBytes`）に合わせた §4 の記述変更の版が改訂履歴に無かった |
| 1.20 | 2026-10-12 | §4 のディスク容量の「古いものから削除」を、最後に使われた（再生・要求された）のが古いものから削除する（LRU。作ってから古いものではない）に直した（行数は増やしていない） | Issue #643。b2a204a が `previewcache` の上限削除を作成順から使用順にしたのに、「古いものから削除」は作成順と読めた |
| 1.21 | 2026-10-12 | §4 のディスク容量に、強制終了で残った変換の一時ファイル（`assets/.previews/.<名前>.ffmpeg.tmp`）を起動時に削除することを足した（行数は増やしていない） | Issue #667。一時ファイルは容量表示にも上限削除にも入らず、同じ出力先が二度と要求されなければ溜まり続けた（`buildServices` が呼ぶ `fsutil.RemoveStaleTemp` が消す。当初の `previewcache.RemoveStaleTemp` は同じファイルを既に消していたので 1.22 で取り除いた） |
| 1.22 | 2026-10-12 | 1.21 の起動時削除（§4 のディスク容量）の担い手を、新設の `previewcache.RemoveStaleTemp` ではなく既存の `fsutil.RemoveStaleTemp`（`assets` 配下を再帰して `.` 始まり `.tmp` 終わりのファイルを消す）と訂正した（要件は変えていない） | Issue #671。`fsutil.RemoveStaleTemp` が既に `.previews` の `.ffmpeg.tmp` を消していたため、`previewcache.RemoveStaleTemp` は常に空振りする重複だった |
| 1.23 | 2026-10-12 | §8 のエクスポート/インポートで、取り込める ID から `reviews` を除いた（`assets/reviews/` は Review Package の動画置き場） | Issue #682。`ValidBundleID` は `.` 始まりしか拒まず、`project_id: "reviews"` のバンドルが Review の受信箱の動画置き場と同じディレクトリに展開され、取り込み失敗時の削除で受信箱ごと消えうる（`domain.ReviewInboxDir`、`bundlezip.Open` が展開前に拒む） |
| 1.24 | 2026-10-12 | §8 のエクスポート/インポートで、取り込めない ID の `reviews` を大文字小文字を区別せず拒むようにし、Windows の予約デバイス名（`CON`・`NUL`・`COM1` など）も加えた | Issue #689。Windows・macOS の既定のファイルシステムは大文字小文字を区別せず、`project_id: "Reviews"` が #682 の拒否をすり抜けて `assets/reviews/` と衝突する。`CON` などは Windows でディレクトリにできず、展開が 500 相当で失敗する（`domain.ValidBundleID`） |
| 1.25 | 2026-10-15 | §8 のエクスポート/インポートで、取り込めないファイルパスに、各要素が Windows の予約デバイス名（拡張子付きを含む）・`* ? " < > |`・制御文字・末尾の `.` や空白である場合を足した | Issue #725。#689 の Windows 名の防御が Project ID（先頭要素）止まりで、`p/NUL.mp4` や `p/a.` が `Open` を通り、Windows の展開が失敗するか `a.` と `a` が互いを上書きした（`domain.ValidBundleFilePath`） |
| 1.26 | 2026-10-16 | §8 のエクスポート/インポートの実装の所在を `domain.ValidBundleID` / `domain.ValidBundleFilePath` から `domain/bundlepath` の `ValidID` / `ValidFilePath` に改めた（拒否する名前・パスは変えていない） | Issue #727。#725 の修正で `backend/internal/domain/` が行数基準値を超え `make lint-lines` が落ちたため、バンドルの ID・パスの検証をサブパッケージに切り出した（`domain.ReviewInboxDir` も `bundlepath.ReviewInboxDir` へ） |
| 1.27 | 2026-10-16 | §8 のエクスポート/インポートで、取り込めないファイルパスに、取り込む全ファイルのパスの間の衝突（大文字小文字だけが違う 2 本、ファイルとディレクトリが同名になる 2 本）を足した | Issue #735。パスを 1 本ずつしか検査せず、`x.mp4` と `X.mp4` は Windows・macOS で片方がもう片方を黙って上書きして 2 つのアセット／Take が同じ動画を指し、`x` と `x/y.mp4` は展開が ENOTDIR で失敗して 422 でなく 500 になった（`bundlepath.Conflict`） |
| 1.28 | 2026-10-16 | §8 のエクスポート/インポートで、取り込めないファイルパスの Windows 予約デバイス名に、上付き数字の `COM¹`〜`COM³`・`LPT¹`〜`LPT³`（拡張子付きを含む）を足した | Issue #744。Microsoft の「Naming Files, Paths, and Namespaces」が予約名とする `COM¹` などが ASCII の数字 `[1-9]` だけの判定をすり抜け、`p/COM¹.png` が `Open` を通って Windows の展開が失敗した（`bundlepath.ValidFilePath`。`com0`・`lpt0` は従来どおり許可） |
| 1.29 | 2026-10-16 | §2 の「生成ジョブの非同期性」に、ジョブを同時に実行するワーカー数 4（`jobqueue.DefaultWorkers`）と、超えたジョブは `queued` で待つことを追記した | Issue #761。`app.services` は既定値の `jobqueue.Options{Logger: logger}` で起動するため同時実行数は 4 だが、仕様に無かった |
| 1.30 | 2026-10-16 | §4 のディスク容量に、生成前の警告の見積もり（Take 1 秒あたり 2 MiB × Take 数 × Shot の長さ）を足した | Issue #759。見積もりの根拠（`bytesPerVideoSecond = 2 << 20`、`generation/orchestrator.go` の `warnLowDisk`）が仕様書に無く、警告の誤差の前提が分からなかった |
| 1.31 | 2026-10-21 | §5 の API キー管理に、キーは Project に属さず全体の設定画面（`/settings`）で登録することを足した | 登録画面が Project の設定の中にしかなく、Project を作るまでキーを登録できなかったため（`spec/api/endpoints.md` の改訂 1.147） |
| 1.32 | 2026-10-21 | §6 のモデル呼び出し耐性の Multi-model routing の参照先を `architecture/model-adapters-m3.md` §13 に改めた | `endpoints.md`・`model-adapters.md` が行数上限（300 行）を超え、後半を別ファイルに分けたため（`spec/api/endpoints.changelog.md` 1.149、`spec/architecture/model-adapters.changelog.md` 1.46） |
| 1.33 | 2026-10-24 | §1 の配布の行に、ライセンスが AGPL-3.0 であること、サードパーティのライセンス表記が `THIRD_PARTY_NOTICES.md` にあること、インストーラーが両ファイルをインストール先に置くことを足した | Issue #826。公開に向けてライセンスを AGPL-3.0 にし、サードパーティのライセンス表記を足したため |
| 1.34 | 2026-10-21 | §1 の配布を、成果物 2 つだけから 4 ファイル（インストーラー・ポータブル・`checksums.txt`・`checksums.txt.sig`）に改め、インストーラーがユーザー単位であること・公開リポジトリ `ousiassllc/mam-releases` にも載せることを足した。ネットワークの例外に自動更新の確認・取得を足した | アプリの自動更新（署名の検証付き）のため。MAM 本体のリポジトリが非公開で、アプリが更新を取得できる場所が必要だった |
| 1.35 | 2026-10-21 | §3 に自動更新の行（作業中は再起動しない・検証が通らなければ入れない）を足した | Windows 版の自動更新（`spec/architecture/desktop.md` §6）。再起動でジョブ・変換・編集の工程を失わない・壊さないことを非機能要件として定めた |
| 1.36 | 2026-10-24 | §1 の配布と「ネットワーク」の例外を、4 ファイルを MAM 自身の Releases にだけ載せ、アプリもそこを確認する、に改めた（別の公開リポジトリには載せない） | 公開後は mam 自身の Release から配る（Issue #827）。リポジトリを公開すれば別の公開リポジトリと PAT は要らず、`GITHUB_TOKEN` だけで足りる |
| 1.37 | 2026-10-24 | §5 に「MCP サーバーの公開」の行を足し（別リスナー・待ち受け先の規則・ベアラートークンと SHA-256 保存・`Origin` 検査・ファイルのチケット）、「ローカルサーバー公開範囲」に MCP だけが別の規則であることを足した | Issue #830。MCP サーバーが tailnet の IP に待ち受けられるようになり、「127.0.0.1 のみ」の要件に例外を設けるため（`spec/architecture/mcp.md`） |
| 1.38 | 2026-10-24 | §5 に「ローカル・代替モデルの接続先」の行を足した（登録した接続先の同じ origin への http・プライベート・tailnet 接続を許す・第三者の応答 URL は従来の規則・リンクローカルは常に拒否・API キーは `base_url` 配下のみ） | Issue #831。ComfyUI などローカルのサーバーは http・プライベートアドレスにあるが、既存の規則は公開アドレスの https だけを許していた |
| 1.39 | 2026-10-24 | §5 に「ChatGPT ログインのトークン」の行を足した（OS ストレージへの項目別・断片保存、どこにも値を出さない、期限前の更新とプロセス間の直列化、再ログイン、失効つきログアウト、非公式の画像生成は既定 OFF） | Issue #832。ChatGPT のサブスクでログインしてテキスト生成と画像生成に使えるようにする |
| 1.40 | 2026-10-25 | §5 に「ComfyUI エンジン・モデルの取得先」の行（取得先ホスト・固定と SHA-256・トークンの送り先・子プロセスの待ち受け）を足した | Issue #833。新しい外向きの通信先（GitHub Releases・Hugging Face）の許可範囲を定めるため |
| 1.41 | 2026-10-25 | §8 のエクスポート/インポートに、ComfyUI ワークフローはバンドルに含めず、取り込み時に足りないワークフロー（版）を警告する（失敗にしない）ことを足した | Issue #834（[comfy-workflows.md](../architecture/comfy/comfy-workflows.md) §6） |
| 1.42 | 2026-10-25 | §5 に「Codex 経由のログイン」の行を足した（mam はトークンを読まない・専用の `CODEX_HOME`・環境の鍵を渡さない・固定した版の検証つき取得・道具の無効化と承認の拒否・ローカル利用に限る） | Issue #845 |
| 1.43 | 2026-10-27 | §1 の配布の行の、macOS 版のビルドの実行先を「Mac の self-hosted runner」から GitHub-hosted の `macos-latest`（Apple Silicon）に改めた | Issue #853。Mac を自社の常駐する機械に置かず、GitHub の hosted runner でビルドする（`spec/environment/setup.md` の改訂 1.43） |
| 1.44 | 2026-10-31 | §7 のログの行に、MCP の `get_app_logs` で読めること・応答の上限・秘密をログに書かず読み取りでも伏せること・保存期間 30 日を足した | Issue #891（親 #889）。エージェントが `internal` エラーの原因をたどれるようにする |
| 1.45 | 2026-11-01 | §1 の配布の行の ffmpeg の記述を、「PATH への導入を案内する」だけから、アプリ内のダウンロード（Windows x64・macOS arm64）・自分で入れたもの・探す順に改めた | PR #911 のレビューの指摘（Issue #900 で実装済みなのにこの行が古かった） |
| 1.46 | 2026-11-01 | §1 のアーキテクチャの行の「Windows では顔同一性の定量評価が使えない」を、Windows のインストーラーが ONNX Runtime の DLL を同梱して動くことに改めた | Issue #910 |
| 1.47 | 2026-11-08 | §8 のエクスポート/インポートに、インポートは AUTO の Project を DIRECTOR として作り（AUTO の同意は選んだ環境のもので、バンドルは運ばない）、その旨をチャットに書くことを足した（自分のバックアップの取り込み直しも DIRECTOR で戻る） | Issue #1115: 他人のバンドルの AUTO が、取り込んだ環境での最初の見直しで有料の生成を始める課金の迂回を防ぐため |
| 1.48 | 2026-11-12 | §7 のログの行の、読み取りで伏せる既知の形に、署名付き URL の署名（`Signature=`・`X-Amz-Signature=` の値）を足した | Issue #1147。`logging.Redact` の実装に合わせた |
| 1.49 | 2026-11-19 | 本文の製品名の表示を「MAM」から「Nefos Video」に改めた（過去の改訂履歴の文は当時のまま） | #1170: 製品名を MAM から Nefos Video に変更（表示名のみ。識別子・パス・実行ファイル名は変更しない） |
| 1.50 | 2026-11-16 | §5 の入力検証の行に音声を足した（WAV・MP3・FLAC・OGG・M4A・50 MB まで。`audiofile.Sniff` が中身から種類を読み、拡張子の種類と一致しなければ拒否する。デコードはしない） | Issue #1153 |
| 1.51 | 2026-12-22 | モデルの取得先に、Civitai の URL のカタログのファイルの接続先とトークンの送り先を足した | Issue #1282 |
