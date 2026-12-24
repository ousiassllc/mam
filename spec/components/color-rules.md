# コンポーネント仕様: 色の決まり（用途 → 許可するトークンのクラス）

> **状態: 実装済み。** Issue #867（用途ごとの許可クラス）→ Issue #1036（Ousiass 共通デザインガイドのトークンへ移行）。画面ごとに色のトーンがばらつくのを止めるため、用途ごとの許可クラスを 1 か所に決める。実装は `backend/internal/web/a11y/color_allowlist_test.go` がこの表を機械的に守らせる。

[shared-ui-parts.md](shared-ui-parts.md) §1「見た目の決まり」は、ページ・カード・補助の文字・フォーカスの輪など、一部の用途の色を決めている。この文書はそれを**網羅した**ものにする（§1 から参照する）。[overview.md](overview.md) §3 のコンポーネントはすべてこの表に従う。

## 1. 方針

- **色は Ousiass 共通デザインガイド（brand-guide `5d816f8`）のトークンだけ。** `static/src/css/tokens.css` が唯一の「値を書く場所」で、`--ink` `--bone` `--mute` `--surface` `--border` `--accent` `--accent-soft` `--focus` と状態色 `--success` `--warning` `--danger` `--info` を、ライト（`:root`）とダーク（`:root[data-theme="dark"]`）の両方で定義する。写真の上に重ねる塗りだけは、写真が下地でテーマの面ではないので、テーマで変わらない専用のトークン `--overlay-deep`・`--overlay-pale` を `:root` に 1 組だけ持つ（§4.2）。スクロールバーのトークン `--scrollbar-thumb`・`--scrollbar-thumb-hover`・`--scrollbar-thumb-active` も `tokens.css` が持つ（`scrollbar.css` が使う）。**`color-mix()` を書いてよいのは `tokens.css` だけ**（つまみのホバー・押下は `--mute` と `--ink` を混ぜた値。クラスや他のファイルには書かない。`a11y/color_allowlist_test.go` の `rawColor` が `color-mix(` を `tokens.css` の外で拒む）。Tailwind 4 の `@theme inline` が `--color-*: initial` で既定のパレットを消し、トークンを `bg-bone` `text-ink` `border-border` のクラスにする。**`bg-neutral-900` や `text-indigo-300` のような既定パレットのクラスは、コンパイルされず、テストも落とす。**
- **ダークの地・面・ガラス**（ガイド §1「ダーク背景」「ガラス」。#1253 / #1254）: ダークの地（`--bone`）はベタの `#0e0e0e`、面は三段（カード・パネル・一覧は下のソフトガラス、サイドナビは浮かぶガラス、ログ・コード・長い入力・ライセンス本文などの文字が詰まった面だけ不透明の `--surface` = `#1c1c1a`。下の 2 項）、行ホバーは `--row-hover` = `#262624`、選択中は `--accent-soft` = `#2a2a2a`。`#000`・`#050505`・`#141414` は使わない。**ライトは変えない**ので、ライトの値が違う面は専用のトークンで切り替える: `--panel`（カード・パネル・一覧・表の塗り。ライトは `transparent`・ダークは `--surface`。クラス `bg-panel`）、`--panel-nav`（サイドナビ。ライトは `--bone`・ダークは `--surface`。クラス `bg-panel-nav`）、`--row-hover`（行ホバー。ライトは従来のホバー面と同じ `#e7e7e5`。クラス `hover:bg-row-hover`）、`--letterbox`（動画・画像の余白。ライトは `#000000`・ダークは `--bone`。クラス `bg-letterbox`）。`bg-black` は `@theme` から外し、コンパイルされない（純黒の再発を防ぐ）。ダークの 2 つのブロック（`prefers-color-scheme: dark` と `[data-theme="dark"]`）は同じ値を持つ（`a11y/dark_surfaces_test.go`）。
- **ガラス**（ガイド C10）は、ダークの**浮いている部品だけ**: モーダルの `<dialog>`（`molecules/modal`・`molecules/modelpick/field.templ`・`gentest` のプレビューや選択の `<dialog>`）、ポップオーバー（`molecules/help` の `Panel`）、トースト（`atoms.Toast`）。値は `tokens.css` の `--glass-*` が持ち（ダーク: `rgb(20 20 18 / 0.42)`・`blur(28px) saturate(1.7)`・枠 `rgb(255 255 255 / 0.18)`・ガイドの影）、`@utility glass`（ポップオーバー）・`glass-modal`（モーダル。ダークの面は `--glass-modal-bg` = `rgb(20 20 18 / 0.8)`（下の段落）。ライトは `--surface` と `--shadow-modal`）・`glass-bar`（モーダルの貼り付き見出し）・`glass-toast`（トースト）が当てる。ライトはどれも `--surface`・`--border`・従来の影・フィルタなしに解決され、**今までと同じ見た目**（トーストはライトでは `--ink` 地に `--bone` 字）。`backdrop-filter` が使えない環境では、ダークの `--glass-bg` を不透明の `--surface` に落とす（`@supports not`）。平らな面（カード・パネル・サイドナビ・一覧・表・フィルターのパネル）にはガラスを使わない（`a11y/dark_surfaces_test.go` の `TestSources_GlassIsOnlyOnFloatingParts`）。ガラス（ポップオーバー・トースト）の上の文字は `--ink` で、`--ink` と `--mute` のどちらもダークの地・面の上で AA 4.5:1 以上（`TestTokens_TextOnGlassIsReadableInDark`。モーダルの面の上は下の段落）。**背後に明るい写真が来る場合は保証しない**: ガイドの値（`#141412` の 42%）では、白地の上で `--ink` が約 2.75:1 になる（ガイドの値の限界で、ポップオーバー・トーストにスクラムは無い。ポップオーバーの文字は `text-ink` のままにし `--mute` を載せない）。トーストのダークの見た目はガイド §4（`--ink` 地に `--bone` 字）とガラスの節が食い違っているので、ガラスの節に合わせて文字を `--ink` にした。**モーダルの塗りだけは濃くする**（#1287: 42% では背後の文字が透けて読めなかった）。色・ぼかし・枠・影はガイド C10 のガラスのままで、不透明度だけ 0.8（`--glass-modal-bg`。`backdrop-filter` が使えない環境は `--surface`）。背後が最悪の白（白い文字・白い写真）でも、スクラム `--scrim` とこの塗りを合成した上で `--ink` / `--mute` / `--mute-on-soft` が AA 4.5:1 以上になり（`--mute` が必要とする下限は約 0.71）、ぼかしを数えなくても地の上との差が 1.25:1 以下（`TestTokens_TheModalGlassHidesWhatIsBehind`）。
- **ダークの地・ソフトガラス・不透明**（ガイド §1「ダーク背景」「ソフトガラスと不透明」。dotfiles `3a4ff6ee`）: ダークの地は `--bone` のベタに、**右上の光・左下の光・上下のフェード・粒**の 5 枚を重ねる（`static/src/css/ground.css`。`layout.Ground` が `<body>` の先頭に置く固定のコンテナで、動きなし・`pointer-events: none`・`z-index: -1` にしない。色は `tokens.css` の `--ground-*`。ライトは描かない＝`--ground-display: none`）。**一覧・カード・設定のパネル**はソフトガラス（`bg-card` / `bg-panel`。`--surface-soft` = `rgb(20 20 18 / 0.55)`・`blur(20px) saturate(1.4)`・縁 `--surface-soft-border` = `.10`・上辺のハイライト `--surface-soft-highlight` = `.05`・落ち影なし。`backdrop-filter` が使えない環境は不透明の `--surface` に縁 `--surface-border` = `.08`・ハイライト `--surface-highlight` = `.04`）。ライトは変えない（`bg-card` は白い `--surface`・`bg-panel` は塗りなし・ぼかしも縁もハイライトもない）。**ログ・コード・長い読み取り専用欄・ライセンス本文・プロンプトの長い入力欄**だけは不透明の `--surface`（`bg-surface` / 入力欄は `bg-field`）で、`face-dense` で縁 `--surface-border` とハイライトを付ける（ライトは縁・ハイライトなし）。生成した画像・動画のプレビュー（`<img>` / `<video>`）は、ソフトガラスやグラデを重ねず、色も変えない。**画面の端と面の間に余白を残す**: 左のサイドナビは画面の端から `--nav-inset`（ダークは `0.5rem`。ライトは `0`）あけて角を丸め、ページの余白とカードの間のすき間は従来のまま。光が見える。
- **モーダル背後のスクラム `--scrim`**（mam の規定。共通ガイドに色の規定が無いので mam で決めた。#1218）: 黒系の `#050505`（純黒は使わない。C8）の半透明で、テーマごとの値を持つ。ライト（`tokens.css`）は `rgb(5 5 5 / 0.32)`、ダーク（`tokens-dark.css` の 2 つのブロック）は `rgb(5 5 5 / 0.6)`。`static/src/css/motion.css` が `dialog::backdrop` に当てる。ダークの 60% は、背後が真っ白でもモーダルの上の文字（`--glass-modal-bg` 込み）が AA（`--mute` 4.52:1・`--ink` 15.35:1）になる値で、余裕が小さいので**これより薄くしない**（`a11y/dark_surfaces_test.go`）。
- **淡い地の上の警告の文字 `--warning-on-soft`**（mam の規定。#1222）: `color-mix(in srgb, var(--warning) 85%, var(--ink))`（`--mute-on-soft` と同じ考え方。ライトは `#685b32`。`tokens.css` の 1 か所）。`--warning` はライトの警告色 10% の地の上で、下の面が `--bone` なら 4.30:1・`--accent-soft` なら 3.82:1 と AA を割る。`--warning-on-soft` は `--surface` 5.89:1・`--bone` 5.42:1・`--accent-soft` 4.81:1。**警告色 10% の地（`bg-warning/10`）と `--accent-soft` / `--row-hover` の上の警告の文字**に使う。地が `--surface` / `--bone` のままの文字、アイコン、枠は `--warning` のまま。検査は `a11y/contrast_test.go`。
- **ライト / ダークの切り替え**: `<html data-theme="light|dark">`（左メニューのテーマボタンが `mam_theme` クッキーと `data-theme` を書き、サーバーが次のページを同じテーマで描く。`backend/internal/web/themestate`）。クッキーが無いときは OS の設定（`prefers-color-scheme`）に従う。クラスに `dark:` は付けない（トークンが切り替わる）。
- 意味は色相でなく**トークン**で決める: **危険 = `danger`・警告 = `warning`・成功 = `success`・情報／進行中 = `info`・主アクション／リンク／選択 = `accent`（インク色）・それ以外 = `ink` / `mute` / `border` / `surface` / `bone`**。状態色は彩度を落とした無彩色寄りで、色だけで意味を伝えない（文言とアイコン `atoms.Icon` を添える）。
- **同じ意味に新しいクラスや `/opacity` を足さない。** 枠は `-/40`、地は `/10`（ガイドの状態色は文字・枠 40%・地 10%）。足したいときは、画面のクラスを変えるのでなく、この文書の表を変える（テストの `colorAllowlist` も同じ版で変える）。
- プリズム（`--prism-*`）はロゴ・ヒーロー・キービジュアル専用で、UI のクラスに使わない。フォーカスだけが `--focus`（プリズムの blue を薄く借りる）を使う。
- コントラストは `a11y/contrast_test.go`（補助の文字に `text-neutral-500` を使わない）と `a11y/field_border_test.go`（入力欄の枠は、ライト・ダークのどちらでも面に対して 3:1 以上）が守る。
- 共通部品が表の正: 色は `atoms.Badge`（`BadgeNeutral`・`BadgeMuted`〔薄い地に `text-mute-on-soft`。表の「キー未登録」〕・`BadgeInfo`・`BadgeWarn`・`BadgeOK`・`BadgeError`）と `atoms.Button`（`TonePrimary`・`ToneDanger`・`ToneNeutral`）から決まる。画面・molecules・organisms・Lit は、同じ意味ならこれと同じクラスを使う。
- **中立ピル**（mam の規定。#1222）: `bg-accent-soft` の地に `text-ink`（`BadgeNeutral`）か `text-mute-on-soft`（`BadgeMuted`）、枠は見せない（`border-transparent`）。`--accent-soft` の上の補助文字は `--mute-on-soft`。
- **フォーカスの輪**は色のクラスでなく、`focus-ring`（`tokens.css` の `@utility`。`outline: var(--focus-ring-width) solid var(--focus)` + `outline-offset: 2px`。色は `--focus` の実線だけで、ガイドの要約の `--ring`（`--focus` の 40%）は足さない。3:1 に届かないため）を `focus-visible:focus-ring`・`peer-focus-visible:focus-ring` のように付ける。`ring-*` / `ring-offset-*` の影の輪は使わない。クラスを付けないリンク・ボタン・`<summary>`・`tabindex` のある要素・`<input type="checkbox|radio|file">`・`<video controls>`・`<audio controls>` も、`tokens.css` の `@layer base` の `:where(a, button, summary, [tabindex], input:is([type="checkbox"], [type="radio"], [type="file"]), video[controls], audio[controls]):focus-visible` が同じ輪（solid `--focus`・offset 2）を出す（ブラウザ既定の輪に任せない）。詳細度が 0 で `utilities` より前の層なので、`focus-visible:outline-none`・`focus-visible:focus-ring` を付けた要素はそちらが勝つ。チェックボックス・ラジオの塗りは、同じ層の `:root { accent-color: var(--accent) }` が `--accent` にする（ブラウザ既定の青にしない）。
- **輪の太さと出方**（mam の規定。#1221）: 太さは部品の種類で分ける（offset はどちらも 2px）。**3px** = ボタン（アイコンボタン・ボタンの見た目のリンクや `<label>` を含む）・スイッチ・チェックボックス・ラジオ・スライダーのつまみ・セグメント・選ぶカードやチップ（中身がラジオ / チェックボックスのもの）・タップで開くカード（中の操作がボタン）。**2px** = 入力欄（`input` / `select` / `textarea`・モデル選択欄）・テキストリンクとリンク型ボタン・ナビの項目・`<summary>`・スクロール領域・動画 / 音声プレイヤーなど、上に無いもの。太さは `tokens.css` の `--focus-ring-width`（継承しない。既定 2px）で、`button`（下線のリンク型は除く）・`input` の button / submit / reset / checkbox / radio / range は `@layer base` が 3px にする。要素で分からないもの（ボタンの見た目の `<a>` / `<label>`・チップ・カード）は `focus-thick`、ボタンだが入力欄であるもの（モデル選択欄）は `focus-thin` を付ける。輪は**即時に出す**（M1）: `transition-colors` の対象から `outline-color` を外してある（`tokens.css` の `@utility transition-colors`。ホバーの色の変化は `--motion-base` のまま）。3px + offset 2px = 5px が切れたり隠れたりしないよう、横に詰めて並べる操作は間隔を 8px（`gap-2`）にし、スクロールの箱の端には余白を置く。検査は `static/src/components/layout/focus-ring.wtest.ts`。

