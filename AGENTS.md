# FretTTY

[Soundshed Guitar](https://guitar.soundshed.com/) を参考に、Linux・固定機材の TUI で音作りと演奏ができるローカル NAM アンプを作る。

- 今回の明示的な再生許可なしに実機音声を開かない。許可・接続確認は持ち越さない。sudo、OS の既定出力・音声経路・デバイス設定の変更には別途明示許可が必要。
- ZOOM AMS-22 のギター入力（`input_channel` 0、左のみ）→ mono → PC の Realtek ALC289 左右を固定し、AMS-22 に戻さない。機材識別子は Git 管理外に置き、`config.local.json` と `config.nam.local.json` を上書き・コミットしない。
- 外部 NAM・IR・録音の自動取得・再配布、無断での同梱・アップロードは禁止。比較モデルは固定。新規 NAM は原則 [TONE3000](https://www.tone3000.com/) から選び、作者・配布ページ・利用条件・SHA256、別の配布元なら理由も記録する。
- 未依頼の依存・クラウド接続・公開・常駐サービス・CI・対応 OS は追加しない。依存は使う機能の PR でのみ導入し、固定タグ・最低 Go 版・推移依存・ライセンス・対応範囲を記録する。

## 最初に読む場所

再開時はブランチと差分を確認し、既存変更を保護する。該当行の関連箇所だけ読み、実装と計画を区別する。変更は最小限にし、main / develop に直接 push・マージしない。

| 変更・調査 | 入口と使用スキル |
|---|---|
| 文書・静的表示 | 該当節や [画面](internal/tui/meter.go) と [テスト](internal/tui/panel_test.go)。NAM に言及しても表示だけならスキル不要。 |
| 設定・CLI・保存だけ | [設定](internal/config)、[CLI](cmd/fretty)、[設定例](examples/config.json)、[ローカルライブラリ](internal/library)。通常はスキル不要。音声制御は RT も適用。 |
| callback・デバイス寿命・ミュート・メーター・チューナー・クリック・リフ比較再生・Rig 交換（Gapless / 停止式） | [amp-audio-rt](.agents/skills/amp-audio-rt/SKILL.md)。Gapless の処理予算も扱う場合は計測行も適用。 |
| 直列 Rig・IR・Gate・EQ・Mix・補正の波形や履歴 | [amp-dsp-regression](.agents/skills/amp-dsp-regression/SKILL.md)。実時間処理も変えるなら RT を併用。 |
| NAM 読込・サイズ・互換性・推論・参照波形 | [amp-nam-oracle](.agents/skills/amp-nam-oracle/SKILL.md)。リアルタイム推論も変えるなら RT を併用。 |
| 音切れ・診断 JSON・処理予算・Gapless の計測 | [amp-audio-diagnostics](.agents/skills/amp-audio-diagnostics/SKILL.md)。保存済み結果の解釈だけならこれのみ。callback や切替制御の変更は RT も適用。 |
| 許可済み実機試験 | [設定と実機試験](README.md#設定と実機試験) と用途別の最新記録（[バイパス](docs/pr1-5-device-test.md)・[NAM](docs/nam-device-test.md)・[TUI 操作](docs/tui-device-test.md)・[メーター](docs/tui-meter-device-test.md)）。入力ゲインの注意を引き継ぎ、起動前に出力端子・小音量・DIRECT MONITOR / LOOPBACK 両方 OFF・ミュート起動を再確認。消音を確認後、演奏開始と終了を案内する。 |

契約・数値は [設計書](docs/architecture.md)、操作は [README](README.md)、コマンドは [Makefile](Makefile)、実機結果は該当記録を正とする。閾値・モデル情報・経緯は転記しない。

## 作業ブランチと push

以下の `<作業名>` は今回の作業名に置き換える。`main` / `develop` は送信元・送信先のどちらにも指定しない。

1. 最新の `origin/develop` から `git switch --no-track -c codex/<作業名> origin/develop` で作成する。作成直後と再開時に `git status -sb` と `git branch -vv` で現在のブランチと追跡先を確認する。
2. push 前に現在のブランチが意図した作業ブランチで、追跡先が未設定または `origin` の同名ブランチであることを再確認する。`origin/main`、`origin/develop` など別の追跡先なら送信を中止し、作業ブランチの追跡設定を修正してから再確認する。
3. 初回・更新とも送信元と送信先を完全な refspec で明示する。`push.default=tracking` では追跡先に送られ得るため、引数なしの `git push` や送信先を省略した `git push origin <ブランチ名>` は使わない。
   - まず `git push --dry-run --porcelain origin refs/heads/codex/<作業名>:refs/heads/codex/<作業名>` で送信先リポジトリと更新予定の ref を確認する。同名の作業ブランチ 1 本だけと確認できなければ送信しない。
   - 確認した refspec のまま `git push -u origin refs/heads/codex/<作業名>:refs/heads/codex/<作業名>` を実行する。結果と `git status -sb` で送信先と追跡先を確認する。誤送信時は直ちに報告し、無断で force push しない。

## 検証

Go 版は [go.mod](go.mod) を参照。直接 go を使う前に `export GOWORK=off GOTOOLCHAIN=local`。調査計画だけなら実行不要。変更時は影響パッケージだけで反復し、最終確認は一つ選ぶ。

- 文書のみなら `git diff --check`、変更パス、リンク先を確認。AGENTS.md・スキルの変更時は `make check-skills` で frontmatter・一覧表・相対リンクと見出しを検証する（`make check` に含む）。既存 CI が走った場合は実結果を確認する。
- 設定・CLI は `CGO_ENABLED=0 go test -count=1 ./internal/config ./cmd/fretty`、静的 TUI・保存・診断の表示だけなら対象を `./internal/tui`・`./internal/library`・`./internal/diagnostics` から選ぶ。最終は `make check`。
- 診断書式・記録・書出し試験、Linux+cgo 接続・音声制御・TUI 連携・RT 音声/DSP は例として `CGO_ENABLED=1 go test -count=1 -race ./internal/audio ./cmd/fretty`。診断は `./internal/diagnostics`、DSP 変更は `./internal/dsp`、TUI 操作は `./internal/tui` も含める。最終は `make check-audio` だけ（check を内包）。デバイス試験は Null のみ。cgo 無効や環境不足は Linux+cgo 未検証。
- NAM は `CGO_ENABLED=0 go test -count=1 ./internal/nam ./internal/dsp`。最終はオフラインのみなら `make check`、RT にも影響するなら上の音声検証を適用。

絞り込みは `-v` で対象名を確認し、0 件・スキップを合格に含めない。並行処理変更は race を確認。`make build` と `make build-audio` は同じ `bin/fretty` を上書きするため検証で併用しない。変更点・実行した検証・未確認を分け、外部 Core、実モデル、実機は個別に報告する。

## レビューと下書き PR

依頼された変更を実装したら、次の順で下書き PR の作成まで進める。

1. 新規ファイルを含む差分全体を自己レビューし、要件の漏れ、既存動作への影響、異常時の挙動、テストの不足、意図しないファイルの混入を確認する。
2. 指摘事項に対応し、必要な回帰テストを追加する。修正した差分を再レビューし、上記の検証を最終版で実施する。未解決の指摘や検証失敗があれば、PR 作成を保留して理由と影響を報告する。
3. レビューと検証を終えた変更だけを作業ブランチにコミットし、[作業ブランチと push](#作業ブランチと-push) の手順で送信する。原則 `develop` 向けの下書き PR を作成する。同じ作業の PR があれば更新する。PR には変更点、レビューでの対応、検証結果、未確認事項を記載する。
4. PR のリンクと CI の結果を報告する。明示的な依頼なしにレビュー待ちへの変更やマージは行わない。
