# fretty

Linux で固定のオーディオインターフェースを1台使い、ギター入力1chを NAM に通してヘッドホンの左右へ送る個人用アンプです。CLI で使えるのはヘルプ、バージョン表示、設定の形式検証です。音声入出力、再生、NAM 読込・推論、TUI は未実装です。

## 初回のローカル確認

Linux、Go 1.27.5 以上、make が必要です。リポジトリ直下で実行します。Go が古い場合は 1.27.5 以上を用意してから続けてください。標準ライブラリだけを使い、通常のテストとビルドに C コンパイラは不要です。

```sh
export GOWORK=off GOTOOLCHAIN=local
go version
make check
make build
./bin/fretty help
./bin/fretty version
go run ./cmd/fretty config validate --file examples/config.json
```

成功すると「設定の形式を確認。機材・モデルは未検証」と表示します。終了コードは成功が 0、読込・形式・値のエラーが 1、コマンド・引数の誤りが 2 です。エラーは標準エラーに出ます。引数なしと `--help` でもヘルプを表示します。

Linux で C コンパイラがある場合は別途 `CGO_ENABLED=1 go test -race ./...` を実行します。

## 合成音での確認

`make check` には mono のバイパスとミュートのテストが含まれます。音声を再生せず、メモリ上で 48 kHz の合成音を処理します。次のコマンドで 256 フレームあたりの処理時間とメモリ確保回数を測定できます。

```sh
CGO_ENABLED=0 go test -run '^$' -bench '^BenchmarkMono$' -benchmem ./internal/dsp
```

測定対象は DSP 単体です。実機での処理時間や音切れは未測定です。

## 設定と次の実機作業

[設定例](examples/config.json) の YOUR_INPUT と YOUR_OUTPUT は仮の識別子です。検証は指定したファイルだけを読み、デバイスの列挙、モデルの確認、設定の自動保存、ネットワーク通信は行いません。モデルがなくても試せます。[設定仕様と音声契約](docs/architecture.md) に希望値と実測値の扱いを示します。

次は明示的に許可された実機試験で入出力を固定し、ミュート状態から開始して実際のレート、バッファ、音切れを確認します。