## 2. 検査の範囲

`TestSources_ColorUtilitiesAreInTheAllowlist`（`backend/internal/web/a11y/color_allowlist_test.go`）が、次のファイルの色のクラスを 1 行ずつ調べ、§3・§4 に無いクラスがあれば `file:line` とクラス名を出して落ちる。

- `backend/internal/web/**/*.templ`・`backend/internal/web/**/*.go`（`*_test.go`・生成された `*_templ.go`・`testdata/` を除く）。`format.go` や `settings_format.go` のように Go の文字列でクラスを返すものを含む。
- `static/src/**/*.ts`・`static/src/**/*.css`（`*.test.ts`・`*.wtest.ts`・`testdata/`・`dist/` を除く）。
- 色のクラス: トークンの色（`bg-` `text-` `border-` `border-t-` `divide-` `outline-` `fill-` `stroke-` `accent-` など）、パレットの色（あれば必ず落ちる）、`white` / `black` / `transparent` / `current`、任意の値の色（`bg-[#123456]`・`text-[rgb(…)]`）。`text-[10px]` のような大きさは色でない。**バリアント付き**（`hover:`・`focus-visible:`・`backdrop:`・`has-[…]:` など）は、バリアントまで含めた形で §3・§4 と一致させる。
- hex（6・8 桁）・`rgb(`・`hsl(`・`oklch(` などの直書きも落とす（コメントの Issue 番号 `#865` は 3 桁なので対象外）。**値を書いてよいのは `static/src/css/tokens.css` だけ。**

