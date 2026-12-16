# fretty

Linux で固定のオーディオインターフェースを1台使い、ギター入力1chを NAM に通してヘッドホンの左右へ送る個人用アンプです。音声対応版には、指定したギター入力を左右に送るバイパスとミュートがあります。実機での動作は未確認です。NAM 読込・推論と TUI は未実装です。

## 初回のローカル確認

Linux、Go 1.27.5 以上、make が必要です。リポジトリ直下で実行します。Go が古い場合は 1.27.5 以上を用意してから続けてください。初回の依存取得には Go モジュールへのアクセスが必要です。通常版のビルドは cgo 無効で、音声デバイスを開けません。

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

## 音声対応版の検証とビルド

Linux で cgo と C コンパイラが使える場合は次を実行します。どちらも実機を開きません。`check-audio` は通常の検証に加え、cgo 有効の vet、race テスト、ビルドを行います。malgo の起動・停止テストは Null バックエンド限定です。

```sh
make check-audio
make build-audio
```

両ビルドとも出力先は `./bin/fretty` です。`make build` を再実行すると通常版に戻ります。

## CI

[GitHub Actions](.github/workflows/ci.yml) は `develop`・`main` 向けの PR と両ブランチへの push で動きます。Ubuntu 24.04 上で `go.mod` 指定の Go を使い、上記の `make check-audio` で通常版と音声対応版を検証します。実機での再生や音切れの確認は行いません。

## 合成音での確認

`make check` には mono のバイパスとミュートのテストが含まれます。音声を再生せず、メモリ上で 48 kHz の合成音を処理します。次のコマンドで 256 フレームあたりの処理時間とメモリ確保回数を測定できます。

```sh
CGO_ENABLED=0 go test -run '^$' -bench . -benchmem ./internal/dsp ./internal/audio
```

DSP 単体と、入力チャンネルの抽出からステレオ出力までの Go 処理を別々に測定します。実機での処理時間や音切れは未測定です。

## 設定と次の実機作業

[設定例](examples/config.json) の YOUR_INPUT と YOUR_OUTPUT は仮の識別子です。検証は指定したファイルだけを読み、デバイスの列挙、モデルの確認、設定の自動保存、ネットワーク通信は行いません。モデルがなくても試せます。[設定仕様と音声契約](docs/architecture.md) に希望値と実測値の扱いを示します。

### 実機試験の手順（再生の許可後のみ）

1. 既存の PulseAudio または PipeWire の PulseAudio 互換サーバーと `libpulse.so.0` を使います。`pactl list short sources` と `pactl list short sinks` の第2列から、同じ機材のギター入力とヘッドホンにつながるステレオ出力を選びます。番号・説明文・モニター入力は使いません。
2. 設定例をローカルにコピーし、`input_device` と `output_device` に上記の名前を指定します。`input_channel` は source 内の 0 始まりの番号です。`model_file` は空、初回は 48000 Hz / 256 frames とします。
3. ヘッドホン音量を下げ、音声対応版で `./bin/fretty bypass --file /path/to/config.json` を実行します。起動時はミュートです。機材情報と操作案内を標準出力に書き終えるまで解除できません。書き込みが2秒以内に完了しない場合はミュートのまま終了します。表示されるレート、入出力の period、チャンネルを確認します。実際の端子とサーバー上の対応は自動判別できません。
4. 標準入力に `unmute` と入力して Enter で解除し、`mute` で再び無音にします。未知の操作でもミュートします。標準出力が詰まっても停止できるよう、操作ごとの状態表示は行いません。`quit`、EOF、Ctrl+C で終了します。

音声サーバーの既定デバイスやルーティング設定は変更しません。指定した入出力が使えない場合は停止します。
