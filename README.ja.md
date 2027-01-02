# FretTTY

[English](README.md) · 日本語

**FretTTY は、Linux 向けの実験的なギターアンプシミュレーターです。** Neural Amp Modeler（NAM）のキャプチャーを使い、ターミナルでギターを鳴らしながら、ペダル・アンプ・キャビネットなどを組み合わせた音色設定（Rig）を作れます。演奏用の NAM やキャビネット用のインパルス応答（IR）は同梱していません。無音デモと、エフェクトを掛けないギター入力の確認には、どちらも不要です。

[無音デモ](#無音デモ) · [インストール](#インストール) · [ギターを鳴らす](#ギターを鳴らす) · [起動方法と操作の早見表](docs/guide-ja.md) · [機能別ガイド](#機能別ガイド) · [困ったとき](#困ったとき)

![FretTTY の無音デモ。Sunset Crunch のペダル、アンプ、キャビネット、ゲートと EQ、入出力メーター、ショートカットを表示](docs/images/amp-demo.png)

*112 列 × 28 行の端末で表示した Amp 画面です。角括弧内の数字で各段のオン・オフを切り替えます。現在の無音デモでは `6` で Gold Drive をバイパスし、もう一度押すと元に戻ります。`5` は Treble の調整に使います。*

## 無音デモ

GNU Make、[Go 1.27.5 以降](go.mod)、対話型ターミナルが必要です。リポジトリのルートで実行します。初回のビルドでは Go モジュールを取得することがあります。

```sh
make demo
```

合成入力を使うため、オーディオデバイスを開かず、音は鳴りません。起動時はミュート状態です。`u` を押すと画像のように POST（出力）メーターが動きます。端末サイズは 2 列表示なら 100×28 以上、1 列表示なら 80×24 を推奨します。最小サイズは 38×10 です。

| デモで試せる操作 | 初期設定のキー |
|---|---|
| デモ用の音色を選ぶ | `o` → ↑/↓ → Enter |
| [ディレイ・コンプレッサー・コーラスを試す](#fx-を試す) | F5 で切り替え、先頭行で → がオン、← がオフ |
| アンプごとに[高域の輪郭と低域の厚み](docs/amp.md#presence-and-resonance)を調整する | Shift+P で Presence、Shift+R で Resonance を選び、←/→ で 1 dB ずつ調整 |
| [アンプの GAIN](docs/amp.md#amp-gain) を調整する | `2` で選択し、←/→ で調整。Enter で音量補正を切り替え、`a` で [Gain A/B](docs/amp.md#gain-ab) を比較 |
| 入力ゲインを −3 dB にする | `m` でミュート → ↑ で INPUT を選択 → `=` → `-3` を入力 → Enter |
| Amp と[演奏画面（Play）](docs/playing.md#levels-and-play-view)を切り替える | F12 |
| 操作方法を調べる | Amp／Play で Ctrl+K を押してコマンド検索、`?` でヘルプ、F1 または `:` で移動先の一覧 |
| [表示設定とショートカット](docs/amp.md#display-and-shortcut-preferences)を変更する | Ctrl+G で開き、`s` で保存、Esc でキャンセル |
| 終了する | `q`。未保存の変更がある場合は確認画面で選択 |

文字入力やキーの割り当てはミュート中に行います。実機で録音中にミュートすると録音が止まります。[無音デモで作った Rig](docs/demo.md) は終了時に消えます。保存した表示設定とショートカットは次回の起動時にも適用されます。

手元のファイルを使う場合は、対応する画面で Ctrl+F を押すと [My Tones の検索](docs/models.md#find-a-sound)が開きます。Enter で検索を確定すると、音色を読み込まずに一覧に戻ります。一覧では `f` でお気に入りを切り替え、`s` で表示順や絞り込みを変更できます。`--library`、`--diagnostics`、`--oversample` を付けずに起動し、モデルまたは Rig を読み込んだ通常の Amp では、`s` または Ctrl+S で Rig の保存画面が開きます。

### FX を試す

無音デモの起動直後は、**Sunset Crunch** の Amp 画面で次の操作を試せます。音は鳴らず、FX を変えてもメーターにはエフェクトを通す前の合成信号が表示されます。

1. **F5** で **Digital Delay** を開き、先頭行で **→** を押して **Delay ON** にします。**←** でオフに戻せます。
2. **↓** を2回押して **Time** を選び、**← / →** で音が繰り返されるまでの時間を調整します。ミュート中に `=` を押すと入力範囲（1〜1500 ms）と現在値が表示されます。`400` → Enter で 400 ms に設定できます。**Feedback** で繰り返しの量、**Mix** で原音に混ぜる割合を調整します。
3. **F5** を押すたびに **Compressor**（音量差を抑える）→ **Chorus**（音に広がりを加える）→ **Drive**（歪みを加える）→ **Tremolo**（音量を周期的に変える）→ **Digital Delay** の順に切り替わります。**Shift+F5** で逆順に進み、**1〜5** で目的の FX を直接選べます。各画面の先頭行で個別にオンにできます。
4. **Esc** で Amp に戻り、**Shift+S** → 名前を入力 → Enter でコピーを保存します。`o` → End → Enter で呼び出せます。デモで保存した音色は終了時に消えます。

実機でも Rig または単体 NAM を読み込んだ Amp から同じ手順で調整できます。**FX 画面を開くと録音が停止します。** 単体 NAM から初めて Rig を保存するときは `s` を使います。[各項目の設定範囲とテンポ同期](docs/amp.md#digital-delay-compressor-and-chorus)

## インストール

Linux に GNU Make と Go 1.27.5 以降を用意し、リポジトリのルートで目的に合ったコマンドを一つ実行します。実機で音を出すビルドには C コンパイラが必要です。

| コマンド | 用途 |
|---|---|
| `make install-go` | Go 版の NAM エンジンで実機のギターを鳴らす。最初に試すならこちら。 |
| `make install` | [A2 SIMD の準備](docs/bench.md#a2-simd-setup)を済ませてから実行。固定したエンジンを検証し、Go にフォールバックできる実機用ビルドと `fretty.LICENSE`、`fretty.NOTICE` を配置する。 |
| `make install-offline` | 無音デモ、音色の検証や AI 連携などをオフライン用ビルドで使う。C コンパイラは不要。 |

既定のインストール先は `~/.local/bin/fretty` です。既存バイナリを置き換えますが、設定やライブラリは変更せず、sudo も不要です。別の場所に置く場合は `PREFIX=/絶対パス` または `BINDIR=/絶対パス`、パッケージング時は `DESTDIR=/絶対パス` を指定できます。

以下の例は `~/.local/bin` が `PATH` に入っている前提です。インストールせずに使う場合は、実機用なら `make build-audio`、オフライン用なら `make build` を実行し、`fretty` を `./bin/fretty` に読み替えてください。どちらも同じ出力先に書きます。

`fretty version` でビルドに含まれる NAM エンジンを確認できます。AVX2 対応の amd64 環境では、Go 版と A2 版のどちらでも、対応する固定幅モデルに [WaveNet AVX2](docs/architecture.md#wavenet-inference) を自動で使います。個別モデルは `fretty model check --file PATH.nam`、演奏中は **MODEL** 行で確認します。複数の方式が混在する場合は **Mixed** と表示されます。

## ギターを鳴らす

PulseAudio または PipeWire の PulseAudio 互換機能が必要です。最初は **BYPASS** のまま、エフェクトを通さないギター音が出るかを確認します。

### 初回設定とデバイスの変更

```sh
fretty config setup
```

初回も機器の変更も同じコマンドです。JSON 対応の `pactl`（PulseAudio 16 以降）で接続中の機器を探します。システムの既定デバイスは変更せず、音も再生しません。

1. **Audio input**（入力）、**Input channel**（チャンネル）、**Stereo output**（ステレオ出力）を順に選びます。**↑ / ↓** で番号を選ぶか、番号を直接入力し、**Enter** で確定します。**[current]** をそのまま使うには **Enter** だけを押します。**Channel 1** は設定ファイルの `input_channel = 0` です。
2. **Review & save** で機器と保存先を確認し、**Enter** で保存します。**b** → **Enter** で選び直し、**Esc** または **Ctrl+C** で中止できます。

初回は 48 kHz・128 フレームの BYPASS 設定を作成します。再設定ではユーザーの `config.toml` の入出力名と入力チャンネルだけを変更し、モデル、補正値、コメントなどは残します。入力を変更した場合は、設定済みの `auto_nam_dbu` が新しい入力とゲインに合うか確認してください。システム設定やシンボリックリンクは更新しません。

`pactl` の JSON 出力が使えないときは[手動設定](#手動設定)を使ってください。

### 演奏を始める

1. **機器側の音量を下げてから**ギター入力とスピーカーまたはヘッドフォンの接続を確認します。オーディオインターフェースの **DIRECT MONITOR** と **LOOPBACK** はオフにしてください。
2. `fretty tui` を実行し、**Muted** と無音を確認します。弱く弾いて **PRE**（入力）メーターを確認し、クリップする場合はインターフェース側の入力ゲインを下げます。
3. **u** でミュートを解除します。接続やウィンドウを変える前に **m** でミュートし、実際に音が止まったことを確認してください。ウィンドウを切り替えるだけではギター音が止まらないことがあります。**q** で終了します。**Unsaved changes** が表示されたら、実機の Amp では **s** で保存してから続行、**d** で破棄、**Esc** でキャンセルできます。Library の編集中はドラフトの確認が別に出る場合があります。

NAM を試すには **m** → **o** で **Tones** を開き、↑/↓ でキャプチャーを選ぶか、**Open local .nam…** で手元の .nam ファイルを指定します。**Enter** で読み込んだ後、無音と PRE をもう一度確認してから **u** を押します。試奏するだけなら Rig の保存は不要です。[NAM の選び方・入手・管理](docs/models.md)

### 手動設定

```sh
fretty config init
pactl list sources
pactl list sinks
```

`init` が表示する設定ファイルを編集します。[TOML の例](internal/config/example.toml)の `YOUR_INPUT` をギター入力の source の **Name**、`YOUR_OUTPUT` をステレオ出力の sink の **Name** に置き換えます。入力には monitor ではなく物理入力を使ってください。チャンネル番号は 0 始まりです。BYPASS から始める場合は `model_file` を空にします。

`fretty config validate --playback` でファイル形式、入出力機器名の指定、入力チャンネル番号の範囲を確認できます。機器の接続や実際のチャンネル数、ストリーム形式、モデル、音の確認は行いません。`--playback` を省くと、オフライン用の未設定テンプレートも形式チェックできます。

### 設定ファイルと音色の置き場所

- `setup`／`init` の保存先は `$XDG_CONFIG_HOME/fretty/config.toml`。変数が未設定・空・相対パスの場合は `~/.config/fretty/config.toml` です。ユーザー設定がなければ `$XDG_CONFIG_DIRS`（既定 `/etc/xdg`）の絶対パスを順番に調べ、最初のファイルだけを読み込みます。
- `fretty config paths` で読み込み元と実際の検索先を表示できます。明示する場合は `fretty tui --file PATH` または `fretty config validate --playback --file PATH`。TOML と[従来の JSON](examples/config.json)に対応しています。
- `model_dir`、`ir_dir`、`preset_dir`、`rig_dir` は TOML の `[audio]` より上で指定します。相対ディレクトリは設定ファイルを置いた場所が基準です。相対指定の `model_file` は `model_dir` があればそこが基準になり、なければ設定ファイルの場所です。設定内で `~` や環境変数は展開しません。

### 実機入力の音を調整する

- `[audio]` の `room_percent = 8` は、ギターに短いステレオの部屋鳴りを足す設定例です（0〜100、既定 0）。モデルなしの入力にも掛かり、グローバルバイパスや Tuner ではフェードアウトします。クリックとドラムには掛かりません。
- `auto_nam_dbu` は、現在のインターフェースゲインでデジタルのフルスケールに達するアナログ入力レベルを **dBu** で実測した場合だけ設定します（−40〜+40）。PRE のピーク値（dBFS）では代用できません。先頭の NAM ステージの IN を 0 dB から変えると自動補正より手動値が優先されます。0 dB に戻すと再び補正が掛かるため、切り替えはミュート中に行ってください。[適用条件](docs/architecture.md#live-guitar-processing)
- 保存済みの Rig では `fretty tui --rig NAME.json --oversample auto` で、演奏前に 4×、処理予算を超えたら 2×を試し、どちらも通らなければ既定の 1×になります。`--oversample 2` や `--oversample 4` で指定することもでき、採用された場合はいずれも直列の NAM 1 段につき 1 ms の DSP 遅延が加わります。実際に選ばれた倍率と方式は **MODEL** に表示され、同じ Rig の演奏中には変わりません。[オーバーサンプリングの仕様](docs/architecture.md#nam-oversampling)

## 機能別ガイド

[日本語の早見表](docs/guide-ja.md)で、目的に合う起動方法と画面ごとのキーを確認できます。CLI の引数の順番は `fretty help tui`、個別の操作は `fretty help rig compare` のように調べられます。[コマンド一覧（英語）](docs/commands.md)

| やりたいこと | 操作・ガイド |
|---|---|
| チューニングを確認する、半音・全音下げで弾く | **t** で [Tuner](docs/playing.md#tuner)。ミュート中も調弦できます。ほかの弦を止めて1本だけ鳴らし、±3セント以内で160ミリ秒以上安定すると **◆ OK** が表示されます。80列×22行以上で音名と調整方向を拡大表示します（表示密度が compact の場合を除く）。**F6** で調弦セットを切り替え、**d** で6弦だけを D2 に固定します。対応する NAM／Rig を読み込んだ Amp または Play では **j** で Tone Down（半音下げ、全音下げ、オフ）。無音デモやバイパス、有効な独自ピッチ設定では使えません。[演奏ガイド](docs/playing.md) |
| ディレイ・コンプレッサー・コーラス・ドライブ・トレモロを使う | Rig または単体 NAM の Amp 画面で **F5**。[FX の操作手順](#fx-を試す) |
| クリックやドラムに合わせて弾く | **F10** の **Rhythm** で **← / →** は16種類のパターン、**j / l** は生ドラムの録音を使った5種類の音色を選択。18行以上の画面で4/4を選ぶと楽器ごとの打点と再生位置を表示。[クリックとドラム](docs/playing.md#click) |
| 手元の WAV に合わせて練習する | 実機入力の Amp／Play で **Ctrl+P** を押し、**o** で WAV を開きます。**u** でミュート解除、**Space** で再生・一時停止。**a** で開始点を決め、Space で再開して **b** で終点を決め、もう一度 Space で反復します。**−** で速度を100%未満に下げ、**g** で周回ごとの加速幅を選び、Space で再開します。[練習モード](docs/practice.md) |
| 練習区間を保存する | ループを設定して **m** でミュートし、**1〜3** の空き枠で名前を入力して Enter、**s** で保存。**t** で目標速度、**h** でカウントインの拍子を変更。[練習ガイド](docs/practice.md) |
| 演奏中に音色や曲を切り替える | [実機入力の Rig と Library](docs/rig.md#files-and-playback) で **F6** を押すと [Show](docs/performance.md) が開きます。Amp／Play で **F7〜F9** はシーン A〜C、**Ctrl+←/→** は前後の曲を呼び出します。 |
| Show を点検・移行する | `fretty show check --all` で未使用のシーンや Rig スロットも点検。移行先では [Show とスロットを別々に復元](docs/performance.md#transfer-a-show)します。 |
| 練習を録音・再生する | 対応する実機入力の Amp でミュート解除後に **v** で録音、もう一度 **v** で停止。通常録音はリズム込みのステレオ出力で最長10分です。**Alt+V** で開始すると、ステレオ出力と加工前のモノラル入力（DI）を別々のファイルに最長30秒間同時録音できます。`fretty recording list` で一覧表示。[録音と再生](docs/playing.md#recording) |
| ゲインや EQ を調整して保存する | [Amp の操作](docs/amp.md)・[今の音を Rig として保存](docs/amp.md#save-the-current-amp-sound-as-a-rig) |
| 手持ちのギターに合わせて音を作る | [ギターの登録と MCP の設定](docs/opencode-ja.md#自分のギターを登録する)・`fretty guitar set "ストラト"` |
| 音色の好みを記録する | [Personal Tone Profile](docs/opencode-ja.md#音色の好みを活かす)・音量を合わせた Blind A/B で **f** → **y**。`fretty profile show` で傾向を確認 |
| 同じ演奏で音色を聴き比べる | **Shift+V** で加工前のギターを最大30秒録音し、**v** で停止。`fretty recording compare` で録音と Rig を選びます。[オフライン測定からブラインド試聴まで](docs/guide-ja.md#同じ演奏で音色を比べる) |
| 目標音色に近づける | [Tone Matching](docs/opencode-ja.md#目標の音色に近づける) で EQ と Gain を提案。[参照 WAV](docs/opencode-ja.md#参照-wav-に近づける) も使えます。 |
| 似た音の NAM を探す | オフラインまたはミュート中の [Library で F9](docs/rig.md#find-similar-nams) → Tab で目標を変更 → Enter で候補に移動。音色は切り替わりません。 |
| Rig を整理する、フットスイッチで切り替える | [Rig Library](docs/rig.md)・[シーンとセットリスト](docs/performance.md)・[MIDI Learn](docs/midi.md) |
| 自分の演奏で AI に相談する | [DI を選んでアンプと設定を比較](docs/opencode-ja.md#自分の演奏でアンプと設定を相談する) |
| AI と音を探す・比較する | [AI と MCP](docs/tone.md)・[アンプ本体との違い](docs/opencode-ja.md#アンプ本体との違い)・[OpenCode 日本語ガイド](docs/opencode-ja.md) |
| 不具合や性能を調べる | [診断・ベンチマーク](docs/bench.md)・[設計](docs/architecture.md)・[開発への参加](CONTRIBUTING.md) |

`fretty doctor` で音声機器を開かずにビルド、設定、素材の場所、録音先を確認できます。機器の接続や実際の書き込みは確認しません。

AI 連携は任意です。既定の MCP ツールは読み取り専用で、音を出したり、モデルをダウンロードしたりしません。MCP ホストにはモデルのメタデータが渡ることがあります。演奏・保存とは区別して使ってください。

### シーンとゲインの保存

設定済みなら `fretty tui --library`、設定前なら素材のフォルダーを指定した `fretty tui --library ./tones` でオフライン編集できます。[実機の確認](#演奏を始める)を済ませて `fretty tui --rig NAME.json --library` で起動すると、Library 画面を閉じた状態で Show と録音が使えます。MIDI は任意です。

- **シーンを保存する**には、スキャン済みの Rig で **m** を押してミュートし、**F6** → ↑/↓ → **s** で名前を入力して Enter を押します。Esc で Show を閉じます。シーンのゲインは呼び出し時に選んでいる側に反映され、EQ やエフェクトは両側で共有します。例えば Gain B を選んで **F7** でシーン A を呼び出しても、Gain A の値は残ります。同じ Rig でシーンを切り替えると、曲送りでも確認なしで現在の音が変わるので、残したい音は先に保存してください。
- **両方のゲインを残す**には、**i** で Library を開き、**s** で別名保存します。保存した Rig を選んで Enter で読み込み、**p** で適用します。適用だけではファイルに保存されません。[曲を切り替えられないとき](docs/performance.md#when-a-song-switch-stops)も参照してください。
- **別のマシンへ移す**ときは、`fretty show backup --out show.json` で書き出します。移行先には [Rig と素材](docs/rig.md#move-rigs-to-another-machine)を用意し、スキャン対象フォルダーからの Rig の相対パスを揃えます。`fretty show restore --file show.json --check` で差分を確認してから[復元](docs/performance.md#on-the-destination-machine)してください。

新しい Show／スロットのバックアップは v2 です。旧版の v1 も復元できますが、選択していない側のアンプ GAIN と音量補正は照合できません。

### 録音の保存先

**Alt+V** で加工前の DI とステレオ出力を同時に最大30秒録音し、**v** で停止します。保存先は `$XDG_DATA_HOME/fretty/recordings`（既定は `~/.local/share/fretty/recordings`）です。保存先が起動時の作業ディレクトリや素材フォルダーの中にあると録音できないため、既定の保存先を使う場合はホームディレクトリから起動せず、別のフォルダーから起動してください。

## 困ったとき

- **PRE が反応しない／クリップする**：ケーブル・入力名・チャンネルを確認します。クリップはインターフェース側のゲインを下げてから再確認してください。
- **POST がクリップする**：FretTTY の OUTPUT や各段のレベルを下げます。ドラムを併用している場合は、Rhythm 側の音量も確認してください。
- **音が出ない**：実機用ビルドか、ミュートされていないか、ステレオ出力先と機器側の音量が正しいかを確認。機器をつなぎ直した後は出力の **Name** を見直してください。
- **PipeWire で音が途切れる**：同じ設定で `fretty tui --block-frames 256` を一度比較してください。これは設定ファイルを書き換えず、オーディオサーバーが実際に使うブロック長は指定値と異なる場合があります。[実機テストの記録](docs/tui-meter-device-test.md)
- **実機で確認した構成**：ZOOM AMS-22 の左入力から Realtek ALC289 のステレオ出力への接続で、[ドライ入力](docs/pr1-5-device-test.md)と [NAM](docs/nam-device-test.md)を確認しています。他の機材での動作を保証するものではありません。

ソースコードは [Apache-2.0](LICENSE) です。NAM・IR・外部のテスト素材には個別の利用条件があります。FretTTY と外部サービスの提携や、素材の再配布権を示すものではありません。
