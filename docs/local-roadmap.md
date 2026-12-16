# ローカル機能の進捗と残作業

#49 マージ後の develop（7c69468）を当初の拡張計画と照合した記録。PR 7f の変更は下表で区別する。
操作は [README](../README.md)、処理予算と検証条件は [設計書](architecture.md) にまとめている。

| 計画 | develop で確認できた実装 | 残る作業・制約 |
|---|---|---|
| PR 1 | [NAM のサイズ指定とメタデータ](../internal/dsp/nam.go)、保存参照波形、処理時間の測定 | 合成モデルでの差と実モデルでの音質・性能は分けて評価する |
| PR 2〜3 | [直列 Rig、IR](../internal/dsp/chain.go)、[Gate、EQ、Master、補正](../internal/dsp/effects.go)、[編集画面](../internal/tui/editor.go) | 固定機材で Gate の調整と音量・音切れの比較が残る |
| PR 4 | [ローカル検索](../internal/library/catalog.go)、[編集・履歴](../internal/library/session.go)、[別名保存](../internal/library/save.go)、試聴と復帰 | 検索のサイズはバイト数。固定サイズの NAM でも編集時に smallest を選べてしまい、検証時に拒否される。お気に入り・最近の選択はセッション内のみ |
| PR 5 | [予算判定とフェード](../internal/audio/transition.go)、同一リフ比較、任意の A2 SIMD | キーボードの準備中の再要求は最後を優先。MIDI では後続を無視していたため PR 7f で対応 |
| PR 6 | 左右の独立処理と共有後段、[ミキサーと自動補正](branch-mixer.md)、[長い IR](room-ir.md) | 長い IR と短いブロックの組み合わせに予算超過例あり。素材ごとの確認が必要 |
| PR 7 | [Pitch Shift](pitch-shift.md)、[Linux MIDI](../internal/tui/midi.go)、[2倍処理](../internal/audio/oversample.go) | Pitch の和音の聴感、実 MIDI 機器、2倍処理の実機負荷は未確認。4倍・8倍・マルチコアは採否未定 |
| PR 8 | ローカル処理に TONE3000 API への依存なし | 別途承認後に規約・表示要件・利用権限を確認し、実装可否を判断する。類似音色検索と音声送信も保留 |

## 次の順序

1. PR 7f で MIDI の未適用要求を1件にまとめる。フェード中の割込みや MIDI によるミュート解除は許可しない。
2. 次のローカル PR では、選択段の NAM サイズを変更するときに対応可否を確認し、非対応の smallest で編集履歴を汚さないようにする。走査時の全モデル構築を避け、選択段と一覧カーソルが異なる場合も確認する。可変サイズだけで A2 と判定しない。
3. 実機試験の許可後に、同条件でバイパス、単一 NAM、NAM + IR、複数 NAM の順に比較する。2倍処理や長い IR は通常経路と分け、処理時間、開始間隔、PipeWire の ERR 差分、聴感を区別する。負荷が高い構成はボトルネックを測定してから拡張を判断する。
