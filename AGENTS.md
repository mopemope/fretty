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
| 文書・静的な表示文言 | 該当節、または [meter.go](internal/tui/meter.go) と [画面テスト](internal/tui/panel_test.go)。音声制御なしならスキル不要（NAM の言及を含む）。制御は RT 行へ。 |
| 設定・CLI | [internal/config](internal/config)、[cmd/fretty](cmd/fretty)、[設定例](examples/config.json)、[PR 0 の設定契約](docs/architecture.md#pr-0-の設定契約)、[初回のローカル確認](README.md#初回のローカル確認)。通常はスキル不要。音声の起動・停止・制御変更は次行も適用。 |
| RT 性能・callback・バッファ・デバイス寿命・ミュート・停止・切断・メーターの信号受け渡し・音切れ | [amp-audio-rt](.agents/skills/amp-audio-rt/SKILL.md) → [internal/audio](internal/audio)、[internal/dsp](internal/dsp)、必要なら [panel.go](internal/tui/panel.go)。 |
| NAM 読込・互換性・推論・参照波形 | [amp-nam-oracle](.agents/skills/amp-nam-oracle/SKILL.md) → 実装は [nam.go](internal/dsp/nam.go)、比較は [oracle_test.go](internal/nam/oracle_test.go)。リアルタイム推論・周期内処理も変えるなら両スキル。 |
| 許可済み実機試験 | [設定と実機試験](README.md#設定と実機試験) と用途別の最新記録（[バイパス](docs/pr1-5-device-test.md)・[NAM](docs/nam-device-test.md)・[TUI 操作](docs/tui-device-test.md)・[メーター](docs/tui-meter-device-test.md)）。入力ゲインの注意を引き継ぎ、起動前に出力端子・小音量・DIRECT MONITOR / LOOPBACK 両方 OFF・ミュート起動を再確認。消音を確認後、演奏開始と終了を案内する。 |

契約・数値は [設計書](docs/architecture.md)、操作は [README](README.md)、コマンドは [Makefile](Makefile)、実機結果は該当記録を正とする。閾値・モデル情報・経緯は転記しない。

## 検証

Go 版は [go.mod](go.mod) を参照。直接 go を使う前に `export GOWORK=off GOTOOLCHAIN=local`。調査計画だけなら実行不要。変更時は影響パッケージだけで反復し、最終確認は一つ選ぶ。

- 文書のみなら `git diff --check`、変更パス、リンク先、スキルの frontmatter（name・description）と表の整合を確認。既存 CI が走った場合は実結果を確認する。
- 設定・CLI は `CGO_ENABLED=0 go test -count=1 ./internal/config ./cmd/fretty`、静的 TUI は対象を `./internal/tui` に替える。最終は `make check`。
- Linux+cgo 接続・音声制御・TUI 連携・RT 音声/DSP は例として `CGO_ENABLED=1 go test -count=1 -race ./internal/audio ./cmd/fretty`。TUI 操作なら `./internal/tui` も含める。最終は `make check-audio` だけ（check を内包）。デバイス試験は Null のみ。cgo 無効や環境不足は Linux+cgo 未検証。
- NAM は `CGO_ENABLED=0 go test -count=1 ./internal/nam ./internal/dsp`。絞り込みで 0 件なら合格にしない。最終はオフラインのみなら `make check`、RT にも影響するなら上の音声検証を適用。

並行処理変更は race を確認。`make build` と `make build-audio` は同じ `bin/fretty` を上書きするため検証で併用しない。差分を見直し、重大な指摘は修正後に再検証する。変更点・実行した検証・未確認を分け、外部 Core、実モデル、実機は個別に報告する。
