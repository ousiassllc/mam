# アーキテクチャ設計

## 1. 設計原則

`spec/spec.md` §29 の技術設計原則、および HALT（`skill://halt`）のサーバーファースト原則をそのまま採用する。

- **Model-Agnostic Core**: Project State / Shot Spec / Judge Result を特定生成モデルの Prompt 形式に依存させない
- **Structured State Before Prompt**: Prompt 文字列を Source of Truth にしない。Source of Truth は Creative Intent / World State / Shot Spec / Constraints / References であり、Prompt はそこから生成される一時的な実行形式
- **Every Generation Is Traceable**: 各 Take について Source Shot Spec・World State version・Prompt version・Model・Parameters・References・Output・Judge result・Repair history を保存する
- **Reversible Decisions**: Shot/Take/Branch/State の主要変更をバージョン化し復元可能にする
- **バックエンドファースト（HALT）**: フロントエンドは API サーバーの中で動く。SPA を作らず、サーバーが UI 制御を握る
- **HATEOAS（HALT）**: サーバーは現在の状態・権限に基づき利用可能なアクションのみを HTML に含める。AUTO/MANUAL/LOCK の状態や Confirmation Level に応じたボタン・フォームの出し分けもこの原則に従う

## 2. 技術スタック

| レイヤー | 技術 | 役割 |
|---------|------|------|
| 実行方式 | Go net/http（Gin） + ブラウザ または Wails ウィンドウ（Windows 版） | ローカルループバック（127.0.0.1）で SSR+HTMX を配信する。ブラウザ版は起動時に既定ブラウザを自動オープンし、Windows 版（Wails v3、WebView2）は同じ URL をネイティブウィンドウで表示する（§11）。サーバーは独立した `http.Handler` として動く |
| サーバーフレームワーク | Go + Gin | ルーティング + SSR。独立した `http.Handler` として起動する |
| API フレームワーク | Huma | OpenAPI 3.1 自動生成、`/api/v1` 配下の JSON API の入出力バリデーション |
| テンプレートエンジン | Templ | 型安全な Go HTML テンプレート（atoms/molecules/organisms/pages） |
| インタラクション | HTMX | サーバー駆動の DOM 更新 |
| リッチUI | Lit (Web Components) | Video Player / Timeline Editor / Take Comparator のみ |
| スタイリング | Tailwind CSS | ユーティリティファースト CSS |
| ビルド | esbuild | TypeScript バンドル |
| 永続化 | SQLite (WAL mode) | Project Data Model の永続化。単一ユーザー・単一バイナリ運用に最適 |
| アセットストレージ | ローカルファイルシステム | Keyframe/Reference/生成動画・画像の保存 |
| バックグラウンド処理 | Go goroutine + 内部ジョブキュー | 生成・Judge・Repair 等の非同期実行、進捗は WebSocket で通知 |
| 外部生成モデル連携 | Model Adapter（アダプタパターン） | 画像/動画生成モデル API をベンダー非依存に抽象化。特定モデルへの構造的依存を作らない。採用プロバイダーは `spec/architecture/model-adapters.md` 参照（画像: GPT Image 2/Nano Banana/Nano Banana Lite/FLUX.2、動画: Kling 3.0/Seedance 2.0/Runway Gen-4.5） |
| エージェント推論用LLM連携 | Reasoning LLM Adapter（アダプタパターン） | Producer/Writer/Director/Judge/Repair等の自然言語推論をLLM API経由で実行する層。Model Adapterとは別レイヤー（画像/動画生成物を伴わない）。採用プロバイダーは Claude Opus系/GPT-5系/Gemini 3.1 Pro（Agentごとのルーティングは `spec/architecture/model-adapters.md` 参照） |
| 認証情報管理 | OS セキュアストレージ（Windows Credential Manager / macOS Keychain / Linux Secret Service） | 外部生成モデル API キーを平文設定ファイルに書かず OS ネイティブストアへ保存・取得する（`internal/credential`）。ストアが `DefaultTimeout`（5 秒）以内に応えないとき（Linux の Secret Service がロック解除の入力待ち）は `credential.ErrUnavailable` で失敗し、全体の設定画面（`GET /settings`）は API キーのパネルだけを「利用できません」にする |

## 3. 全体構成図

```mermaid
flowchart TB
    subgraph Local["ローカル環境（Go 単一バイナリ）"]
        Browser["既定ブラウザ<br/>(アプリ起動時に自動オープン)"]
        subgraph Backend["Go バックエンド"]
            Router["router（ページ/アクション/APIルート）"]
            Handler["web/handler"]
            Service["service（Agentロジック含む）"]
            Repo["repository"]
            Domain["domain"]
            Orchestrator["Orchestrator Agent<br/>状態機械 + goroutineワーカー"]
        end
        DB[("SQLite (WAL)")]
        FS[("ローカルFS<br/>Assets/Keyframe/Video")]
    end
    ExtAPI["外部 LLM推論API群<br/>（Reasoning LLM Adapter経由）<br/>+ 画像/動画/音声生成モデルAPI群<br/>（Model Adapter経由）"]

    Browser <-->|"HTMXフラグメント / JSON（ループバック）"| Router
    Router --> Handler --> Service --> Repo --> Domain
    Service --> Orchestrator
    Orchestrator --> Repo
    Orchestrator --> FS
    Orchestrator -->|Model Adapter経由| ExtAPI
    Repo --> DB
```

## 4. Agent Architecture

`spec/spec.md` §20 の Agent 構成を `internal/agent` パッケージ群として実装する。Orchestrator は Core State Machine（§22: DRAFT→PLANNING→VISUAL_DESIGN→(AWAITING_APPROVAL)→GENERATING→JUDGING→(REPAIRING)→EDITING→EDIT_JUDGING→AUDIO→FINAL_QC→READY→EXPORTED）を管理する状態機械として実装する。

```mermaid
flowchart TB
    Orchestrator[Orchestrator Agent] --> Producer[Producer Agent]
    Orchestrator --> Director[Director Agent]
    Orchestrator --> Editor[Editor Agent]
    Producer --> Writer[Writer Agent]
    Director --> Storyboard[Storyboard Agent]
    Storyboard --> ArtDirector[Art Director Agent]
    ArtDirector --> PromptPlanner[Prompt Planner]
    PromptPlanner --> ModelAdapter[Model Adapter]
    ModelAdapter --> Models[Image/Video Generation Models]
    Models --> Judge[AI Video Judge]
    Judge --> Repair[Repair Agent]
    Repair --> ModelAdapter
    Editor --> AudioDirector[Audio Director]
    Editor --> FinalQC[Final QC]
```

Orchestrator の責務（§20.1）: 次に実行する Agent の決定、人間確認要否判定、生成続行/Retake/部分修正/別モデル利用の判断、コスト上限監視、編集での修正可否判定、撮影工程への差し戻し判定、Project State 更新。

## 5. ディレクトリ構成