`TestColorRulesSpec_MirrorsTheTests` が、§3・§4 の表とテストの一覧が 1 クラスずつ一致することを確かめる（表だけ・テストだけを変えると落ちる）。

## 3. 用途 → 許可するクラス

<!-- color-allowlist:begin -->

| 用途 | 許可するクラス | 根拠の目安 |
|------|---------------|-----------|
| ページ背景・本文 | `bg-bone` / `text-ink` | §1・`AppLayout` |
| トースト | `glass-toast`（クラスでなく `tokens.css` の `@utility`。ライト: `--ink` 地に `--bone` 字のピル。ダーク: ガラスに `--ink` 字） | O3・ガラスの節（`atoms.Toast`。`--toast-bg`・`--toast-fg`） |
| カード・パネル・一覧・表・サイドナビ・モーダルの面 | `bg-surface` / `bg-card` / `bg-panel` / `bg-panel-nav` / `border-border`（`bg-card`: 一覧・カード・設定のパネルの面。ライトは白い `--surface`・ダークはソフトガラス。`bg-surface` は文字が詰まった面（ログ・コード・長い欄・ライセンス本文）だけ。`bg-panel`: 塗りの無いカード・パネル・一覧・表の外枠。ライトは無地・ダークは `--surface`。`bg-panel-nav`: サイドナビ（`glass-nav`）。ライトは `--bone`・ダークは浮かぶガラス。モーダルは `glass-modal`・ポップオーバーは `glass`） | §1・ガイド C8 |
| 入力欄の地 | `bg-field`（`atoms.Input`・`Select`・`Textarea`（`fieldClass`）、モデル選択欄のボタン、発行したトークンの読み取り専用欄。`--field`: ライトは `--bone`（変えない）・ダークは `--surface`。カードの面の中で入力欄だけが一段暗く凹まないようにする。ガイド §4「フォーム」。Lit の入力欄・読み取り専用欄は面の上なので `bg-surface`。`pre` / `code` の入れ子パネルは `bg-bone` のまま） | §1・ガイド C8・§4「フォーム」・`a11y/field_border_test.go`（`TestFields_AreTheFieldFillNotThePage`） |
| 補助・説明の文字 | `text-mute` / `text-mute-on-soft`（`text-mute-on-soft` は、ホバーの行（`hover:bg-row-hover`）・選択中の面（`bg-accent-soft`）の**中**の補助文字だけ。`--mute` はその上で 4.5:1 に届かない（ライト 4.29:1 / ダーク 4.22〜4.46:1）。値は `tokens.css` の 1 か所 `color-mix(in srgb, var(--mute) 85%, var(--ink))`（ガイドの定義。ライト `#5c5c5e` = 5.39:1・ダーク `#9c9c9f` = 5.24〜5.54:1）で、ダークのブロックには書かない）（1 行の補足・キャプションだけ。2 文以上の説明・注意・手順・空状態の案内は `text-ink`） | §1・`contrast_test`・`a11y/texttest/mute_text_test.go`（ソースの文言）・`a11y/texttest/mute_rendered_test.go`（描画した HTML）・`a11y/texttest/mute_soft_test.go`（ホバー・選択の面の中の `text-mute` を落とす。ドラッグ中のドロップ領域 `data-lora-zone` と選んだモデルのカード `data-mp-choose` は、あとから面が `--accent-soft` になるので同じ扱い。ユーザー発言の吹き出し（`bg-accent-soft`）の返信の引用は `message_frame.templ` が役割で切り替え、`mute_soft_test.go` が描画して確かめる。選択中の Shot カードの Take 行の「選択」「除外」は `atoms.LinkButtonOnSoftFor`（`atoms.LinkButtonFor` の `text-mute` を `text-mute-on-soft` にしたもの）。共通部品を各面に置いて確かめるのは `mute_parts_test.go`） |
| 入力欄のプレースホルダー | `--mute`・不透明度 1（`tokens.css` の `::placeholder`）。Light・Dark のどちらも `--surface`・`--bone`・`--field` 上で AA 4.5:1 |
| 枠・区切り | `border-border` / `divide-border` | §1・一覧 |
| 据え置きの面（現在地・コード欄・チップ） | `bg-accent-soft` | ガイドの `--accent-soft` |
| ホバー面 | `hover:bg-accent-soft`（ボタン・アイコンボタン） / `hover:bg-row-hover`（一覧・表の行、リンクのカード、ナビの項目。ダークは `#262624`。ナビの現在地には付けない: 選択中の `#2a2a2a` を保つ） / `hover:border-mute` / `peer-not-checked:hover:border-mute` | §1・`peer-not-checked:` は選ぶカード（選んだカードの枠をホバーで灰色に戻さない）。`/60` の薄めはガイドに無いので使わない |
| ホバーの文字 | `hover:text-ink` | §1 |
| 主アクション（実ボタン） | `bg-accent` / `hover:bg-accent/85` / `text-bone` | `TonePrimary` |
| リンク・アイコン強調 | `text-accent` / `decoration-mute`（リンクは `underline` を添える。下線の色は `tokens.css` の `:where(a, button).underline` が `--mute` にするので、`underline` だけでも `decoration-mute` と同じ） | §1・`Icon` 周り |
| 選択・現在地 | `border-accent` / `has-[:checked]:border-accent` / `peer-checked:border-accent` / `peer-checked:bg-accent-soft` / `hover:border-accent` / `border-t-accent` / `border-accent-soft` | 選ぶカード・ナビ・スピナーの回る弧（`border-t-accent`）と、スピナーの輪の残り（`border-accent-soft`。共通ガイド O12） |
| 危険 | 文字 `text-danger`、枠/面 `border-danger/40`・`bg-danger/10`・`hover:bg-danger/10`（`ToneDanger` のホバー） | `ToneDanger`・`BadgeError` |
| 警告 | 文字 `text-warning`（`--surface` / `--bone` の地・アイコン）・`text-warning-on-soft`（警告色 10% の地 `bg-warning/10`・`--accent-soft`・`--row-hover` の上の文字。下の節）、枠/面 `border-warning/40`・`bg-warning/10` | `BadgeWarn` |
| 成功 | 文字 `text-success`、枠/面 `border-success/40`・`bg-success/10` | `BadgeOK` |
| 情報・進行中 | 文字 `text-info`、枠/面 `border-info/40`・`bg-info/10` | `BadgeInfo` |

