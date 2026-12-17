---
name: amp-audio-diagnostics
description: 音切れ・XRUN・診断 JSON の比較・callback 負荷・Gapless の処理予算。静的な画面変更や波形だけの検証は対象外。
---

## まず既存の証拠を選ぶ

- **診断がある**：[保存した診断の比較](../../../README.md#保存した診断の比較)に従い、指定された 2 件以上を `diagnostics compare` でオフライン比較。v1（bypass / nam）と v2（rig）は比較可能。入力不備や欠測を 0 としない。機材名・個人パス・素材を報告に載せない。
- **処理負荷を測る**：下の合成入力で、同じホスト・Go 版・ブロック長・構成・反復条件の前後を比べる。race 実行は時間比較に使わない。
- **実機が必要**：[実機手順](../../../README.md#設定と実機試験)の「音切れの比較」を参照。毎回の明示許可がなければ計画まで。通常の希望値と比較用の条件を混同しない。経路・入力ゲイン・演奏を固定し一条件ずつ変更。解除区間のノード別 pw-top ERR（XRUN と他のエラーの累計）の差分と聴感を別記。
- **ライブラリ交換**：[切替の診断](../../../README.md#切替の診断)は v4 専用。固定経路の v1〜v3 用の比較表とは分け、事前判定・実際の切替負荷・再起動の成否を区別する。

## 診断の読み方

[記録](../../../internal/audio/diagnostics_linux.go) と [比較](../../../internal/diagnostics/compare.go) を分ける。希望 frames・実効入出力 period・観測 frames を区別。Go p99 はミュート中を含む正常ブロックの概算。Go の処理超過と開始間隔の超過は別で、どちらも XRUN 件数や往復遅延ではない。b / t の経路別には分けられず、履歴の欠落時は該当区間を断定しない。

比較表示だけなら TestCompare。書式・互換性変更は TestCompare と Linux+cgo の TestDiagnosticsCompare 系で実際の書出しと読取りを往復。記録側の変更では往復に加え TestDiagnosticsClock・TestDiagnosticsAllocs も選ぶ。

## 測るものに合わせる

[設計書](../../../docs/architecture.md) の「拡張 PR 5」「拡張 PR 5b」のコマンドは別目的。

- 通常経路：`CGO_ENABLED=0 go test -v -count=1 -run '^Test(NAM|Rig|RigEffects)Budget$' ./internal/audio`。最長 IR も必要な場合のみ `FRETTY_LONG_BUDGET=1`。BenchmarkSwitch は手動 bypass。
- BenchmarkSwitchGapless は合成の単一・二重処理。p99・最大・周期超過・allocs/op を別々に報告。平均や中央値だけで判断せず、実モデルには外挿しない。
- BenchmarkTransitionAdmission は本番の事前判定を合成 Rig で通した許可回数。callback 単価ではない。負荷依存の数値を CI 合否にせず、境界は TestTransitionBudget で確認。

[検証区分](../../../AGENTS.md#検証)に従う。0 allocs/op・Null 合格でも実機での音切れ防止やドライバ込みの処理時間は保証できない。
