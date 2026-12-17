# PR 7j　合成 WaveNet 単体の推論負荷

[PR 7h](nam-2x-fir.md) で予算を超えた wave8 の構成からモデルを 1 個取り出し、同じ 10 層で幅を倍にした Wave16 も測定した。128 フレームの CPU プロファイルでは行列の積和関数 `nam.mac` 自身が Wave8 で 76.75%（4.49 / 5.85 秒）、Wave16 で 85.08%（3.25 / 3.82 秒）を占めた。

## 検証した変更

[検証用の積和](../internal/audio/testdata/wave/probe/vector.go) では、4 出力分の重みを使い回し、時間方向の 8 標本を AVX2 対応 CPU で並列計算する。入力チャンネルの加算順は維持し、乗算と加算を分けた。標本数が 8 の倍数でない場合、出力数が 4 の倍数でない場合、AVX2 が使えない場合は元の関数に戻す。測定時は AVX2 を必須とした。

`mac` は vst3go/v2 v2.2.3 の非公開関数で、実験には Go 1.27.5 の `GOEXPERIMENT=simd` が必要。[overlay 生成器](../internal/audio/testdata/wave/overlay.go) で既存の依存パッケージを別の import パスにも割り当て、一時ファイルで元の関数名だけを変える。通常のビルド、モジュールキャッシュ、A2 の経路、Gapless 判定は変更しない。実用化には依存先での対応や保守方法の検討と、複数 NAM・2倍処理・切替を含む経路での再測定が必要。

## 測定

Linux amd64、Ryzen 9 4900HS、Go 1.27.5、CGO_ENABLED=0。プロファイルは通常ビルド。比較表は同じ実験用バイナリ内で元の Go 実装と試作を測定した。[合成重み](../internal/audio/gapless_test.go) は幅 8 / 16、カーネル長 3、dilation 1〜512 の 10 層、Fasttanh。48 kHz、振幅 0.25、750 Hz の mono 正弦波を使用した。[計測対象](../internal/audio/wavenet_test.go) は無音初期化後に 32 ブロック予熱した単一の `Model.Process`。IR、ルーティング、2倍処理、デバイス待ち時間を含まない。512 フレームはライブラリ内で 256 ずつ処理する。

各 1,000 ブロック × 3 試行。各欄は平均時間の中央値 / 各試行の p99 の中央値 / 全試行の最大（µs）。p99 は nearest rank。周期超過は各実装 24,000 回中 0 回、全条件 0 B/op、0 allocs/op。

| モデル | フレーム | Go | 試作 |
|---|---:|---:|---:|
| Wave8 | 64 | 124.3 / 332.1 / 542.5 | 61.9 / 140.7 / 207.8 |
| Wave8 | 128 | 216.4 / 238.1 / 677.2 | 83.6 / 110.1 / 320.4 |
| Wave8 | 256 | 419.4 / 458.6 / 662.0 | 171.0 / 460.7 / 544.1 |
| Wave8 | 512 | 836.5 / 951.2 / 1,323.4 | 309.4 / 888.7 / 1,376.6 |
| Wave16 | 64 | 373.3 / 431.2 / 520.7 | 129.2 / 350.3 / 563.0 |
| Wave16 | 128 | 739.1 / 766.9 / 1,073.0 | 219.4 / 241.0 / 665.3 |
| Wave16 | 256 | 1,480.9 / 1,598.9 / 2,363.4 | 418.5 / 449.6 / 1,019.3 |
| Wave16 | 512 | 2,940.7 / 3,066.0 / 4,540.2 | 836.8 / 898.2 / 1,787.9 |

128 フレームで平均時間の中央値から求めた速度比は Wave8 が 2.59 倍、Wave16 が 3.37 倍。Wave8 の 256 では p99 が微増し、Wave8 の 512 と Wave16 の 64 では最大時間が増えた。ホスト負荷による変動を含む。単体の結果から実機での音切れや Gapless の可否は判断できない。

[波形比較](../internal/audio/testdata/wave/vector_test.go) は 7,000 標本の合成スイープと末尾の無音を合わせた 9,233 標本。1 / 8 / 17 / 63 / 64 / 65 / 128 / 255 / 256 / 257 / 512 フレームと一括を試し、分割時はバッファ兼用と別出力を交互に使った。257 フレームでは内部で 256 + 1 に分かれ、入力が続く間に SIMD と従来の積和を繰り返し切り替える。出力が 1 チャンネルの最終段は常に従来の積和を使う。両モデルとも元の Go の一括出力と全標本で有限かつ float32 のビットが一致した（最大絶対誤差、RMSE ともに 0）。この比較は実装間の回帰確認に限る。既存の保存済み Core 参照波形は別の小型モデル用で、Wave8 / Wave16 の公式 Core 比較、実モデル、実機は未検証。

## 再測定

リポジトリ直下で実行する。通常の単体測定とプロファイルには overlay は不要。

```sh
export GOWORK=off GOTOOLCHAIN=local CGO_ENABLED=0
tmp=$(mktemp -d)
go test -run '^$' -bench '^BenchmarkWaveNet$' -benchtime=1000x -count=3 ./internal/audio
for width in 8 16; do
  go test -run '^$' -bench "^BenchmarkWaveNet$/^Wave${width}$/^128$" -benchtime=3s \
    -cpuprofile="$tmp/$width.prof" -o "$tmp/audio.test" ./internal/audio
  go tool pprof -top "$tmp/audio.test" "$tmp/$width.prof"
done
```

比較は Linux amd64、AVX2 環境で実行する。race 検査は測定と分ける。

```sh
export GOWORK=off GOTOOLCHAIN=local CGO_ENABLED=0
tmp=$(mktemp -d)
src=$(go list -f '{{.Dir}}' github.com/meteuix/vst3go/v2/pkg/dsp/nam)
go run internal/audio/testdata/wave/overlay.go "$src" "$tmp" >"$tmp/wave.json"
GOEXPERIMENT=simd go test -overlay="$tmp/wave.json" -run '^TestWaveVector$' -count=1 ./internal/audio
GOEXPERIMENT=simd go test -overlay="$tmp/wave.json" -run '^$' -bench '^BenchmarkWave(Net|Vector)$' -benchtime=1000x -count=3 -benchmem ./internal/audio
CGO_ENABLED=1 GOEXPERIMENT=simd go test -race -overlay="$tmp/wave.json" -run '^TestWaveVector$' -count=1 ./internal/audio
```
