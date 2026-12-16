# 診断比較と練習機能のローカル検証

基点は develop 4483faa。Linux amd64、Go 1.27.5、GOWORK=off、GOTOOLCHAIN=local。各節は直前のブランチに積み上げた時点の結果。既定の Go キャッシュはサンドボックス内で書き込めないため、通常の環境で検証した。外部 Core 比較、実モデル、実機での再生・録音、I/O 遅延、音切れの測定は全節で未実施。

## PR 1 · codex/diagnostics-compare

- cmd/fretty/main.go とテスト、internal/diagnostics の比較処理・合成 JSON・テスト、README、本文書。
- 再レビューで model / open / close の受理漏れを修正。internal/audio/diagnostics_linux_test.go で実装の書き出しから全 6 エラーの比較までを合成データで検証。追加の `CGO_ENABLED=1 go test -race -count=1 ./internal/audio -run "^TestDiagnostics"` も成功。
- [保存した診断の比較](../README.md#保存した診断の比較) の通り、diagnostics compare に 2 件以上を渡す。
- `CGO_ENABLED=0 go test -count=1 ./internal/diagnostics ./cmd/fretty`、`make check`、`git diff --check` 成功。実機で採取した JSON は使用していない。
