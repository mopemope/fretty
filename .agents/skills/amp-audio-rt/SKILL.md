---
name: amp-audio-rt
description: 音声 callback・バッファ・ミュート・デバイス寿命・メーター連携・RT 性能や音切れ調査に使う。静的表示やオフライン比較だけなら不要。
---

## 入口

[音声契約](../../../docs/architecture.md#音声契約と今後の実装順序)の該当節と [audio](../../../internal/audio)・[dsp](../../../internal/dsp) の変更経路で所有者と寿命を追う。

- 制御側で初期化・事前確保し、処理側だけが DSP 状態と作業領域を所有する。入出力バッファの借用は呼出中のみ。アプリの callback に確保・待機・ロック・I/O・ログ・TUI 更新を足さない。
- ミュート起動。異常時は左右を無音に保つ。終了はミュート → 停止 → callback 終了確認 → 解放。
- [NAM](../../../docs/architecture.md#nam-の-cli-とブロック処理) はミュートでも早期 return せず、ゼロ入力で履歴を進めて出力を消す。[PRE](../../../docs/architecture.md#入出力ピークとクリッピング警告) は選択入力の処理前をミュート中も測り、POST はゲイン・ミュート後を測る。

## 検証

[検証区分](../../../AGENTS.md#検証)に従い、再生許可なしでは静的調査・合成音・Null まで。変更に応じて既存テストを選ぶ。

- audio の TestRoute で合成音のバイパス出力とミュート・解除を確認。
- audio の TestNAMRoute 系で端数フレーム、L/R 一致、非有限推論時のブロック全体の左右消音と異常保持。TestRouteMeters・TestNAMMeterTaps で測定位置を確認。
- [TestPanel](../../../internal/tui/panel_test.go) でフォーカス復帰時に自動再発音しないこと、audio の TestTUIInputEOF で端末 EOF、TestRouteConcurrentStop・TestNAMConcurrentStop で停止との競合を確認。

## 報告

allocs/op、race、実機の処理時間・音切れを分け、未測定を明記する。0 allocs/op でもドライバを含む経路のリアルタイム性は保証できない。[音切れの原因](../../../docs/tui-meter-device-test.md#音切れとアンダーラン)は未確定。実機調査の依頼には、経路とゲインを固定し、バイパス/NAM、希望 256/512 フレーム、行入力/TUI を一条件ずつ変える計画を示す。実効 period、最大処理時間、ミュート解除区間、アンダーランと聴感を同じ時間軸で記録する。
