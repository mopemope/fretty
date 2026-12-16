---
name: amp-nam-oracle
description: Use when changing .nam loading, inference, model compatibility, or reference audio tests.
---
モデルとDIの出所・再利用条件・SHA256、公式Core版、活性化設定、サンプルレート、無音初期化、ブロック長を先に固定する。公式Coreのrenderで独立した期待値を生成し、同じ入力・固定ゲインでGo出力と比較する。サンプル数・有限値・最大絶対誤差・RMSE・分割不変性を見る。許容値は比較前に定義し、テストを通すためだけにgoldenを更新しない。非対応形式・レートは黙って変換しない。他人のNAM/IRや録音を無断で同梱・アップロードしない。実行していなければ未検証と記す。
