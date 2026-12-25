# コンポーネント仕様: 共通の画面部品（カード・アイコン・モーダル・一覧の行・「?」ヘルプ）

> **状態: 一部実装済み。** Issue #846（トップ画面のカード）と #847（設定画面のサブページ化）が共有する部品の見た目と契約。**`atoms.Icon`（#846 の 8 個。§2）と `molecules.ToolCard`（`StatusURL` の形。§3）は #846 で、モーダル（§4）・一覧の行のカード `SettingsCard`（§5。実体は `settingsui.CardItem`）・#847 のアイコン 7 個（`IconKey`・`IconText`・`IconMedia`・`IconLocal`・`IconPlug`・`IconUpdate`・`IconClose`）は #847 の段階 ①・②-1・②-2 で実装済み**（2026-10-25）。表 `SettingsTable`・`TableRowItem`（§5。`settingsui.SettingsTable` ほか）と `IconCopy`（MCP のトークンのコピーに使う）は段階 ②-3 で実装済み（2026-10-25）。オーナーは §8 の質問を推奨する既定で決定した。

[overview.md](overview.md) §3 のコンポーネントの階層に、次の部品を足す案。使う画面は [home-screen.md](home-screen.md)（`tool_card`・`atoms.Icon`）と [settings-screen.md](settings-screen.md)・[settings-screen-categories.md](settings-screen-categories.md)（すべて）。`atoms.Icon`・`molecules.ToolCard` は先に出る #846 が作る（#846 決定事項 1）。**モーダルは #847 で作る**（2 つの Issue の文面が食い違っていたが、オーナーが決定。§6.1）。一覧の行・サイドナビは #847 が作る。

## 1. 見た目の決まり（色は Ousiass 共通デザインガイドのトークンだけ）

**用途ごとの許可クラスの網羅した表（と例外・検査）は [color-rules.md](color-rules.md)（#867 → #1036 でガイドのトークンへ移行）。この節の表はその一部で、食い違うときは color-rules.md が正。**

`static/src/css/app.css` は `@import "tailwindcss"`・トークン（`tokens.css`。ライト / ダークの値と Tailwind の `@theme`、`focus-ring`）・スライダーの CSS（`slider.css`。下の表）・チェックボックスの CSS（`checkbox.css`。下の表）と `@source` だけ。色は `tokens.css` のトークン（ガイドの値。独自のパレットは作らない）だけを使い、既定のパレット（`neutral-*` `indigo-*` など）は使えない。

| 用途 | クラス | 備考 |
|------|--------|------|
| ページの背景・本文 | `bg-bone text-ink`（`AppLayout`） | 変えない |
| カード・パネル・一覧・表の面 | `bg-surface border border-border rounded-lg`、内側 `p-4`（ライトは塗りの無い無地のカードもあり、その面は `bg-panel`: ライトは無地・ダークは不透明の `--surface` `#1c1c1a`。サイドナビは `bg-panel-nav`）。モーダル・ポップオーバー・トーストはダークだけガラス（`glass-modal` / `glass` / `glass-toast`。モーダルの塗りだけ濃い。ライトは今までと同じ見た目）。値とルールは [color-rules.md](color-rules.md) §1 | 既存の `GenerationTest` の選択カードが `bg-surface`、`ProjectList` が `border-border bg-panel` |
| 補助の文字 | `text-mute`（補助・キャプション用。本文の長文には使わない） | 旧パレットの `text-neutral-500` は使わない（`a11y/contrast_test.go`） |
| 主要な文字 | `text-ink` | |
| アイコンの色 | `text-accent`（インク色） | 飾りなので 1.4.11 の対象外だが、見える色にしておく |
| フォーカスの輪 | `focus-visible:focus-ring`（`tokens.css` の `@utility`。`outline: var(--focus-ring-width) solid var(--focus)` + `outline-offset: 2px`。太さは部品の種類で 3px / 2px（[color-rules.md](color-rules.md) §1「輪の太さと出方」）。色は `--focus` の実線だけ。`--focus` はライト `#4a72d0`・ダーク `#60a5fa`） | `peer-focus-visible:focus-ring`（チャットの添付）も同じ。輪は `outline` なので Windows のハイコントラスト（`forced-colors`）でも描かれ、`ring-*` の影の輪は使わない。輪を出さない見出しなどは `focus-visible:outline-none` |
| ホバー | `hover:border-mute hover:bg-row-hover`（一覧・表の行・リンクのカード。ダークは `#262624`）。ボタンは `hover:bg-accent-soft` | 見た目の補助。ホバーだけに意味を持たせない |
| 動き | 色・背景の `transition-colors`（`--motion-base` 180ms・`--ease-out`）と `motion-reduce:transition-none`。拡大・移動・アニメーションは使わない。例外は下の「動き（#1040）」 | #797（`prefers-reduced-motion`）。スピナーは処理中表示なので、reduced-motion でも回す（#1040） |
| 主ボタンの `bg-accent` | `atoms.TonePrimary` の実ボタン専用 | カードの見た目に使わない（カードはリンクであってボタンではない） |
| 状態 | `atoms.Badge`（neutral / info / warn / ok / error）と文字。**色だけで伝えない**（#790・#795） | §2 の対応表 |
| カードの枠 | `border-border` は飾り。カードはタイトルの文字とフォーカスの輪で見分ける | 入力欄の枠のコントラスト（`field_border_test`）の対象ではない |
| スライダー（`input[type=range]`。#955） | アプリの**すべて**のスライダーが `static/src/css/slider.css` の共通の見た目（レール 4px・つまみ 16px の丸（6px は進捗バー O12 の高さで、スライダーではない）。塗り `--accent`・残り `--accent-soft`・つまみ `--surface` に `--border` 1px の縁）。`focus-visible`（`--focus` の輪）・無効（`--mute`）を持つ。色は [color-rules.md](color-rules.md) §4.1。値は `<output>` を横（参照画像・LoRA の強さ）か上（プロンプトマッチの目標）に置く（動画の再生位置は、下のタイムコードが値） | 要素は `<input type=range>` のまま（矢印キー・ドラッグ・範囲・刻み・初期値は変えない）。WebKit にレールの塗りの疑似要素が無いので、塗りは `--fill`（`components/slider/slider.ts` が値から書く。Lit は `sliderStyle()`）と `linear-gradient` で描く。新しいスライダーは class で見た目を足さず、幅・並べ方だけ書く |
| 進捗バー（`<progress>`。ガイド O12） | アプリの**すべて**の `<progress>` が `static/src/css/progress.css` の共通の見た目（高さ 6px・角丸 full・レール `--accent-soft`・塗り `--accent`。ブラウザ標準の青い塗り・枠は `appearance: none` で消す）。`aria-label` で名前を付ける。Windows のハイコントラストはシステムの色（`Highlight`・`GrayText`）。予算のメーターも同じ塗り（状態色にしない。#1221）で、上限に近い（80% 以上）・達した（100% 以上）はメーターの下の文（「上限に近づいています（80% 以上）。」「上限に達しました。」。`data-testid="budget-meter-note"`）で伝える。Lit の独自の帯（動画プレイヤーの読み込み）も高さ 6px・角丸 full・`role="progressbar"` と `aria-valuenow` | 値のない（不明な）作業にはバーを出さない（[jobs-screen.md](jobs-screen.md)） |
| チェックボックス（`input[type=checkbox]`。ガイド §4「フォーム」。#1268） | アプリの**すべて**のチェックボックス（`role="switch"` を除く。次の行）が `static/src/css/checkbox.css` の共通の見た目（18px・`rounded-sm`（`--r-sm`）・外枠 1px `--mute`・地は入力欄と同じ `--field`・オンは `--accent` の塗りに `--bone` のチェック。ブラウザ標準の 13 px 前後の箱は `appearance: none` で消す）。`components` レイヤーなので、`sr-only`（選ぶカードの見えない箱）・`mt-1` などのユーティリティが勝つ。無効は不透明度 .5（入力欄と同じ。O7）。フォーカスの輪は `tokens.css` の `@layer base` が出す。Windows のハイコントラストは標準の箱（`forced-colors`）。ラジオは対象外（`accent-color` のまま） | 色は `--mute` / `--accent` / `--bone` / `--field` のトークンだけ（[color-rules.md](color-rules.md)）。検査: `a11y/formstate/formstate_test.go` |
| スイッチ（`atoms.Switch`＝`input[type=checkbox][role=switch]`。#1220） | **続けて効くオン・オフの設定は、保存ボタンの有無に関係なくすべてスイッチ**。**同意・確認、複数から選ぶもの、選ぶカードの見えない入力、送信 1 回だけの指示（保存したキーの削除）、一覧の絞り込み（お気に入りだけ・モデルのフィルター）はチェックボックスのまま**。見た目は `static/src/css/switch.css`: トラック 36×20・つまみ 14・角丸 full。OFF は `--accent-soft`＋ `--border`（つまみ `--mute`）、ON は `--accent`・つまみ `--bone`。無効は不透明度 .4。フォーカスの輪は共通の輪。Windows のハイコントラストは `CanvasText` / `Highlight` と、つまみの位置で ON / OFF を見分ける。`checkbox.css` はスイッチに当たらない。文言は Regular 14px・`--ink`。要素はチェックボックスのままなので、送る名前・値とキーボード操作（Space）は変わらず、読み上げは「スイッチ・オン / オフ」。保存のしかたは変えない（保存ボタンのある画面は保存ボタンで保存する） | `static/src/components/layout/switch.wtest.ts`・`atoms/field_test.go` |
| 欄の名前（#1220） | 入力・セレクト・テキストエリア・ファイルの `<label>` と欄の組の `<legend>` は **12px・Regular・`--mute`**（`--accent-soft` の地の上では `--mute-on-soft`）。`<label>` 自身か名前の `<span>` に付ける。チェックボックス・スイッチ・選ぶカードの文言、押して使う `<label>`（ファイル選択のボタン・ドロップ領域）は欄の名前ではないので対象外。長い説明は名前に入れず、欄の下の `<p class="text-sm text-ink">` に出して `aria-describedby` で結ぶ。`text-xs` を外枠に付けて入力欄や説明へ継承させない（T3） | `a11y/texttest/field_name_test.go`・`typography_test.go` |
| 左の 2px の縦線（#1220） | **引用と現在地だけ**。色は無彩色（引用 `--border` / `--rule-on-soft`、現在地 `--accent`）。お知らせのバナー（`settingsui.Banner`・`organisms/settings/media/banner.templ`・Lit の `NOTICE_BANNER`）には付けず、アイコンと文で伝える。ツリーの入れ子の 1px の線（`organisms/branch_view.templ`）は対象外 | `molecules/settingsui/settingsui_test.go` |
| 選択の色と ON の色（#1220） | 選択中の表示に状態色を使わない。セグメントの選択面は `--surface`、選んだカード・チップは `--accent` の枠と `--accent-soft` の地。状態色は成功・注意・エラー・情報だけ。**無効の選択肢・選択カードの不透明度は .6**（.4 では文字が読めない）。チェックボックス・ラジオの ON の色は `--accent`（チェックボックスは `checkbox.css`、ラジオは `accent-color: var(--accent)`） | `a11y/formstate/formstate_test.go` |

### 文字（Issue #1037）

文字は Ousiass 共通デザインガイド（T1〜T5）に従う。値は `static/src/css/tokens.css` の 1 か所に書き、画面は名前だけを使う。検査は `a11y/texttest/typography_test.go`。

| 項目 | 決まり |
|------|--------|
| フォント（T1） | 英字・UI・日本語は `font-sans`（Sora → Noto Sans JP）、コードと桁を揃える数値は `font-mono`（JetBrains Mono）。いずれも SIL OFL。`static/fonts.mjs` が `@fontsource-variable/*` から `dist/fonts.css` と `dist/fonts/*.woff2` を作り、レイアウトが `paths.StaticFontsCSS` を読む（ネットワークからは取らない）。ライセンス全文は `THIRD_PARTY_NOTICES.md` |
| サイズ（T3） | `text-xs` 12 · `text-th` 13（表の列の見出しだけ。mam の規定） · `text-sm` 14 · `text-base` 16 · `text-lg` 18 · `text-xl` 24（h3）· `text-2xl` 32（h2）· `text-3xl` 40（h1）。Tailwind の既定の大きさ（20・30・36）は無効。本文（文章として読ませる `<p>`・表の本体・一覧（`ul` / `ol` / `li`。JS が `createElement` で組み立てる行も）・コピーして使うコマンドの `pre`・カードや表の主たる値（接続先 URL・モデル ID の `code`）・警告とエラーの文（`text-warning` / `text-danger`）・入力欄（`input` / `select` / `textarea`。`type=file` と Lit の入力も）・リンク型ボタンの文字）は `text-sm` 以上、`text-xs` は 1 文の注記・バッジ・`dt` のラベルだけ。**2 文以上の `<p>` は `text-xs` にしない**。**`text-xs` は子に継承される**ので、`text-xs` の外枠（`div` / `label` / `details` / `form`）の中に本文・入力欄・警告・ボタンを置かない（外枠から外し、短い注記・ラベルにだけ個別に付ける）。**`label` / `legend` は名前だけ**にし、2 文以上の説明は入力欄の下の `<p class="text-sm text-ink">` に出して `aria-describedby` で結ぶ（読み上げで名前が長くならない）（`a11y/texttest/typography_test.go` の `TestSources_TextToReadIsAtLeast14px`・`TestSources_TextToReadIsNot12pxByInheritance`・`TestRendered_TextToReadIsNot12px` が検査。後の 2 つは祖先の `text-xs` と描画した HTML を見る） |
| 行間（T4） | サイズごとに `xs` 1.6 · `sm` 1.7 · `base` 1.8 · `lg` 1.7 · `xl` 1.5 · `2xl` 1.4 · `3xl` 1.3。`body` は 16px・1.8 |
| ウェイト（T2） | Regular（400）と SemiBold（600）の 2 段だけ。SemiBold は見出し（`h1`〜`h4`）・ボタン・`<summary>`・`<strong>` だけ。表の見出し（列・行）は Regular。ナビ・リンク・ラベル・数値には付けない（現在地は色と背景で示す）。`font-medium` は使わない |
| 数値（T5） | 桁を揃える数値（金額・容量）は `font-mono tabular-nums`、表の数値列は右寄せ（件数・実績・日時の列も `font-mono tabular-nums`。日時は左寄せのままでよい）。表の列の見出し（`<th scope="col">` すべて。mam の規定。#1222）は `text-th`（13px）・`font-normal`・`text-mute`（`--accent-soft` の地の上は `text-mute-on-soft`。`TestSources_ColumnHeadersAre13pxRegularMute`）、行の見出し（`<th scope="row">`）と `<legend>` は Regular（`font-normal`） |