選択中の表示に状態色（成功・注意・エラー・情報）は使わない（セグメントの選択面は `--surface`、選んだカードは `--accent` の枠と `--accent-soft` の地）。チェックボックス・ラジオ・スイッチの ON の色は `--accent`。左の 2px の縦線は引用（`--border` / `--rule-on-soft`）と現在地（`--accent`）だけで、お知らせバナーには付けない（#1220。[shared-ui-parts.md](shared-ui-parts.md) §1）。

### 3.1 意味の色の枠・薄い面

警告・成功・情報・危険は、**文字は状態色、枠は `-/40`、地は `/10`**（バッジ・アラート・注意の箱とも同じ。表の読み。新しい色・不透明度は足さない）。

**ガイド（brand-guide `5d816f8`）の枠は 40%・地は 10%** なので、状態色は枠 `border-{danger,warning,success,info}/40`・地 `bg-…/10` の 1 通りにした（2026-11-22。旧 `border-…/60`・`bg-…/20` は呼び出し側をすべて直して許可から外した）。バッジ（`atoms.Badge`・Lit の `lib/ui/badge.ts`）・インラインアラート・注意書きの箱・接続の通知・ステータスの帯がこれを使う。

<!-- color-allowlist:end -->

### 3.2 Issue #867 → #1036 の対応（旧パレットのクラスの寄せ先）

| 旧（既定パレット） | 新（トークン） |
|------|----------|
| `bg-neutral-950` | `bg-bone` |
| `bg-neutral-900` | `bg-surface` |
| `bg-neutral-800` / `bg-neutral-700` / `bg-indigo-500/20` | `bg-accent-soft` |
| `text-neutral-100` / `-200` / `-300` | `text-ink` |
| `text-neutral-400` | `text-mute` |
| `border-neutral-800` / `-700` / `-600` | `border-border` |
| `border-neutral-500`（入力欄） | `border-mute` |
| `bg-indigo-500 text-white hover:bg-indigo-400` | `bg-accent text-bone hover:bg-accent/85` |
| `text-indigo-300` / `border-indigo-400` | `text-accent` / `border-accent` |
| `text-red-300` など（`red` / `amber` / `emerald` / `sky`） | `text-danger` / `text-warning` / `text-success` / `text-info` |
| `focus-visible:ring-2 focus-visible:ring-indigo-400 focus-visible:ring-offset-*` | `focus-visible:focus-ring` |
| `shadow-indigo-400/40` などの光る縁取り | 外す（影はモーダルだけ。選択は枠 `border-accent` と面 `bg-accent-soft`） |

## 4. 例外（許可リストに無いが、意味が違うので残すクラス）

表に行が無く、寄せると意味か見た目か a11y が壊れるものだけを、理由とともに列挙する。**ここに無い色のクラスは使えない。** 増やすときは理由を書いてこの表とテストの `colorExceptions` を同じ版で変える。

<!-- color-exceptions:begin -->

