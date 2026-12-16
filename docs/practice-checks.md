# 診断比較と練習機能のローカル検証

基点は develop 4483faa。Linux amd64、Go 1.27.5、GOWORK=off、GOTOOLCHAIN=local。各節は直前のブランチに積み上げた時点の結果。既定の Go キャッシュはサンドボックス内で書き込めないため、通常の環境で検証した。外部 Core 比較、実モデル、実機での再生・録音、I/O 遅延、音切れの測定は全節で未実施。

## PR 1 · codex/diagnostics-compare

- cmd/fretty/main.go とテスト、internal/diagnostics の比較処理・合成 JSON・テスト、README、本文書。
- 再レビューで model / open / close の受理漏れを修正。internal/audio/diagnostics_linux_test.go で実装の書き出しから全 6 エラーの比較までを合成データで検証。追加の `CGO_ENABLED=1 go test -race -count=1 ./internal/audio -run "^TestDiagnostics"` も成功。
- [保存した診断の比較](../README.md#保存した診断の比較) の通り、diagnostics compare に 2 件以上を渡す。
- `CGO_ENABLED=0 go test -count=1 ./internal/diagnostics ./cmd/fretty`、`make check`、`git diff --check` 成功。実機で採取した JSON は使用していない。

## PR 2a · codex/gain-ramp

- internal/dsp/{controls,mono,ramp_test}.go、internal/tui/panel.go とテスト、internal/audio/nam_test.go、README、architecture.md、本文書。TUI の矢印と 0 で変更。
- 再レビューで補間途中に片側の目標だけを変えた場合の進捗ずれを修正。再検証成功。BenchmarkRamp は 1024 ns/op、0 allocs/op。並行公開と合成 NAM の b / t 併用時も検査した。
- 以降の音声検証は `CGO_ENABLED=1 go test -count=1 -race ./internal/audio ./internal/dsp ./internal/tui ./cmd/fretty`、`CGO_ENABLED=1 go test -run '^$' -bench 'Benchmark(Ramp|Click|Memory)' -benchmem ./internal/dsp ./internal/tui`、`make check-audio`、`git diff --check`。
- 音声検証成功。BenchmarkRamp（256 標本、毎回変更）967.2 ns/op、0 B/op、0 allocs/op。合成 NAM の DRY でも左右一致と相反するゲイン変更時の振幅を検証。

## PR 2b · codex/gain-memory

- internal/tui/{panel,memory_test}.go、README、本文書。NAM 読込時に a でゲイン A/B を切り替え、矢印・0 で編集。GAIN A/B は選択中のゲイン組。
- 再レビューでリフでもリピート通知を要求し、A/B 切替時の公開値を音声出力で検証。再検証成功。BenchmarkMemory は 956.8 ns/op、0 allocs/op。
- PR 2a 記載の音声検証成功。BenchmarkMemory（組の交換・公開と 256 標本のバイパス処理、端末描画を除く）920.2 ns/op、0 B/op、0 allocs/op。端末ごとのキーリピート通知は未確認。

## PR 3 · codex/practice-click

- internal/dsp/{controls,mono,metronome,metronome_test}.go、internal/tui/panel.go、internal/{audio,tui}/click_test.go、README、architecture.md、本文書。実入力 TUI の解除中に k で開始・停止、[ と ] でテンポ変更。
- PR 2a 記載の音声検証成功。BenchmarkClick（137 BPM、バイパス 256 標本）953.1 ns/op、0 B/op、0 allocs/op。137 BPM の 1,024 拍、120 → 240 BPM の途中変更、可変ブロック、合成 NAM の PRE / POST と異常時の全消音を確認。クリックの聴感と実機の周期内処理は未確認。
- 再レビューでクリックのないブロックは位相だけを進めるよう変更。停止直後の残音、ブロック間での停止と再開、拍をまたぐ OUTPUT 補間を追加検証。PR 2a の音声検証にベンチ対象 ./internal/audio を追加し、すべて成功。
- 最終計測は BenchmarkRamp 976.4 ns/op、BenchmarkMemory 973.4 ns/op、BenchmarkClick 524.5 ns/op、BenchmarkClickRoute 9791 ns/op。すべて 0 B/op、0 allocs/op。ClickRoute は合成 NAM で 256 標本ごとにゲイン変更とクリック開始を行い、PRE / POST、左右複製までを含む。実機 I/O は含まない。