### 形・余白・線（Issue #1038）

形・余白・線・影・レイヤー・動きは Ousiass 共通デザインガイド（S1〜S3・O4・M1）に従う。値は `static/src/css/tokens.css` の `@theme` に書き、Tailwind の既定の値は無効（`--radius-*`・`--shadow-*`・`--text-*` を `initial` にしている）。検査は `a11y/shape_test.go`。

| 項目 | 決まり |
|------|--------|
| 角丸（S1） | `rounded-sm` 4（タグ・チェック・バッジの角）· `rounded-md` 8（入力・ボタン・カードの中の入れ子の面）· `rounded-lg` 12（カード。画面に単独で置く枠付きの一覧・フォーム・パネルも。`a11y/shape_test.go` の `TestSources_PanelsOfTheirOwnAreRoundedLg`）。**選ぶ枠（`pick.Card`）は角を持たず、呼び出しが決める**: 短いラベルのチップ（モード・レベル・サイズ・はい/いいえ）は `rounded-md`、タイトルと説明を持つカード（インテント・テンプレート）は `rounded-lg`。余白つきの面と枠の `li` / `div` / `span` / `section` は `rounded-lg`、ドロップ領域・動画のプレースホルダ・再生失敗の枠も `rounded-lg`（`TestSources_CardsAreRoundedLg`）· `rounded-xl` 16（モーダル `<dialog>`）· `rounded-full`（ピル・アバター）。素の `rounded` は使わない |
| 余白（S2） | 4px 基準（`1`=4・`2`=8・`3`=12・`4`=16・`6`=24 …）。`.5` の値（`gap-1.5` ・ `bottom-1.5` など。上下左右の位置も）と、20 の値（`p-5`・`gap-5`・`px-5`・`pl-5` など。リストのインデントは `pl-4` か `pl-6`）は使わない（カード・ダイアログの内側は `p-4` か `p-6`、間は `gap-4` か `gap-6`）。枠付きのカード（`rounded-lg border`）を並べる `grid` / `flex-wrap` の間は 12（`gap-3`。標準は 16 の `gap-4`）で、8（`gap-2`）にしない（チップ・切替・ボタンの列・フォームの欄は `gap-2` のまま。`a11y/card_gap_test` の `TestSources_CardGridsAreNotGap2` が `.templ` の grid / flex-wrap の中のカードを見つける）。メニュー項目は高さ 40（`min-h-10`）・項目間 8（`gap-2`。左側メニューも設定のナビも同じ）、ボタンは小 32（`min-h-8`）・標準 40（`min-h-10`）。画面のガターは 16、`md` 以上で 24（`p-4 md:p-6`） |
| 影（S3） | 影はモーダルの `<dialog>` の `shadow-modal`（`0 1px 2px rgba(0,0,0,.06)`。`glass-modal` が当てる）だけ。カード・パネル・通知は影なしで、`border border-border` で区切る。例外はダークのガラス面（モーダル・ポップオーバー・トースト）の `box-shadow` で、`tokens.css` の `--glass-shadow` だけを使う。ホバーの光る縁取りは使わない（色・背景・枠の色だけ） |
| レイヤー（O4） | `z-dropdown` 100 · `z-sticky` 200 · `z-drawer` 300 · `z-modal` 400 · `z-toast` 500。カードの中で、全面を覆うクリック領域の上に出す部品だけ `z-raised`（部品の中の積み順で、ページのレイヤーではない）。`z-10` などの数字は使わない |
| 動き（M1） | `transition-colors`（既定で `--motion-base` 180ms・`--ease-out`）と `motion-reduce:transition-none`。`transition`（すべての値）・`transition-shadow`・`transition-transform` は使わない |
| ドロップ領域（O8） | 破線の `border-border`・`rounded-lg`・`p-6`（24px。ガイド §7 P1 の 24–28）。ファイルをドラッグしている間は `border-border` を外してから `border-accent bg-accent-soft` を付ける（`lib/ui/dropzone.ts` の `highlightZone`。Tailwind の出力では `border-border` が後ろにあり、外さないと枠が変わらない）。ドロップ・ドラッグ終了で戻す。入力画像（`gentest/inputs`）・プロンプトマッチ（`gentest/match`）・LoRA の取り込み（`loraimport`）の 3 つが同じ形 |
| 切替のセグメント（O8） | 地（トラック）が `bg-accent-soft`（`p-1`・`gap-1`・`rounded-md`）、選択中の面が `bg-surface text-ink`（`rounded-sm`）。選ばれていない側は地が見える（面を持たない）。文字は `font-semibold`。`molecules/locktoggle` の AUTO / MANUAL / LOCK |

### 動き（Issue #1040）

動きは Ousiass 共通デザインガイド（M1〜M5）に従う。値は `static/src/css/tokens.css` の `--motion-*` / `--ease-*`、モーションは `static/src/css/motion.css` と `static/src/components/ripple/`。

| 項目 | 決まり |
|------|--------|
| ホバー・フォーカス（M1） | 色・背景だけ、`--motion-base` 180ms（フォーカスは即時〜`--motion-fast` 120ms）。`transition-colors` が既定でこの値を取り、対象に `outline-color` を含めない（フォーカスの輪は即時に出る。#1221）。光彩・拡大はしない |
| 処理中表示（M3） | スピナー（`atoms.Spinner`）と、更新ボタンの待ち中に出る同じスピナー（矢印のアイコンは回さず、待ち中だけスピナーに替える）は、`prefers-reduced-motion: reduce` でも回す（`motion-reduce:animate-none` を付けない）。移動・スライドの飾りだけを止める（`motion-reduce:transition-none`）。オーバーレイのフェードは reduce で 100ms 以内 |
| リップル（M4） | **ボタンの外見（`atoms.ButtonClass` / `SmallButtonClass`・ページ送りのリンク）を使う `<label>`・`<a>` にも `data-ripple` を付ける**（`a11y/shape_test.go` の `TestSources_ButtonLookedElementsHaveTheRipple`。`transition-colors` には必ず `motion-reduce:transition-none` を添える: `TestSources_TransitionsStopForReducedMotion`）。`data-ripple` の付いたボタン（`atoms.Button` / `SmallButton` / `ButtonLink` / `…For` / `IconButton`・モーダルとトーストの閉じる・左メニューのボタン）の押下で、押した点から円が広がって消える（`--motion-slow` 280ms・`--ease-out`。円は `currentColor` の 20%）。無効なボタンと reduced-motion では出ない |
| 出現・退出（M5） | `<dialog>`・popover・トーストは、出現がフェードイン `--motion-fade-in` 320ms（`--ease-out`）、退出がフェードアウト `--motion-fade-out` 240ms（`--ease-in`）。スクラム（`dialog::backdrop`）は `--scrim` を同じ時間でフェードする。移動は付けない。インラインアラートも同じで、閉じるボタンで `data-leaving` が付き、フェードアウトしてから取り除く。接続断の通知（`atoms.ConnectionNotice`。`[data-connection-lost]`）も同じで、つながり直すと `lib/ui/connection-notice.ts` の `hide()` が `data-leaving` を付け、フェードが終わってから取り除く。確認モーダル（`confirm.ts`）の取り除きと、モーダル・モデル選択・インラインダイアログの中身の消去は、このフェードが終わってから行う（待つのは `getAnimations()` の transition。固定時間のタイマーは使わない。`components/lib/ui/fade.ts`）。reduced-motion では 100ms 以内 |

### 部品・オーバーレイ（Issue #1041）

オーバーレイと部品は Ousiass 共通デザインガイド（O1〜O4・O7）に従う。

| 項目 | 決まり |
|------|--------|
| スクラムで閉じる（O1） | モーダルの `<dialog>` は、外側（スクラム）のクリックで閉じる（`static/src/components/scrim`。Esc・閉じるボタンも）。**押し始めもスクラム上だったときだけ**閉じる（欄の文字をなぞり選びして、スクラム上で離しただけでは閉じない。`pointerdown` の起点を見る）。閉じるボタンは `modal.Host` と同じ、ゼロ高さの `sticky top-0` の箱に入れ、スクロールしても届く位置に置く（モデルピッカーも同じ）。**保存するフォーム**の欄（ダイアログの中の `<form>` の `input` / `select` / `textarea`。検索欄（`type=search`）、`form` が存在しない名前の欄、`hx-get` のフォーム、ページ側のフォームに属する欄は除く）を変更したダイアログだけ、先に確認のモーダル「入力した内容は保存されません。閉じますか？」を出し、入力途中の内容を巻き込んで消さない。モデルピッカー・画像ピッカー・ポーズ選択のような「選ぶだけ」のダイアログは、絞り込みを触っても外側のクリックで 1 回で閉じる。スクラムはダイアログと一緒にフェードする（M5） |
| 確認・破壊的操作（O2） | 確認は OS 標準の `confirm()` でなく、中央のモーダル（`modal.Confirm`。`--r-xl`・`shadow-modal`・危険ボタン「実行する」と「キャンセル」）。`hx-confirm` の要素は `htmx:confirm` をこのモーダルが受けてから送る（`static/src/components/confirm`）。破壊的でない確認（コピー・作り直し・取り消し・オンにする・ダウンロード・復元・学習を始める）は、その要素の `data-confirm-tone="primary"` と `data-confirm-label="コピーする"` を `confirm.ts` が読み、危険ボタンでなく主ボタンと具体的な言葉で出す（`modal.Confirm` は両方のボタンを持ち、使わないほうを取り除く）。`AppLayout` が `#confirm-template` を埋め込む。モデルマネージャーの年齢確認・ライセンス確認もページ内の枠でなく同じ `<dialog>`（`modal.InlineHost`。`showModal()` で開く） |
| トースト（O3） | 「保存しました」のような **1 行の短い成功の文だけ**。画面下中央（下から 24）・高さ 40・ピル・`glass-toast`（ライトは `--ink` 地に `--bone` 字、ダークはガラスに `--ink` 字）・同時に 1 つ（新しいものが前を置き換える）・3 秒で自動消去（`static/src/components/toast/toast.ts` の `TOAST_MS` の 1 か所で持ち、CSS のトークンは足さない。mam の規定）。閉じるボタンも持たない。サーバーが返す成功は `atoms.ToastOOB`（`#toast-region` の中身を置き換える） |
| インラインアラート（O3） | エラー・業務エラー（403 / 409 / 423・予算超過・LOCK 違反など）・エラー詳細は、ページ上部（`#content` の先頭の `#alert-region`）に `atoms.Alert`（お知らせ / 成功 / 注意 / エラーの 4 種。アイコン＋見出し＋本文）で出す。閉じるまで残る（長い文を読み終えるため。WCAG 2.2.1）。同じ文は重ねない。サーバーは `atoms.ErrorAlertOOB`（`beforeend`）、スクリプトは `lib/alert.ts`（エラーは `#alert-template`、注意は `#alert-warning-template`） |
| 接続の通知（O3） | 接続が切れた通知（`atoms.ConnectionNotice`）は、警告のアイコン＋文言＋ `border-warning/40` の枠と `bg-warning/10` の地（スナックバー。影なし）。トーストではない。左下に出し（`bottom-20 left-4`。トースト `bottom-6` の上で、重ならない）、幅は `max-w-[calc(100vw-2rem)]`・ボタンは `flex-wrap` で折り返す |
| 入力欄の無効（O7。#1258） | `Input`・`Select`・`Textarea`（`atoms.fieldClass`）と Lit の入力・セレクト・テキストエリア（タイムラインのクリップ）の無効は不透明度 .5（`disabled:opacity-50`・`disabled:cursor-not-allowed`。ボタンの .4 とは別の値）。画面は欄ごとに別の値を足さない | `a11y/formstate/formstate_test.go` |
| ボタン型の選択（チャットの選択肢・選択チップ。O7。#1265） | 無効は不透明度 .6（`disabled:opacity-60` / `peer-disabled:opacity-60`。ボタンの .4 では、題が Light で 2.81:1・補足が約 1.7:1 になり読めない。.6 で題は Light 5.35:1 以上。補足は有効時の `text-mute-on-soft` に .6 をかけると、文字内で一番濃い画素の実測で Light 2.74:1・Dark 3.15:1（レビューの測り方では Light 2.07:1・Dark 2.34:1 で 2.5:1 に届かなかった。こちらでは再現できていない）なので、余裕を持たせて、無効のときは題と同じ `--ink` にする（チャットの選択肢の補足は `group-disabled:text-ink`、答え済みの組は `in-data-answered:text-ink`）。補足も 2.5:1 以上（Light 5.5:1・Dark 7.2:1）。有効な選択肢との違いは、不透明度と枠の濃さ）。`pick.Glow`（モデルのカード）はガイドに値が無いので .6 のまま | 〃 |
| 設定の表の見出し行（§4「テーブル」。#1264） | `thead` に `border-b border-border`（下線 1px）。見出しは `text-th text-mute font-normal`（上の「数値（T5）」の行の列の見出し） | 〃 |
| カードの中の入れ子の面（§4「カード」。#1266） | エラー・コマンドの `<pre>`（`modelmgr` のエンジン・ランタイムの失敗内容、FaceFusion の手順のコマンド）の地は `bg-bone`（カードの `--surface` と同色にしない）。Light は白のカードの上に bone、Dark は `--surface` の上に `--bone` | 〃 |
| ボタン（O7） | `font-semibold`・`rounded-md`・無効は不透明度 .4（`disabled:opacity-40`・`disabled:cursor-not-allowed`。リンク型ボタン `LinkButton` / `LinkButtonFor`・Lit の行のボタン・`modelpick` の入力風のボタンも）・小は高さ 32（`min-h-8`）・標準は 40（`min-h-10`）。種類は主（`TonePrimary`）・サブ（`ToneNeutral`。透明＋ `border-border`）・ゴースト（`ToneGhost`）・危険（`ToneDanger`）。`<label>` でファイル選択を開くものなど、ボタンに見える `<button>` でない要素は `atoms.ButtonClass` / `SmallButtonClass` の class を使う |
| アコーディオン（O8） | native の `<details>`。見出し `<summary>` は SemiBold・`text-sm text-ink`・フォーカスの輪の 1 つの class（`atoms.SummaryClass`）。`<summary>` は配置の class だけを足し、太さ・色は足さない（`a11y/texttest/typography_test` が、`<summary>` が `atoms.SummaryClass` を使うかを見る） |
| スクロール領域（B1〜B6） | スクロールバーは `static/src/css/scrollbar.css` の 1 つの規則（幅・高さ 8px・矢印なし・丸い `--mute` のつまみ。強制カラー時は OS の標準。例外はサイドメニューのたたんだレールだけで、つまみはスクロール中にだけ出る。[side-menu.md](side-menu.md) §2）。スクロールする領域に、フォーカスできる要素が中に無い（読み取り専用・ボタンが出ない・文字だけ）ことがありうるときは、`tabindex="0"`・名前（`role="region"` と `aria-label`。ログは `role="log"`）・`focus-visible:focus-ring` を付ける。キーボードの ↑ ↓ PageUp PageDown Space Home End で動かせるようにするため（`SettingsTable` の囲み・`#chat-thread`・結果の比較表・Take の比較表・値の選択表・コマンドの `<pre>`） |
| 独自ウィジェット（Lit。P3） | `mam-timeline-editor`・`mam-take-comparator`・`mam-mask-paint` は共通ガイドに無い独自ウィジェットで、見た目・状態表示・操作・文言は案件ガイド [lit-widgets-guide.md](lit-widgets-guide.md) が決める（ボタン・入力・バッジ・通知・数値は上の表と同じ部品を使う） |