| クラス | 使う場所 | 理由 |
|--------|---------|------|
| `border-mute` | 入力欄（`atoms.fieldClass`）と、Lit が出す `<input>`・`<select>`・`<textarea>`（Take の指示欄・タイムラインのクリップ）と、実行の確認カード（`gentest/confirm.templ`・`gentest/chat/proposal.templ`・`gentestinpaint/form.templ`。ガイド S4 の強調枠 = 1px `--mute`。`border-accent` は選択・現在位置だけ） | 入力欄の枠は、面に対して **3:1 以上**（WCAG 1.4.11）が必要で、`--border`（罫線用の薄い線）では足りない。`--mute` はライト・ダークのどちらでも 3:1 を超える（`a11y/field_border_test.go`） |
| `border-danger` | モデル選択欄（`modelpick/field.go` の `fieldBorder`）の、拒否されて `aria-invalid` になった状態の枠（不透明の 1px。`/40` を付けない） | 入力欄の枠は 3:1 以上が必要で、状態色の枠 `border-danger/40`（バッジ・アラート用）は面に対して 2:1 前後で足りず、通常の `border-mute` より薄くなる。不透明の `--danger` はライト約 7:1・ダーク約 8:1（`a11y/field_border_test.go`）。エラー文と `aria-invalid` も添える（色だけで伝えない） |
| `border-rule-on-soft` | ユーザー発言の吹き出し（`bg-accent-soft`）の中の、返信の抜粋の左の縦線（`molecules/message_frame.templ`。エージェント側の吹き出しは `border-border` のまま） | ダークの `--border` は吹き出しの地 `--accent-soft` と同じ `#2a2a2a` で線が消える。`tokens.css` の `--rule-on-soft`: ダークは `--mute`（地の上で 3:1 以上。`a11y/contrast_test.go`）・ライトは従来の `--border`（変えない）。`border-mute` はライトの見た目も変えるので使わない |
| `bg-letterbox` | 動画・画像のプレビューの背景（`<video>`・`<img>` の余白）と動画プレイヤーの舞台 | 映像の余白は地の色で、ライトは黒（映像が浮かない）・ダークは `--bone` = `#0e0e0e`（ガイド C8: 純黒を大きな面に使わない）。`tokens.css` の `--letterbox`。純黒の `bg-black` は `@theme` から外してあり、使えない（`color_allowlist_test.go` の負の例）。モーダルの背後（スクラム）はクラスでなく `--scrim`（mam の規定。ライト `rgb(5 5 5 / 0.32)`・ダーク `rgb(5 5 5 / 0.6)`。下の節。`static/src/css/motion.css` が `dialog::backdrop` に当てる） |
| `border-transparent` | 現在地でないナビ・ステップの枠（`border-l-2` の幅を取っておく） | 枠の幅を保って現在地の切り替えで文字がずれないようにする（色はない） |
| `bg-danger/70`・`bg-warning/70`・`bg-success/70`・`bg-info/70` | 動画の上・Take のレーンの上に重ねる塗り（Judge の指摘の位置・選んだ区間・ドラッグ中の区間・読み込みの進捗） | 映像・レーンが透けて見える**重ね塗り**で、`/20`（バッジ）では映像の上で見えない。意味は表と同じ（danger = 重大・warning = 中・info = 軽い／ドラッグ中・success = 選んだ）。**文字は重ね塗りの上に直接置かない**（下の色が映像・レーンで決まり、AA が保てない）。選んだ区間の番号は `bg-surface text-ink` のチップ |
| `data-[under=true]:hover:bg-accent-soft` | モデル選択ダイアログの閉じるボタン（`modelpick/field.templ`）の、カードが下を通っているあいだ（`data-under="true"`）のホバー面 | 表の `hover:bg-accent-soft` と同じ色・同じ意味。そのあいだ付く `glass-bar` の `background` のほうが後に書かれて同じ強さで勝つので、ホバー面が消える。`data-under` を付けた同じ強さで足して順番で勝たせる |
| `group-disabled:text-ink`・`in-data-answered:text-ink` | チャットの選択肢（`gentest/chat/thread.templ`）の補足（`text-mute-on-soft`）の、選択肢が無効のとき（`group-disabled`）と答え済みの組の中（`in-data-answered`） | 無効の選択肢は不透明度 .6 で、補足が `--mute-on-soft` のままだと、一番濃い画素の実測で Light 2.74:1・Dark 3.15:1、レビューの測り方では Light 2.07:1・Dark 2.34:1（再現できていない）と、2.5:1 に余裕が無い。題と同じ `--ink` にして Light 5.5:1・Dark 7.2:1 にする（表の `text-ink` と同じ色・同じ意味。無効の見え方は不透明度が担う） |

<!-- color-exceptions:end -->

### 4.1 スライダー（`input[type=range]`。Issue #955）

`::-webkit-slider-*` / `::-moz-range-*` は Tailwind のクラスで書けないので、スライダーだけは CSS（`static/src/css/slider.css`）で描く。**色はトークンのカスタムプロパティ（`var(--accent)` など）だけ**で、hex・`rgb(` の直書きは §2 のテストが落とす。`--thumb`・`--rail`・`--fill` などのカスタムプロパティは、部品の中の大きさ・塗りの割合で、デザイントークンではない。

| 部位・状態 | 色（トークン） |
|-----------|--------------------|
| 塗り（選んだ値までのレール） | `--accent` |
| 残りのレール | `--accent-soft` |
| つまみ | 面 `--surface`・縁 `--border` 1px（共通ガイド O11。ホバー・ドラッグ中の塗り替えはしない） |
| キーボードのフォーカス（`:focus-visible`） | つまみの外側に `--bone` の隙間 2px と `--focus` の輪 3px（太さの区分は §1）。Windows のハイコントラストは 3px の `outline` |
| 無効（`:disabled`） | 塗り `--mute`・残り `--accent-soft`・つまみ `--accent-soft`（縁 `--mute`） |
| Windows のハイコントラスト（`forced-colors`） | システムの色（`Highlight`・`GrayText`・`ButtonFace`・`ButtonText`） |

**WebKit（macOS の WKWebView）には、塗りの部分を指す疑似要素が無い**ので、レールは `linear-gradient(to right, 塗り var(--stop), 残り var(--stop))` で描く。`--fill`（0〜1）は値から `static/src/components/slider/slider.ts` が書く（読み込み・HTMX の差し替え・`input` のたび）。Lit が描くスライダーは `sliderStyle()`（`slider-model.ts`）で `style` に書く。`appearance: none` でブラウザの標準の見た目に頼らないので、Chromium（Windows の WebView2）と WebKit で同じ形になる。値・範囲・刻み・矢印キー・ドラッグは `<input type=range>` のままで、変えない。値の表示は各画面の `<output>`（スライダーの横か上）が持つ。

- **プロンプトの重み調整（`mam-prompt-weight`・`mam-weight-note`。Issue #1046）**: バーの色は上の表の既存のクラスだけ（面 `bg-surface`・枠 `border-border`・文字 `text-ink` / `text-mute`・押せる所のホバー `hover:bg-accent-soft`・モデルの注 `text-warning`）。新しいクラスを足さない。用途ごとの決まり（W1〜W8）は [shared-ui-parts.md](shared-ui-parts.md) §1「プロンプトの重み調整」。

