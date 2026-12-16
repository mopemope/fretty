---
name: amp-dsp-regression
description: 直列 Rig・Cab IR・WAV・FIR・Gate・EQ・Mix・ゲイン補正の波形・履歴・数値回帰。NAM 単体の互換性比較は対象外。
---

## 期待する音の変化を試験にする

[chain.go](../../../internal/dsp/chain.go) と [設計書](../../../docs/architecture.md) の「直列 Rig」「Gate、EQ、音量補正」から変更段の前後だけ確認。まず変更前に失敗する最小の合成入力を選び、期待値と許容誤差の根拠を決める。測定値に合わせて上限を広げない。

- **IR**：[TestFIR・TestWave](../../../internal/dsp/ir_test.go)。単位インパルスと無音でタップ列・遅延・末尾の消失を確認する。WAV 読込なら長さの境界、パディング、非有限値、形式・レート違いの拒否を追う。
- **Gate・EQ**：[TestGateEnvelope・TestEQResponse](../../../internal/dsp/effects_test.go)。開閉をまたぐ段階入力でヒステリシス・保持・減衰を、既知の正弦波で過渡後の入出力 RMS 比を dB で比較。更新中は有限性、並行編集なら TestConcurrentEffects を race 付きで確認。
- **段の順序と補正**：同ファイルの TestRigMixAndPosition・TestCorrection。PRE / POST の差は非線形段で確認。Mix 0・中間・1 を比較し、0 でも段の出力ゲインは掛かる点と、段 bypass なら段全体を素通しする点を区別。入力校正と送出校正の符号、送出校正と正規化の排他、欠落値を確認。
- **履歴**：同じ初期状態・固定設定で、一括と端数入り分割を独立インスタンスで比較。制御変更は同じ標本位置にそろえる。段 bypass で FIR・EQ の残音は破棄し NAM は無音で進める。全体の DRY と混同しない。[TestRigBypassDoesNotReplayDelayedAudio・TestRigRoute](../../../internal/audio/rig_test.go) で復帰時と故障時の出力も見る。

反復は `CGO_ENABLED=0 go test -count=1 ./internal/dsp ./internal/audio` から対象を絞る。[検証区分](../../../AGENTS.md#検証)に従い、入力・分割・最大誤差や応答・未確認の聴感を区別する。