### 商用利用の可否（Issue #928）

モデルの商用利用の可否は `Badge` の手書きではなく、`atoms.CommercialBadge`（アイコン + 語）・`atoms.CommercialMark`（アイコンだけ）と、それを包む `molecules/commercial`（`Badge`・`Mark`・`Note`・`Filter`）で出す。色は商用OK＝`BadgeOK`、条件つき＝`BadgeWarn`、商用NG＝`BadgeError`、不明＝`BadgeWarn`（全バッジが状態色の枠 `/40` を持つので、不明だけの枠は足さない。語とアイコンで見分ける）。詳細は [../architecture/model-license.md](../architecture/model-license.md) §4・§5。

### 状態の種類と `Badge` の対応（両 Issue で共通）

| 意味 | `Badge` | 文言の例 | 決まり |
|------|---------|---------|--------|
| 使える・済んでいる | `BadgeOK` | 起動中・ログイン済み・設定済み・接続できた | |
| 件数・中立の情報 | `BadgeNeutral`（0 件も同じ） | 保存 3 件・受け取り 0 件・未導入・停止中・未ログイン・未設定 | 「無い」ことは悪いことではない |
| 進行中・補足 | `BadgeInfo` | 起動しています・確認中・変更あり | |
| 対応が要る | `BadgeWarn` | ComfyUI が必要です・再ログインが必要・キーストアを利用できません | 文言に「必要」「できません」など**理由の言葉**を含める |
| 失敗 | `BadgeError` | 起動に失敗・接続できなかった | 理由は文字で添える |

### プロンプトの重み調整（`mam-prompt-weight`。Issue #1046）

`<mam-prompt-weight>`（Lit。`static/src/components/prompt-weight/`）は、プロンプトの語を選ぶと出る「強める + / 弱める −」のバー。**動き（語を 0.1 刻みで `(語:1.2)` にする・範囲 0.5〜1.5・ComfyUI の読み方・モデルごとの「効く・効かない」）は [gentest-tiers.md](gentest-tiers.md) §4「語のウェイト」が決めている**。ここには、バーを **Ousiass 共通デザインガイドの形で描く**ための、色・状態・操作・キーボード・文言の決まりを置く（モデルごとの注意を出す `mam-weight-note`・「?」の `mam-weight-help` も同じ決まりに従う）。バーは templ の `atoms` を使えない（Lit が描く）ので、同じ意味には `atoms.SmallButton`・`atoms.Badge` と**同じクラス**を書く（[color-rules.md](color-rules.md) §1「共通部品が表の正」）。

| 項目 | 決まり |
|------|--------|
| 面・枠（色。W1） | バーの面は `bg-surface`・枠は `border border-border`・角は `rounded-md`・内側は `p-2`・並びは `gap-2`（S1・S2。`.5` の値は使わない）。**影・光らせる・アクセントの塗りは使わない**（S3。バーは入力欄の補助で、主役ではない）。文字は `text-ink`、範囲・ショートカットの 1 行は `text-mute`、モデルの注は `text-ink`（黄色にしない。Issue #1163。色だけで伝えない: 注は必ず文で言う。W5） |
| 文字（T1〜T5。W2） | 全体 `text-xs`（補助の部品なので 12px）。ただしモデルの注意の文（`mam-weight-note`。`text-ink`）は `text-sm`（警告の文は 14px 以上）。**ボタンの文字は `text-sm font-semibold`（小ボタンは 14px。T3・T8）**。**いまの強さ（`1.2 倍`）は桁を揃える数値なので `font-mono tabular-nums`**（T5）、小数 1 桁（`toFixed(1)`）。ボタンの文言は「強める +」「弱める −」（`−` は U+2212。ハイフンにしない）。数値の後ろに必ず「倍」を付け、単位なしの数字にしない |
| ボタン（O7・M1・M4。W3） | `atoms.SmallButton`（`ToneNeutral`）と同じ: `inline-flex items-center justify-center rounded-md border border-border text-sm font-semibold text-ink hover:bg-accent-soft transition-colors motion-reduce:transition-none`、高さは **32 以上**（`min-h-8`）、`data-ripple`（M4）。**押せないときは `aria-disabled="true"`＋不透明度 .4（`aria-disabled:opacity-40`）＋ `aria-disabled:cursor-not-allowed`**。`disabled` 属性にしない（フォーカスを残し、注の理由を読めるようにするため）。フォーカスは `focus-visible:focus-ring`（輪は色のクラスでない。[color-rules.md](color-rules.md) §1） |
| 出る・消える（状態。W4） | **語を選んだときだけ**出て（バー本体の `role="group"` の `hidden` を外す。`<mam-prompt-weight>` の要素そのものは隠さない。W8）、選びを外す・フォーカスがバーとプロンプト欄の外へ移る・`Esc` で消える。**消えるときに動かさない**（M5 は `<dialog>`・popover・トーストの決まり。バーはフェードも移動もさせない。レイアウトが動くことの補足は下の「フォーカス」）。ネガティブプロンプトには出さない。動画のフォーム（段が無い）には付けない |
| 状態の見せ方（W5） | 状態は **文で言う**（色だけにしない）: ①強めても弱めても変えられない端（0.5・1.5）は、そのボタンが押せない（W3）＋範囲の 1 行「0.5〜1.5」 ②選ばれたモデルが全部 `unsupported` ならボタンは両方押せず、注は `text-ink` で「（モデル名）では、ウェイト (語:1.3) は効きません。強調したい語は、文で言い換えてください…」（`weight-facts.ts` の `cautionOf`。名前は表示名で、識別子は出さない） ③一部だけ効きが弱いモデルは、その行を注に足す（「名前: 効きが弱いかも」） ④文字数の上限を超えるときは、変えずに「文字数の上限（N 文字）を超えるので、ウェイトは付けられません」を注に出す（`text-ink`）。注は 1 つの領域（`data-testid="gt-weight-note"`）に並べ、複数でも 1 つの `role="status"` の中に入れる。エラーの `atoms.Alert`（O3）にはしない（入力の補助で、業務エラーではない） |
| 操作（W6） | マウス: ボタンを 1 回押すと 0.1 変わる。**押しても、プロンプト欄の選びとフォーカスを失わない**（`mousedown` の既定動作を止める）ので、続けて押せる。押したあとは、変えた部分全体（`(語:1.2)`）が選ばれたまま。元に戻すは、フォーカスがプロンプト欄にあるときはブラウザの「元に戻す」（`Ctrl/⌘+Z`）で 1 回分ずつ（`execCommand("insertText")`）。確認のモーダルは出さない（元に戻せるため。O2 の対象外） |
| キーボード（W7） | **プロンプト欄の中で `Ctrl/⌘ + ↑` が強める、`Ctrl/⌘ + ↓` が弱める**（ComfyUI の画面と同じ。バーの 1 行の説明にもこの順で書く）。`Esc` でバーを消す。ボタンは本物の `<button>`（`Tab` で届き、`Enter`・`Space` で押せる）。**バーの中（ボタンにフォーカスがあるとき）でも `Esc` で消え、フォーカスはプロンプト欄へ戻る**。矢印キー単独は、プロンプト欄の本来の動き（カーソル移動）を奪わない |
| アクセシビリティ（W8） | バーは `role="group"` と `aria-label="選んだ語のウェイト"`。注は `role="status"`（スクリーンリーダーに伝える領域。**バーが現れる前から DOM にあり、中身だけが変わる**ようにする。現れると同時に作った領域は、読み上げられないことがある。`display: none` の中の領域はアクセシビリティツリーに無いので、要素そのものを隠さず、隠すのはバー本体（`role="group"`）だけ。バーが無いあいだは、注を含む外枠を `sr-only` にして、領域を残す。外枠が `sr-only` のあいだ注は空）。ボタンは `aria-describedby` で注に結ぶ。タッチの的は高さ 32 以上（W3）、WCAG 2.5.8 の 24 を超える。ダーク・ライトとも `tokens.css` のトークンだけで、`prefers-reduced-motion` で変わる動きは無い（動かさないため） |

**実装との差分（2026-11-12 時点）: 無し。** #1046 で洗い出した 6 件（ボタンの高さ `min-h-8`・`motion-reduce:transition-none`・`data-ripple`、いまの強さの `font-mono`、バーの中のボタンからの `Esc`、バーが現れる前から DOM にある注の `role="status"`）は、見た目の 4 件が #1094、操作・アクセシビリティの 2 件が #1095 で直り、`mam-prompt-weight.ts` は上の表のとおり。`mam-prompt-weight.wtest.ts` が、押せるボタンの高さ 32 以上・`data-ripple`・`<output>` の等幅、ボタンからの `Esc`（バーが消えてフォーカスがプロンプト欄へ戻る）、注の領域がバーより先にあることを確かめている。`mam-weight-note`（`settingsui.Note` と同じ `flex items-start gap-2 text-sm text-ink`＋ `text-mute` のアイコン・`role="status"`。#1163）と `mam-weight-help` も、この表のとおりで差分は無い。

## 2. `atoms.Icon`

- 署名の案: `templ Icon(name IconName, class string)`。`IconName` は文字列型の定数（綴りの間違いはコンパイルで落ちる）。未知の名前は描かない。
- 出力: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true" focusable="false" class="{class}">…</svg>`（`stroke-linecap` / `stroke-linejoin` は各形に付く）。`<title>` は付けない。大きさは `class`（既定 `size-icon-md shrink-0`。ガイドの 16 / 20 / 24 = `size-icon-sm` / `size-icon-md` / `size-icon-lg` だけで、`h-4 w-4` などは書かない。`size-icon-xl`（32）は空状態だけ。トークンは `tokens.css` の `@theme` の `--icon-sm` / `--icon-md` / `--icon-lg` / `--icon-xl`（1 / 1.25 / 1.5 / 2rem）で、`@utility size-icon-*` が幅と高さを両方決める。Lit の `lib/ui/icon.ts` の既定は `size-icon-sm`。スピナーは `size-icon-md`）。色は `currentColor`（親の `text-*`）。
- アイコンだけで意味を持つボタンは作らない。必要ならボタンに `aria-label`（`IconButton`。子に `Icon` を置く）。このリポジトリのアイコンはすべて飾りで、意味は文字が持つ。文字のグリフ（× ✓ ★ ↑ ↓ ‹ ›）をアイコンの代わりにしない。Lit のウィジェットは `components/lib/ui/icon.ts` の `icon()`（`atoms.Icon` と同じ path）を使う。
- 入手元は #846 決定事項 3(a) を #1039 で改めた: **Iconoir（MIT。Ousiass 共通デザインガイド I1）の SVG のパスを `atoms/icon.templ` にコピー**する（npm の依存は足さない。`regular` 版・線 1.5）。`atoms` の行数は約 414 行で、約 16 個で 150 行前後の見込み（1 ファイル 300 行以内に収める）。コピー元の版は `icon.templ` の先頭のコメントに固定する。

