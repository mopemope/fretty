---
name: amp-nam-oracle
description: NAM の読込・サイズ選択・互換性・推論・参照波形の比較。NAM に言及するだけの文書・画面は対象外。
---

## 入口

実装は [nam.go](../../../internal/dsp/nam.go)、比較は [oracle_test.go](../../../internal/nam/oracle_test.go) から追う。通常はリポジトリ内の合成 DI・モデル・独立参照波形を使う。公式 Core のインストールや外部モデル取得は不要。

## 検証

- 読込・サイズは [TestSizes](../../../internal/dsp/nam_test.go)・[TestCheckNAM](../../../internal/dsp/nam_file_test.go) を選ぶ。default / smallest / full は個別構築。固定モデルの smallest 拒否、メタデータの 0 と欠落を区別する。合成の可変サイズ成功だけで実 A2 対応としない。
- [比較条件](../../../docs/architecture.md#参照波形と比較条件)とテストで、公式 Core 版、モデル・DI・参照波形の由来・利用条件・SHA256、活性化設定、レート、無音初期化、固定ゲイン、ブロック長、事前に定めた誤差上限を照合する。
- [検証区分](../../../AGENTS.md#検証)に従い、同一入力でサンプル数・有限値・最大絶対誤差・RMSE・端数を含む分割不変性を確認する。NAM 互換性の参照波形は公式 Core の独立 render に限る。Go 出力から作らず、合格目的で期待値や上限を変えない。
- 互換性・許容値を変える場合に限り、許可済みローカル素材で [check-nam-core](../../../README.md#オフラインでの-nam-波形比較)・[check-nam-rig](../../../README.md#キャビネット込みの実モデル) の該当手順を使う。非対応形式・レートを黙って変換しない。

## 報告

保存波形・外部 Core・実モデル・実機を分ける。通常実行で外部比較がスキップされたらその旨を記し、未確認の形式を対応済みとしない。
