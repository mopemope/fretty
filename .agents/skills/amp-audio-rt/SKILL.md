---
name: amp-audio-rt
description: 音声 callback・バッファ・ミュート・メーター・チューナー・クリック・デバイス寿命・リフ比較再生・Rig 交換（Gapless / 停止式）。静的な表示や保存済み診断の解釈だけなら不要。
---

## 信号と所有者を追う

[route.process](../../../internal/audio/route.go) → [Mono](../../../internal/dsp/mono.go) → 出力の順に、変えた経路だけ追う。[音声契約](../../../docs/architecture.md#音声契約と今後の実装順序)を参照。

- 制御側で準備・事前確保し、処理側が履歴と作業領域を所有。入出力の借用は呼出中のみ。アプリの callback に確保・待機・ロック・I/O・ログ・TUI 更新・デバイス操作を追加しない。
- ミュート起動。停止・解放は制御側で、消音 → 停止 → callback 終了確認 → 解放。ミュート中はゼロ入力で NAM 履歴を進め出力を消す。PRE は選択入力の処理前をミュート中も測定、POST は最終出力を測定。
- チューナーは上書き前の PRE を世代付きで分析側へコピー。ミュート解除中の原音でもゲインを維持し、クリックは混ぜない。手動 bypass と同様に wet の履歴は進める。

## 変更別の回帰確認

[検証区分](../../../AGENTS.md#検証)で実機許可なしでは合成音・Null まで。該当するテストだけを選ぶ。

- audio の TestRoute・TestNAMRoute 系で端数、L/R 一致、非有限入力のゼロ置換と推論異常時の全ブロック左右消音・異常保持を区別。TestRouteMeters・TestNAMMeterTaps、TestTuner・TestClickRoute 系で測定点と操作を確認。
- [TestPanel](../../../internal/tui/panel_test.go) でフォーカス復帰時の無断再発音を防ぎ、audio の TestTUIInputEOF・TestRouteConcurrentStop・TestNAMConcurrentStop で終了と競合を確認。
- [リフ比較再生](../../../internal/audio/compare_linux.go)は実入力の Rig 交換とは別。事前処理した 2 波形の最大絶対値が 1 を超える場合だけ共通減衰。callback 内で NAM を推論しない。`--riff --compare` は実出力を開くため要許可、`--diagnostics` 併用不可。TestComparison 系と TestNullComparison で位置同期・反転・再ミュート後の先頭復帰を確認。
- [Rig 交換](../../../internal/audio/transition.go)では検査用と再生用を分離し、境界で引き渡す。完了世代を確認するまで旧・新を保持。未評価・予算不足は停止式、事前の DSP 異常は交換中止。途中の短いブロック・超過は消音して停止式へ。ミュート・フォーカス喪失で自動再開しない。
- TestTransition 系で混合・異常・割当・世代、TUI の TestLibraryLive 系で中断・復帰を検証。TestNullLibraryRestart / TestNullLibraryLive は Linux+cgo 必須。Live の成功には停止式も含む。`-v` の streams・acknowledged を確認し、1 ストリームでの完了と区別する。

AllocsPerRun は予熱後の整数平均。まれな確保や I/O は呼出先でも確認し、割当・race・実機の結果を分ける。計測や音切れ調査は [amp-audio-diagnostics](../amp-audio-diagnostics/SKILL.md)。