| `IconName`（案） | 当初の名前（Lucide。いまの絵は各 `case` のコメントの Iconoir の名前） | 使う場所 | 入れる Issue |
|------------------|---------------|---------|-------------|
| `IconFlask` | `flask-conical` | 単発生成 | #846 |
| `IconNetwork` | `network` | ノード | #846 |
| `IconWorkflow` | `workflow` | ワークフロー | #846 |
| `IconPackage` | `package` | モデルマネージャー | #846 |
| `IconSettings` | `settings` | 設定 | #846 |
| `IconChart` | `chart-column` | 制作指標 | #846 |
| `IconReview` | `clipboard-check` | レビューパッケージ | #846 |
| `IconChevronRight` | `chevron-right` | カードの行き先の矢印 | #846 |
| `IconKey` | `key-round` | 設定の概要: API キーとログイン | #847 |
| `IconText` | `message-square-text` | 〃 テキスト生成（LLM） | #847 |
| `IconMedia` | `clapperboard` | 〃 画像・動画モデル | #847 |
| `IconLocal` | `hard-drive` | 〃 ローカル・代替モデル | #847 |
| `IconPlug` | `plug` | 〃 MCP サーバー | #847 |
| `IconUpdate` | `refresh-cw` | 〃 バージョンとアップデート | #847 |
| `IconClose` | `x` | モーダルの閉じるボタン | #847 |
| `IconCopy` | `copy` | MCP トークンのコピー | #847 |
| `IconHelp` | `help-circle`（Iconoir。旧 Lucide `circle-question-mark`） | 「?」ヘルプのボタン（§9） | #866 |
| `IconProjects` | `folder-kanban` | 左メニュー: プロジェクト（`atoms/icon_nav.templ`。行数の上限のため `icon.templ` から分けた） | #915 |
| `IconChat` | `message-square` | 〃 Project のチャット | #915 |
| `IconBrief` | `file-text` | 〃 Brief | #915 |
| `IconEdit` | `scissors` | 〃 編集 / 書き出し | #915 |
| `IconCost` | `sliders-horizontal` | 〃 設定 / コスト | #915 |
| `IconBranch` | `git-branch` | 〃 Branch | #915 |
| `IconWorld` | `globe` | 〃 World State | #915 |
| `IconLibrary` | `library` | 〃 Reference Library | #915 |
| `IconNotes` | `sticky-note` | 〃 Notes | #915 |
| `IconSeries` | `users` | 〃 Series（`sidenav.Views` が SeriesID を持つとき） | #915 |
| `IconPanelClose` | `panel-left-close` | 〃 たたむボタン | #915 |
| `IconPanelOpen` | `panel-left-open` | 〃 開くボタン | #915 |
| `IconJobs` | `list-checks` | 左メニュー: ジョブ | #980 |
| `IconPlay`・`IconPause`・`IconSkipPrev`・`IconSkipNext` | `play`・`pause`・`skip-prev`・`skip-next`（Iconoir） | プレーヤーの操作（`atoms/icon_player.templ`） | #1179 |
| `IconArrowUp`・`IconArrowDown`・`IconChevronLeft` | `arrow-up`・`arrow-down`・`nav-arrow-left` | 並べ替え・戻る（`atoms.BackLink` が前置する。ラベルは「← 」を付けない言葉だけ） | #1179・#1198 |
| `IconPlus` | `plus` | チャットの添付ボタン（`sr-only` の「添付」を添える） | #1198 |
| `IconStar` | `star`（輪郭のまま。塗らない。状態は線の色（`text-ink` ↔ `text-mute`）と `aria-pressed` で示す） | お気に入り | #1179 |
| （`IconMedia`・`IconReview`・`IconChart`・`IconSettings` などは左メニューでも再利用） | | Scene / Shot・レビュー・制作指標・設定 | #915 |

- 16 個で、#846 の 8 個 + #847 の 8 個。Issue の「10 個前後」より多いのは、#847 が概要のカードにもアイコンを付けるため（§8 の質問 1。付けないなら #847 は `x` と `copy` の 2 個）。`IconClose`（`x`）はモーダルの部品が使うので、どちらの Issue が持つかはモーダルの担当（§8 の質問 7）に従う。表の「#847」は決定のとおり。
- 上の Lucide の名前は、2026-10-25 に `lucide-icons/lucide` の `main` の `icons/<名前>.svg` が存在することを確かめた（HTTP 200）。コピーする版（タグ）は実装のときに決め、その版に同じ名前があることを確かめる。名前は Lucide の版で変わることがある。
- **ライセンスの扱い（計画）**: Lucide の `LICENSE` は、ISC（Lucide Icons and Contributors）に加えて、Feather 由来のアイコンの一覧と MIT（Cole Bemis）の全文を持つ。上の表では `x`・`chevron-right` が Feather 由来。このため、取り込む版の `LICENSE` の**全文**を `backend/internal/web/atoms/icons/LICENSE`（置き場は案）に置き、`scripts/third-party-notices.sh` が「同梱した素材」の節として `THIRD_PARTY_NOTICES.md` に載せる（今のスクリプトは Go のモジュールと npm のパッケージだけを拾い、コピーした素材は拾わない）。`third-party-notices_test.sh` に、その節があることの検査を足す。README のライセンスの記述にも一行足す。

## 3. `molecules.ToolCard`（カード）

設定画面（概要・「ローカル・代替モデル」）で使う、リンクとしてのカード（トップ画面のツールのカードは #978 で外した）。**カードの中にボタンもリンクも入れない**（カード全体が 1 つの `<a>`）。

テンプレートは `ToolCardItem(c ToolCard)`（`<li>`）、状態の断片は `ToolStatus([]StatusLine)`。

```go
type ToolCard struct {
    ID          string        // 要素 id の元（"generation-test" など。英小文字とハイフン）
    Href        templ.SafeURL // paths.* から作る
    Icon        atoms.IconName
    Title       string        // リンクの名前になる
    Description string        // 1 行の説明（2 行までに折り返す）
    CTA         string        // 既定 "開く"。見た目だけ（aria-hidden）
    StatusURL   string        // 空でなければ、状態を hx-get で後から読む（モデルマネージャーのカード）
    // Status []StatusLine は #847 が足す（StatusURL が空のときの、サーバーで組み立てた状態。設定の概要）。#846 は StatusURL だけ
}
type StatusLine struct{ Tone atoms.BadgeTone; Text string } // Text は Badge の文字（状態を言葉で言う）。実装は #846
```

```html
<li>
  <a id="tool-<ID>" href="…" data-testid="tool-card" data-tool="<ID>"
     aria-labelledby="tool-<ID>-title" aria-describedby="tool-<ID>-desc tool-<ID>-status"
     class="flex h-full min-h-36 flex-col gap-3 rounded-lg border border-border bg-surface p-4 … (§1 のホバー・フォーカス)">
    <span class="flex items-center gap-3">
      <span class="flex h-9 w-9 shrink-0 items-center justify-center rounded-md bg-accent-soft text-accent" aria-hidden="true">{Icon}</span>
      <span id="tool-<ID>-title" class="text-base font-semibold text-ink">{Title}</span>
    </span>
    <span id="tool-<ID>-desc" class="text-sm text-mute">{Description}</span>
    <span id="tool-<ID>-status" class="mt-auto flex min-h-6 flex-col gap-1 text-xs text-ink"
          hx-get="{StatusURL}" hx-trigger="load" hx-target="this" hx-swap="innerHTML"></span>
    <span class="inline-flex items-center gap-1 text-sm text-accent" aria-hidden="true">{CTA}{IconChevronRight}</span>
  </a>
</li>
```

- **名前と説明**: リンクの名前はタイトルだけ（`aria-labelledby`。WCAG 2.5.3 の「見える名前を含む」を、タイトルを名前とする方針で満たす）。説明と状態は `aria-describedby`。CTA は見た目だけなので読ませない（`aria-hidden`）。
- 並べ方は `<ul role="list">`（Safari の VoiceOver が `list-style: none` のリストを読まないため）。1 グループのカードは 1 つの `<ul>`。
- `StatusURL` の枠は、読み込み前は空（高さ `min-h-6` を確保してレイアウトが跳ねないようにする）。読み込みに失敗しても枠は空のままで、エラーのトーストは出さない（応答は常に 200。[home-screen.md](home-screen.md) §5）。状態の枠は `aria-live` にしない（読み上げで割り込ませない。フォーカスしたときに `aria-describedby` で読まれる）。
- `hx-*` は子の `<span>` に置く。`<a>` 自体には付けない（通常のリンクのまま、右クリック・中クリック・「リンクをコピー」が使える）。
- 置き場所: `backend/internal/web/molecules/tool_card.templ` と `tool_card_test.go`（`molecules/` は約 1,663 行で、上限 2,000 行まで約 337 行）。#847 の部品は §7 の別パッケージに置く。
- テスト（実装のとき）: ①リンクの名前がタイトルで、カードの中に `<button>`・入れ子の `<a>` が無い ②`aria-describedby` の id がすべて存在する ③一覧のカードの名前が重複しない（`a11y` に足す）④`text-neutral-500` が無い（既存の検査）。

## 4. `molecules` のモーダル（`Modal`）

ネイティブの `<dialog>` を 1 つだけ、ページの枠に置く。中身は `hx-get` で差し込む。使う画面は #847 の設定画面だけで、トップ画面（#846）は使わない。**この部品は #847 で作る**（オーナー決定。§6.1・§8 の質問 7）。以下は部品そのものの契約。

```html
<dialog id="mam-modal" aria-labelledby="mam-modal-title" aria-describedby="mam-modal-desc" data-modal
        class="m-auto w-[min(40rem,calc(100vw-2rem))] max-h-[calc(100vh-4rem)] overflow-y-auto rounded-xl glass-modal p-0 text-ink">
  <div id="mam-modal-body"></div>
  <p id="mam-modal-failure" role="alert" class="px-4 pb-2 text-sm text-danger" hidden></p>
  <button type="button" data-modal-close aria-label="閉じる" class="absolute right-3 top-3 …">{IconClose}</button>
</dialog>
```