```
.
├── go.mod                  # モジュール: github.com/ousiassllc/mam
├── Makefile                # dev / build / test / lint / fmt（§9）
├── Taskfile.yml            # `wails3 package GOOS=windows` の入口（`build/` の Taskfile を取り込む。通常は `scripts/package-windows.sh` 経由。§11）
├── LICENSE                 # GNU Affero General Public License v3.0（AGPL-3.0）の全文
├── THIRD_PARTY_NOTICES.md  # Windows 版が含むサードパーティのライセンス表記（`scripts/third-party-notices.sh` が生成。手で編集しない）。NSIS インストーラーは `LICENSE` とこのファイルをインストール先に置く（§11）
├── .gitattributes          # 行末を LF に固定（`* text=auto eol=lf`）しバイナリを `binary` にする。Windows runner（`core.autocrlf=true`）の checkout で `scripts/*.sh` が CRLF になるのを防ぐ（環境構築 spec のリリース節）
├── .air.toml               # make dev のホットリロード設定
├── .golangci.yml           # lint。depguard でレイヤー依存ルールを強制し、gocyclo / gocognit で関数の複雑度の悪化を止める
├── .linterly-baseline      # 行数上限（300 行 / 2000 行）を超えている既存のファイル・ディレクトリの行数。CI は悪化だけを止める（環境構築 spec の Linterly 節）
├── lefthook.yml            # Git フック。pre-commit は linterly（scripts/linterly-staged.sh 経由）・fmt-check（Go / templ / TS）・lint-go・lint-static（tsc + Biome lint）、pre-push は build/vet と make test
├── .github/
│   ├── dependabot.yml      # 依存の更新 PR を週次で作る（gomod・npm（`/static`）・github-actions。環境構築 spec の CI 節）
│   └── workflows/
│       ├── ci.yml          # CI（`ci` ジョブ: lint・脆弱性検査（`make vuln`）・テスト・ビルド・行数上限の基準値チェック。`macos` ジョブ: GitHub-hosted の `macos-latest` で、dmg の作成・`cmd/wails` の darwin での vet・更新まわりのテスト・本物の dmg への更新の適用（`main` への push とこのリポジトリの PR だけ）。環境構築 spec の CI 節）
│       ├── upstream-check.yml # 固定した重み・パッケージの URL・サイズ・SHA-256 を上流と照合する定期ワークフロー（週 1 回と手動。PR・push では走らない。不一致でジョブが失敗する。`make upstream-check` と同じ）
│       ├── release-macos.yml # macOS（Apple Silicon）の dmg をビルドする再利用ワークフロー（`release.yml` の `build-macos` が呼ぶ。GitHub-hosted の `macos-latest`）
│       └── release.yml     # `main` の CI 成功後に次の patch 版を自動で（手動の `v*` タグでも）Windows インストーラーと macOS（Apple Silicon）の dmg をビルドし、署名して GitHub Releases へ公開（§11）
├── scripts/
│   ├── build.sh            # 本番ビルド（templ → esbuild/tailwind → go build）。`--all` で全プラットフォーム
│   ├── package-windows.sh  # Windows 版のパッケージング（フロント → Wails ウィンドウ版 exe → NSIS インストーラー。§11）
│   ├── package-macos.sh    # macOS（Apple Silicon・署名なし）版のパッケージング（フロント → Wails ウィンドウ版 → MAM.app → dmg。`desktop.md` §7）
│   ├── make-checksums.sh   # リリースの `checksums.txt`（Windows インストーラーと macOS dmg）を作る（`release.yml` の `sign`）
│   ├── smoke-windows.sh    # インストーラーのスモーク（`/S` で入れ、`mam.exe` を起動して `GET /` が 200 か確認）。Windows の機械で手動実行する（release.yml は動かさない）
│   ├── fetch-face-models.sh # 顔検出・埋め込みモデル（YuNet / SFace）の取得と SHA-256 検証（§9 / model-adapters.md §10.1）
│   ├── fetch-onnxruntime.sh # Windows 版が同梱する ONNX Runtime（固定した版）の DLL の取得と SHA-256 検証（`package-windows.sh` と CI の `windows` ジョブが呼ぶ。model-adapters.md §10.1）
│   ├── linterly-staged.sh  # コミット対象ファイルの行数上限チェック（pre-commit）
│   ├── linterly-baseline.sh # 行数上限の既存超過を `.linterly-baseline` と比べ、悪化を検出する（`make lint-lines`・CI）。`update` で基準値を書き換える
│   ├── slow-tests.sh       # `go test -json` を読み、テストの出力と 3 秒（`SLOW_TEST_SECONDS`）を超えたテストの一覧を出す（`make test-go`）
│   ├── require-tests-passed.sh # `go test -v` の出力で、名前を挙げたテストがすべて `PASS` になったことを確かめる（Skip・失敗・欠けは失敗。CI の `windows` ジョブが実モデルのテストの全 Skip を見逃さないために使う）
│   ├── ci-ensure-test-tools.sh # CI の `ci` ジョブで、イメージに無い ffmpeg と日本語フォント（`fonts-noto-cjk`）を apt で入れる（失敗は再試行し、だめならジョブを落とす）
│   ├── stress-test.sh      # テストのフレークを追うために Go のテストを `-race` で繰り返す（`make stress`）。同時に走らせるプロセスは既定 2・上限 4（超える指定は断る）で、`-c` で CPU を絞って負荷を再現する。共有のマシンに負荷をかけないため
│   ├── third-party-notices.sh # `THIRD_PARTY_NOTICES.md` を再生成する（Windows 版 exe にリンクされる Go モジュールと本番フロントエンドバンドルの npm パッケージ、同梱する ONNX Runtime のライセンスファイルを写す。`go`・`node` と `npm ci --prefix static` が要り、ライセンスファイルが無い依存があると失敗する）
│   └── *_test.sh           # スクリプトのテスト（`linterly-baseline_test.sh`: 行数基準値、`slow-tests_test.sh`: 遅いテストの一覧、`stress-test_test.sh`: 繰り返し実行の上限と既定、`complexity-ratchet_test.sh`: `.golangci.yml` の複雑度の許可リスト、`makefile_test.sh`: `Makefile` のターゲット、`sign-checksums_test.sh`: `checksums.txt` の署名、`make-checksums_test.sh`: `checksums.txt` の作成、`third-party-notices_test.sh`: 表記ファイルの生成、`check-third-party-notices_test.sh`: 表記ファイルが最新かの検査、`fetch-onnxruntime_test.sh`: ONNX Runtime の取得の検証、`fetch-onnxruntime/extract_test.sh`: 取得の成功経路と zip の展開手段のフォールバック、`require-tests-passed_test.sh`: 指定したテストがすべて `PASS` かの検査。`make test-scripts`。一覧の正は `Makefile` の `test-scripts`）
├── README.md               # 製品の紹介と、声・口パクをローカルで作る手順（ローカルのモデル・入手元・ライセンスの表）。仕様は `spec/` へ誘導する
├── notices.go              # ルートの Go パッケージ `mam`。`THIRD_PARTY_NOTICES.md` を `go:embed` して `ThirdPartyNotices` で渡す（`go:embed` は親ディレクトリを読めないためルートに置く。設定画面「第三者のライセンス」が読む。`spec/components/settings-screen-licenses.md`）
├── docs/screenshots/       # 画面のスクリーンショット画像。Issue・PR の番号ごとのディレクトリ（`docs/screenshots/<番号>/`）に置く
├── third_party/            # 上流のコードをそのまま写した外部コード（`onnxruntime-purego/`: Windows 対応の PR #17 を足した ONNX Runtime のバインディング。由来は `VENDORED.md`。`go.mod` の `replace` が指す。Linterly の行数チェックから除外。Issue #949）
├── build/                  # Wails v3 のパッケージング設定（`config.yml`・`Taskfile.yml`・`windows/`: アイコン・マニフェスト・`info.json`・`nsis/project.nsi`、`onnxruntime/`: 同梱する ONNX Runtime の `LICENSE` と `ThirdPartyNotices.txt` の写し。§11）
├── backend/
│   ├── cmd/
│   │   ├── server/         # ブラウザ版（全 OS）のエントリーポイント
│   │   │   ├── main.go     # `app.Run` を呼び、起動完了で `openBrowser` する
│   │   │   └── browser.go  # OS別のブラウザ自動オープン
│   │   ├── upstreamcheck/  # カタログが固定した URL（重み・パッケージ・エンジンのビルド）が、上流にまだ固定したサイズ（と、ダウンロードせずに分かる SHA-256）であるかを照合するコマンド。不一致で終了コード 1（`make upstream-check`・`.github/workflows/upstream-check.yml`。`spec/architecture/model-manager/local-runtime.md` §12.10、実装は `modelmgr/upstream/`）
│   │   └── wails/          # Windows 版のエントリーポイント（`//go:build windows`。Wails ウィンドウ。§11）
│   │       ├── main.go     # Wails アプリ・ウィンドウ・単一インスタンス。`app.Run` を別 goroutine で動かし、起動完了で URL を開く
│   │       └── dialog.go   # 起動エラーの Win32 MessageBox（コンソールが無いため。Wails のダイアログはイベントループが要るので使わない）
│   └── internal/
│       ├── app/            # 配線（DI）・起動・グレースフルシャットダウン。`cmd/server/main.go` から移した起動処理（設定読込・データディレクトリのロック・ロガー・`buildServices`・ジョブ復旧・`runHTTP`）、`listen.go`（127.0.0.1 の空きポート確保。使用中なら別ポートへフォールバック）、`judge.go`（AI Video Judge の起動時の準備。`newJudgeSetup`。ffmpeg と顔モデル・ONNX Runtime を探し、無ければ縮退して警告ログ。model-adapters.md §10）。`Run(ctx, Options)` は待ち受けが始まった時点で `Options.OnReady(url)` を呼ぶ。`args.go`（`ValidateArgs`。コンソールの無い `cmd/wails` が `--help`・引数の誤りをダイアログ用の文字列で受け取る）
│       ├── desktop/        # `cmd/wails` のうち Wails に依存しない部分（OS 非依存でテストする）: `Navigator`（サーバーの URL とウィンドウの準備完了を待ち合わせて読み込む）、`Server`（`app.Run` のバックグラウンド実行と停止）、`Updater` / `InstallCommand`（自動更新で検証済みのインストーラーを終了後に `/S` で起動する。`desktop.md` §6）
│       ├── config/         # フラグ / 環境変数（MAM_*）からの設定解決（データディレクトリ・ポート等）
│       ├── logging/        # 構造化ログ（slog、レベル別、ローカルファイルへローテーション出力）
│       ├── exeinstall/     # 取得したプログラム（Codex の app-server・ffmpeg）の入れ方の共通部分: zip / tar.gz から、カタログが名指しした実行ファイルだけを安全に展開（パス・リンクの拒否、サイズ・SHA-256 の確認、失敗時は書いたものを消す）、書き込み可の確認、macOS の隔離属性の除去
│       ├── fsutil/         # 一時ファイル→リネームのアトミック書き込み、異常終了時の一時ファイル掃除
│       ├── httpclient/     # ベンダー API アダプターが共通で使う HTTP クライアント（別ホストへのリダイレクトでは独自認証ヘッダーを引き継がない）
│       ├── safefetch/      # ベンダー API が返したダウンロード URL の検証（https 以外と、公開インターネット以外のアドレス（ループバック・リンクローカル・プライベート・マルチキャスト・CGNAT などの IANA 特殊用途範囲。IPv4 を埋め込んだ IPv6 は埋め込み先で判定）への接続を拒否）
│       ├── facesim/        # 顔の同一性の局所計測（ONNX Runtime で YuNet / SFace をプロセス内実行、外部送信なし。`model-adapters.md` §10.1）
│       ├── facefusion/     # 外部ツール FaceFusion（顔の入れ替え）の検出・モデルの表とライセンスの級・`headless-run` の起動（同梱しない。`gentest/face-swap.md`）
│       ├── textutil/       # 文字列ヘルパー（ルーン単位の切り詰め `TruncateRunes` / `TruncateRunesEllipsis`、ID の短縮 `ShortID`）。domain からは使わない
│       ├── testenv/        # テストの共通ヘルパー: ffmpeg が無いときの扱い（`MissingFFmpeg`: ローカルは Skip、`CI=true` では失敗）、並列実行（`Parallel`: 並列数を 8 に絞る）、ffmpeg の素材（`FFmpegFile` / `PatternVideo`: プロセスごとに 1 回だけ作り共有する）、期限の起点（`EndsAfterFirstRequest`: 最初のリクエストをサーバが受けてから一定時間後に終わる ctx。固定の期限だと負荷時に最初のリクエストの前に切れる。`CountGets`: ジョブ API のハンドラが受けた GET＝最初の状態確認を数える。受理前の POST では起点にならないため。`CPUTime`: 処理が使った CPU 時間を測る（Linux はスレッドの CPU 時間）。`Starvation`: 一定量の CPU 仕事が使った CPU 時間の何倍の時計時間を要したか（空いたマシンでは 1。Linux 以外は常に 1）。時計の上限に掛けると、負荷でスケジュールされない時間を遅さと取り違えて落ちるのを防ぎつつ、空いたマシンでは時計のままの厳しさを保つ。ロックや I/O の待ちは赦さない）
│       ├── bgwork/         # 専用ゴルーチンで動かす処理の panic をログに落とす（`RunSafely`）と、起こし合図をまとめて 1 本のワーカーで走らせる `Worker`、専用ゴルーチンで起こした処理の終了を待てる `Group`（サーバー全体を落とさない）
│       ├── version/        # ビルドが埋め込む版（`Version`。開発ビルドは `dev`）と署名の公開鍵（`ReleasePublicKey`）、更新を確認するリポジトリ（このリポジトリ自身。`GitHubOwner` / `GitHubRepo`）
│       ├── keylock/        # キー別のロック（`Locker`）。待機側は ctx のキャンセルで諦められ、エントリは保持・待機中だけ存在する（キーの数だけ増え続けない）。service 層専用ではなく、`agent/orchestrator`（Project ごとの `advance` を 1 度に 1 つに直列化）、`service/take.go`（`compose` のみ。Shot ごと）、`service/editor.go`（`stage` / `auto` / `preview`）、`previewcache`（ファイルごと）が使う
│       ├── media/          # ffmpeg / ffprobe（Take の解像度・フレームレート取得、4K プロキシ・サムネイル、部分採用の合成）。実行には上限時間があり、超えたら強制終了して `ErrTimeout` で失敗にする（キャンセルとは区別する。値は `spec/requirements/non-functional.md` §3）。ffmpeg / ffprobe の探し方（設定したパス → `PATH` → macOS の Homebrew の場所 → ボタンで取得して入れたもの）は `media/locate`（`ffmpeg-lookup.md`）、取得して入れる処理（固定した版のカタログ・SHA-256 の検証・原子的な導入）は `media/ffmpegdl`（`ffmpeg-download.md`）。演出の描画は `media/picture`（比率合わせ・切り抜き・Motion）・`media/look`（ルック）・`media/flare`（オーバーレイ）・`media/overlay`（テロップ。画像で描くのは `overlay/rich`）、Take の動きと黒帯の測定は `media/measure`（描画の順は [../components/overview.md](../components/overview.md) §1.1）
│       ├── previewcache/   # プレビューファイル（Take の 4K のプロキシ・サムネイルと Rough Cut のプレビュー `edit-<版ID>.mp4`）を `assets/.previews` に 1 度だけ作る（`Path` がファイルを `.previews` 直下に固定する）。同じファイルへの同時要求は 1 回の ffmpeg 実行を待ち、作る処理はクライアントの切断では止めない（サービスの `Close` で止める）。失敗は 10 分覚えて再実行しない（`ErrFailedRecently`）。高さの判定（`Tall`）も Take ごとに覚える。合計が上限（4 GiB）を超えたら最後に使われた（`Make` で要求された）のが古いものから削除し（`prune`。LRU で、作ってから古いものではない。ファイルが既にあるときも `Make` が更新時刻を更新する）、Take のアーカイブでその Take の分も消す。合計は `Size()` で Storage 画面に出す（`PreviewBytes`）。強制終了で残った変換の一時ファイル（`.<名前>.ffmpeg.tmp`）は `Size()` にも `prune` にも入らないので、起動時の `fsutil.RemoveStaleTemp`（`assets` 配下を再帰して、`.` で始まり `.tmp` で終わるファイルを消す。`.previews` も対象）が消す（`app` の `buildServices`、Queue 開始前。`previewcache` 自身は掃除しない）。`service` の `core.previews`（`wiring.go` が作る）が持ち、`take_media.go` / `editor_export.go` / `policy.go` が使う
│       ├── apperr/         # 人が読む失敗の共通の形（コード・原因と対処の文（日本語と英語のカタログ）・助けになる設定画面・機械が返した詳細）。画面・MCP ツール・結果の履歴が同じ文を引く（`spec/architecture/errors.md`）
│       │   └── errmap/     # ComfyUI・ベンダー・LLM・ネットワーク・ディスクなど外から来たエラーを `apperr` のコードへ写す。見分けられない失敗は `CodeUnknown` で、相関 ID を付けてログに出す
│       ├── failreport/     # ffmpeg の失敗をサービスが伝えるための文（共通エラーと、利用者が読む原因と対処。原因が分からない失敗にはログと共有するエラー ID を付ける）。サービスの下・`errmap` の上
│       ├── worktrack/      # ジョブ表に行が無い作業（動画の書き出し・音声の段・Editor Judge・ワークフローの実行・ボイストレーニング・Codex の導入・ffmpeg のダウンロード）のメモリ上の記録。ジョブ一覧が読む。永続しない（`spec/components/jobs-screen.md` §2）
│       ├── imgprep/        # ControlNet のワークフローの制御画像（Canny のエッジ）を mam の中で純 Go で作る（Issue #993。`spec/architecture/model-manager/custom-nodes.md` §5.1）
│       ├── modelfilter/    # モデルを一覧する画面・MCP ツールが共通で使う絞り込みの条件（`Condition`。クエリ文字列と JSON で同じ言葉）と、それに 1 件を照らす `Match`（Issue #1011。`spec/architecture/model-manager/model-filter.md`）
│       ├── licenses/       # 設定画面「第三者のライセンス」が並べるライセンスの一覧（`Catalog`。いまの出どころは `THIRD_PARTY_NOTICES.md`。`spec/components/settings-screen-licenses.md`）
│       ├── planadvice/     # 企画のジョブが止まったときに、先へ進むためにすることの案内（失敗の文はオーケストレーターが書いたものを並べて出す。Issue #1001）
│       ├── characterdraft/ # LLM の API キーが無く企画が止まったとき、Brief に添えた画像から LLM を使わずに Project の登場人物の下書き（仮の名前と顔の参照画像だけ）を作る（Issue #1022）
│       ├── chatgpt/        # ChatGPT でのサインイン（公式の「Sign in with ChatGPT」と、オプトインの非公式な画像生成用の Codex 公開クライアントの 2 系統。トークンは系統ごとに OS のセキュアストレージ（`tokenstore/`）に置く。`oauth/`: OAuth 2.0 / OIDC、`codex/`: Codex の app-server 経由のログイン、`chatgpttest/`: テスト用の偽の auth.openai.com。`spec/architecture/chatgpt-signin.md`）
│       ├── mcp/            # MCP サーバー（`spec/architecture/mcp.md`、ツールの足し方は `mcp/README.md`、ツール一覧は `spec/api/mcp-tools.md`）
│       │   ├── bind/       # 待ち受けるアドレスの規則と `mcp.json`
│       │   ├── server/     # Streamable HTTP・ベアラー認証・Origin 検査・リスナーのライブ切り替え（`Manager`）
│       │   ├── mcpkit/     # `Registrar`・エラー写像・ジョブ・ファイル。ツールのパッケージには依存しない（`mcptest/`: ツールのテスト用のインメモリ MCP クライアント）
│       │   ├── tools/      # ドメインごとのツール（`tools/<ドメイン>`。`Register(r, svc)` を公開する）
│       │   └── toolset/    # 全ツールパッケージの `Register` を並べる 1 ファイル（`all.go`）
│       ├── modelmgr/       # ローカルモデル管理（同梱の ComfyUI の導入・起動、モデルのカタログ・導入・Hugging Face からの取り込み・LoRA の取り込み、ローカルランタイム。`spec/architecture/model-manager/model-manager.md`・`local-runtime.md`）
│       │   ├── catalog/ store/ engine/ extract/ fetch/ proc/ track/ upstream/
│       │   │               # `catalog`: 導入できるモデルと固定した ComfyUI のエンジン（バイナリに埋め込んだデータ。URL は固定し SHA-256・サイズを持つ）、`store`: エンジンとモデルの置き場とその記録、`engine`: 同梱の ComfyUI の導入、`extract`: ポータブルの 7z の展開、`fetch`: 取得する URL の許可、`proc`: ComfyUI とローカルランタイムを mam の子プロセスとして動かす、`track`: ジョブの進み具合（メモリ上）、`upstream`: カタログの固定を上流と照合する（`cmd/upstreamcheck` が呼ぶ）
│       │   ├── gpu/ detect/ vramfit/ adult/
│       │   │               # `gpu`: GPU の検出と ComfyUI のビルドの選択、`detect`: すでにある ComfyUI の検出、`vramfit`: モデルの VRAM の目安に GPU が足りるかの判定（Issue #927）、`adult`: 成人向けモデルの判定
│       │   ├── hf/ hfplan/ lorafile/
│       │   │               # `hf`: Hugging Face の検索・ファイル一覧・ヘッダーの読み取り（ファイルは取らない）、`hfplan`: 取り込めるファイル・入れる先・GPU に載るかの判断、`lorafile`: 利用者が選んだ LoRA ファイルの検査（Issue #1119）
│       │   └── nodecat/ nodes/ runtime/ lipsync/
│       │                   # `nodecat`: 同梱の ComfyUI が読んでよいカスタムノードの許可リスト、`nodes`: その導入・検査・削除、`runtime`: ローカルのランタイム（GPT-SoVITS・MuseTalk）の導入、`lipsync`: ローカルの口パク（MuseTalk 1.5）のクライアント
│       ├── domain/         # Project/Scene/Shot/Take/WorldState等のドメインモデル。サブパッケージ `bundlepath/` は Project バンドルの ID・ファイルパスの検証（`ValidID` / `ValidFilePath`。行数上限のため分けた）
│       ├── repository/     # SQLite アクセス層（domainのみに依存）
│       │   ├── bundle/ review/ # bundle: Project バンドルの書き出し・取り込み（行の検証と全テーブル一覧を持つ）。review: チームコラボレーション（レビュー依頼・返答・コメント）の永続化。どちらも `repository` の接続・エラーに依存
│       │   ├── jobrecent/  # `job` テーブルの読み取り（新しい N 件＋終わっていないもの。ジョブ一覧の画面が使う。#980）
│       │   ├── testdb/     # テスト専用。マイグレーション済みの DB を 1 回だけ作り（`migratedTemplate`）、テストごとにファイルを複製して渡す（`Path` / `Open`）。本番コードから import しない
│       │   └── migrations/ # goose 形式の SQL マイグレーション（タイムスタンプ版、go:embed、起動時に自動適用）
│       ├── bundlezip/      # Project バンドルの ZIP（`manifest.json`・`data.json`・`assets/`）の書き出し・読み取り・検証（サイズ・パス）・アセットディレクトリへの展開。DB は触らない（`service.BundleService` が `repository/bundle` と組み合わせる）
│       ├── credential/     # OSセキュアストレージ（Keychain/Credential Manager/Secret Service）経由の外部モデルAPIキー保存・取得。`credentialtest/` はテスト専用の `credential.Store`（`Memory`・戻らない `Blocking`。テストごとに持つ。本番コードから import しない）
│       ├── agent/          # Producer/Writer/Director/Storyboard/ArtDirector/PromptPlanner/ModelAdapter/
│       │   │               # VideoJudge/RepairAgent/EditorAgent/AudioDirector/FinalQC/Orchestrator
│       │   ├── artdirector/ audiodirector/ commandinterpreter/ continuation/ editor/ finalqc/
│       │   │   generation/ judge/ modeladapter/ promptplanner/ repair/ stateextractor/
│       │   │               # 同名の Agent / Orchestrator（Art Director、Audio Director、Command Interpreter、Continue Agent、Editor Agent + Editor Judge、Final QC、Generation Orchestrator、AI Video Judge、Model Adapter、Prompt Planner、Repair Agent、State Extractor）。`modeladapter/configcheck/` は Model Adapter 設定（`modeladapter.Config`）の整合性検査（`Validate`）と、読み込んで検査する `Load`。`modeladapter/aspectsize/` は Brief の縦横比（`domain.BriefAspectRatios`）ごとの画像サイズ（GPT Image 2・FLUX.2）。GPT Image は向き（縦長・横長・正方形）で決め、FLUX.2 は表に無い縦横比を `domain.DefaultAspectRatio` のサイズにする。`repair/escalation/` は自動 Repair ループが Shot ごとに「どの Judge 結果についてユーザーに確認したか」を 1 件だけ覚える `Memory`（`Ask` / `Forget`。新しい結果で置き換わり、確認待ちでなくなった Shot は忘れる。同じ状態で二度確認しない）
│       │   ├── jev/        # TypeSafe Jev クライアント（Repair Agent のシャドー実行、model-adapters.md §4.5）
│       │   ├── cloudenhance/ # 「動画を大きくする」「動画をなめらかにする」が、ローカルの ComfyUI のワークフロー（SeedVR2・RIFE）と有料のクラウド（Topaz Video API）で共有する操作・元動画の事実・出力への要求・`Cloud` インターフェース（Issue #1031）
│       │   ├── topaz/      # Topaz Video API のクライアント（見積り → 承認 → アップロード → 処理 → ダウンロード）。`cloudenhance.Cloud` を実装する（Issue #1031）
│       │   ├── genplan/    # AUTO の生成を始める前に示す、有料の生成の計画（どの Shot に Reference Pack を付け、どの動画モデルで何 Take 作るか）と見積り。価格を決められないものは「不明」にする（`spec/spec.md` §4.3）
│       │   ├── gentestchat/ # 単発生成の画面のチャットの LLM 側（Reasoning LLM が 1 手ずつ JSON のアクションで答える。Issue #1138。`spec/architecture/gentest/gentest-chat.md`）
│       │   ├── imagematch/ # プロンプトマッチの Reasoning LLM 側（参考画像から英語のプロンプトを書く `Describe`・似ている度の `Compare`・差分と利用者の言葉からの `Revise`。Issue #916）
│       │   ├── prompttranslate/ # 単発生成のプロンプトを Reasoning LLM で英語にする（Prompt Planner の割り当ての経路で推論し、トークン単位で見積りに入れる。`spec/architecture/gentest/gentest.md` §3.1）
│       │   ├── resilience/ # LLM Adapter と Model Adapter が共有するサーキットブレーカーと指数バックオフ再試行
│       │   ├── briefing/   # チャット発言からの Creative Brief 抽出（Extractor インターフェース。M1 はルールベース、LLM 版は Reasoning LLM Adapter の Issue で差し替え）と、その規則（Subject の読み取りと否定・一般的な答えの拒否、明示した変更だけが上書きする規則、掲載先ごとの推奨値の表、確認カード「この内容でよいですか？」と FULL AUTO / KEY CHECK の開始条件。#1114）
│       │   ├── llm/        # Reasoning LLM Adapter（Agent ごとのプライマリ/代替プロバイダーを設定値から解決。指数バックオフ再試行・プロバイダー単位サーキットブレーカー・代替へのルーティング。Anthropic/OpenAI/Google の HTTP バックエンド）
│       │   ├── planning/   # 企画〜Shot 計画の Agent（Producer/Writer/Director/Storyboard）。llm.Completer 経由で推論し、構造化出力を検証する
│       │   ├── orchestrator/ # Orchestrator Agent。Core State Machine の遷移を永続化し、plan ジョブとして Producer → Writer →（承認）→ Director → Storyboard を実行する
│       │   └── jobqueue/   # 内部ジョブキュー（goroutineワーカー。ジョブは job テーブルに永続化し、再起動時に復旧）
│       ├── service/        # アプリケーションサービス層（agentを利用しユースケースを実装）。services.go が DI ルート、wiring.go が機能ごとの `wire*`（plan → judge → generation → repair → director → continuity → editor の順）とジョブキューの `OnChange` を最後に 1 つだけ登録する `watchJobs`
│       │   ├── appupdate/  # 自動更新の状態（`View`）・手動確認（`CheckNow`）・起動 1 分後と 6 時間ごとのスケジュール（`Start`）。Wails 版だけが組み立てる（`desktop.md` §6）
│       │   ├── audiosettings/ # Audio Director のプロバイダーの選択（`audio.json` の `voice_provider` / `lip_sync_provider` / `fallback_to_cloud` の読み書き。`Service.Load`・`Save`・`View`・`Preflight` / `Settle`）。`GenerateAudio` が実行のたびに設定を読み、「ローカルが使えないときはクラウド」がオンのときだけ、実行の開始前の検査でその実行の全体をクラウドに切り替える（`model-adapters-m3.md` §14.10）
│       │   ├── chatbrief/  # チャット発言が Brief に何を意味するか（質問への回答・確認カードへの承認・発言からの抜き出し）を決めて Turn に足す（`Planner`。`service` が行数の上限を超えているためサブパッケージ）。テストは `service` の公開 API 越しに、値域外の回答の聞き直しと、最初の発言の主人公が曖昧な答えで失われないシナリオ（#1114）を確かめる
│       │   ├── finalframe/ # テスト専用（`unix` のみ。非テストの `.go` は無い）。Continue Agent に渡す最終フレームの元になる Take ファイルの選び方を `service` の公開 API 越しに確かめる回帰テスト
│       │   ├── joblist/    # ジョブ一覧の読み取り専用サービス（`job` テーブルの行に、種類ごとの対象・進み具合・行き先を足す。#980。spec/components/jobs-screen.md）
│       │   ├── modelsettings/ # 全体の設定画面の「画像・動画モデル」の保存先（`models.json` の `images` / `policies` の読み書き。`Service`・`InvalidError`・`ErrPinned`）。`service` の行数基準値のために別パッケージにしてあり、`service` は import しない。同じ理由の別パッケージに、「LLM の割り当て」の `llm.json`（`routes`）の読み書きの `llmassign/`（`Service`・`InvalidError`・`ErrPinned`）と、両者が使う設定 JSON の読み書きの `settingsfile/`（`Read` / `Write`。他のキーを残して書く）がある
│       │   ├── servicetest/ # テスト専用。`service.New` に `t.Cleanup(svc.Close)` を付けて組み立てる（`New`）。本番コードから import しない
│       │   ├── takepreview/ # テスト専用（`unix` のみ。非テストの `.go` は無い）。`TakeService.Video` / `Thumbnail` の Take のプレビューを実 ffmpeg で確かめる回帰テスト
│       │   └── updater/    # 自動更新の GitHub 照会・ダウンロード・チェックサムと ed25519 署名の検証・安全ゲート（`SafeGate`）。サブパッケージ `tempcleanup/`（古いダウンロードの掃除）・`checkflow/`（テスト専用）
│       ├── router/         # ページ(pages.go)/アクション(actions.go)/API(api.go, Huma)ルート定義。全体の設定画面（`GET /settings` と、「LLM の割り当て」「画像・動画モデル」の PUT / DELETE）のルートとそのサービスは `router/settingsroutes/`（`New` / `Register`）にあり、`router.Options.Settings` で `router.New` に渡す（`Settings` が nil なら画面は API キーの区画だけで、PUT / DELETE のルートは無い。`router` と `service` の行数基準値のため）（`router/stack/` はミドルウェア〜ルート全体の配線だけを確かめるテスト専用、`router/swap/` はメモ・参照ライブラリの操作が差し替える範囲を確かめる回帰テスト専用）
│       └── web/
│           ├── a11y/       # テスト専用（非テストの `.go` は無い・本番コードから import しない）。配色（`text-neutral-500` を使わない）、Input / Select / Textarea と Lit のフィールドの枠線のコントラスト 3:1（WCAG 1.4.11）、一覧の行ごとの操作ボタンの accessible name が行ごとに一意であること（`atoms.RowLabel` 経由）、`data-focus-key` の値がラベルや並びが変わっても行ごとに安定していること（`spec/components/overview.md` §5.2 の規約）を確かめる回帰テスト
│           ├── handler/    # projects.go, chat.go, scenes.go, generation.go, take.go, director.go, editor.go, branch.go, settings.go ...（機能ごと）。全体の設定画面の「画像・動画モデル」のモーダル・行ごとの保存・全体の PUT / DELETE は `handler/settings/media/`（`handlers.go`・`view.go`。行数基準値のために別パッケージ）、「LLM の割り当て」のは `handler/settings/llm/`
│           ├── handler/appupdate/ # 全体の設定画面の「バージョンとアップデート」（`SectionData`・`POST /settings/update/check` の `Check`）。`handler` の行数基準値のためサブパッケージにしている
│           ├── health/     # `GET /healthz` と `GET /api/v1/health` が共有するレディネス JSON の応答（`Response` / `Handler`）。Templ / HTMX の `handler/` から切り離してあり、`router/` が `service.HealthService` とともに使う
│           ├── middleware/  # CSRF、ループバック限定ガード、セキュリティヘッダ（CSP）、ロギング/リカバリ
│           ├── paths/       # ルート URL の組み立て（ハンドラーとテンプレートで共有）
│           ├── selector/    # `hx-target` の ID セレクタの組み立て（`selector.ID`。外部由来の ID を CSS エスケープする。手で `#shot-` + ID と連結しない。`paths/` の隣）
│           ├── atoms/       # button, badge, field, spinner, toast 等
│           ├── molecules/   # shot_card, locktoggle/(AUTO/MANUAL/LOCK), notecard/, take_card, world_state_field, approval_card, escalation_card 等
│           ├── organisms/   # chat_workspace, shot_inspector, take_comparison 等（Brief フォームはサブパッケージ `briefform/`）。編集画面の部品はサブパッケージ `editorpanel/`（`panel.templ`・`stages.templ`・`data.go`・`audio.go`）、World State の画面部品はサブパッケージ `worldstate/`（`view.templ`・`responses.templ`・`data.go`）、Series 画面の部品はサブパッケージ `seriesview/`（`view.templ`）、Scene / Shot 画面の部品はサブパッケージ `sceneshot/`（`view.templ`・`responses.templ`・`data.go`）、メモ一覧は `notelist/`（`list.templ`・`onpage.go`）、オーナー側のレビュー一覧は `reviewlist/`（`list.templ`）、Shot Inspector は `shotinspector/`（`view.templ`・`data.go`）、Brand Template は `brandtemplate/`（`panel.templ`）、API キーのパネルは `credentialpanel/`（`panel.templ`）、画像・動画モデルの割り当ては `settings/media/`（`section.templ`・`modal.templ`）、LLM の割り当ては `settings/llm/`（`section.templ`・`modal.templ`）、テスト専用の `a11y/`（非テストの `.go` は無い・本番コードから import しない。organisms 直下から移した a11y・Branch ツリー（tree ロールを付けない入れ子の `<ul>`・`aria-current`）の描画テストで、行数基準値のために分けてある）。設定画面の「バージョンとアップデート」は `updatepanel/`
│           ├── pages/       # projects_page, chat_workspace_page, brief_page, editor_page 等
│           └── layout/      # レイアウトラッパー
└── static/
    ├── embed.go            # src/dist を go:embed（`static.Dist()`）
    ├── package.json        # esbuild / Tailwind / htmx / Lit / vitest（lib）/ @web/test-runner（Lit コンポーネント、`*.wtest.ts`）
    ├── biome.json          # TypeScript の整形・lint（Biome）の設定。`make fmt` / `make fmt-check` / `make lint-static` が使う
    ├── build.mjs           # esbuild（JS）+ Tailwind（CSS）のビルド・ウォッチ
    └── src/
        ├── main.ts         # エントリーポイント。htmx へ CSRF トークンを付与、Lit コンポーネントを import、その場保存するコントロールの保存失敗時の巻き戻し（`installSaveOnChangeRevert`）・swap 後のフォーカス復帰（`installFocusRestore`）・履歴スナップショットの後始末（`installHistorySnapshotHygiene`）を組み込む
        ├── chat.ts         # Chat Workspace の挙動（WebSocket で更新通知を受け、フラグメントを再取得）
        ├── shot.ts         # 生成中 Shot の進捗表示
        ├── ajax.ts         # chat.ts / shot.ts 用の htmx.ajax ラッパー
        ├── components/
        │   ├── video-player/         # mam-video-player
        │   ├── timeline-editor/      # mam-timeline-editor
        │   ├── take-comparator/      # mam-take-comparator
        │   ├── save-on-change/       # 変更でその場保存するコントロール（`hx-trigger="change"` の MODE・Production Template・Quality・Confirmation Level）が保存に失敗したとき、値を保存済みの値へ戻す。`main.ts` が `htmx:afterRequest` で組み込む（Lit ではない）
        │   ├── focus-restore/        # 利用者の操作で始まった htmx の swap（`HX-Trigger` 起点の再読込・`hx-swap-oob` を含む）が、フォーカス中のコントロールを消した、または `hx-disabled-elt` で `disabled` にしたとき、差し替え後の同じコントロールへフォーカスを戻す（`htmx:beforeRequest` / `beforeSwap` / `afterSwap` / `afterRequest`。`main.ts` が組み込む。Lit ではない。詳細は [components/overview.md](../components/overview.md) §5.2）。Lit コンポーネント（`take-comparator/`・`timeline-editor/timeline-focus.ts`）向けの `lit-focus.ts`（`focusAfterUpdate()`・`focusFirst()`）と、テスト用の `focus-assert.ts` も置く
        │   ├── scroll/               # 取り直しで描き直された `data-keep-scroll` の箱（単発生成の比較表）を、読んでいた位置へ戻す（`keep-scroll.ts`。Issue #940。`main.ts` が `installKeepScroll()` で組み込む。Lit ではない）
        │   ├── poll/                 # `hx-trigger="every …"` の要求を、タブが隠れているあいだと区画の動画・音声が再生中のあいだは出さない（`poll-guard.ts`。Issue #925。`main.ts` が `installPollGuard()` で組み込む。更新ボタン `molecules/refresh.Bar` の要求は人の要求なので止めない。Issue #962）
        │   ├── alert/                # アラート（`#alert-region`）。操作が通らなかったこと（LOCK 違反・予算超過・要求の失敗）を、閉じるまで出す
        │   ├── toast/                # トースト（`#toast-region`）。うまくいったことを短く 1 つだけ出し、3 秒で消える
        │   ├── confirm/              # 確認のモーダル（`confirmDialog`）。ブラウザの `confirm()` の代わり。`testkit.ts` はテスト用の差し替え
        │   ├── modal/                # 設定画面のモーダル（`<dialog id="mam-modal">`。本体は HTMX が埋める。`spec/components/shared-ui-parts.md` §4）
        │   ├── scrim/                # モーダルの `<dialog>` の外（`::backdrop`）をクリックして閉じる（Esc と同じ。Ousiass UI ガイド O1）
        │   ├── inline-dialog/        # モデル管理の問い（成人向けモデルの年齢確認・モデルのライセンス）を `<dialog data-inline-dialog-host>` で中央のモーダルとして開く
        │   ├── help/                 # 画面の「?」のヘルプ（`popover`。`spec/components/shared-ui-parts.md` §9）
        │   ├── copy/                 # 一度だけ見せる値（MCP のトークンなど）の「コピー」ボタン
        │   ├── restart/              # 設定の保存のあとに「再起動して反映」のパネルを読み直す
        │   ├── sidenav/              # サイドメニューの折りたたみ状態（Cookie。`spec/components/side-menu.md` §4）
        │   ├── theme/                # 配色テーマの選択（Cookie。サーバーの `themestate` が同じ Cookie から `<html data-theme>` を描く）
        │   ├── ripple/               # ボタンを押した点から広がる波紋（Ousiass UI ガイド M4）
        │   ├── slider/               # 共通のスライダー（レールの塗りを値から書く。Issue #955）
        │   ├── comfy-frame/          # `<mam-comfy-frame>`: ComfyUI のノード画面を iframe で出す（`spec/architecture/comfy/comfy-embedding.md`）
        │   ├── model-pick/           # モデルの絞り込みと選択（全モデル一覧の画面で共通。絞り込みはサーバーへの要求で、このスクリプトは絞らない。Issue #1011）
        │   ├── lora-import/          # モデル管理の「ファイルを追加」（LoRA ファイルの送信前の検査と転送の進み具合。Issue #1119）
        │   ├── mask-paint/           # `<mam-mask-paint>`: 描き直す部分のマスクを描く（`spec/components/gentest-screen.md`）
        │   ├── prompt-weight/        # `<mam-prompt-weight>`・`<mam-weight-help>`・`<mam-weight-note>`: プロンプトの語のウェイト（`(語:1.2)`）を書かずに入れるバー（`spec/components/gentest-tiers.md`）
        │   ├── gentest/              # 単発生成のフォーム（詳細設定 `advanced.ts`・入力画像 `inputs.ts`・拡大表示 `lightbox.ts`・プロンプトマッチ `match.ts`・結果の ZIP の選択 `export/`・動画の入力画像の役割 `roles/`）
        │   ├── gentest-tiers/        # かんたん（`easy.ts`）・こだわり（`refine.ts`）の段と、画面に出す値（`exposed.ts`）・レシピ（`recipe.ts`）。`spec/components/gentest-tiers.md`
        │   ├── gentest-chat/         # 単発生成のチャット（`chat.ts`。スレッドとカードはサーバーが返し、ここはブラウザ側の動き。`spec/components/gentest-chat.md`）
        │   ├── gentest-gpt/          # 単発生成のフォームの「GPT Image 2.6 の設定」の区画（複雑さ・出力形式・GIF のコマ数。Issue #1096）
        │   ├── gentest-lora/         # LoRA の選択の下の注（分かっていること・ベースモデルが合わない警告・推奨の強さ。Issue #1119）
        │   ├── gentest-history/      # テストだけ（`history-pages.wtest.ts`: 単発生成の履歴のページ送り。Issue #1079）
        │   ├── gentest-results/      # テストだけ（`result-modal.wtest.ts`: 履歴の結果の詳細モーダル。Issue #1004）
        │   ├── layout/               # テストだけ（`*.wtest.ts`: 実際の Tailwind CSS での描画の検査。フォーカスリング・長い名前・モデル管理のカードの列・横スクロールしないこと）
        │   ├── test/                 # テストだけ（`*.wtest.ts` と `ws-handler-error.test.ts`: 画面をまたぐ動き。チャットの URL・切れた接続・htmx の履歴・Review Workspace・Shot カードの再取得・トーストの重複・最上位ノードの swap）
        │   ├── testdata/             # テストが読む HTML などの固定データと、テスト用の差し替え（`fakes.ts`: `lib/api` の `fetch` と `lib/ws` の `WebSocket`）
        │   └── lib/
        │       ├── api.ts            # CSRFトークン自動付与のHTTPクライアント
        │       ├── ajax.ts / errors.ts / ui/connection-notice.ts (+ components/toast, alert, confirm, scrim) # フラグメント再取得・エラー表示
        │       ├── history.ts / htmx-config.ts / sync.ts / thread.ts / shot.ts # htmx 履歴・設定・直列再取得・スレッド操作
        │       ├── ui/               # badge.ts / button.ts / dropzone.ts / fade.ts / icon.ts / connection-notice.ts: 見た目の部品（クラス・アイコン・フェード・接続断の通知）
        │       ├── ws.ts
        │       ├── query.ts          # `selfAndDescendants`: htmx の outerHTML swap で `htmx:load` が届く最上位ノード自身も含めて要素を探す
        │       ├── logger.ts
        │       ├── video.ts          # フレーム精度シーク・タイムコード変換
        │       ├── timeline-model.ts # タイムライン共通データモデル
        │       └── edit-model.ts     # 編集画面のクリップ操作モデル
        ├── css/
        └── dist/                     # ビルド成果物（git 管理外。.gitkeep のみコミット）
```

### レイヤー依存ルール

```
handler → service → agent → repository → domain
                        ↓
   Templ テンプレート（atoms/molecules/organisms/pages）
```

- `domain/`: 他レイヤーに依存しない
- `repository/`: `domain/` のみに依存
- `agent/`: `domain/`, `repository/`, Model Adapter経由の外部API呼び出しに依存
- `service/`: `domain/`, `repository/`, `agent/` に依存。ユースケース単位のオーケストレーション
- `web/handler/`: `service/`, `domain/` に依存。`repository/`・`agent/` を直接使わない
- `web/health/`: `service/`（`HealthService` / `HealthStatus`）だけに依存し、`handler/` とは互いに参照しない。`router/` が `GET /healthz` と `GET /api/v1/health` に使う
- `router/`: `handler/` を参照してルートを定義（設定画面のルートは `router/settingsroutes/` を `router.Options.Settings` 経由で受ける）
- `service/Services`（`service/services.go`）が DI ルート。`internal/app`（`app.Run` → `buildServices`）がインフラ（DB・ジョブキュー・認証情報ストア・ロガー）を生成して `service.New(Deps)` に渡し、`router.New(services, opts)` が `services` を各ルート登録関数へ渡す。`service.New` は `newWiring(deps)` を作り、`service/wiring.go` の `wirePlan` → `wireJudge` → `wireGeneration` → `wireRepair` → `wireDirector` → `wireContinuity` → `wireEditor` → `watchJobs` をこの順に呼ぶ。各 `wire*` は前の `wire*` が設定したものだけを読み、ジョブキューの `OnChange` は `watchJobs` が最後に 1 つだけ登録する（呼び出すエージェントが揃ってから。`Queue` の開始後に登録すると panic する）。新機能は「サービス追加 → Reasoning LLM・ジョブキュー・Model Adapter が要るなら、前提のエージェントより後ろになる `wire*`（無ければ新設）に組み込んで順序の制約を守る → ジョブ状態の変化でチャットを更新するなら `watchJobs` から呼ぶ → `Services` にフィールド追加 → ルートを `pages.go`/`actions.go`/`api.go` に追加」で組み込む。インフラに依存しないサービスは `Services` へのフィールド追加と `wiring.services` の 1 行で済む
- `Services.Close`（`service/services.go`）は、まずジョブ状態の変化で起こした後続処理（Repair / Retake Loop と生成の follow-up。`bgwork.Group`）の終了を待ち（以後の起動は受け付けない。後続処理が Worker を起こすため先頭で待つ）、次に editor の再開 Worker など `Services` が持つバックグラウンドの Worker を止め、実行中のプレビュー変換（`previewcache`）も取り消す（クライアントの切断では止めないが、停止では止める）。ジョブ状態の変化がこの Worker を起こすため、**ジョブキューを止めた後・DB を閉じる前**に呼ぶ（`app/services.go` は `closers` を逆順に走らせるので、`services.Close` を `jobs.Stop` より前に積む）。`Services` に Worker を足す機能は、その停止を `Close` に足してこの順序を守る。テストでは `servicetest.New` が DB を閉じるクリーンアップより後に `Close` を登録し、先に走らせる
- レイヤー依存ルールは `.golangci.yml` の depguard で機械的に検査する（違反はlintエラー）
- 関数の複雑度（循環的 25・認知的 50 超）も `.golangci.yml` の `gocyclo` / `gocognit` で検査する。既存の超過関数は除外ルールで 1 関数ずつ（ファイルと複雑度の範囲まで固定して）許可し、新規の超過と悪化を止める（環境構築 spec の「関数の複雑度」節）

## 6. 起動方式（ローカル Web サーバー）

`backend/cmd/server/main.go`（ブラウザ版）は `internal/app` で Gin サーバーを `127.0.0.1:<port>` で起動し、既定ブラウザで `http://127.0.0.1:<port>` を自動的に開く。OS標準のブラウザ（Chrome/Edge/Firefox/Safari）でHALTのSSR+HTMX+Lit UIを表示する。Windows 版（`backend/cmd/wails`）は同じサーバーをネイティブ WebView2 ウィンドウで開く（§11）。

```go
// backend/internal/app（概念コード。cmd/server も cmd/wails も同じ起動処理を呼ぶ）
ginEngine := router.New(services) // Gin *gin.Engine（HALTのSSR+HTMXルート+Huma APIを登録済み）

ln := listenLoopback(preferredPort) // 使用中なら空きポートへフォールバック
srv := &http.Server{Handler: ginEngine}

go srv.Serve(ln)
opts.OnReady(baseURL(ln)) // cmd/server: openBrowser(url) / cmd/wails: window.SetURL(url)
waitForShutdownSignal()
```

- HTMX のフラグメント swap・`hx-boost`・WebSocket はすべて `127.0.0.1` へのループバック HTTP リクエストとして処理する
- 本番ビルドでは `static/src/dist` を `go:embed` し、単一バイナリに同梱する（サーバー・アセットとも1バイナリで完結）
- `internal/router`, `internal/web`, `internal/agent` 等はすべて `http.Handler` 単位で完結しており、実行方式（ブラウザで開く or Wails ウィンドウで開く）に依存しない
- サーバーは `127.0.0.1` のみにバインドし、加えて `LoopbackOnly` ミドルウェアがループバック以外のクライアント・`Host`（DNSリバインディング対策）・`Origin` を 403 で拒否する（`Origin` はループバックのホストであること。さらに `GET/HEAD/OPTIONS` 以外のリクエストと WebSocket のハンドシェイクでは、`Origin` の host:port が `Host` と一致する、つまりこのサーバー自身のオリジンであることを求め、同じループバック上の別ポートのページからのリクエストも拒否する）。CSRF は Cookie（`mam_csrf`、HttpOnly/SameSite=Strict）と `<meta name="csrf-token">` の二重送信方式で、`GET/HEAD/OPTIONS` 以外は `X-CSRF-Token` ヘッダ（htmx・`lib/api.ts`が付与）の一致を必須とする（ボディは読まない。フォームフィールドでの送信は受け付けない）。これらのミドルウェア（`LoopbackOnly`・CSRF・`MaxBody`・`Recovery`）の拒否は、`HX-Request` のリクエストには他のエラーと同じ `text/html` のトースト（`HX-Reswap: none`）で返し、それ以外には JSON（または空ボディ）で返す。htmx がレスポンスを得られなかった場合（`htmx:sendError`/`htmx:timeout`/`htmx:responseError`）は `main.ts` がトーストを表示する
- `SecurityHeaders` ミドルウェア（`LoopbackOnly` の次）が全応答に `Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self' ws://<Host>; img-src 'self' data: blob:; media-src 'self' blob:; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'` と `X-Content-Type-Options: nosniff` を付ける。スクリプトは `/static/app.js` だけで、インライン `<script>`・`eval` は動かない（htmx の `allowScriptTags=false`・`allowEval=false` と二重の防御）。`style-src` が `'unsafe-inline'` なのは Lit の動的な `style` 属性と htmx のインジケーター用 `<style>` のため。`frame-ancestors 'none'` でクリックジャッキングも防ぐ。`ws://<Host>` は古い WebKit が同一オリジンの `ws:` を `'self'` に含めないための明示で、`Host` は `LoopbackOnly` を通ったループバックのホスト:ポートだけを入れる。ハンドラが自分で付ける `Content-Security-Policy`（アセット・動画配信の `sandbox`）は上書きされる
- 設定は `--data-dir`（既定: OS のユーザー設定ディレクトリ配下の `mam`）・`--port`（既定 8787、使用中なら空きポート）・`--no-browser`・`--log-level`（既定 `info`）・`--static-dir`（開発時のみ、ディスクから静的アセットを配信）と、モデル関連の設定（下の `--llm-config` 等）がある。すべてのフラグは、フラグ名を大文字・`_` 区切りにした `MAM_*` 環境変数でも指定できる（`MAM_DATA_DIR`・`MAM_PORT`・`MAM_NO_BROWSER`・`MAM_LOG_LEVEL`・`MAM_STATIC_DIR` と、モデル関連の `MAM_LLM_CONFIG` 等）。フラグは環境変数より優先され（`--port`・`--no-browser` はフラグが無いときだけ環境変数を読む）、環境変数の不正値（数でない・範囲外の `MAM_PORT`、`1/true/yes/on`・`0/false/no/off` 以外の `MAM_NO_BROWSER`、不正な `MAM_LOG_LEVEL`）は起動エラーになる。
- 起動処理は `internal/app` が持ち、`cmd/server` と `cmd/wails` は表示の仕方（ブラウザを開く／ウィンドウに URL を読み込む）だけが違う。どちらも同じ `127.0.0.1` のサーバーを起動し、設定（フラグ・`MAM_*`）、データディレクトリのロック、ジョブ復旧、グレースフルシャットダウン（時間切れの残リクエストは中断する）は共通である
- データディレクトリは起動時に排他ロック（`<data-dir>/.mam.lock`、OS のファイルロック。プロセスが死ねば OS が解放する）を取る。同じディレクトリで 2 つ目のインスタンスを起動するとエラーで終了し、実行中のインスタンスの一時ファイルやインポート途中のディレクトリを起動時の掃除（`fsutil.RemoveStaleTemp` / `RemoveStaleImports`）で消すことはない。別の `--data-dir` を指定すれば並行して起動できる。
- 起動時の掃除（`fsutil.RemoveStaleTemp` / `RemoveStaleImports`）は best-effort。削除できないファイルや読めないディレクトリがあっても警告ログを残して走査を続け、起動は止めない（残るのは参照されないゴミだけで、次回の起動で再び掃除される）。
  - `--llm-config`: Reasoning LLM の Agent ごとのプロバイダー割り当て JSON（`model-adapters.md` §2.1）。指定しない（`MAM_LLM_CONFIG` も空の）ときは、データディレクトリの `llm.json` があれば起動時に読み、無ければ既定値を使う（ファイルが無いのはエラーにしない。読めない・JSON として不正・未知のキーがあるときは、指定したファイルと同じく起動エラー）。指定したときはそのファイルだけを読み、データディレクトリの `llm.json` は読まず、設定画面からも書き換えない（運用者が固定したもの）。`config.Config.LLMSettingsFile()` が（パス, 固定されているか）を返す
  - `--model-config`: 画像・動画生成 Model Adapter の設定 JSON（`model-adapters.md` §9.2。Multi-model routing も同じ JSON、`model-adapters-m3.md` §13）。指定しないときはデータディレクトリの `models.json` を `llm.json` と同じ規則で読む（`config.Config.ModelSettingsFile()`）
  - `--judge-config`: AI Video Judge のフレーム抽出と顔類似度の閾値 JSON（`model-adapters.md` §10）
  - `--jev-config`: Repair Agent の TypeSafe Jev シャドー実行（固定バージョン・base URL・タイムアウト・単価）JSON（`model-adapters.md` §11.4）
  - `--face-model-dir`: 顔検出・埋め込みモデルのディレクトリ（既定 `<data-dir>/models`、`model-adapters.md` §10.1）
  - `--onnxruntime-lib`: 顔モデル用 ONNX Runtime 共有ライブラリ（1.23.x、`model-adapters.md` §10.1）。空のとき Windows は `mam.exe` と同じディレクトリの `onnxruntime.dll`（インストーラーが置く）、それ以外はシステムの標準ライブラリ検索
- データディレクトリ配下に `mam.db`（SQLite）・`logs/`・`assets/` を置く
- Huma の対話ドキュメントページは CDN から UI を読み込むため無効化し、OpenAPI 3.1 は `/api/v1/openapi.json` で配信する（外部通信を行わない）

## 7. HTMX ルーティングパターン

HALT の3パターン（ページルート/アクションルート/APIルート）をそのまま適用する。

| パターン | 例 | HX-Request分岐 | 返却 | 登録先 |
|---------|-----|----------------|------|--------|
| ページルート | `GET /projects/:id`, `GET /projects/:id/scenes/:sceneId` | する | フルページ or フラグメント | Gin |
| アクションルート | `POST /shots/:id/generate`, `POST /takes/:id/select`, `PUT /shots/:id/locks` | しない | フラグメントのみ | Gin |
| APIルート | `GET /api/v1/shots/:id/takes`, `GET /api/v1/projects/:id/edit-timeline` | しない | JSON（Lit Web Components向け） | Huma |

Lit Web Components（Video Player/Timeline Editor/Take Comparator）はデータ取得を `/api/v1` の JSON API（GET）で行い、保存・選択などの更新は JSON API の応答がサーバー側から渡すアクションルート（`save_url` / `select_url` など。`PUT /edit-timelines/:id`、`POST /takes/:id/select` 等）へ API クライアント経由の CSRF トークン付き `fetch` で送る。HTMX リクエストはトリガーしない（HALTの境界ルールに従う）。生成進捗は WebSocket（`/ws/shots/:id`）で配信する。チャット画面は、WebSocket（`/ws/projects/:id`）の新着通知を受けて `GET /projects/:id/messages?after=` のフラグメントを HTMX で取得・追記する（WebSocket では本文を配信しない）。再取得の URL はクライアントで組み立てず、サーバーが描画した HTML の `data-messages-url`（`chat_workspace.templ`。全履歴）・`data-next-url`（`message_frame.templ`。そのメッセージより新しいもの）・`data-card-url`（同。カード 1 枚の現在の描画）で渡し、`chat.ts` はそれを読むだけにする（サーバーが次の遷移先を渡す HATEOAS の方針）。

## 8. Lit Web Components 一覧

アプリ名プレフィックス: `mam-`。HALT の使用基準（リアルタイム編集/複雑なD&D/Canvas描画/WebSocket同期）に該当する3コンポーネントのみ実装する。それ以外（Brief フォーム、Inspector、AUTO/MANUAL/LOCKトグル、Branch ツリー等）は HTMX + Templ で実装する。

| コンポーネント | 用途 | 該当基準 |
|--------------|------|---------|
| `<mam-video-player>` | Take/Rough Cutのフレーム精度プレビュー、Judge Issueのフレームマーカー重畳表示 | Canvas描画、WebSocketでの生成進捗同期 |
| `<mam-timeline-editor>` | AI Editorのカット点・尺・トランジション編集 | 複雑なドラッグ＆ドロップ |
| `<mam-take-comparator>` | 複数Takeのスコア比較、区間指定によるPartial Take合成 | 複雑なドラッグ＆ドロップ（区間指定） |

## 9. ビルド / 開発ワークフロー

```makefile
.PHONY: dev
dev:
	@concurrently \
		"air" \
		"templ generate --watch" \
		"npm run dev --prefix static"
```

- `.templ` 編集 → `templ generate --watch` が `_templ.go` を再生成 → `air` が Go 変更を検知しサーバー再起動（`_templ.go` は `go build` だけで動くよう git 管理する）
- `.ts` 編集 → esbuild がバンドル → ブラウザリロードで反映
- `.css` 編集 → Tailwind がビルド → ブラウザリロードで反映
- `make dev` は `MAM_STATIC_DIR=static/src/dist` を設定し、再ビルドのたびにバイナリを作り直さずディスク上のアセットを配信する
- 本番ビルド: `make build`（`scripts/build.sh`）が `templ generate` → `esbuild`（minify） → `tailwind`（minify） → `go build`（`go:embed`で静的アセット同梱、`CGO_ENABLED=0`）を一括実行し `bin/mam` を生成する（`make build-all` = `scripts/build.sh --all` は windows / darwin / linux × amd64 / arm64 の全プラットフォームを `bin/mam-<os>-<arch>` に生成する）。SQLite は純 Go ドライバ（modernc.org/sqlite）のため各 OS/arch へクロスコンパイル可能
- Windows 版: `scripts/package-windows.sh` が上の本番ビルドと同じフロントエンド工程の後に `wails3 package GOOS=windows` を実行し、ポータブル `mam.exe` と NSIS インストーラーを作る（`desktop.md` §4）。ローカルの確認は Windows 上で行う（Wails v3 の `wails3` CLI と NSIS（`makensis`）が必要）
- その他のターゲット: `make test`（Go `-race`（`make test-go`。`go test -json` を `scripts/slow-tests.sh` に流し、3 秒を超えたテストを遅い順に最大 20 件 stderr に一覧する。警告だけで失敗にはしない）+ フロントの vitest + web-test-runner の Lit コンポーネントテスト（Chrome が必要）+ `make test-scripts`（`bash scripts/linterly-baseline_test.sh`・`scripts/makefile_test.sh`・`scripts/slow-tests_test.sh`・`scripts/complexity-ratchet_test.sh`・`scripts/sign-checksums_test.sh`・`scripts/make-checksums_test.sh`・`scripts/third-party-notices_test.sh`・`scripts/check-third-party-notices_test.sh`・`scripts/fetch-onnxruntime_test.sh`・`scripts/fetch-onnxruntime/extract_test.sh`・`scripts/require-tests-passed_test.sh`・`scripts/stress-test_test.sh`。一覧の正は `Makefile` の `test-scripts`。行数基準値・遅いテストの一覧・`Makefile` のターゲット・複雑度の許可リスト・`checksums.txt` の署名と作成・サードパーティ表記の生成と最新かの検査・ONNX Runtime の取得・指定したテストがすべて `PASS` かの検査のテストと、`make stress` のプロセス数の上限と既定のテスト。`jq` は行数基準値と遅いテストの一覧のテストが、`golangci-lint` は複雑度の許可リストのテストが要る））、`make stress`（`scripts/stress-test.sh`。テストのフレークを追うために Go のテストを `-race` で繰り返す。同時に走らせるプロセス数 `JOBS` の既定は 2、上限は 4 で、超える指定は丸めずに断る）、`make lint`（golangci-lint + `tsc --noEmit` + Biome lint）、`make vuln`（`govulncheck ./...` を Linux ホストと Windows ターゲット（`GOOS=windows CGO_ENABLED=0`。`backend/cmd/wails` は `//go:build windows` で Linux の解析に入らないため）の両方で実行する。コードから到達できる既知の脆弱性（標準ライブラリ・依存モジュール）がどちらかにあれば失敗する。`make tools` が入れる `govulncheck` が要る。CI の「Vulnerability check」ステップ。`spec/environment/setup.md` の CI 節）、`make lint-lines`（`scripts/linterly-baseline.sh check`。`.linterly-baseline` より悪化した行数超過があれば失敗する。CI の「Line limit (no regression)」ステップ）、`make linterly-baseline`（同 `update`。基準値の書き換え。`spec/environment/setup.md` の Linterly 節）、`make fmt` / `make fmt-check`（Go・templ に加えてフロントの TypeScript を Biome で整形・検査）

## 10. テスト戦略

HALT のレイヤー別テスト方針を踏襲する。

| レイヤー | 手法 | 検証内容 |
|---------|------|---------|
| Go ハンドラ | `httptest` + HTMLアサーション | 正しいフラグメント/フルページ、ステータスコード |
| Templ テンプレート | `Render()` → HTML文字列アサーション | コンポーネント出力 |
| Agent（Producer/Judge/RepairAgent等） | Go ユニットテスト（外部APIはモック） | Shot Spec変換、Judge出力パース、Repair戦略選択ロジック |
| Lit コンポーネント | `@open-wc/testing` + `@web/test-runner` | 単体の振る舞い |
| シェルスクリプト | `bash scripts/linterly-baseline_test.sh`（`make test-scripts`。JSON の報告を返す偽の `linterly` と一時ディレクトリの基準値で `scripts/linterly-baseline.sh` の判定を検証する）、`scripts/slow-tests_test.sh`（`go test -json` を流して遅いテストの一覧を検証する）、`scripts/complexity-ratchet_test.sh`（使い捨てのモジュールを `.golangci.yml` で lint する）、`scripts/makefile_test.sh`（`Makefile` の全ターゲットと `.gitattributes` の行末・バイナリ指定を検査する）、`scripts/make-checksums_test.sh`（ダミーのファイルで `scripts/make-checksums.sh` が `checksums.txt` に Windows のインストーラーと macOS の dmg だけを載せること、どちらかが無い・版が違うと失敗することを検証する）、`scripts/third-party-notices_test.sh`（偽の `go` と `node` で `scripts/third-party-notices.sh` が表記ファイルを作ること、ライセンスファイルの無い依存で失敗することを検証する）、`scripts/check-third-party-notices_test.sh`（生成スクリプトを差し替えて、`scripts/check-third-party-notices.sh` が出力の違いを失敗にすることを検証する）、`scripts/require-tests-passed_test.sh`（作り置きの `go test -v` の出力で、`scripts/require-tests-passed.sh` が Skip・失敗・出力に無いテストを失敗にすることを検証する）。ほかの `*_test.sh` と一覧の正は `Makefile` の `test-scripts` | 行数基準値スクリプトの check / update の振る舞い、遅いテストの一覧の判定、複雑度の許可リストの判定、`Makefile` の `.PHONY` / `make help`、`checksums.txt` の作成、サードパーティ表記の生成と最新かの検査、実モデルのテストが Skip されていないかの検査 |
| DB を使うテスト | `repository/testdb`（`testdb.Open` / `testdb.Path`）。テストバイナリごとにマイグレーション済みの DB を 1 回だけ作り、テストごとに複製する（マイグレーションの再適用を避ける）。DB の開き方・マイグレーション自体を検証するテスト（`repository/db_test.go` など）は `repository.Open` を直接使う | リポジトリ・サービス・Agent のテストが、他のテストと状態を共有せず速く走る |
| router の HTTP テスト | `internal/router` のフィクスチャ（`newApp` / `newEngine` / `newGenApp` / `newTakeApp` / `newJudgeApp`）は `testenv.Parallel`（並列数 8）で並列に走り、鍵の保管庫は `credentialtest.Memory`。ffmpeg の素材は `testenv.FFmpegFile` / `PatternVideo` がプロセスごとに 1 回だけ作る。`t.Setenv` を使うテストは並列にできないので `newSerialApp` / `newSerialEngine` を使う。3 秒を超えるテストは `make test-go` が一覧に出す | router のテストが直列で数分かかり、同じ素材をテストごとに作る無駄を避ける（`spec/environment/setup.md` の CI 節） |
| `Services` を作るテスト | `service/servicetest`（`servicetest.New`）。`service.New` の後始末として `Services.Close` を登録する（DB を閉じるクリーンアップより後に登録して先に走らせる） | 再開 Worker のゴルーチンが閉じた DB を触らない |
| E2E | 未導入（方針: Playwright で Gin サーバーを直接起動してブラウザから検証する） | HTMXインタラクション込みのユーザーフロー。現状は Go ハンドラ（`internal/router` の `httptest`、HTMX ヘッダ込み）と Lit のブラウザ内テストで層別に検証しており、ブラウザ通しのフローは自動検証されない |

## 11. デスクトップ版（Wails v3: Windows・macOS）

Windows と macOS（Apple Silicon）では、ブラウザ版と同じ `127.0.0.1` のサーバーを `internal/app` で起動し、Wails v3 のネイティブウィンドウ（Windows は WebView2、macOS は WKWebView）がその URL を開く。Gin の `http.Handler` を Wails の AssetServer へ直接渡す方式は、AssetServer が WebSocket を 501 で拒否するため採らない。`LoopbackOnly`・CSRF・WebSocket・Range・アップロードは変更しない。単一インスタンス・終了・起動エラー・パッケージング（NSIS インストーラー）・GitHub Releases への配布・実装時に検証する項目は `spec/architecture/desktop.md` に書く。ブラウザ版の `cmd/server` は全 OS で残す。インストール済みの Windows 版は新しいリリースを自分で確認して入れ替える（自動更新。ヘッドレスの `cmd/server` は更新しない）。流れ・安全ゲート・署名・ユーザー単位のインストールは `spec/architecture/desktop.md` §6 に書く。

## 改訂履歴

[overview.changelog.md](overview.changelog.md) を参照（本文の行数を増やさないよう別ファイルに分けている。環境構築 spec の Linterly 節）。