### 4.2 写真の上の重ね塗り（`--overlay-deep`・`--overlay-pale`。Issue #1093 の MP-3）

マスク描画（`mam-mask-paint`。[lit-widgets-guide.md](lit-widgets-guide.md) §5・§6.3）は、描き直す部分を写真の上に不透明度 .55 の赤で重ねる。`--danger` は面（カード・文字）の上で 3:1 を保つ色で、写真の上では下地によって見えなくなる（ライトの `#7a4545` は中間のグレーの写真で 1.4:1、ダークの `#c49a9a` は明るい壁で 1.4:1）ので、重ね塗りには次の専用トークンを使う。

| トークン | 値 | 使う下地 | 3:1 を保つ下地（不透明度 .55） |
|---------|----|----------|------------------------------|
| `--overlay-deep` | `#5a0000` | 平均の相対輝度が 0.11 以上の写真（読めない写真も） | 白 4.0:1・明るい壁 3.6:1・空色 3.5:1 |
| `--overlay-pale` | `#ff8c96` | 平均の相対輝度が 0.11 より暗い写真 | ほぼ黒 3.3:1・黒 3.3:1 |

- 写真の上にあり、テーマの面の上ではないので、**ライト・ダークで値は同じ**。クラスには使わず（Tailwind の `@theme` に足さない）、キャンバスが `getComputedStyle` で読む。直書きの原色は使わない（§2）。
- **限界**: 半透明の 1 色で、あらゆる下地に 3:1 を保つことはできない（中間のグレーでは .55 のどんな色でも届かない）。2 つの切り替え（0.11）は、2 つが同じ見え方になる輝度で、中間調（輝度 0.02〜0.4）の写真では 3:1 に届かない。色相（赤）で見分けられることは変わらない。不透明度を上げる・縁取りを足す案は、写真の見えやすさと部品の形が変わるので採っていない。
- 検査: `backend/internal/web/a11y/overlay_test.go`（値・切り替えの位置）、`mam-mask-paint-look.wtest.ts`（写真の明るさでトークンを選ぶこと）。
- 共通ガイド（brand-guide `622ea73` 時点）の本体には、この 2 つのトークンは無かった（`5d816f8` でも無い）。Nefos Video の `tokens.css` が先に持ち、ガイドへの追加は別に提案する。

## 5. #865・#866 の UI もこの表に従う

#865（モデルマネージャーのモデルのカード。`organisms/modelmgr/catalog.templ`・`settingsui.Card`）と #866（「?」ヘルプ。`molecules/help`・ポップオーバーのパネル・`atoms.IconHelp`・`SettingsSection` のヘルプ）で足した UI は、この表に従う。カードの面は `bg-surface border-border`、状態は `Badge`、同意の注意は `text-warning`、「?」ボタンは `border-border text-ink`・ホバー `hover:border-mute`・フォーカス輪 `focus-visible:focus-ring`。**これから足す画面・部品も同じ**（表に無い色が要るなら §1 の方針に従って表を変える）。

## 6. 改訂履歴