- **見た目**: 面・枠・影は `glass-modal`（ライトは `--surface`・`border-border`・`--shadow-modal`。ダークはガラスで、塗りは背後の文字が透けない濃さの `--glass-modal-bg`）。背後のスクラムはクラスでなく `tokens.css` の `--scrim`（mam の規定。ライト `rgb(5 5 5 / 0.32)`・ダーク `rgb(5 5 5 / 0.6)`。[color-rules.md](color-rules.md) §1）を `static/src/css/motion.css` が `dialog::backdrop` に当てる。
- **置く場所**: 設定の各ページの枠（`pages/settings_pages.templ`。1 ページに 1 つ）。`AppLayout` には足さない（他の画面に不要な要素を出さない。§8 の質問 4）。幅は既定 40rem（640 px）で、1024 px のウィンドウでも余白が残る。広い内容（モデルの割り当て表）は `data-size="lg"` で `max-w-3xl`。高さは画面の高さ − 4rem までで、超えたら中がスクロールする（700 px の高さでも収まる）。
- **断片の形**（`GET …/edit` などが返す。ルートの根は `#mam-modal-content`）: `<h2 id="mam-modal-title">`（モーダルの名前）→ 任意で `<p id="mam-modal-desc">` → 本文（フォーム）→ フッター（`キャンセル`（`type=button data-modal-close`）と `保存`）。**最初に触る要素に `autofocus` を 1 つだけ付ける**（最初の入力欄。編集できる欄が無いときは閉じるボタン）。エラーは本文の先頭の `<p role="alert" id="mam-modal-error" tabindex="-1">`。
- **開く**: 開くボタンは `hx-get="{URL}" hx-target="#mam-modal-body" hx-swap="innerHTML" data-modal-open data-focus-key="{キー}"` を持つ（属性は `modal.OpenAttrs(url, focusKey)` が作る）。応答が `#mam-modal-body` に入ったら（`htmx:afterSwap`）、`static/src/components/modal/` が `dialog.showModal()` を呼び、`autofocus` の要素へフォーカスする。応答が 404・409 でも、理由の断片（`role="alert"` と「閉じる」だけ）を同じように表示する（`main.ts` が HTML のエラー応答を swap する）。
- **閉じる**: `Esc`（ネイティブの `cancel`）、`キャンセル`、`閉じる`、保存の成功（下）。**背景のクリックでは閉じない**（入力途中の消失を防ぐ。§8 の質問 5）。閉じたとき（`close` イベント）に `#mam-modal-body` を**空にする**（発行したトークン・入力値を DOM に残さない）。さらに `htmx:beforeHistorySave` で本文を空にし `open` を外す（`modal.ts` の `htmx:beforeHistorySave` のリスナーが行う。`lib/history.ts` の `sanitizeHistoryHtml` は変えていない。トークンが htmx の履歴スナップショット（sessionStorage）に残らないように）。
- **閉じるときの送信中の要求**: 閉じたときに、モーダルの中から送った**答えの来ていない GET**（ポーリング・`hx-trigger="load"`）だけを取りやめる（答えが空になった本文に戻らないように）。**POST・PUT・DELETE は取りやめない**: サーバーが適用済みかもしれず、答えの OOB の行（保存した設定・発行したトークンの件数）を反映するため。閉じたモーダルに答えが入ったときは、OOB を反映したあと本文を空にする（`htmx:afterSwap`。トークンは DOM に残らない）。
- **入れ替えの間は触れない**: 本文が入ったあと htmx が `hx-*` を処理する（swap が settle する）まで約 20ms ある。その間にフォームが送られるとブラウザ自身が送り、キーが URL に載る。そのため `modal.ts` は本文を `inert` にして、`htmx:afterSettle` で外して初期フォーカスを置く。キーのフォームは念のため `method="post"`（万一ブラウザが送っても、キーは URL ではなく本文）。2026-10-25 の実機（headless Chromium）で、本文が出た直後に打鍵と送信をするとこの競合が起きることを確かめて直した。
- **フォーカスの閉じ込め**: `showModal()` が外側を `inert` にするので、独自の閉じ込めは書かない。Windows 版の WebView2（Chromium）でも同じ動作の見込み（**未検証**。実機が要る）。
- **フォーカスの戻り**（`focus-restore` と同じ考え方）: 開くボタンを `htmx:beforeRequest` の時点で覚える（`document.activeElement`、`data-focus-key`、最も近い `id` 付きの祖先の id）。閉じたあと、(1) 覚えたボタンがまだ DOM にあればそこへ、(2) 行が OOB で差し替わっていれば、覚えた行の中で種類と `data-focus-key` が同じコントロールへ、(3) 無ければその行、(4) それも無ければ一覧の見出しへ（`tabindex="-1"` を付けて）。開くボタンには必ず `data-focus-key`（`edit-<行のキー>`・`add`・`issue` など。ラベルが変わってもキーは変えない）。
- **長い本文の頭**（Issue #1097）: スクロールするのはダイアログ自身（`overflow-y-auto`）。閉じるボタンは高さ 0 の `sticky top-0` の箱（`z-sticky`）に入れてダイアログの最初の子に置き、`Frame` の見出し `h2` も `sticky top-0 z-raised bg-surface` にするので、本文が長くても（高さ 400 px の横向きの端末でも）名前と閉じるボタンは上端に残り、本文だけがその下をスクロールする。`modal.ts` は開くたびに `scrollTop = 0` にする（`showModal()` が `autofocus` のブロックを見える位置へスクロールして頭が切れる・閉じたダイアログが前のスクロール位置で戻る・開いたままのダイアログに別の結果が入るのを防ぐ）。回帰テストは `modal_test.go`（構造）と `gentest-results/result-modal.wtest.ts`（高さ 400 px で実描画を測る）。
- **成功**: 保存の応答は 200 で、本文は**一覧の行の OOB だけ**（`hx-swap-oob="true"`。同じ `id` の行を置き換える。新しい行は `beforeend:#<一覧の id>`）、ヘッダーに `HX-Trigger-After-Swap: modal-close`。モーダルの本文には空が入る。`modal/` は `document` で `modal-close` を聞いて閉じる（htmx 2.0.11 の `htmx.js` は、リクエストを出した要素が swap で DOM から消えていると、`HX-Trigger-After-Swap` を `<body>` に起こす。2026-10-25 に読んで確認。`bubbles` なので `document` で受けられる）。
- **失敗（422）**: 応答の本文はモーダルの断片（`#mam-modal-body` に入り直す）。理由は `#mam-modal-error`、入力は**残す**（`value` を描き戻す）。`aria-invalid="true"` と `aria-describedby="mam-modal-error"` を、問題の欄に付ける。差し替え後は、問題の欄（無ければ `#mam-modal-error`）にフォーカス（`autofocus` を付け直す）。**秘密の値（API キー・トークン）は 422 でも描き戻さない**（入力し直す）。 理由の `#mam-modal-error` を取り除く答え（接続先のモーダルの接続テストの `DraftTestResult`）が入ったときは、同じ入れ替えのうちに、その理由を指していた欄の `aria-invalid` と `aria-describedby` を外す（`modal.ts`。宙に浮いた参照を残さない）。
- **トースト・アラートは見えない**: `#toast-region` と `#alert-region` は `<body>` の子で、モーダルは最前面の層（top layer）に出るため、モーダルが開いている間のトーストはモーダルの背後に隠れる。そのためモーダル内の失敗は、断片の `role="alert"` に出す。HTML でない失敗（通信断・タイムアウト・5xx の非 HTML）は `htmx:responseError` / `sendError` / `timeout` を `modal/` が聞き、`#mam-modal-failure` に `requestFailureMessage` の文言を出す（トーストは出さない）。
- **二重送信**: モーダルのフォームは `hx-sync="this:drop"` と `hx-disabled-elt="find button[type=submit]"` を持つ（`double_submit_test`）。削除などの危険な操作は `hx-confirm`（#847 決定事項 8(a)。`destructive_confirm_test`）。
- **リンクから開く・広いダイアログ**（Issue #1004）: `modal.OpenLinkAttrs(url, focusKey)` は `OpenAttrs` の `<a>` 版（`type` が無く `href` が同じ内容のページ。スクリプトが無い・新しいタブで開く操作はそのページへ行き、ふつうのクリックは本文を求める）。本文の最初のブロックに `data-modal-wide`（`modal.WideAttr`）を付けると、ダイアログがその間だけ広くなる（`has-[[data-modal-wide]]:w-[min(64rem,…)]`。単発生成の結果の詳細が、画像と設定を並べるのに使う）。同じ URL がページとモーダルの本文の両方を返すときは、`HX-Target` が `mam-modal-body` かどうかで分け、`Vary: HX-Request, HX-Target` を付ける。
- **置き場所**: `molecules/modal/`（`Host`・`Frame`・`Error`・`Actions`・`Cancel`・`Notice`・`OpenAttrs`）と `static/src/components/modal/`（`modal.ts`・`modal.wtest.ts`。Lit ではなく `focus-restore` と同じ `installModal()`。`main.ts` が呼ぶ）。テストは wtr: 開くとフォーカスが `autofocus` へ・`Esc` で閉じて開いたボタンへ戻る・行が差し替わっても戻る・成功で閉じる・422 で開いたまま入力が残る・閉じると本文が空・履歴の保存で空になる。

## 5. 一覧の行（`SettingsCard`・`SettingsTable`・`SettingsTableRow`）

#847 の一覧は 2 つの形。どちらも**行の `id` が OOB の差し替え先**（既存の `credential-row-<provider>` などの `id` と `data-testid` はそのまま使う。既存のテストの変更を減らすため）。

| 形 | 使う所 | 構造 |
|----|-------|------|
| `SettingsCard` | API キー・ChatGPT のログイン・ローカルの接続先・MCP の待ち受け先 | `<li id="<種類>-row-<キー>" data-testid="settings-card">`。名前（`<h3>`。`<h4>` も可）・状態の `Badge`・**リスクの印（`Card.Marks`。「非公式」「商用注意」。状態の前に並べる文字のバッジ）**・1 行の説明・要約・ボタンの行。`ul role="list"`、`grid-cols-2`（1024 px でも 2 列）。`Card.Class` は `<li>` に足す class（音声・口パクの選択中の枠 `has-[:checked]:border-accent`）。**長い説明・注意書き・ライセンスはカードに出さず、「詳細」ボタンで開くモーダルへ置く（#1005。ChatGPT のログインと音声・口パクのカード。API キーと同じ形）**。名前・バッジは長くても折り返す（`break-words`。`Badge` は `max-w-full`） |
| `SettingsTable` ＋ `SettingsTableRow` | LLM の割り当て・画像・動画モデル・MCP のトークン | `<table class="w-full text-sm">`、`<caption class="sr-only">`、`<th scope="col">`、行の見出し `<th scope="row">`、`<tr id="<種類>-row-<キー>">`。1 つの行に要約と「編集」 |

- 行のボタンは **`atoms.SmallButtonFor(tone, "編集", 行の名前, attrs)`**（見える文言は「編集」のまま、`aria-label` が「編集: <行の名前>」。#783・#793。`a11y/row_names_*` の検査に足す）。モーダルを開くボタンは `ModalOpen` の属性を持つ。
- 状態は `Badge` ＋文字（§1）。「変更あり」「既定」のような印も文字のバッジ（色だけにしない）。
- 説明・要約は `text-mute`、折り返しを許す（`break-words`）。切り詰め（`truncate`）で情報を隠さない。
- 実装（`settingsui/table.templ`）: `SettingsTable(bodyID, caption, []Column)`（`<tbody id=bodyID>` が一覧。新しい行の OOB は `beforeend:#<bodyID>`。広い表はその箱の中で横にスクロールし、ページを広げない）・`TableRowItem(TableRow{ID, TestID, Attrs, OOB})`（`SettingsTableRow` の実体）・`RowHead`（`<th scope="row">`）・`Cell`。`Column.Class` を `<th>` と同じ列の `Cell` に付けて、狭い窓で列を隠す（`hidden lg:table-cell`）。**OOB の `<tr>` は応答の先頭に置く**（HTML のパーサーは先頭の `<tr>` だけを行として読む）。
- 置き場所: `molecules/settingsui/`（`card.templ`・`table.templ`・`nav.templ`）。`molecules/` の直下に置くと上限（2,000 行）に近づくため、サブパッケージにする（§8 の質問 3）。サイドナビ `SettingsNav` は [settings-screen.md](settings-screen.md) §4。
- **モデルマネージャーのモデルのカード**（Issue #865）: `SettingsCard` と同じ面（`rounded-lg border border-border bg-surface p-4`・見出しは `<h3>`・状態は文字の `Badge`・`ul role="list"` の `grid`）を使うが、複数のバッジ・メタの表・進捗・`<details>` と、右上の操作（`shrink-0`）が要るため、`CardItem` ではなく `organisms/modelmgr` の `modelCard` として持つ。**#954 で、モデルを並べる所はすべて `molecules/modelcard` の 1 つのカード（名前・アイコン・大きさ・状態・商用利用のアイコン・ボタンだけ。細かい情報はタップで開く詳細モーダル）になった**（`pick.OpenFrame` の枠）。見た目と構造は [model-manager-screen.md](model-manager-screen.md) の「カードと詳細モーダル（#954）」。`ToolCard` はリンクのカードで、使わない。

## 6. 2 つの Issue の取り合い

### 6.1 モーダルの担当（2 つの Issue の文面が食い違っていた。決定: #847）

| Issue | 文面（原文） | 読み取れること |
|-------|-------------|---------------|
| #846 決定事項 1（オーナー決定: 推奨どおり (a)） | 「カード・アイコン・モーダルの部品は、先に出るトップ画面の Issue で作り、設定画面でも使う」。関連の節にも「カード・アイコン・モーダルの部品を共有する」とある | モーダルは #846 で作る。ただし #846 の「やること」（§1 カード・§2 アイコン・§3 トップ画面）に、モーダルの項目は無い。トップ画面もモーダルを使わない |
| #847 「やること」2「共通の部品」 | 「**モーダル**（molecules ＋ 小さな TS）」の箇条書き（`<dialog>` の `showModal()`・フォーカスの閉じ込めと戻り・`hx-get`・OOB・422）。「**概要のカード**: トップ画面の Issue の `tool_card` と同じ部品を使う」 | モーダルは #847 で作る。カードだけを #846 から借りる。受け入れ条件にもモーダルの開閉・フォーカスの戻りがある |

オーナーは 2026-10-25 に「モーダルの部品は #847 で作ります」と決定した（#846 の Issue のコメント）。#846 ではモーダルを作らない。

### 6.2 そのほかの部品

| 部品 | #846 | #847 | 備考 |
|------|------|------|------|
| `atoms.Icon` | 作る（8 個） | 8 個を足す | 先に出るほうが `atoms/icon.templ` と `LICENSE`・`THIRD_PARTY_NOTICES.md` の仕組みを作る |
| `molecules.ToolCard` | 作る（`StatusURL`） | 概要で使う（`Status`） | `Status` を持つ形は #847 が足してよい。#846 の時点では `StatusURL` だけでも契約は変わらない |
| 一覧の行・サイドナビ | 使わない | 作る | |
| モーダル | 作らない | 作る（決定。§6.1） | 画面で使うのは #847 だけ |
| 状態の `Badge` の対応（§1） | 使う | 使う | 同じ文言・同じ色 |

## 7. 改訂履歴

