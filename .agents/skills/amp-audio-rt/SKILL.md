---
name: amp-audio-rt
description: Use when changing audio callbacks, DSP buffering, mute, stream lifecycle, or real-time performance.
---
docs/architecture.md の音声契約を読み、入出力バッファの所有者・寿命、起動/停止の順序を示す。合成音でバイパス、ミュート、端数フレーム、異常値、停止中の競合を確認。コールバックで初期化、メモリ確保、ロック、チャネル待ち、I/O・ログ・TUI更新をしない。起動はミュートで、RT外で事前確保する。DSPのallocs/op、race、実機の処理時間と音切れは別々に測る。0 allocだけでドライバ経路のリアルタイム性を保証しない。必要な検証がない場合は未実装・未測定と記す。