| 版 | 日付 | 変更内容 | 変更理由 |
|----|------|---------|---------|
| 1.0 | 2026-10-28 | 新規作成。用途 → 許可クラスの表（§3。Issue の案をオーナーが 2026-10-28 に確認してそのまま確定）、意味の色の枠・薄い面（§3.1）、旧クラスの寄せ先（§3.2）、例外（§4）、#865・#866 も従うこと（§5）、検査の範囲（§2）を決めた。UI のクラスをこの表に寄せ、`a11y/color_allowlist_test.go` で許可リスト外を落とすようにした | Issue #867 |
| 1.1 | 2026-11-01 | §4 の「選択」の行に、生成テストのモデルのカードが使う `peer-checked:border-indigo-400`・`peer-checked:bg-indigo-500/20`・`peer-checked:shadow-indigo-400/40` を足した（チェックボックスを見えなくして、カード全体を選択の枠と光る縁取りで示す） | Issue #906 |
| 1.2 | 2026-11-02 | §3 のフォーカス輪に `has-[[data-card-open]:focus-visible]:ring-indigo-400`、§4 の「選択」の行に `hover:border-indigo-400`・`hover:shadow-indigo-400/40` を足した（モデルマネージャーのカードは、タップするとモーダルが開く「開くカード」。ホバーとキーボードのフォーカスで、選ぶカードと同じ枠・光る縁取り・輪を使う。新しい色は足していない） | Issue #954 |
| 1.3 | 2026-11-02 | §4.1 を足した（スライダーの色・状態。`static/src/css/slider.css`）。§1 の `app.css` の書き方に `slider.css` の import を足した。新しい色相・シェードは足していない（表の indigo・neutral・white だけ） | Issue #955 |
| 2.0 | 2026-11-05 | 色を Ousiass 共通デザインガイド（brand-guide `622ea73`）のトークンへ移した。§1 を「トークンだけ。`static/src/css/tokens.css` が値を書く唯一の場所」に改め、§3・§4 の許可クラスを `bg-bone` `text-ink` `border-border` などへ、フォーカスの輪を `focus-ring` へ、§4.1 のスライダーをトークンの変数へ置き換えた。ライト / ダークの切り替え（`data-theme`）を足した。テストの許可表・入力欄の枠のコントラスト検査も同じ版で改めた | Issue #1036 |
| 2.1 | 2026-11-06 | §3 の「ホバー面」に `peer-not-checked:hover:border-mute` を足した（選ぶカードのホバーの枠は、選んでいないカードだけ。`hover:border-mute` は `peer-checked:border-accent` より後に描かれて、選んだカードの枠をホバーで灰色に戻していた）。新しい色は足していない | Issue #1061 |
| 2.2 | 2026-11-06 | §5 に、プロンプトの重み調整（`mam-prompt-weight`）が既存のクラスだけで描かれることと、決まりの置き場所（shared-ui-parts.md §1）を足した。許可クラスの表（§3・§4）は変えていない | Issue #1046 |
| 2.3 | 2026-11-12 | §4.2 を足した（写真の上の重ね塗りの専用トークン `--overlay-deep`・`--overlay-pale`。`tokens.css` に追加。`--danger` の .55 は写真の上で弱いため）。§1 に一文を足した。許可クラスの表（§3・§4）は変えていない | Issue #1093（MP-3） |
| 2.4 | 2026-11-16 | ライトの `--mute` を `#8b8b8e` から共通ガイドの `#6b6b6e` に改めた（`text-mute` の補足の文字が白の面で 3.40:1 → 5.31:1、bone の面で 3.11:1 → 4.87:1）。ダークは `#8b8b8e` のまま（`tokens.css` の 2 つのダークのブロックに明示した。これまでは `:root` の値を引き継いでいた）。許可クラスの表（§3・§4）は変えていない。`a11y/contrast_test.go` に、ライト・ダークの値と 4.5:1 の検査を足した | Issue #1159 |
| 2.5 | 2026-11-19 | 本文の製品名の表示を「MAM」から「Nefos Video」に改めた（過去の改訂履歴の文は当時のまま） | #1170: 製品名を MAM から Nefos Video に変更（表示名のみ。識別子・パス・実行ファイル名は変更しない） |
| 2.6 | 2026-11-22 | §3・§3.1 に状態色の枠 `border-{danger,warning,success,info}/40`（ガイド brand-guide `5d816f8` の枠 40%・地 10%）を足した。`/60`・`/20` は移行中として残す | #1179 #1176: 状態色をガイドに合わせる下準備 |
| 2.7 | 2026-11-22 | §3・§3.1 から状態色の `/60`（枠）・`/20`（バッジの地）を外し、枠 `/40`・地 `/10` だけにした。バッジに 1px の枠 `/40` を足し、LOCK の選択面は `bg-accent-soft text-accent` にした | #1176: 色（C）の指摘 |
| 2.8 | 2026-11-22 | §3 の「リンク・アイコン強調」に `fill-current` を足した（輪郭のアイコン `IconStar` を、お気に入りがオンのとき文字色で塗る。`Icon` は `fill="none"` なので、塗りはクラスで上書きする）。新しい色は足していない | #1179: アイコン（I）の指摘（★ ☆ の文字を Iconoir の star に） |
| 2.9 | 2026-11-22 | §4.1 のスライダーのつまみを、面 `--surface`・縁 `--border` 1px に改めた（共通ガイド O11）。ホバー・ドラッグ中のつまみの塗り替えは外した。新しい色は足していない。スピナーの輪の残りに `border-accent-soft` を許可した（O12）。§4 の `accent-*` の行は、予算の `<progress>` だけの例外と明記した（共通の進捗バー `progress.css` が塗りを描く） | #1181: 部品・オーバーレイ（O）の指摘 |
| 2.10 | 2026-11-22 | §3 の「ホバー面」から `hover:bg-accent-soft/60` を外し、`hover:bg-accent-soft` だけにした（ガイドに無い薄め方）。§1 のフォーカスの輪に、クラスを付けない要素向けの `tokens.css` の `@layer base` の規則を足した。トークンの出典を `5d816f8` に改めた | #1184: 色（C）の指摘 |
| 2.11 | 2026-11-22 | §3 の「リンク・アイコン強調」から `fill-current` を外した（2.8 を戻す）。お気に入りの星は輪郭のままで、状態は線の色（`text-ink` ↔ `text-mute`）と `aria-pressed` で示す（ガイド I2: 塗りのアイコンは逸脱） | #1187: アイコン（I）の指摘 |
| 2.12 | 2026-11-22 | §1 のフォーカスの輪の `:where()` に `input` の checkbox / radio / file と `video[controls]` を足し、`:root { accent-color: var(--accent) }` を足した。§3 の「補助・説明の文字」を、2 文以上の説明は `text-ink` と明記した（`a11y/texttest/mute_text_test.go` が検査）。新しいクラスは足していない | #1191: 色（C）の指摘 |
| 2.13 | 2026-11-22 | §3 の「リンク・アイコン強調」に、下線の色は `tokens.css` の `:where(a, button).underline` が `--mute` にすることを書いた。動画のプレースホルダの進捗の塗りを `bg-info/70` から `bg-accent` にした（§4 の重ね塗りの例外は、動画の上・レーンの上だけ） | #1194: 部品・オーバーレイ（O）の指摘 |
| 2.14 | 2026-11-22 | §1 のフォーカスの輪の `:where()` に `audio[controls]` を足した（`video[controls]` と同じ輪）。§3 の「補助・説明の文字」の検査を、タグ（p / li のほか td・span・label・div）と祖先の `text-mute` の継承、Go 定数・カタログ JSON 由来の文言（描画した HTML）まで広げた（`a11y/texttest/mute_text_test.go`・`mute_rendered_test.go`）。2 文以上のモーダルの説明・設定の説明・導入前のライセンス同意文・AUTO の同意文などを `text-ink` にした。新しいクラスは足していない | #1195: 色（C）の指摘 |
| 2.15 | 2026-11-22 | §4 の重ね塗りの例外（`bg-success/70` 等）の上には文字を直接置かないと書いた（Take 比較の選んだ区間の番号は `bg-surface text-ink` のチップ。`text-bone` は Light で 4.5:1 未満だった。`contrast_test`）。ポーズ素材のライセンス概要（カタログ JSON 由来の複数文）とチャットの見積り拒否の状態行を `text-ink` にし、`mute_rendered_test` の描画対象にポーズ選択の 3 状態とチャットのスレッドを足した | #1201: 色（C）の指摘 |
| 2.16 | 2026-11-22 | §3 に、入力欄のプレースホルダー（`::placeholder`）は `tokens.css` の `@layer base` で `--mute`・不透明度 1 にすると書いた（Tailwind の既定は `currentcolor` の 50% で、Light の `--bone` 上 3.8:1 だった）。検査 `TestTokens_PlaceholderIsMute`（`a11y/contrast_test.go`）を足した | #1204: 色（C）の指摘 |
| 2.17 | 2026-11-22 | §4 の `border-mute` の使う場所に、実行の確認カード 3 件（強調枠）を足した（`border-accent` だった。accent の枠は選択・現在位置だけ）。検査 `TestSources_ConfirmCardsHaveTheEmphasisBorder`（`a11y/gutter_emphasis_test.go`）を足した | #1206: 形・余白・線（S）の指摘 |
| 2.18 | 2026-11-22 | §1 に、スクロールバーのトークン `--scrollbar-thumb*` と `color-mix()` は `tokens.css` だけに置くことを足した。§4.2 の末尾の `622ea73` を「622ea73 時点」と明記した | レビュー指摘: スクロールバーの値の置き場所が書かれていなかった |
| 2.19 | 2026-12-07 | ダークの地・面を新しい値にそろえた（`--bone` = `#0e0e0e`・`--surface` = `#1c1c1a`。`#050505`・`#141414` を外した）。§1 にダークの地・面とガラスの節を足し、§3 に `bg-panel`・`bg-panel-nav`・`hover:bg-row-hover`・`text-mute-on-soft` を足して「トースト」の行を `glass-toast` に置き換えた（`bg-ink` / `text-bone` の組は他で使われない）。§4 の `bg-black` を `bg-letterbox` に置き換え、`@theme` の `--color-black` を外した | #1253 / #1254: 色（C）の指摘 |
| 2.20 | 2026-12-07 | §3 の `bg-panel`・`text-mute-on-soft`・`hover:bg-row-hover` の適用漏れを直した（枠だけのカード・確認ボックス、`pick.Card` の `rounded-lg` 版と中の補助文字、設定のナビのホバー。サイドナビは現在地にホバーの面を付けない）。クラスの表は変えていない | #1253 / #1255: 色（C）の指摘 |
| 2.21 | 2026-12-07 | §3 に入力欄の地 `bg-field` を足した（`tokens.css` の `--field`: ライトは `--bone` のまま・ダークは `--surface`。`@theme inline` の `--color-field`）。`atoms.fieldClass`・モデル選択欄のボタン・発行したトークンの読み取り専用欄の `bg-bone` を置き換えた。許可表の検査・入力欄の枠の 3:1 検査（`--field` 上）・ソースの検査 `TestFields_AreTheFieldFillNotThePage` を同じ版で直した | #1253 / #1257: 色（C）の指摘 |
| 2.22 | 2026-12-07 | 選択中の Shot カードの Take 行の「選択」「除外」を `atoms.LinkButtonOnSoftFor`（`text-mute-on-soft`）にした。`LINK_BUTTON` と `linkButtonClass` が同じ語であることの検査（`shape_test.go`）に、`linkButtonOnSoftClass` が `text-mute` だけを替えたものであることを足した。`mute_parts_test.go` を足し、共通部品（ボタン・バッジ・Take 行・Shot カード）を選択面・ホバーの行・状態色の淡い地の中に置いても `text-mute` が出ないことと、`atoms.LinkButton*`・`atoms.BackLink*`・`LINK_BUTTON` をそれらの面の中に置かないことを確かめる | #1253 / #1260: 色（C）の指摘 |
| 2.23 | 2026-12-08 | ダークの地（右上・左下の光、上下のフェード、粒。`ground.css`）、ソフトガラス（`bg-card`・`bg-panel`）、浮かぶガラスのサイドナビ（`glass-nav`・端から `--nav-inset`）、文字が詰まった不透明の面の縁とハイライト（`face-dense`）を足した。§3 に `bg-card` を足した。ライトは変えない | #1269: ダークのルール（dotfiles `3a4ff6ee`） |
| 2.24 | 2026-12-08 | ダークの地のコンテナ（`.ground`）自身が `--bone` を塗るようにした。粒は `mix-blend-mode: overlay` で、コンテナ内の下地と混ざる。下地が透明だと粒が白のまま乗り、地が中央値 25（最暗 21）・粒の強さ約 2.7・右上の光 33〜38 まで浮いた。塗ったあとは地の中央値 15（最暗 14）・粒の強さ約 0.1・右上の光 25 前後（swarm-viewer・puppet-remo の main と同じ重ね方）。ライトは描かないので変わらない | #1269: ダークの地が明るく粒が強すぎる |
| 2.25 | 2026-12-08 | モデル選択ダイアログの貼り付き閉じるボタン（`molecules/modelpick/field.templ`）を、モーダルの × と同じ板なしのアイコンにした。面（`hover:bg-accent-soft`。ガイドの `--surface-sel`）はホバーのときだけ。スクロールでカードかバーが本当にボタンの下を通っているあいだだけ（`model-pick.ts` が `data-under="true"` を付け外しする）`glass-bar`（モーダルの見出しバーと同じブラー）の地が付き、通らないときは地なし。常にある不透明の `bg-surface` の板は廃止（c2d621b3 で付けたもの） | #1269: ダークで閉じるボタンが四角い板に見えた |
| 2.26 | 2026-12-08 | `--mute-on-soft` を共通ガイドの `color-mix(in srgb, var(--mute) 85%, var(--ink))` にそろえた（ライト `#5c5c5e`・ダーク `#9c9c9f`。これまでのライトは `--mute`、ダークは直書きの `#9b9b9e`）。ダークのブロックの直書きは外し、定義は `:root` の 1 か所。§3 の「補助・説明の文字」の行を直した。`checkbox.css` の色はトークンだけ。許可クラスの表は変えていない | #1253 の指示: ガイドどおりにそろえる |
| 2.27 | 2026-12-08 | §4 に `group-disabled:text-ink`・`in-data-answered:text-ink` を足した（チャットの選択肢の補足が、無効のときと答え済みの組の中で `--ink` になる。有効時の `--mute-on-soft` に不透明度 .6 をかけた補足が、レビューの測り方で Light 2.07:1・Dark 2.34:1 と 2.5:1 に届かなかった。こちらの実測は Light 2.74:1・Dark 3.15:1 で再現できていない） | #1272: 「動画を作りたい」の無効な補足が 2.5:1 に届かない |
| 2.28 | 2026-12-24 | §4 に `border-rule-on-soft` を足した（ユーザー発言の吹き出しの返信の抜粋の縦線。ダークで `border-border` が地と同色で消えていた）。`tokens.css` に `--rule-on-soft` を足した。ライトは変えない | #1256: 色（C）の指摘 |
| 2.29 | 2026-12-24 | ダークの `glass-modal` の塗りを専用の `--glass-modal-bg`（`rgb(20 20 18 / 0.8)`）にした。ぼかし・枠・影とライトは変えず、ポップオーバー・トースト・`glass-bar` も変えない。許可クラスの表は変えていない | #1287: ダークのモーダルで背後の文字が透ける |
| 2.30 | 2026-12-24 | モーダル背後のスクラム `--scrim` をテーマ別の黒系（`#050505`。ライト 32%・ダーク 60%）にし、mam の規定として §1 に書いた | #1218 |
| 2.31 | 2026-12-24 | 淡い地の上の警告の文字 `--warning-on-soft` を足し、§1・§3 に書いた（警告のアイコン・枠と `--surface` / `--bone` の上の文字は `--warning` のまま）。中立ピルの配色も §1 に書いた | #1222 |
| 2.32 | 2026-12-24 | §3 に、選択中の表示に状態色を使わないこと・checkbox / radio の ON の色（`--accent`）・左の 2px の縦線は引用と現在地だけ（無彩色。お知らせバナーには付けない）を書いた（詳細は [shared-ui-parts.md](shared-ui-parts.md) §1） | #1220: 選択の色・ON の色・左の縦線の規定 |
| 2.33 | 2026-12-24 | §1 にフォーカスの輪の太さ（3px / 2px）と即時の出方を mam の規定として書いた（`--ring` は足さない）。§4 の `accent-danger`・`accent-warning`・`accent-success`（予算のメーターの状態色の例外）を無くし、§4.1 のつまみの輪を 3px にした | #1221 |