| 版 | 日付 | 変更内容 | 変更理由 |
|----|------|---------|---------|
| 0.1 | 2026-10-25 | 新規作成（案） | Issue #846 決定事項 5(a)・#847 決定事項 1(a)。実装前にオーナーが確認するための共通部品の仕様 |
| 0.2 | 2026-10-25 | モーダルの担当を未決にした（§6.1 に #846・#847 の原文を併記、§8 の質問 7 を追加） | 独立レビュー（PR #849）の指摘。#846 決定事項 1 は #846 で作ると読め、#847 の「やること」は #847 で作ると読める。仕様書が片方に決めていた |
| 0.3 | 2026-10-25 | 状態を「一部実装済み」にした（`atoms.Icon` の 8 個と `molecules.ToolCard` を #846 で実装）。§8 をオーナーの決定の表にし、モーダルを #847 で作ることを §6.1 に記録した | Issue #846 の実装と、オーナーの 2026-10-25 の判断 |
| 0.4 | 2026-10-25 | §1 のフォーカスの輪を `outline-none` から `outline-hidden` にした（輪郭が `forced-colors` で描かれる） | 独立レビュー（PR #849 の 2 周目）の指摘。輪は box-shadow で、Windows のハイコントラストでは消える |
| 0.5 | 2026-10-25 | §4 に「入れ替えの間は触れない」を足した。状態を更新した。`atoms.Icon` の #847 の 7 個・モーダル（`molecules/modal/`・`static/src/components/modal/`）・`SettingsCard`（`settingsui.CardItem`）を実装した。`SettingsTable`・`IconCopy` は後続。モーダルの関数の名前を実装に合わせた（`ModalOpen` → `OpenAttrs`）。成功の通知は `atoms.SuccessToastOOB` | Issue #847 段階 ①・②-1・②-2 の実装 |
| 0.6 | 2026-10-25 | `SettingsTable`・`TableRowItem`・`RowHead`・`Cell` と `IconCopy` を実装した（§5 に実装の形を足した。状態を更新した） | Issue #847 段階 ②-3 の実装 |
| 0.7 | 2026-10-25 | 「コピー」のボタン（`data-copy-source`・`data-copy-status`。`static/src/components/copy/`）を MCP のトークンの発行のモーダルに実装した。`SettingsTable` は ②-5（モデルの表）・②-6（トークンの表）が使う | Issue #847 ②-5・②-6 |
| 0.8 | 2026-10-25 | §4 のモーダルの履歴の掃除の置き場所を、実装どおり `modal.ts` の `htmx:beforeHistorySave` に直した（`lib/history.ts` は変えていない） | PR #849 の第 2 周の独立レビューの指摘 |
| 0.9 | 2026-10-25 | §4 に「閉じるときの送信中の要求」（GET だけ取りやめ、POST・PUT・DELETE は答えを受けて OOB を反映し本文を空にする）を足し、理由を取り除く答えが欄の `aria-invalid`・`aria-describedby` も外すと書いた | PR #849 の第 3 周の独立レビューの指摘 |
| 0.10 | 2026-10-28 | §5 に、モデルマネージャーのモデルのカード（`modelCard`）と `SettingsCard`・`ToolCard` の関係を足した | Issue #865 |
| 0.11 | 2026-10-28 | §9「「?」ヘルプ」と §10「ヘルプに移した説明の一覧」を足した。§2 に `IconHelp` を足した。`SettingsSection` の説明は常時表示でなくヘルプになった | Issue #866 |
| 0.12 | 2026-10-28 | §9 のヘルプを、見出しの下に開く開示（インライン）から、ネイティブの Popover API のポップオーバー（ボタンの近くに浮かぶ）に変えた。同時に開くのは 1 つ・`Esc` でボタンへ戻る・外側のクリックで閉じる・`Tab` の動き・`role="group"`・狭い画面での位置（ずらす・反転）を決めた。モデルマネージャーの h1 の説明と「?」は付けない（動かさない）に戻した | オーナーの決定（#866） |
| 0.13 | 2026-10-28 | §1 の冒頭に、色の用途別の許可クラスの表 [color-rules.md](color-rules.md) への参照を足した。`Badge`・`Button` の色は、その表の正とした | Issue #867 |
| 0.14 | 2026-10-29 | §9.1 に、ポーリングで差し替わる範囲のカードの「?」のパネルを範囲の外に置き、差し替えても開いたままにする例外を足した（`Card.HelpPanelElsewhere`・`help.ts` の `htmx:afterSettle`）。§9.2 の `Card.Help` の行を合わせた | Issue #866。オーナーの決定（案 A） |
| 0.15 | 2026-11-01 | §10 の生成テストの行に、作成フォームの区画の説明・モデルごとの性質と選べない理由・パラメーター・見積り・実行の補足を足した | Issue #906 |
| 0.16 | 2026-11-02 | §1 の表に、スライダーの共通の見た目（`slider.css`・`--fill`・`components/slider/`）を足した。`app.css` の説明に `slider.css` の import を足した | Issue #955 |
| 0.17 | 2026-11-03 | §10 の生成テストの行に、かんたんのプロンプトの見出しに足した「プロンプトのウェイト」の「?」（`help.Row`。`gentestadv.WeightIntro`）を足した | Issue #977（ステージ 2） |
| 0.18 | 2026-11-03 | §4 に `modal.OpenLinkAttrs`（リンク版の開く属性）と `data-modal-wide`（本文が広いダイアログを求める）を足した | Issue #1004（生成テストの結果の詳細を、一覧のタイルからモーダルで開く） |
| 0.19 | 2026-11-03 | §5 の `SettingsCard` に、リスクの印（`Card.Marks`）・`Card.Class`・折り返し、長い説明は「詳細」のモーダルへ置く決まりを足した。§9.2 の `Card.Help` の行を、ChatGPT のカードが「?」をやめたことに合わせた | Issue #1005 |
| 0.20 | 2026-11-06 | §1「部品・オーバーレイ」の表に、独自ウィジェット（Lit）の案件ガイド [lit-widgets-guide.md](lit-widgets-guide.md) への案内の行を足した | Issues #1043・#1044・#1045 |
| 0.21 | 2026-11-06 | §1 に「プロンプトの重み調整（`mam-prompt-weight`）」を足した（面・文字・ボタン・出る・消える・状態の見せ方・操作・キーボード・アクセシビリティの 8 項目 W1〜W8）。動きは gentest-tiers.md §4 が決めたままで、ここは描き方だけ。実装との差分 6 件を表にし、#1094・#1095 に分けた（修正は別 Issue） | Issue #1046。`mam-prompt-weight` の見た目・操作が案件ガイドに載っていなかった |
| 0.22 | 2026-11-06 | §4 に、長い本文のモーダルの頭の決まりを足した（閉じるボタンと見出しは、スクロールするダイアログの上端に貼り付く。開くたびに先頭から始まる） | Issue #1097 |
| 0.23 | 2026-11-06 | §10 のモデルマネージャーの行から「試し生成」の区画を外し、区画「モデル」の「?」に生成テスト画面へのリンクを入れることを書いた（状態は仕様のみ） | Issue #1100 |
| 0.24 | 2026-11-10 | 画面名・機能名の「生成テスト」を「単発生成」に改めた（本文の文言だけ。仕様は変えない。過去の改訂履歴の文は当時のまま） | Issue #1137 |
| 0.25 | 2026-11-12 | §1「プロンプトの重み調整」の「実装との差分」6 件を解消済みにした（差分の表を外し、直った点とそれを確かめるテストの記述に置き換えた）。W7 の「バーの中の `Esc`」は、押したあとにフォーカスが戻るプロンプト欄をバーが作用している欄と書いた（実装: `onKey`）。W8 の注の領域は、バーを描くときに常に置き、中身だけを更新する（実装: `render`） | Issues #1094・#1095 |
| 0.26 | 2026-11-22 | §2 のアイコン一覧の注に、グリフをアイコンの代わりにしないことと、Lit 側の `icon()` を足した。`IconButton` は子に `Icon` を置く形（引数は `attrs` だけ）に改めた。✓・★・☆・×・‹・› の文字を `Icon` に置き換えた | #1179: アイコン（I）の指摘 |
| 0.27 | 2026-11-22 | §1 のスライダーの行から、ホバー・ドラッグ中のつまみの塗り替えを外し、つまみの縁を `--border` 1px にした。進捗バー（`progress.css`）の行を足した | #1181: 部品・オーバーレイ（O）の指摘 |
| 0.28 | 2026-11-22 | §1 の文字の行を、表の本体・一覧・警告・入力欄・リンク型ボタンの文字は 14px 以上（`text-xs` は注記・バッジ・表の見出し・`dt` のラベルだけ）、行の見出しと `<legend>` は Regular に改めた。`a11y/texttest/typography_test` に、`<th scope="row">`・`<legend>` に `font-semibold` を付けない検査を足した | #1185: タイポグラフィ（T）の指摘 |
| 0.29 | 2026-11-22 | §1 の余白の行に、リストのインデントは `pl-5` でなく `pl-4` か `pl-6` と書いた。`a11y/shape_test` の 20px 検査を `pl`・`pr`・`ml`・`mr` に広げ、`<main>` の `p-8` も落とす | #1186: 形・余白・線（S）の指摘 |
| 0.30 | 2026-11-22 | §2 のアイコン一覧の `IconStar` を、塗らない輪郭のままに改めた（状態は線の色と `aria-pressed`）。文字グリフ ⚠ ● ▼ ★ をやめ、⚠ は `icon('warning')`、▼ は `icon('arrow-down')`、● ★ は文言だけにした | #1187: アイコン（I）の指摘 |
| 0.31 | 2026-11-22 | §M5 の出現・退出に接続断の通知（`[data-connection-lost]`）を足した（`motion.css`。`hide()` はフェードアウトのあとで取り除く）。サムネイルの × ↑ ↓ ・お気に入りの星・LOCK の 3 値ボタンに `data-ripple` を付けた（M4） | #1188: モーション（M）の指摘 |
| 0.32 | 2026-11-22 | §O1 の入力保護の確認を、保存するフォームの欄だけに限った（検索・フィルタ・ピッカーは外側クリックで即閉じる）。§O2 に、非破壊の確認を `data-confirm-tone` / `data-confirm-label` で主ボタン・具体的な言葉にすることを足した。§O7 に、リンク型ボタンなどの無効の見た目と、ボタンに見える `<label>` の class（`ButtonClass` / `SmallButtonClass`）を足した。§O8 に、`<summary>` を 1 つの class（`atoms.SummaryClass`）にそろえることを足した | #1189: 部品・オーバーレイ（O）の指摘 |
| 0.33 | 2026-11-22 | スクロール領域（B1〜B6）の行を足した。中にフォーカスできる要素が無いことがありうるスクロール領域（設定テーブルの囲み・チャットスレッド・結果の比較表・Take の比較表・値の選択表・コマンドの `<pre>`）に `tabindex="0"`・名前・`focus-visible:focus-ring` を付けた | #1190: スクロールバー（B）の指摘 |
| 0.34 | 2026-11-22 | §1 の文字の行に、一覧（ul / ol / li）・警告とエラーの文・入力欄（file と Lit の入力も）・2 文以上の `<p>` を `text-sm` 以上と書き、列の見出し `<th>` を `font-semibold` にそろえ、件数・日時の列を `font-mono tabular-nums` にした。`a11y/texttest/typography_test` に 2 つの検査を足した | #1192: タイポグラフィ（T）の指摘 |
| 0.35 | 2026-11-22 | §1 の角丸の行に、画面に単独で置く枠付きの一覧・フォーム・パネルは `rounded-lg` と明記した（プロジェクト一覧・取り込みフォーム・LoRA のファイル情報・Codex エンジン・ChatGPT ログインの案内・ffmpeg のダウンロードを `rounded-md` から直した）。`a11y/shape_test` に検査を足した | #1193: 形・余白・線（S）の指摘 |
| 0.36 | 2026-11-22 | O1: スクラムは押し始めもスクラム上のときだけ閉じる。モデルピッカーの閉じるボタンを `sticky` の箱に。O3: 接続通知の位置・幅・折り返し。O7: リンク・リンク型ボタンの下線色を `tokens.css` の `:where(a, button).underline` の 1 か所に（`--mute`）、手書きのボタンの class を `atoms.ButtonClass`・`lib/ui/button.ts` に寄せた。O12: 更新ボタンの待ち中は `atoms.Spinner`、動画のプレースホルダの進捗の塗りは `bg-accent` | #1194: 部品・オーバーレイ（O）の指摘 |
| 0.37 | 2026-11-22 | §1 の文字の行に、`text-xs` は子に継承されるので外枠に付けず個別に付けると書き、検査を祖先の `text-xs` と描画結果まで広げた（`a11y/texttest/typography_test.go`）。ポーズ選択・音声の設定・接続テスト・AUTO の注記・重みバーの警告・こだわりの「元に戻す」（`lib/ui/button.ts` の `BUTTON`）などを 14px 以上にした | #1196: タイポグラフィ（T）の指摘 |
| 0.38 | 2026-11-22 | §1 の角丸の行に、選ぶ枠（`pick.Card`）は角を持たず呼び出しが `rounded-md`（チップ）か `rounded-lg`（カード）を決めると書いた。参照画像の行・画像のドロップ領域・動画の生成中プレースホルダと再生失敗の枠を `rounded-lg` にした。検査 `TestSources_CardsAreRoundedLg`（`a11y/shape_test.go`）を足した | #1197: 形・余白・線（S）の指摘 |
| 0.39 | 2026-11-22 | §2 のアイコン一覧に `IconPlus`（Iconoir の `plus`）を足し、戻るリンクの矢印（`←`）とチャットの添付の `＋` を文字でなく Icon にした。`BackLink` のラベルは矢印抜きの言葉だけ | #1198: アイコン（I）の指摘 |
| 0.40 | 2026-11-22 | §1 のリップルの行に、ボタンの外見の `<label>`・`<a>`（ファイル選択・ページ送り）にも `data-ripple` を付けると書いた。LOCK 切替・左メニューの `transition-colors` に `motion-reduce:transition-none` を揃え、検査 `TestSources_ButtonLookedElementsHaveTheRipple`・`TestSources_TransitionsStopForReducedMotion` を足した | #1199: モーション（M）の指摘 |
| 0.41 | 2026-11-22 | §1 のスライダーの行のレールを 6px から 4px に直した（`slider.css` の `--rail: 0.25rem` とガイド O11 が正で、6px は進捗バー O12 の値）。テキストだけのボタン（`atoms.LinkButton`）の見た目を `linkButtonClass`（atoms）と `LINK_BUTTON`（`lib/ui/button.ts`）の 1 か所にし、Lit の複製 4 か所と絞り込みボタンを置き換えた。検査 `TestSources_LinkButtonLookIsWrittenOnce`（`a11y/shape_test.go`）を足し、`TestSources_ButtonLookIsWrittenOnce` の手書きサブボタンの検出を `hover:` 抜きに広げた | #1200: 部品・オーバーレイ（O）の指摘 |
| 0.42 | 2026-11-22 | §1 の文字の行に、JS が組み立てる一覧の行・コピーして使うコマンドの `pre`・カードや表の主たる値の `code` を 14px 以上と書いた。`a11y/texttest/typography_test` に、`.ts` の `className` / `classList.add` の文字列を見る検査と `pre` の `text-xs` の検査を足した | #1202: タイポグラフィ（T）の指摘 |
| 0.43 | 2026-11-22 | §1 の文字の行に、`label` / `legend` の説明は名前だけにし、2 文以上の説明は入力欄の下の `<p class="text-sm text-ink">` に出して `aria-describedby` で結ぶと書いた。`a11y/texttest/typography_test` の対象タグに `span` / `label` / `legend` / `fieldset` を足した。見出しの階層（ファイル群の `h3`、単発生成のカードの `h2`）と、ComfyUI ノード入力の表の値・型の `font-mono`（int/float は右寄せ `tabular-nums`）を揃えた | #1205: タイポグラフィ（T）の指摘 |
| 0.44 | 2026-11-22 | プロジェクトチャットの見出し行（`chat_workspace.templ`）・スレッド（`chat_thread.templ`）・入力欄（`chat_composer.templ`）の左右の余白を `px-4` から `px-4 md:px-6` にした（S5: ガターはモバイル 16・デスクトップ 24。アラート領域と端が揃う）。検査 `TestSources_ChatGutterIsSixteenThenTwentyFour` を足した | #1206: 形・余白・線（S）の指摘 |
| 0.45 | 2026-11-22 | §2 のアイコンの大きさを `h-4 w-4` / `h-5 w-5` / `h-6 w-6` から、`tokens.css` の `--icon-sm` / `--icon-md` / `--icon-lg`（`--icon-xl`）と `@utility size-icon-*` に改めた（見た目は 16 / 20 / 24px のまま）。`iconDefaultClass`・`lib/ui/icon.ts` の既定・各 Icon の呼び出し・スピナーを寄せ、検査 `TestSources_IconsAreAtTheGuidesSizes` を `size-icon-*` の検査に、`TestTokens_IconSizesAreNamed` を足した | #1207: アイコン（I）の指摘 |
| 0.46 | 2026-11-22 | §1 に、ドロップ領域（`p-6`・ドラッグ中は `border-border` を外して `border-accent bg-accent-soft`。3 か所が `lib/ui/dropzone.ts` を使う）と切替のセグメント（地 `bg-accent-soft`・選択面 `bg-surface text-ink`）の行を足した | #1203: 部品・オーバーレイ（O）の指摘 |
| 0.47 | 2026-11-22 | §1 の余白の行に、枠付きのカードを並べる `grid` / `flex-wrap` の間は `gap-3`（密 12）か `gap-4`（標準 16）で、`gap-2`（8）にしないと書いた。単発生成の「やりたいこと」・保存したレシピ・ポーズ・参照画像のピッカー・入力画像の行・質問の選択カードの `gap-2` を `gap-3` にし、入力画像の行は `md:grid-cols-5` を `md:grid-cols-4` にした（カードに役割の選択と強さのスライダーがあり、5 列では幅が足りない）。`a11y/card_gap_test` に `TestSources_CardGridsAreNotGap2` を足した | #1215: 形・余白・線（S2） |
| 0.48 | 2026-11-22 | 改訂履歴の版が重複していた（0.43 が 2 つ）ので、後ろの 0.43（ドロップ領域）以降を 0.46・0.47 に採番し直し、昇順にした（他の文書にこの文書の版番号を指す参照は無い） | レビュー指摘: 改訂履歴の版の重複と順序 |
| 0.49 | 2026-12-08 | §9.1 の「?」ヘルプのパネルの例と「見た目」を、`bg-surface border border-border` から `glass`（ライトは今までと同じ見た目・ダークはガラス）に直した | #1253: 統合研磨（仕様と実装の乖離） |
| 0.50 | 2026-12-08 | 入力欄の無効を .5・ボタン型の選択の無効を .4・設定の表の見出し行の下線・入れ子の `<pre>` の地 `bg-bone`・チェックボックスの共通の見た目（`checkbox.css`）を §1 に足した。Light も変わる（今回は Light も直す指定） | #1258 #1264 #1265 #1266 #1268 |
| 0.51 | 2026-11-16 | §1 のプロンプトの重み調整の表で、モデルの注と `mam-weight-note` の黄色の `text-warning` を `text-ink`（`settingsui.Note` と同じ形）に改めた | Issue #1163 |
| 0.52 | 2026-12-24 | §4 の「見た目」と §1 の面の行を、ダークのモーダルの塗りを濃いガラス（`--glass-modal-bg`）にした | #1287 |
| 0.53 | 2026-12-24 | §11 にツールチップ部品を足し、ブラウザ標準の `title` 属性をやめた（無効ボタンの理由は近くの文言にした） | #1300 |
| 0.54 | 2026-12-24 | §9 のスクラムの色をテーマ別の `--scrim`（mam の規定）にした | #1218 |
| 0.55 | 2026-12-24 | §1 に 13px の段（`text-th`。表の列の見出しだけ）を足し、列の見出しを 13px・Regular・`--mute` にした。トーストの 3 秒の持ち場所を書いた | #1222 |
| 0.56 | 2026-12-24 | §1 にスイッチ（`atoms.Switch`。チェックボックスとの使い分け）・欄の名前（12px・`--mute`）・左の 2px の縦線（引用と現在地だけ。お知らせバナーから外す）・選択の色と ON の色の行を足した | #1220: スイッチ・選択の色・欄の名前・左の縦線の規定 |
| 0.57 | 2026-12-24 | §1 のフォーカスの輪の太さを部品の種類で 3px / 2px にし、即時に出すこと（M1）と、予算のメーターを常に `--accent` の塗りにして上限の文を出すことを書いた | #1221 |
| 0.58 | 2026-12-25 | §1 のスクロール領域の行に、例外（サイドメニューのたたんだレールは、つまみをスクロール中にだけ出す）を足した | #1315 |

