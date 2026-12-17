# ローカル機能の進捗と残作業

#54 マージ後の develop（2cf69e8）を当初の拡張計画と照合した記録。PR 1〜7 の主要機能は実装済み。以下では実装と実機検証を区別する。
操作は [README](../README.md)、処理予算と検証条件は [設計書](architecture.md) にまとめている。

| 計画 | develop で確認できた実装 | 残る作業・制約 |
|---|---|---|
| PR 1 | [NAM のサイズ指定とメタデータ](../internal/dsp/nam.go)、保存参照波形、処理時間の測定 | 合成モデルでの差と実モデルでの音質・性能は分けて評価する |
| PR 2〜3 | [直列 Rig、IR](../internal/dsp/chain.go)、[Gate、EQ、Master、補正](../internal/dsp/effects.go)、[編集画面](../internal/tui/editor.go) | 固定機材で Gate の調整と音量・音切れの比較が残る |
| PR 4 | [ローカル検索](../internal/library/catalog.go)、[編集・履歴](../internal/library/session.go)、[別名保存](../internal/library/save.go)、試聴と復帰、[サイズの検証と履歴保護](../internal/library/size_test.go) | 検索のサイズはバイト数。お気に入り・最近の選択はセッション内のみ |
| PR 5 | [予算判定とフェード](../internal/audio/transition.go)、同一リフ比較、任意の A2 SIMD、[MIDI での再選択](../internal/tui/midi.go) | 新旧の同時処理が予算を超える組合せは停止式で交換。実機の切替音は未確認 |
| PR 6 | 左右の独立処理と共有後段、[ミキサーと自動補正](branch-mixer.md)、[長い IR](room-ir.md) | 長い IR と短いブロックの組み合わせに予算超過例あり。素材ごとの確認が必要 |
| PR 7 | [Pitch Shift](pitch-shift.md)、[Linux MIDI](../internal/tui/midi.go)、[2倍処理](../internal/audio/oversample.go) | Pitch の和音の聴感、実 MIDI 機器、2倍処理の実機負荷は未確認。4倍・8倍・マルチコアは採否未定 |
| PR 8 | ローカル処理に TONE3000 API への依存なし | 別途承認後に規約・表示要件・利用権限を確認し、実装可否を判断する。類似音色検索と音声送信も保留 |

## #54 後の優先順

1. **PR 7h で対応**　[2倍処理の測定と最適化](nam-2x-fir.md)。最初に負荷を測り、左右分岐で負担の大きい補間と間引きの計算を削減する。既定の1倍、遅延補正、予算判定、停止式への切替を維持する。
2. **PR 7i で対応**　[長い IR の64フレーム処理](room-ir.md#pr-7i)。履歴の積和を前半にも分配した。最長 IR の二重処理では周期超過が残る。4倍・8倍・マルチコアの採用は保留する。
3. **PR 7j で検証**　[合成 WaveNet 単体の推論負荷](wavenet-inference.md)。積和の SIMD 化で平均処理時間が短縮した。Go の実験機能と依存先の非公開関数を使うため試作に限定。
4. **PR 7k で検証**　[複数 WaveNet と 2 倍処理・Gapless の処理予算](wavenet-budget.md)。128 フレームの SIMD 試作で Wave8 の 2 倍単独は予算内。2 倍同士の切替は Wave8・Wave16 とも予算外。採用判断には依存先での対応や保守方法の検討が残る。
5. **実機試験は許可後**　同条件でバイパス、単一 NAM、NAM + IR、複数 NAM の順に比較する。2倍処理や長い IR は通常経路と分け、処理時間、開始間隔、PipeWire の ERR 差分、聴感を区別する。128 フレームの安定性を確認するまで通常の設定を変えない。実モデルでのサイズ別の公式 Core 比較、実 MIDI 入力と切断時の挙動も別途確認する。
6. **PR 8 は別途承認後**　ローカル演奏を独立して維持する。認証・モデル取得・検索の着手前に利用条件と表示要件を確認する。音声送信にはその都度明示的な同意が必要。