## 8. オーナーへの確認事項と決定（2026-10-25: すべて推奨する既定で決定）

| # | 質問 | 決定（推奨する既定） |
|---|------|-------------|
| 1 | #847 の概要のカードとサイドナビにアイコンを付けるか | カードには付ける（`ToolCard` と同じ部品）。サイドナビは文字だけ（幅 200〜240 px で文字を優先）。付けないなら #847 のアイコンは 2 個で済む |
| 2 | カードの「開く」を、枠のあるボタン風にするか、文字＋矢印にするか | 文字＋矢印（カード全体がリンクなので、別のボタンに見せない。`bg-accent` は実ボタン専用） |
| 3 | #847 の部品を `molecules/settingsui/`・`molecules/modal/` のサブパッケージに置くか、`.linterly-baseline` を広げて `molecules/` に置くか | サブパッケージ（`organisms/` が基準値を超えた経緯を繰り返さない）。`ToolCard` だけは `molecules/` の直下 |
| 4 | モーダルの `<dialog>` を `AppLayout` に置くか、設定のページごとに置くか | 設定のページごと（他の画面に影響しない） |
| 5 | 背景のクリックでモーダルを閉じるか | 閉じない（`Esc` と「キャンセル」「閉じる」だけ。入力途中の消失を防ぐ） |
| 6 | Lucide の `LICENSE` の置き場所と、`THIRD_PARTY_NOTICES.md` への載せ方 | §2 の案（全文を `atoms/icons/LICENSE` に置き、スクリプトの「同梱した素材」の節で載せる） |
| 7 | **モーダルの部品をどちらの Issue で作るか（決定: #847 で作る）**。#846 決定事項 1 は「カード・アイコン・モーダルの部品は、先に出るトップ画面の Issue で作り」、#847 の「やること」2 は「モーダル（molecules ＋ 小さな TS）」を #847 の共通の部品に挙げていて、食い違っている | 【決定】**#847 で作る**。理由: ①トップ画面はモーダルを使わない（#846 の「やること」にもモーダルの項目が無い）ので、#846 で作ると使い道の無い部品を先に出すことになり、動作（フォーカスの戻り・Esc・422）を実画面で確かめられない ②#847 の受け入れ条件がモーダルの開閉とフォーカスの戻りを含む ③#847 の実装順（settings-screen.md §7 の ②-1）が、モーダルを API キーのカードで先に確かめる。#846 で作る場合は、#846 に `molecules/modal/`・`static/src/components/modal/`・`IconClose`・wtr のテストを足し、#846 のレビューの範囲が広がる。どちらでも §4 の契約は変わらない |

## 9. 「?」ヘルプ（`molecules/help`。Issue #866）

画面の説明の段落（長い文・ヒント）を、いつも見える場所から外し、見出しの横の「?」ボタンで開く短い**ポップオーバー**（ボタンの近くに浮かぶ、モーダルでない小さなパネル）にする部品。**モーダル（§4。設定の編集・ページに 1 つ）でも、`inline-dialog`（モデルマネージャーの同意・確認）でもない**: ヘルプは操作を止めず、背景を `inert` にせず、フォーカスも閉じ込めない。中身は**今まで画面に出していた文言をそのまま移したもの**で、ヘルプのために新しい文は書かない。

### 9.1 形（ネイティブの Popover API）

```html
<div class="flex items-center gap-2">
  <h2 class="text-base font-semibold">見出し</h2>
  <button type="button" data-help-toggle popovertarget="help-<ID>" aria-expanded="false" aria-controls="help-<ID>" aria-label="見出しの説明" class="…">{IconHelp}</button>
  <div id="help-<ID>" popover role="group" aria-label="見出しの説明" data-help-panel class="inset-auto m-0 max-h-[calc(100dvh-1rem)] w-[min(24rem,calc(100vw-1rem))] overflow-y-auto break-words rounded-lg glass p-3 text-sm text-ink"><p>説明…</p></div>
</div>
```

**なぜネイティブの Popover API か**: ①最前面の層（top layer）に出るので、`overflow-hidden` の親・カード・表の箱に切られない（近くに浮かべる部品の最大の問題）②`Esc`・外側のクリック／タップで閉じる・1 つ開くと他が閉じる、をブラウザが持つ（自前で書くとバグの元）③ボタンの `popovertarget` で、クリック・`Enter`・`Space` の開閉が JS なしでも動く。対象のブラウザ（Windows の WebView2 = Chromium、macOS の WKWebView = Safari 17 以降、開発用の Chrome）は、いずれも Popover API に対応している（Chrome 114・Safari 17・Firefox 125。2026-10-28 時点）。CSS の anchor positioning は Safari 26 以降のため使わず、位置は §9.1 の「位置」のとおり `help.ts` が決める。

- **開く・閉じる**: ボタンのクリック・`Enter`・`Space` で開閉する。初めは閉じている（開いた状態は覚えない。ページを読み直す・本文が差し替わる（OOB でカードが入れ替わる）と、差し替えられる範囲の中のパネルは新しい要素なので閉じる）。`aria-expanded` は `toggle` イベントで `help.ts` が追随させる。**例外（Issue #866 の決定、2026-10-29）**: ポーリングで 2 秒ごとに差し替わる範囲（ChatGPT の `#chatgpt-panel`）のカードの「?」は、パネルを差し替えの範囲の外に置く（`settingsui.Card.HelpPanelElsewhere`。カードはボタンだけを描き、パネルは `Section` が `Panel` の外に描く）。差し替わってもパネルは開いたままで、`help.ts` が `htmx:afterSettle` で、新しいボタンの `aria-expanded` を開いている状態に合わせ、パネルを新しいボタンの近くへ置き直す。`Esc` で閉じるとフォーカスは新しいボタンへ戻る。この形のパネルは、ボタンの直後（`Tab` の順）にならない。説明にリンクを入れない（今の 3 枚は文だけ）。
- **同時に開くのは 1 つ**（決定）: `popover`（`auto`）の標準の動きで、別のヘルプのボタンを押すと、開いていたヘルプは閉じる。理由: 複数が重なると狭い画面で読めず、閉じる操作も増える。
- **外側のクリック／タップで閉じる**: 標準の light dismiss。パネルの中のクリックでは閉じない。
- **`Esc`**: フォーカスがボタン・開いているパネルの中・ページ（`body`。パネルの文字をクリックした後など）にあるとき、パネルを閉じて**フォーカスをボタンへ戻す**（`help.ts` が行う。ブラウザの自前の戻しは、タッチや Safari のようにボタンが押してもフォーカスされない環境で `body` に落ちるため頼らない）。その `Esc` は `preventDefault` され、同時に開いている `inline-dialog` を閉じない。ヘルプが開いていないとき、フォーカスが別の部品にあるときは何もしない（モーダル・`inline-dialog` の `Esc` とぶつけない）。
- **フォーカスと `Tab`**（決定）: 開いてもフォーカスは**ボタンに残す**（ダイアログではない。もう一度 `Enter` で閉じられる）。パネルは DOM でボタンのすぐ後ろにあるので、`Tab` でボタンの次にパネルの中のリンクへ進む（読み上げも続きとして読む）。**フォーカスがボタンとパネルの外へ出たら（`Tab`・`Shift+Tab`）閉じる**（外側のクリックのキーボード版。`focusin` で見る）。リンクの無い説明では、`Tab` は次のコントロールへ進んで閉じる。
- **ARIA**（決定）: ボタンの名前は「<主題>の説明」（`help.ToggleLabel`。ページ中の「?」を一覧で見分けられるよう「ヘルプ」だけにしない）、`aria-expanded`、`aria-controls`。アイコンは飾り（§2）。パネルは `role="dialog"` にしない（ダイアログは開いたらフォーカスを中へ移し、名前と閉じ方を持つもので、非モーダルの説明に合わない）。`role="group"` と `aria-label`（ボタンと同じ「<主題>の説明」）にする（ランドマークを増やさず、読み上げが「<主題>の説明、グループ」と名前を告げる）。閉じている間は `display: none`（ブラウザ）で、読まれず、キーボードでも届かない。そのため**パネルに `flex`・`grid`・`block` などの display のクラスを付けない**（閉じたまま見えてしまう。`help_test`）。
- **位置と狭い画面（約 375 px）**（`help.ts` の `place`）: パネルは `position: fixed`（top layer はビューポート基準）で、`toggle` で開いた直後に**ボタンの下**（ボタンの左端にそろえ、間 6 px）へ置く。幅は `min(24rem, 100vw − 1rem)`（375 px では 359 px）で、**はみ出すときは左へずらす**（左右とも 8 px の余白。`left = clamp(ボタンの左, 8, ビューポートの幅 − パネルの幅 − 8)`）。**下に高さが足りなければボタンの上へ反転する**（`top = ボタンの上 − 6 − パネルの高さ`。上にも足りなければ、窓の下端から 8 px 上にそろえる）。高さは `max-h-[calc(100dvh-1rem)]` で、超えたらパネルの中がスクロールする。ウィンドウのリサイズとページのスクロール（ボタンが動く）で置き直す。ページを横にスクロールさせない（`fixed` で、幅が窓を超えない）。親の `overflow` で切られない（top layer）。広い画面と同じ部品・同じ出し方で、画面幅による分岐は無い（上の計算だけ）。
- **見た目**: 新しい色・影は作らない（§1）。ボタンは 28 px 角（`h-7 w-7`。WCAG 2.5.8 の 24 px 以上）の丸（`rounded-full`。`atoms.Badge` の形（`rounded-full px-2 py-1`）を手書きしない検査 `badge_test` は、この丸ボタンには当たらない）で、`border-border text-ink`（ホバーで `border-border text-ink`。[color-rules.md](color-rules.md) §3 の「ホバー面」と §4 の `hover:text-ink`）、輪は §1 のフォーカスの輪、`transition-colors motion-reduce:transition-none`。パネルの面・枠は `glass`（ライトは §1 のカードと同じ `--surface`・`border-border`・影なし、ダークはガラス。§1）で、`rounded-lg`・`p-3`、文字は `text-ink`。アイコンは `atoms.IconHelp`（§2。Lucide `circle-question-mark`）。
- **置き場所**: `backend/internal/web/molecules/help/`（`ID`・`ToggleLabel`・`Toggle`・`Panel`・`Text`・`Row`。サブパッケージにするのは `molecules/` の行数の上限を守るため）と `static/src/components/help/`（`help.ts`・`help.wtest.ts`。Lit ではなく `inline-dialog` と同じ `installHelp()`。`main.ts` が呼ぶ。委譲のイベントなので、後から入った本文の「?」も動く）。`main.ts` では **`installInlineDialog()` より前**に呼ぶ（どちらも `document` の `keydown` で `Esc` を受け、先に走った方が `preventDefault` して取る。ヘルプが先でないと、ヘルプを開いたままフォーカスがページにあるとき `Esc` がヘルプでなく `inline-dialog` を閉じる。`help.wtest.ts` が見張る）。

### 9.2 画面の部品からの使い方

| 部品 | 使い方 |
|------|-------|
| `molecules.SettingsSection(title, explanation)`・`SettingsSectionH3(title, explanation)` | 見出し（h2 / h3）の横にボタン、下に `explanation`（文字列。改行で段落）のパネル。`explanation` が空ならボタンも出さない。`SettingsSectionHelp(level, title, component)` は説明が段落でないとき（リンク・複数の要素） |
| `molecules.SettingsSectionAt(level, title, description)` | **状態を言う 1 行**（バージョンとアップデートの「現在のバージョン…」）だけ。説明には使わない |
| `settingsui.Category(title, explanation)` | 分類の h2 の横にボタン。`explanation` は `templ.Component`（`help.Text(...)`・`nil` でボタン無し） |
| `settingsui.Card.Help` | カードのタイトルの横にボタン、その直後にパネル（`SettingsCard`。§5）。パネルの id は `help.ID(カードの ID)`。`HelpPanelElsewhere` を立てると、ボタンだけを描く（パネルは呼び出し側が同じ id で、差し替えの範囲の外に描く。§9.1 の例外。#1005 で ChatGPT のカードは「?」をやめて「詳細」のモーダルにしたので、今これを使うカードは無い） |
| `help.Row(id, subject, explanation)` | 上の部品を使わない見出し（単発生成のページの h1 など）。子が見出し。ボタンの直後にパネルを置く（`Tab` の順） |

- パネルの id は主題（見出しの文字・カードの ID）から決まる（`help.ID`。同じ入力は同じ id）。1 ページの主題は重複させない。

### 9.3 ヘルプに入れてよいもの・いけないもの

- **入れる**: 画面・区画・カードが**何のためか**、仕組みの補足、制限・注意の長文、使い方の手順（今まで見出しの下・カードの説明に常時出していた段落）。
- **入れない（見えたままにする）**: 操作のラベル、状態（バッジ・「ログイン済み」・「設定済み」）、結果・エラー（`role="alert"`・`role="status"`・トースト）、確認（`hx-confirm`・同意）、固定されていて変えられない理由（`llm-pinned`）、操作の可否に関わる前提（「反映にはアプリの再起動が必要です」）。ヘルプを開かないと操作の結果や失敗の理由が分からない画面にしない。
- パネルの中に操作（フォーム・ボタン）は置かない。リンクは可（`Tab` でボタンから入れる）。
- **新しい文を足さない**: ヘルプの中身は、今まで常時表示していた文言の移動だけ（段落の区切りを変えるのは可。ヘルプのための言い換え・追加は不可）。

### 9.4 テスト

- `molecules/help/help_test.go`: ボタンの名前・`popovertarget`・`aria-expanded="false"`・`aria-controls` とパネルの id が一致・パネルは `popover` + `role="group"` + 同じ名前で display のクラスが無い・説明が空ならボタンが出ない・id が主題で決まる。
- `molecules/settings_section_test.go`・`molecules/settingsui/settingsui_test.go`・`organisms/settings/llm/section_test.go`: 説明がパネルの中にだけある・ボタンが見出しの後ろ・操作に関わる文（再起動の注記・固定・エラー）は本体に残る。
- `pages/help_moved_test.go`: §10 の対象画面で、長い説明がパネルの中にだけあり（ページの本体には無く）、見出し・状態は本体に残る。パネルごとにそれを開くボタンが 1 つある。
- `static/src/components/help/help.wtest.ts`（実 Chrome）: クリック・`Enter`・`Space` で開閉し `aria-expanded` が追随・`Esc`（ボタンから・パネルの中のリンクから・フォーカスがページにあるとき）で閉じてボタンにフォーカスが戻る・外側の（実ポインターの）クリックで閉じ中のクリックでは閉じない・1 つ開くと他が閉じる・`Tab` でボタンからパネルのリンクへ入り、さらに `Tab`・`Shift+Tab` で出ると閉じる・`overflow: hidden` の親に切られない・デスクトップ幅（1280）と狭い幅（375）で、ボタンが右端・下端・左下のどこにあってもパネルがウィンドウの内側に収まり、ページが横にあふれない。

## 10. ヘルプに移した説明の一覧（Issue #866）

| 画面 | ヘルプへ移した説明（常時表示から） | 本体に残すもの |
|------|-------------------------------|---------------|
| モデルマネージャー（[model-manager-screen.md](model-manager-screen.md)） | 各区画（ComfyUI エンジン・モデル・Hugging Face から導入・Hugging Face のトークン・外部の ComfyUI。「試し生成」は #1100 で廃止）の説明。ローカル音声・口パクとモデルの区画の「?」には、カードをタップすると詳細（出典・ライセンス・ファイル一覧・SHA-256）が見られること・実行環境の扱い・自動起動の意味も入る（#954）。区画「モデル」の「?」の末尾には、単発生成画面へのリンク（`mm-open-gentest`。リンクはパネルに置いてよい。§9.3）も入る（#1100）。**h1 の下の説明は動かさない**（h1 に「?」は付けない。オーナーの決定） | h1・h1 の下の説明・各区画の h2・操作・状態・結果・エラー |
| 設定: API キーとログイン（[settings-screen-categories.md](settings-screen-categories.md)） | 「API キー」「ChatGPT でログイン」の説明（ChatGPT の公式・Codex・画像のカードの長い説明は、#1005 から「?」ではなくカードの「詳細」のモーダル） | h3・カードの名前・状態・要約・操作 |
| 設定: テキスト生成（LLM） | 分類の説明、反映の補足（次の呼び出しから使われる・再起動で反映される設定）、ChatGPT プランの長文（`llm-chatgpt-note`） | 「保存した割り当ては、次の呼び出しからすぐ使われます」（操作の前提。`llm-apply-note`）・固定・エラー・結果・表 |
| 設定: 画像・動画モデル | 分類の説明（`models.json` の保存先を含む）、「画像モデル（用途ごと）」「動画モデル（Quality Policy ごと）」の説明 | h2・h3・表 |
| 設定: ローカル・代替モデル | 分類の説明（`local.Description`） | h2・固定の注意・接続先のカード・エラー |
| 設定: MCP サーバー | 分類の説明（`mcp.Description`） | h2・待ち受け先・トークンの表・エラー |
| 設定: 概要 | 分類の説明 | h2・カード（各分類の状態） |
| 単発生成（[gentest-screen.md](gentest-screen.md)） | （Issue #977 ステージ 2: かんたんのプロンプトの見出しにも「プロンプトのウェイト」の「?」を足した。書き方とボタンの使い方だけで、モデルごとの効き方は語を選んだときのバーに出る。[gentest-tiers.md](gentest-tiers.md) §4）各ページのリード文（h1 の下）。作成フォームでは、モデル・プロンプト・入力画像の区画の説明、モデルごとの性質（シード・ネガティブ・参照画像）と選べない理由、パラメーター・見積り・実行の補足（Issue #906） | h1・モデルのカード（名前・出どころ・単価・選べないバッジ）・フォーム・結果・エラー |
| プロジェクトの設定 | Production Template・Quality Policy・ディスク・Brand / Safety Constraints・Brand Templates・プロジェクトバンドルの区画の説明 | h2・フォーム・状態・結果 |

初回ガイド（`organisms/onboarding/`。[onboarding-screen.md](onboarding-screen.md)）は #866 の対象外で、変えない。ただし「API キーとログイン」の区画（`credentials.Section`・`chatgpt.SectionIf`）を共有しているため、そこに入る「?」は初回ガイドにも出る（同じ部品・同じ動き。§9）。
| 0.51 | 2026-12-08 | ボタン型の選択（チャットの選択肢・選択チップ）の無効を .4 から .6 に上げた（題が Light 2.81:1・補足が約 1.7:1 で薄すぎた。.6 で題は 3:1 以上、補足は 2.5:1 以上）。ボタンの .4 と入力欄の .5 は変えない | #1272: #1265 の無効な選択肢が薄すぎる |
| 0.52 | 2026-12-08 | チャットの選択肢の補足を、無効のとき（と答え済みの組）は題と同じ `--ink` にした（有効時の `--mute-on-soft` に .6 をかけた補足は、一番濃い画素の実測で Light 2.74:1・Dark 3.15:1。レビューの測り方の Light 2.07:1・Dark 2.34:1 は再現できていないが、2.5:1 に余裕を持たせるため）。補足は Light 5.5:1・Dark 7.2:1 になる。題の見え方・.6 の不透明度・上端フェードは変えない | #1272: 「動画を作りたい」の無効な補足が 2.5:1 に届かない |

## 11. ツールチップ（`static/src/components/tooltip/`。Issue #1300）

ブラウザ標準の `title` 属性は使わない（キーボードとタッチで読めず、見た目と遅延を決められない）。短い補足は `data-tooltip="文"` を持たせる。`title` が残るのは `<iframe>` の名前だけで、`a11y/titleattr/title_attr_test.go`（`TestSources_HaveNoTitleAttribute`）が、HTML の属性・`templ.Attributes` の `"title"`・TS の `setAttribute('title')` / `.title =` の再混入を落とす。

### 11.1 使い方

| 属性 | 意味 |
|------|------|
| `data-tooltip="文"` | ツールチップの文。空なら出ない。文だけ（中にボタンやリンクは置かない） |
| `data-tooltip-clip` | 画面の文字の全文。文字が切れている（省略記号・たたんだサイドメニュー）ときだけ出し、全部見えている所には何も出さない |
| `data-tooltip-clipped` | `data-tooltip-clip` の持ち主が文字そのものでないとき（サイドメニューのリンクなど）、切れを測る子 |

- **文字がすでに見えている所には何も足さない**（全文の補足は `data-tooltip-clip` を付ける）。
- **無効ボタンの理由はツールチップにしない**（無効のボタンはフォーカスできない）。近くの文言で言う: API キーの「設定」はキーストアの文、キーの保存はモーダルの文、固定ファイルの操作は画面の上の注記、追加ノードの導入はカードの注記、選んだ結果の ZIP 保存は「カードをタップで選ぶ」。
- **キーボード**: リンク・ボタン・入力欄の中の持ち主は、そのコントロール（欄は `<label>`）にフォーカスが来たときに出る。中に複数あるとき（モデルのカードのバッジ）は「見えている語: 文」を行で並べる。それ以外の持ち主は、スクリプトが `tabindex="0"` を付ける（`data-tooltip-clip` は切れている間だけ）。`htmx:load` で後から入った中身にも付ける。カードのクリック領域の下になる持ち主は前に出す（`[data-card] [data-tooltip-tab]`）。

### 11.2 振る舞いと見た目

- 表示の遅延はホバー 400ms、キーボードのフォーカス（`:focus-visible`）は即時。タッチのポインターでは出さない。
- 消える: ポインターが離れる（ツールチップの上に移る間は残る。WCAG 1.4.13）・フォーカスが外れる・押す・`Esc`・持ち主が差し替えや閉じたダイアログで無くなる。`Esc` はツールチップだけを閉じ、下のヘルプやモーダルは次の `Esc` で閉じる（`main.ts` で最初に `installTooltip()` を呼ぶ）。
- `popover="manual"` の 1 つの箱を、持ち主のモーダルの `<dialog>` の中（無ければ `body`）に置く（top layer。親の `overflow` に切られず、モーダルの中でも inert にならない）。位置は「?」ヘルプと同じ `lib/ui/place.ts`（下。はみ出せば左へ・上へ）。スクロール・窓の大きさ・htmx の差し替えに追従する。
- `role="tooltip"`。持ち主の名前（`aria-label`・文字）が文を含まないときだけ、表示中に `aria-describedby` を付ける。読み上げ用の名前（`aria-label` など）は変えない。
- 12px・padding 6×10・角丸 4px・幅は最大 `min(24rem, 100vw − 1rem)` で折り返す。面はポップオーバーのガラス（§1）。フェードイン 320ms（`motion.css`。reduced motion は 100ms）。
