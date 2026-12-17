# fretty

Linux 向けの個人用ギターアンプです。ZOOM AMS-22 のギター入力を PC 内蔵スピーカーの左右に送り、[バイパス](docs/pr1-5-device-test.md)と [Princeton Deluxe による NAM 再生](docs/nam-device-test.md)の両方で、ギター音と再ミュートによる消音を確認しました。[TUI の実機試験](docs/tui-device-test.md)では入出力ゲインを操作し、左右の信号の一致と、スピーカーでの音量変化・消音を確認しました。

## 無音で TUI を試す

Linux、Go 1.27.5 以上、make、38 列 × 10 行以上の対話端末があれば、クローン直後にリポジトリ直下で実行できます。初回は Go の依存モジュール取得が必要です。

```sh
make demo
```

従来の `make demo-silent` も同じ動作です。音ありの自動演奏は [`make demo-riff`](#marshall-jcm800-で-tui-を試す) に移しました。通常版のビルド後は `./bin/fretty tui --demo` でも起動できます。機材設定や NAM は不要です。音声デバイスを開かず、合成入力をバイパス処理して表示します。

1. 起動時は MUTED で PRE だけが動きます。`u` で DEMO に切り替えると POST も動きます。音は出ません。
2. `Tab` または ↑↓ で INPUT / OUTPUT を選び、←→ で 1 dB ずつ調整します。片方を +12 dB にすると POST に CLIP が点灯します。
3. `0` で選択中のゲインを戻し、`r` で最大値と CLIP を消去します。`m` で再ミュートし、`q` で終了します。

## 初回のローカル確認

Linux、Go 1.27.5 以上、make が必要です。リポジトリ直下で実行します。Go が古い場合は 1.27.5 以上を用意してから続けてください。初回の依存取得には Go モジュールへのアクセスが必要です。通常版のビルドは cgo 無効で、音声デバイスを開けません。

```sh
export GOWORK=off GOTOOLCHAIN=local
go version
make check
make build
./bin/fretty help
./bin/fretty version
go run ./cmd/fretty config validate --file examples/config.json
```

成功すると「設定の形式を確認。機材・モデルは未検証」と表示します。終了コードは成功が 0、読込・形式・値のエラーが 1、コマンド・引数の誤りが 2 です。エラーは標準エラーに出ます。引数なしと `--help` でもヘルプを表示します。

## Marshall JCM800 で TUI を試す

Linux + cgo の音声対応デモです。**どちらも実機の出力を開きます。** [設定と実機試験](#設定と実機試験)の手順で、Realtek ALC289 の出力端子と小音量を確認してください。ギターを接続する場合は AMS-22 の DIRECT MONITOR と LOOPBACK を OFF にし、入力ゲインを下げて始めます。

| コマンド | 入力 |
|---|---|
| `make demo-riff` | 合成した 4 秒のリフを繰り返し再生。録音デバイスは開きません。 |
| `make demo-guitar` | AMS-22 のギター入力（左 ch 0）。自動演奏はありません。 |

[自動演奏](presets/demo-riff.json)の OUTPUT は +7 dB、[ギター入力](presets/demo.json)は 0 dB です。ギターは ↓ で OUTPUT を選び、→ で +12 dB まで上げられます。どちらも INPUT 0 dB、MUTED で起動します。消音を確認してから `u` で再生、`m` で消音、`q` で終了します。再生中に `b` を押すと同じフレーズのまま NAM と BYPASS（原音）を聴き比べられます。プリセットの自動演奏（`--preset PATH --riff`）では BYPASS 側だけを +7.4 dB 補正し、初期設定の JCM800 で 4 秒間の平均的な聴感音量をそろえています。固定補正のため、INPUT やモデルを変更すると音量差が出ることがあります。`make demo-guitar` には補正をかけません。入力を切り替えるときは終了してもう一方を起動します。

`make demo-guitar` は `--block-frames 128` で機材設定の希望値を今回の起動だけ上書きします。48 kHz で 1 ブロックは約 2.67 ms です。実際の入出力 period と往復遅延は環境によって変わります。直接 `tui` を実行する場合は `--preset` の後、`--diagnostics` の前に指定できます。省略時は機材設定の値を使います。

両方とも `model_file` が空の `config.local.json` と、下記のモデルが必要です。起動時の自動取得はありません。

- [Marshall JCM800 SC 20 Full Rig](https://www.tone3000.com/tones/29891)（axlthunder、Amp + Cab、A1 Legacy の A1-Standard）を `models.local/jcm800-sc20.nam` に置きます。
- SHA256 は `775258cfbc5d790073ce1a42fbd675537700494d063644e0b5ee28c86722c36f` です。
- [配布ページの T3K ライセンス](https://www.tone3000.com/tones/marshall-jcm800-sc-20-full-rig-29891)ではソフトウェアでの利用と生成音の公開が可能です。作者の許可なくモデル本体をアップロード・再公開・再配布できません。モデルは Git 管理外です。クローン時の同梱やデモ起動時の自動取得は行いません。別の NAM を使う場合は[ローカルライブラリ](#ローカルライブラリ)に置き、個々のモデルの利用条件を確認してください。

## NAM の 2 倍オーバーサンプリング

既定は 1 倍です。実入力の `tui` と `nam` で、その起動だけ `--oversample 2` を指定できます。`--preset`、`--rig`、`--library`、`--midi` を使う場合はその後、`--block-frames` と `--diagnostics` の前に置きます。リフ再生・比較は対象外です。次の例は実機を開くので、[設定と実機試験](#設定と実機試験)の手順に従ってください。

```sh
./bin/fretty tui --file config.local.json --preset presets/demo.json --oversample 2 --block-frames 128
```

起動時と Rig の交換準備中に、合成入力で処理時間を測ります。準備に数秒かかることがあります。予算に収まれば画面に `NAM 2x` と表示し、NAM 1 段につき 1 ms の遅延が加わります。左右の段数が異なる場合は長い側にそろえます。予算超過・未評価では 1 倍で動作します。

ライブラリの Gapless 切替は追加遅延が一致し、新旧同時処理も予算内の場合に限ります。条件を満たさない場合は停止式で交換し、ミュート状態で再開します。[処理予算と遅延補正の詳細](docs/architecture.md#nam-2x)

## 同じリフで 2 つの NAM を聴き比べる

Linux + cgo 版の再生専用モードです。**実機の出力を開きます。** [設定と実機試験](#設定と実機試験)に沿って、出力端子と小音量を確認してください。録音デバイスは開きません。

```sh
bin/fretty tui --file config.local.json --riff --compare first.nam second.nam
```

`model_file` が空の機材設定と、手元にある 48 kHz の NAM ファイル 2 つを指定します。両方に同じ 4 秒の合成リフを通してから、ミュートで起動します。モデルによっては準備に時間がかかります。Ctrl+C で中止できます。

| 操作 | 動作 |
|---|---|
| `u` | ミュートを解除し、選択中のモデルで先頭からループ再生 |
| `c` | 再生位置を保ってモデル 1 / 2 を切替。消音中は選択のみ |
| `m` | 消音。`m` → `c` → `u` で別のモデルを先頭から試聴 |
| ← / → | 両モデル共通の OUTPUT を 1 dB ずつ変更。初期値は −18 dB |
| `r` / `q` | ピーク消去 / 終了 |

INPUT は 0 dB 固定です。両モデルの音量差を保ち、どちらかがフルスケールを超える場合だけ共通の減衰量（TRIM）を適用します。聴感音量には差があるので、小音量から始めてください。MIX は切替後の共通出力ゲイン適用前、POST は適用後のピークです。ゲイン A/B（`a`）や原音バイパス（`b`）は比較画面では使いません。

## NAM の事前チェック

通常版（`CGO_ENABLED=0`）でも、手元の NAM を再生前に確認できます。音声デバイス、ネットワーク、外部の公式 Core は使いません。

```sh
./bin/fretty model check --file internal/nam/testdata/synthetic.nam
```

`--file` にモデル自体のパスを指定します。事前チェックと再生のどちらも、信頼できるローカルの通常ファイルを **最大 16 MiB** まで読み込みます。モデルに 48 kHz の明示が必要で、実効レートも 48 kHz、入出力とも mono が条件です。読込失敗時にバイパスへ切り替わることはありません。`config validate` は従来どおり設定だけを検証し、モデルを開きません。

事前チェック専用のインスタンスに 48 kHz の合成正弦波を 256、256、17 フレームに分けて入力します。出力がすべて有限なら、モデル名（未設定なら「不明」）、形式、周波数と成功結果を表示します。読込や推論に失敗すると標準エラーに理由を出し、終了コード 1 を返します。音質、公式 Core との同等性、リアルタイム動作は保証しません。

## オフラインでの NAM 波形比較

新しいモデルは原則 [TONE3000](https://www.tone3000.com/) から探し、作者と利用条件を確認します。現在の検証対象は 48 kHz・mono で、ギター用にはキャビネット込み（`amp_cab`）を優先します。以下の公式サンプルと作者配布の Princeton Deluxe は比較結果を再現するため、検証時の配布元とファイルを固定しています。

`make check` で自作 WaveNet の出力を公式 Core の保存済み波形と比較します。Core のインストールや録音は不要です。

公式サンプルも比較する場合は、リポジトリ直下から次を実行します。Git、CMake、Ninja、C++ コンパイラが必要です。Core とサブモジュールの取得後は、Go 依存がキャッシュ済みならオフラインで実行できます。

```sh
work=$(mktemp -d)
git clone --depth 1 --branch v0.6.2 https://github.com/sdatkinson/NeuralAmpModelerCore.git "$work/core"
git -C "$work/core" submodule update --init --depth 1
cmake -S "$work/core" -B "$work/out" -G Ninja -DCMAKE_BUILD_TYPE=RelWithDebInfo \
  -DCMAKE_CXX_FLAGS_RELWITHDEBINFO='-O2 -DNDEBUG -ffp-contract=off' -DNAM_ENABLE_A2_FAST=OFF
cmake --build "$work/out" --target render -j 4
GOPROXY=off make check-nam-core NAM_CORE="$work/core" NAM_RENDER="$work/out/tools/render"
```

`check-nam-core` は一時ディレクトリに毎回両モデルの波形を生成します。保存済み波形は更新しません。[比較条件と実測値](docs/architecture.md#pr-2--オフラインの-nam-比較)を参照してください。

### キャビネット込みの実モデル

上でビルドした Core と、optilude の [Princeton Deluxe - V10 T9 B2](https://github.com/optilude/AmpSim/blob/f73d701c5e0f2fdde344a8e12ed223433725b978/Models/Princeton%20Deluxe/V10%20T9%20B2.nam) を使います。次の取得操作だけネットワークが必要です。同じシェルで、リポジトリ外の作業ディレクトリに保存します。

```sh
curl -fsSL 'https://raw.githubusercontent.com/optilude/AmpSim/f73d701c5e0f2fdde344a8e12ed223433725b978/Models/Princeton%20Deluxe/V10%20T9%20B2.nam' \
  -o "$work/princeton.nam"
GOPROXY=off make check-nam-rig NAM_RENDER="$work/out/tools/render" NAM_RIG="$work/princeton.nam"
```

`NAM_RIG` はこのモデル専用です。SHA256 が異なると Core の実行前に停止します。参照波形は一時ファイルに生成し、テスト終了時に削除します。通常の `make check` と CI は外部モデルを取得せず、この比較をスキップします。

### A2 の Go 版と公式 SIMD 版を比較する

Linux + cgo の任意テストです。音声デバイスを開かず、合成した Lite / Full の重みとリポジトリ内の合成 DI を使います。通常の実行ファイルや CI は公式 SIMD 版を必要としません。

[nam-a2-engine v2.1.0 の固定版](https://github.com/tone-3000/nam-a2-engine/tree/69e58b70d9c1bbc76befe88be1ecf23bf3603db3) の `engines/simd` の C ソース・ヘッダーと、ルートの `VERSION`、`LICENSE`、`NOTICE` を元の配置で用意します。配布モデルや録音は不要です。

```sh
make bench-a2 NAM_A2=/absolute/path/to/nam-a2-engine
```

SHA256 の照合後、`a2bench` タグで出力誤差とブロック境界を検証し、64 / 128 / 256 / 512 フレームの処理時間を測定します。SIMD が利用できない場合は比較を中止します。[測定条件と結果](docs/architecture.md#拡張-pr-5d--a2-推論の比較)を参照してください。

### A2 の公式 SIMD 版を演奏に使う

Linux + cgo の任意ビルドです。上記と同じ固定版ソースを指定します。
通常の `make build` と `make build-audio` は引き続き Go 版を使います。

```sh
make check-a2 NAM_A2=/absolute/path/to/nam-a2-engine
make build-a2 NAM_A2=/absolute/path/to/nam-a2-engine
./bin/fretty-a2 model check --file /absolute/path/to/model.nam --size default
```

`build-a2` は SHA256 照合後に `a2simd` タグを付け、`bin/fretty-a2` と同じ場所に
公式版の LICENSE と NOTICE を出力します。配布時は両方を添えてください。
`model check` は音声デバイスを開かず、選択したサイズの `backend` を表示します。
表示例は `A2 Lite (avx2+fma)`、`A2 Full (avx2+fma)`、`Go` です。
[対応形状](docs/architecture.md#拡張-pr-5e--a2-の実装選択)を確認できないモデルや
SIMD 非対応 CPU では Go 版を使います。読み込みに失敗したモデルはエラーになります。


## 音声対応版の検証とビルド

Linux で cgo と C コンパイラが使える場合は次を実行します。どちらも実機を開きません。`check-audio` は通常の検証に加え、cgo 有効の vet、race テスト、ビルドを行います。malgo の起動・停止テストは Null バックエンド限定です。

```sh
make check-audio
make build-audio
```

両ビルドとも出力先は `./bin/fretty` です。`make build` を再実行すると通常版に戻ります。

## CI

[GitHub Actions](.github/workflows/ci.yml) は `develop`・`main` 向けの PR と両ブランチへの push で動きます。Ubuntu 24.04 上で `go.mod` 指定の Go を使い、上記の `make check-audio` で通常版と音声対応版を検証します。実機での再生や音切れの確認は行いません。

## 合成音での確認

`make check` にはバイパスに加え、自作 WaveNet での入力 1 ch の抽出、NAM 推論、左右出力、ミュートと再開、異常時の消音、停止のテストが含まれます。音声を再生せず、メモリ上で 48 kHz の合成音を処理します。次のコマンドで 256 フレームあたりの処理時間とメモリ確保回数を測定できます。

```sh
CGO_ENABLED=0 go test -run '^$' -bench . -benchmem ./internal/dsp ./internal/audio
```

自作 WaveNet の DSP 単体（`BenchmarkNAM`）と、入力チャンネルの抽出からステレオ出力までの Go 処理（`BenchmarkNAMRoute`）を別々に測定します。キャビネット込みの実モデルの性能はこの値から推定できません。実機での処理時間と音切れの回数は未測定です。

上で取得した Princeton Deluxe のフルサイズでも、合成 DI を使って DSP 単体の平均処理時間を測れます。48 kHz / 256 フレームの周期は約 5.33 ms です。平均値から実機での最悪処理時間や音切れの有無は判断できません。

```sh
GOPROXY=off CGO_ENABLED=0 go test -run '^$' -bench '^BenchmarkFullRig$' -benchmem -count=3 ./internal/nam -args -rig "$work/princeton.nam"
```

## 設定と実機試験

普段の構成は ZOOM AMS-22 の左入力（`input_channel: 0`）から PC 側の Realtek ALC289 へのステレオ出力です。左右の入力は同じ信号だったため加算しません。希望値は 48 kHz / 128 フレームです。PC のヘッドホン端子は未確認です。

**音切れは未解決です。** [メーターの実機試験](docs/tui-meter-device-test.md)では、AMS-22 本体の入力ゲインを下げた後、ミュート中の PRE は最大 −12.1 dBFS で CLIP は点灯しませんでした。再生中には音の途切れとプツプツ音があり、試験時間帯に PipeWire が fretty のアンダーランを記録しました。原因は調査中です。

[設定例](examples/config.json) の YOUR_INPUT と YOUR_OUTPUT は仮の識別子です。検証は指定したファイルだけを読み、デバイスの列挙、モデルの確認、設定の自動保存、ネットワーク通信は行いません。モデルがなくても試せます。[設定仕様と音声契約](docs/architecture.md) に希望値と実測値の扱いを示します。

### 再生せずに機材を確認する

既存の PulseAudio または PipeWire の PulseAudio 互換サーバーと `libpulse.so.0` を使います。次のコマンドは音声を流さず、入出力の情報を表示します。

```sh
pactl list sources
pactl list sinks
```

- ギター入力と再生先のステレオ出力を個別に選び、両方の `Name`、`Sample Specification`、`Channel Map`、`Active Port` を確認します。番号・説明文・モニター入力（`.monitor`）は使いません。PC 内蔵のアナログ出力は、スピーカーとヘッドホンで同じ sink 名を共有する場合があります。再生前に端子を確認してください。
- 各端子がどのチャンネルに対応するかは機材側でも確認します。`input_channel` は source のチャンネルマップ内の 0 始まりの位置です。例えば `front-left,front-right` の場合、左が 0、右が 1 です。
- Git 管理外の `config.local.json` に source 名を `input_device`、sink 名を `output_device` として設定します。`model_file` は空、初回の希望値は 48000 Hz / 128 frames とします。

```sh
cp -n examples/config.json config.local.json
# 機材名と入力チャンネルを編集した後に形式を確認
./bin/fretty config validate --file config.local.json
```

### NAM 用の設定

バイパス用の設定を残し、同じ AMS-22 入力と ALC289 出力を使う NAM 用の設定を別に用意します。以下は設定ファイルの準備だけです。

```sh
cp -n config.local.json config.nam.local.json
# config.nam.local.json の model_file に手元の .nam のパスを指定
./bin/fretty config validate --file config.nam.local.json
```

`model_file` には信頼できる 48 kHz・mono のローカルモデルを指定します。例えば `"model_file": "../models/princeton.nam"` は設定ファイルのディレクトリを基準に解決します。絶対パスも使えます。`~` や環境変数は展開しません。`config validate` はモデルを開きません。

### TUI の起動時プリセット

機材設定と別に、モデルと初期ゲインをまとめた JSON を指定できます。例えば `presets/clean.json` に次の内容を用意します。

```json
{
  "schema_version": 1,
  "name": "Clean",
  "model_file": "amps/clean.nam",
  "input_db": 0,
  "output_db": -6
}
```

5 項目すべてが必須です。上限は 64 KiB、ゲインは −60 〜 +12 dB の整数です。空白だけの名前やモデルパス、重複キー、null、機材やミュートなどの追加項目は使えません。相対パスはプリセットのディレクトリ基準で、この例では `presets/amps/clean.nam` を読みます。絶対パスはそのまま使い、`~` や環境変数は展開しません。機材設定の `model_file` は省略または空文字にします。値があると競合エラーになります。

**実機再生の許可と下記の機材確認後のみ**、`./bin/fretty tui --file config.local.json --preset presets/clean.json` で起動します。診断を併用する場合は末尾に `--diagnostics PATH` を付けます。MODEL 行にはプリセット名とモデル名が表示されます。起動後の変更は保存されません。

### TUI の操作（実機再生の許可後のみ）

音声対応版の `./bin/fretty tui --file config.nam.local.json` は、下記の実機試験と同じ機材を開きます。事前に出力端子、小音量、DIRECT MONITOR と LOOPBACK の OFF を確認します。標準入出力は端末が必要です。`model_file` が空または省略なら BYPASS、指定時は NAM のモデル名（未設定ならファイル名）が表示されます。モデル読込失敗時は終了します。

起動時は必ず **MUTED** です。プリセット指定時はその初期ゲインで、指定しない場合は入力・出力とも 0 dB で始まります。操作に Enter は不要です。

| キー | 操作 |
| --- | --- |
| ↑ / ↓ または Tab | INPUT（NAM の前）と OUTPUT（NAM の後）を選択 |
| ← / → | 選択中のゲインを 1 dB ずつ変更（−60 〜 +12 dB） |
| 0 | 選択中のゲインを 0 dB に戻す |
| a | 同じ NAM のゲイン A/B を切替。両方とも起動値から始まり、矢印・0 は選択中の組だけを編集。チューナー中は切替無効。リピート通知のない端末では短く押す。終了時に破棄 |
| k | 実入力 TUI のミュート解除中に 4/4 メトロノームを開始 / 停止（初期 OFF） |
| [ / ] | テンポを 1 BPM ずつ下げる / 上げる（40〜240 BPM、初期 120） |
| b | NAM と BYPASS を切り替え（モデル読込時のみ、ミュート状態は維持） |
| t | 実入力の TUI でチューナーを開始 / 終了（測定中は生音、b は無効） |
| u / m | ミュート解除 / 消音 |
| r | 入出力の最大ピークと CLIP を消去（ゲインとミュートは維持） |
| q / Esc / Ctrl+C | 消音して終了 |

**チューニング** は `m` で消音してから `t` を押し、1 弦ずつ弾きます。標準の E2・A2・D3・G3・B3・E4 と Drop D の D2 を含む単音を A4 = 440 Hz 基準で測ります。針が中央より左（−）なら低く、右（＋）なら高く、±3 cents 以内で OK と表示します。これは調整の目安で、測定精度の保証ではありません。無音や不確かなときは音名と針が消えます。強い倍音でオクターブを誤る場合があります。和音の各弦は分離できません。

**メトロノーム** は 1 拍目を強調します。クリックは POST に含まれ、負の OUTPUT で小さくなります。正の OUTPUT では増幅しません。消音、フォーカス喪失、画面縮小、チューナー開始で停止します。復帰後はミュートを解除した状態で改めて `k` を押します。チューナー中、行入力、無音デモ、リフでは使えません。

再生中のゲイン変更は現在値から 5 ms かけて dB 単位で滑らかに反映し、ミュート中は即時反映します。NAM の歪み方で音量は変わります。

`TUNER / DRY` で `u` を押すと、現在の INPUT / OUTPUT ゲインで生音が左右から聞こえます。NAM と音量が変わり得るので小音量で確認してください。もう一度 `t` を押すと元の NAM または手動 BYPASS に戻ります。`t` はミュート状態を変えません。リピートを識別できない端末では短く押してください。行入力・`--demo`・`--riff` では利用できません。

38 列 × 10 行未満に縮小した場合と、端末からフォーカス喪失の通知が届いた場合は消音します。復帰後は改めて `u` で解除します。ゲインは保存されません。モデル変更は終了後に設定ファイルを変更して再起動します。

#### ミュートのまま AMS-22 の入力を調整する

1. **MUTED** のまま `r` を押してから、普段の演奏で最も強く弾く部分を試します。`PRE` は選択した入力チャンネルの信号を INPUT ゲインとミュートの前で測ります。
2. `PRE` に **CLIP** が出たら AMS-22 本体の入力ゲインを少し下げ、再び `r` を押して弾きます。最大ピークが 0 dBFS に達せず余裕が残るか確認してください。
3. `POST` は出力ゲインとミュートを適用した後の、左右に送る共通の信号です。ミュート中はバーが無音に戻り、以前のピークと警告は消去するまで残ります。

バーは約 100 ms ごとのピーク（−60 〜 0 dBFS）、数値は起動後または消去後の最大値です。無音は −∞、絶対値が 1 以上のサンプルを検出すると該当する行に **CLIP** が残ります。警告はフルスケールへの到達を示します。アナログ段での歪みの有無や発生箇所は判定できません。

入力段ですでにクリップした信号は INPUT を下げても復元できません。リミッターはないため、増幅時には出力のクリッピングにも注意してください。

### 行入力版の実機試験の手順（再生の許可後のみ）

1. AMS-22 の DIRECT MONITOR と LOOPBACK が OFF であること、PC の出力端子と小音量を確認します。音声対応版（`make build-audio`）で以下のどちらかを実行します。
   - NAM 推論は `./bin/fretty nam --file config.nam.local.json`。モデルの読込・初期化に失敗すると、音声機材を開く前に終了します。バイパスには切り替わりません。
   - バイパスは `./bin/fretty bypass --file config.local.json`。`model_file` は空または省略にします。
2. 起動時はミュートです。NAM の場合はモデルのファイル名も確認します。機材情報と操作案内を標準出力に書き終えるまで解除できません。書き込みが2秒以内に完了しない場合はミュートのまま終了します。表示されるレート、入出力の period、チャンネルを確認します。実際の端子とサーバー上の対応は自動判別できません。
3. 標準入力に `unmute` と入力して Enter で解除し、`mute` で再び無音にします。未知の操作でもミュートします。標準出力が詰まっても停止できるよう、操作ごとの状態表示は行いません。`quit`、EOF、Ctrl+C で終了します。

音声サーバーの既定デバイスやルーティング設定は変更しません。指定した入出力が使えない場合は停止します。

音声バッファのサイズ不整合と NAM 推論の非有限出力はどちらも左右を消音し、最初の異常の種類を標準エラーに表示して終了します。モデルを変える場合は終了後に設定を変更して再起動します。

### 音切れの比較（各回、別途実機再生の許可を得た場合のみ）

`bypass`・`nam`・`tui` の末尾に `--diagnostics PATH` を付けます。例は `./bin/fretty nam --file config.nam.local.json --diagnostics /tmp/nam-256-01.json` です。毎回新しいパスを選びます。機材を開く前に 0600 で排他的に作成し、既存ファイルなら終了します。終了時に端末復元と音声の停止・解放を済ませてから JSON 1 件を書きます。書き出しとクローズは合計 2 秒で待機を打ち切ります。失敗時には空または不完全なファイルが残ることがあります。音声・機材識別子・モデルパスは記録しません。

1. 毎回、AMS-22 の入力 ch 0、DIRECT MONITOR / LOOPBACK 両方 OFF、PC の Realtek ALC289 の同じ出力端子・小音量、ミュート起動と消音を確認します。上の手順でクリップを避けた入力ゲインを固定し、同じフレーズを同じ時間だけ演奏します。NAM は同じモデル、アプリの入出力ゲインは 0 dB に揃えます。
2. 行入力 BYPASS/256 → 行入力 NAM/256 → TUI NAM/256 → TUI NAM/512 の順で比較します。256 と 512 用には希望の `block_frames` だけを変えた別のローカル設定を使います。可能なら最後に最初の条件を再試行します。診断を外して同じ比較を行い、計測の影響も確認します。
3. 別端末の `pw-top` で該当ノードごとにミュート解除直前と再ミュート直後の ERR を控えます。各回の解除区間、入出力 period、Go 処理時間の最大・p99・超過回数、開始間隔の最大・超過回数、ERR の差分、聴感上の途切れの時刻を並べます。診断なしの回は解除時刻を手元で控え、取得できない値は未測定とします。
4. BYPASS でも起きれば経路とスケジューリング、NAM だけならモデル負荷、TUI だけなら描画などの影響から調べます。512 だけで改善しても既定値は変更しません。

#### JSON の読み方

固定 NAM と固定 Rig は version 3、バイパスは従来の version 1 で保存します。version 3 の `nam_oversampling` は起動時に準備した再生経路の記録です。例えば `--oversample 2` が処理予算を超えた場合、次の値になります。

```json
{"requested": 2, "applied": 1, "fallback_reason": "over_budget"}
```

- `requested` は指定倍率（省略時は 1）、`applied` は準備した NAM の適用倍率です。複数の NAM には同じ倍率を適用します。再生中の一時的なバイパスやミュートの時間は区別しません。
- `fallback_reason` は指定どおりなら `none`、2 倍を指定して 1 倍に戻した場合は予算超過なら `over_budget`、未評価なら `unassessed` です。
- NAM を含まない Rig では `applied` は `null`、理由は `no_nam` です。モデル準備の失敗は `first_audio_error.kind` が `model` で、倍率未確定のため `applied` は `null`、フォールバックは行わないため理由は `none` です。

- `started_at` は診断開始の壁時計です。各 `at_ns` はそこからの単調時計による経過 ns です。`mute_changes` の初回と変化点は DSP が使った状態です。`unmute` から次の `mute` まで、末尾は `last_block_end_ns` までを目安にします。変化点は先頭 256 件、超過などの `events` は先頭 1024 件を保存します。各 `*_dropped` が正なら以降の時系列は不完全です。最大値の時刻と最初の音声エラーは別に残ります。
- period の取得不可は `null` です。`callbacks` とフレーム範囲・時間統計はミュート中を含む正常な非ゼロブロックが対象です。0 件なら範囲と時間は 0 です。`go_max_ns` と `go_p99_ns` は Go 側の音声処理区間だけを測ります。p99 は 10 µs 幅のバケット上端を実測最大値で制限し、20.47 ms を超える最終バケットでは最大値を使います。
- `go_over_budget` はそのブロックの実フレーム数 / 48000 秒を超えた回数です。`interval_over_budget` は連続する正常ブロックの開始間隔が前のブロックの同予算を超えた回数です。わずかな揺れでも増えます。これらから XRUN 件数や往復遅延は求められません。

#### 切替の診断

実入力の `tui --file PATH --rig PATH --library DIR` に `--diagnostics PATH` を追加すると、終了時にセッション全体を 1 件の JSON（version 4、mode `library`）に保存します。実機再生には上記の許可と確認が必要です。ライブラリ外の新しいファイルを指定してください。固定経路用の `diagnostics compare` は v1〜v3 専用です。

保存済みの v4 ファイル 1 件を、音声機材を開かずに集計できます。cgo 無効のビルドでも使えます。入力は 1 MiB 以下の通常ファイルです。

```sh
./bin/fretty diagnostics summary session.json
```

先頭に記録できた切替結果の件数と記録上限による欠落数を表示します。ストリームごとに `non_transition` と `transition#N` を比較し、同じ番号の `#N` で要求時刻（セッション開始からの ms）、結果、事前判定、中断理由を確認します。

- `Go_avg_ms`、`Go_p99_ms`、`Go_max_ms` は区間ごとの処理時間です。`Go_over` は処理時間、`gap_over` はブロック開始間隔の周期超過回数です。`gap_max_ms` は最大開始間隔です。標本がない欄は `—` です。
- 再起動を要求したストリームに `restart_ms` と結果を表示します。`started` は次の起動成功、`open_error` は次の起動エラー、`unknown` は成否不明です。次の記録が上限で省略されても、計測済みの時間は表示します。初期準備の失敗は `setup_error` で確認できます。

切替結果（`outcome`）の読み方は次のとおりです。

| 値 | 意味 |
|---|---|
| `gapless` | callback が同じストリーム内で新しい Rig へ切替完了 |
| `fallback` | 発音中の切替要求から停止式へ移行を要求 |
| `stopped` | 最初から停止式を要求。ミュート中の交換や復帰を含む |
| `incomplete` | 取消・差し替え・準備失敗などで適用も再起動要求もなし |

- `preflight` は事前判定です。許可は `admitted`、予算超過は `over_budget`、未評価は `unassessed`、追加遅延の差は `delay_mismatch`。ほかに `bypass`、`inactive`、`probe_error`、判定結果なしの `not_evaluated` があります。許可後の中断は `abort` で短いブロック（`short_block`）、期限超過（`deadline`）、消音（`muted`）、開始前の停止式移行（`not_started`）を区別します。
- 各要求の `transition` は切替処理中のブロック（履歴の準備・完了・中断を含む）、ストリームの `non_transition` はそれ以外（ミュート中も含む）です。`callbacks` が 0 なら測定値はありません。`go_total_ns`、`go_p99_ns`、`go_max_ns`、`go_over_budget` で処理負荷を比較します。開始間隔は後のブロック側で数え、再起動をまたぎません。短いフェードの p99 はほぼ最大値です。
- 時刻はセッション開始からの ns です。`requested_at_ns` は準備要求、`transition.first_start_ns` は切替処理の初回、`fade_start_ns` は混合を出力した最初のブロックの開始、`applied_at_ns` は切替完了ブロックの終了です。
- `restart_requested` が true でも再起動の成功は保証されません。次のストリームの開始に成功した場合、元のストリームの `restart_ns` に停止処理開始から次の起動処理が戻るまでの時間を記録します。再開時はミュートです。聴感上の無音時間や XRUN は別途確認してください。
- 先頭 64 ストリーム、合計 128 要求まで記録します。`streams_dropped` と `switches_dropped` は記録できなかった件数です。

### 保存した診断の比較

行入力 NAM なし/256 → 行入力 NAM あり/256 → TUI NAM あり/256 → TUI NAM あり/512 をそれぞれ独立に起動して保存した後、音声サーバーなしで比較できます。

```sh
./bin/fretty diagnostics compare bypass256.json nam256.json tui256.json tui512.json
```

v1（bypass・nam）、v2（rig）、v3（nam・rig）の通常ファイル（各 1 MiB 以下）を引数順に表示します。req / IN / OUT は希望 frames と入出力の実効 period、frames は観測範囲です。欠測や標本なしの統計は — です。Go の p99・最大・予算超過率はミュート込みの正常 callback が対象です。開始間隔（gap）は有効な区間数が不明なので割合を出しません。超過件数は聴感上の音切れ回数と一致するとは限りません。いずれも b / t の区間情報はなく、起動後の経路別には分けられません。

`NAM_req→applied` 列は指定倍率と適用倍率を `2x→1x/over_budget` のように表示します。旧 v1・v2 の倍率は不明のため `—` です。

unmute は解除時間の概算で、ミュート履歴の欠落時は — です。events_lost と mute_lost は各履歴の欠落数、first_error は最初の音声エラーと開始からの経過 ms です。音声エラーが記録された報告も比較できます。読み取り失敗や不完全な JSON は終了コード 1、引数不足は 2 です。

## ローカル Rig（実験用）

[設定例](examples/rig.json) の参照先は手元のファイルに変更してください。
`fretty rig check --file examples/rig.json` は機材を開かずに検証します。
実機使用の許可・確認後に限り、実入力 TUI の `--preset PATH` を
`--rig PATH` に置き換えられます。機材設定の model_file は空にします。

Rig は最大64 KiB。相対パスは Rig 基準で、固有の id を持つ合計 1〜8 段を指定します。通常は記載順に直列処理します。
NAM の size は default（従来通り）、smallest、full。固定モデルでは smallest を拒否します。
IR は 48 kHz WAV（PCM16/24、float32）、最大 1 MiB、通常は各チャンネル 4,096 標本までです。
[Room / Reverb IR](docs/room-ir.md) は role を指定すると最長 2 秒まで使用できます。
**直列 Rig の最終段と分岐 Rig の共有後段**では 2ch のステレオ IR も使えます。[設定例](examples/rig.json) の最後の
`cab` の `file` に手元の 2ch WAV を指定してください。追加の設定は不要です。
`fretty rig check --file examples/rig.json` で `最終段: stereo IR (L/R)` と表示されます。

入力は従来どおり選択した 1ch です。最終段の WAV の左右をそれぞれの出力に使います。
モノ IR と従来の NAM のみの直列 Rig では左右同じ音が出ます。POST は左右の大きい方を表示し、
片側でも非有限の出力を検出すると両側を消音します。
各段の in_db / out_db は -60〜12、mix は0〜1（省略時1）、bypass は段全体を迂回します。
段をバイパスすると IR と EQ の残響を消去します。NAM は履歴を進めるため無音入力で処理を続けます。
role は明示した用途であり、IR の自動追加はありません。複数段の負荷は構成ごとに異なります。
Rig の診断は mode が `rig` です。

### 共有前段から左右の AMP / CAB に分岐する

[分岐 Rig の設定例](examples/rig-split.json) はドライブを一度だけ通した後、左と右で
別々のアンプとキャビネットを使います。ファイル参照を手元の NAM と mono WAV に
変更し、`fretty rig check --file examples/rig-split.json` で機材を開かずに確認できます。

```text
                       ┌─ amp-l → cab-l → L
入力 → Gate → drive ───┤
                       └─ amp-r → cab-r → R
```

- 共有する先頭の段は `branch` を省略します。最初の段から左右に分けることもできます。
- 左右の各段に `"branch":"left"` または `"branch":"right"` を付けます。各側で記載順に処理し、左右に少なくとも 1 段ずつ必要です。合流前の IR は mono に限ります。
- 各段の音量、EQ、Mix、バイパス、NAM のサイズは独立です。左右で同じファイルを使っても履歴は別です。全体のバイパスとチューナーでは左右とも同じ DRY 音になります。

### 合流して共有後段を使う

[合流の設定例](examples/rig-merge.json) では左右の AMP / CAB の後に
`"branch":"post"` を付けた段を並べています。最初の `post` で合流し、
以降の段はすべて `post` にします。再分岐はできません。前段と左右を含めて合計 8 段までです。

- **IR** は左右別に処理します。mono WAV なら同じフィルターを左右に適用し、
  2ch WAV なら L に左のフィルター、R に右のフィルターを使います。左右の残響は独立です。
- **mono NAM** は左右平均 `(L + R) / 2` を入力にして一度だけ処理します。
  Mix 1 ではこの段の出力が左右同じになります。Mix 0.5 なら各側の原音を半分ずつ残し、
  バイパス時はそのまま左右を通します。逆相の信号は平均で打ち消し合います。

ライブラリでは最後の R 段を選び、`+` で素材を追加してから `w` を押すと
共有後段（POST）になります。さらに `+` で後段を追加できます。
設定例のファイル参照を手元の素材に変更し、`fretty rig check --file examples/rig-merge.json`
で各段の出力先と読み込みを確認できます。

### Rig の編集

実入力 TUI で `e` を押すたびに Rig → Gate → EQ → Master → 通常表示に切り替わります。
`j` / `l` で段、上下で項目、左右で値を変更します。ON は右、OFF は左です。
EQ の Band 項目でバンドを選びます。変更はセッション中のみ有効です。
`m`、`u`、`q`、`t`、`a`、`b`、メトロノームの操作は通常表示と共通です。

次の値は Rig JSON のトップレベルに追加できます。省略時はゲートと DC 除去が無効で、トーンはフラットです。

```json
{
  "gate": {"enabled": true, "threshold_db": -55, "hold_ms": 20, "release_ms": 50, "range_db": 80},
  "master": {"dc_block": true, "bass_db": 0, "middle_db": 0, "treble_db": 0}
}
```

各ブロックには次のように `eq` を指定できます。位置は `pre` または `post`。
bands を指定する場合は6個で、空のオブジェクトは各位置の既定値を使います。
既定の並びは low_cut、low_shelf、bell、bell、high_shelf、high_cut です。
周波数は20〜20000 Hz、Q は0.2〜10、シェルフとベルのゲインは±15 dB です。

```json
{"eq":{"position":"post","bands":[{"enabled":true,"hz":80},{},{"enabled":true,"kind":"bell","hz":425,"db":2,"q":1},{},{},{}]}}
```

NAM 段の `normalize` は -18 dB を目標に正規化し、`calibrate` は入力を校正します。
後続 NAM 用の出力校正 `send_calibrated` と同じ段での正規化は排他です。
すべて既定 OFF。校正を使うときだけ、`rig check --file PATH` または TUI の
`--rig PATH` の直後に `--full-scale-dbu N` で既知の機材値を指定してください。
補正量は rig check と編集画面で確認できます。補正だけで各段の正の増幅合計が
12 dB を超える場合や必要な値が欠けている場合は起動を拒否します。

### ローカルライブラリ

当面は、利用条件を確認して自分でダウンロードした `.nam` を Git 管理外のフォルダーに置いて使います。FretTTY に TONE3000 の API キーやログイン設定は不要です。次は `~/Guitar/Models` に `clean.nam` を置いた例です。すべて音声機材を開かずに実行できます。

```sh
dir="$HOME/Guitar/Models"
sha256sum "$dir/clean.nam"
./bin/fretty library list --dir "$dir" --filter kind:nam
./bin/fretty model check --file "$dir/clean.nam"
./bin/fretty tui --library "$dir"
```

作者・配布ページ・利用条件と SHA256 を手元に記録してください。ファイルに含まれない出典情報は自動取得しません。TUI で候補を選んで `a` で詳細を確認し、[オフライン編集](#音を出さずに編集する)で Rig に追加できます。

`fretty library list --dir DIR [--filter TEXT]` は指定フォルダー以下の .nam、
.wav と Rig（.json / .rig）を機材なしで一覧にします。空白区切りで名前・パス・
作者・メーカー・種類・バイト数・タグを絞り込めます。最大4096項目、深さ8、
候補合計512 MiB。シンボリックリンクは追跡しません。走査では推論器を作らず、
実際の互換性は選択後に確認します。

CLI の `--filter` とライブラリ画面の `/` は同じ検索条件を使います。
例えば `fretty library list --dir DIR --filter 'kind:nam author:aya tag:clean'` は
作者に aya、タグに clean を含む NAM だけを表示します。TUI では空欄のまま Enter で検索を解除します。
発音中は検索入力中も小文字の `m` で即時消音します。音を保つには `kind:NAM` や `Make:` のように大文字の `M` を使ってください。

- `kind:nam`、`kind:ir`、`kind:rig` はファイルの種類、`bytes:4096` はファイルのバイト数に完全一致します。NAM の推論サイズは選択段で変更します。
- `name:`、`path:`、`author:`、`make:`（メーカー）、`gear:`（機材の種類）、`tag:` は各項目を部分一致で検索します。Rig の作者とタグは各段に記載された情報から探します。
- 英字の大文字と小文字を区別しません。自由語も含め、空白で区切った全条件に一致する候補を表示します。未定義の項目名や値のない `tag:` などは文字列として検索します。

各段の任意の `sha256` は、読み込む NAM / IR の内容と照合します。
参照先の照合に失敗すると、ライブラリには `2段目 IR 変更 (SHA256 不一致)` や
`1段目 NAM 見つかりません` のように表示します。段番号は左右の分岐を含む
Rig の記載順で、先頭が 1 です。試聴前に元の Rig の準備で失敗した場合は
`復帰元`、一覧取得後の Rig のハッシュ不一致は `Rig 変更`、
Rig 自体が見つからない場合は `Rig 見つかりません`、形式不正などで読み込めない場合は `Rig 読込失敗` と表示します。
変更の判定には保存済みまたは選択時のハッシュが必要です。
`author`、`source`、`license`、`tags` は資料に基づいて指定できます。

#### 同名候補の詳細

ライブラリの ↑↓ で候補を選び、`a` で詳細を開きます。オフライン編集と実入力の両方で使えます。表示対象は一覧で選んだファイルです。編集中の段や検索条件は変わりません。

| キー | 操作 |
|---|---|
| `[` / `]` | 保存済み Rig の全体と各段を記載順に前後へ移動。選択した項目は維持 |
| ←→ または `1`〜`5` | `1` 相対パス、`2` 作者、`3` 配布元、`4` 利用条件、`5` SHA256 |
| ↑↓ ・ PgUp / PgDn ・ Home / End | 長い値を行単位・ページ単位で移動、先頭・末尾へ移動 |
| Esc または `a` | 元の候補に戻る |

38 列 × 10 行でも SHA256 は 32 桁ずつ 2 行で確認できます。候補のパスはライブラリのルートからの相対パスです。改行や制御文字はエスケープして表示します。発音中は詳細を開いても音が続き、`m` で消音できます。

一覧を作成した時点の情報を使います。NAM の作者・配布元・利用条件はファイル内の `metadata.modeled_by`、`source`、`license` に基づき、記載のない項目は「不明」と表示します。詳細表示時の再読込や配布元への接続は行いません。

#### 保存済み Rig の各段の出典

Rig を選んで `a` を押すと、まず Rig 全体の詳細が開きます。作者欄は各段の作者をまとめたもので、SHA256 は Rig ファイル自体の値です。`]` で 1 段目に進みます。例えば `5` を選んでから `]` を押すと、各段の保存済み SHA256 を順に確認できます。

各段には段番号、共通・L・R・POST の経路、NAM / IR の種類を表示します。パスは **Rig ファイルのあるフォルダーを基準** に表示します。作者・配布元・利用条件・SHA256 は Rig に保存された値です。記載がなければ「不明」と表示します。

- 「SHA 一覧と一致」「SHA 一覧と不一致」は、保存値と一覧作成時の同じパス・種類の素材の SHA256 を比較した結果です。走査後の変更は反映されません。
- 「SHA 未記録」は保存値がない場合、「一覧なし」は参照先が候補にない場合です。ファイルの消失、走査対象外、読込失敗などが考えられます。
- 「未照合」は `sub/../amp.nam` や `amp.nam/` など、パスを短縮すると誤って別の参照と一致する可能性がある場合です。試聴や読込時の照合は従来どおり行います。

#### 音を出さずに編集する

`fretty tui --library DIR` で空の Rig（OUTPUT -18 dB）から開始します。
最初は上下で NAM を選び、`+` で追加します。次に必要な IR を選んで
`+` で追加し、`r` で Rig 名を、`s` で新規ファイル名を入力します。
入力の確定は Enter、取り消しは Esc です。

| 操作 | キー |
|---|---|
| 候補選択・段選択 | ↑↓・←→ |
| 検索・お気に入り切替・お気に入り限定・最近選んだ順 | `/`・`f`・`g`・`o` |
| 段の追加・置換・削除・複製 | `+`・Enter・`x`・`d` |
| 段を前後に移動 | `h`・`l` |
| 選択段の出力先変更 | `w` で 共通 → L → R → POST → 共通 |
| [分岐ミキサー](docs/branch-mixer.md) | L と R を作ってから `c` で編集 |
| 選択段の [IR 用途](docs/room-ir.md) | `z` を押して `1` Room・`2` Reverb・`3` Cab・`0` 未指定。Esc で取り消し |
| 選択段の NAM 用途 | `n` で用途一覧を開き、数字で選択。例として `1` は amp_head、`2` は amp_cab、`0` は未指定。Esc で取り消し |
| 選択段の NAM サイズ変更 | 可変サイズのモデルで `z` を押すと default → smallest → full → default |
| Rig 全体の [Pitch Shift](docs/pitch-shift.md) | `j` で半音数と Mix を空白区切りで入力（例 `-7 0.75`） |
| 取り消し・やり直し | `u` または Ctrl+Z・Ctrl+Y |
| 名前変更・別名保存・終了 | `r`・`s`・`q` |

キャビネット込みの NAM には、←→ でその段を選んで `n` → `2` を押します。
同じ経路の直後に `cab` の IR があると二重適用の警告が出ます。
例えば `2→4 R +1` は右経路で 2 段目の NAM に 4 段目の IR が続き、ほかに 1 件あることを示します。
←→ で段を移動すると、その段を含む組み合わせを優先して表示します。
左右が同じ IR に合流する場合は各 NAM を選んで確認できます。CLI の警告には全件を表示します。
用途の指定は音声処理や NAM サイズを変えません。同じ NAM（パスと SHA256 が一致）を
Enter で選び直しても段の設定は維持されます。追加時や別の NAM への置換時は用途を未指定とし、
ファイル名や `gear_type` から推測しません。用途の選択時には参照先と SHA256 を照合します。
試聴画面では従来どおり `n` で元の Rig に戻ります。

Pitch Shift の半音数は −24〜+24 の整数、Mix は 0〜1 です。どちらかが 0 なら無効です。
Enter で編集案に反映し、`s` で別名保存できます。演奏中の音に反映するには `v` で試聴するか `p` で確定します。

分岐を作るには、共通の前段に続けてアンプを追加し、`w` で L にします。
`d` で複製して `w` で R にし、Enter で別のアンプに置き換えます。
`+` は選択段と同じ出力先に追加します。共通段は分岐の直前、L / R は合流の直前、POST は一覧の末尾に入ります。
分岐の構成は保存・試聴・適用時に検証します。

左右がそろったら `c` でミキサーを開きます。↑↓ で項目、Tab で L / R を選び、←→ で値を変更します。
Enter で編集案にまとめて反映し、Esc で破棄します。音への反映は試聴・確定時です。

Rig を選んだ場合は Enter または `+` で全段を読み込みます。同じ音色の別の
モデルは候補ファイルを選び直してください。サイズ変更は同じファイル内の設定です。
`z` は左右キーで選択した段に作用します。上下キーで選んだ一覧の候補は使いません。
WAV を追加した直後の用途は未指定です。長い IR は保存・試聴の前に Room または Reverb を選びます。
数字を押すと WAV の形式・長さと参照先を確認し、成功した場合だけ用途を変更します。
固定サイズで `smallest` を指定した場合や、ファイルの変更・消失を検出した場合は理由を表示し、
編集中の Rig と取り消し・やり直しの履歴を維持します。保存済み Rig の読み込みでも
非対応の `smallest` は拒否します。
お気に入りと最近の選択はセッション中だけ保持します。編集履歴は最大32件です。

保存先は指定フォルダー直下の新しい JSON ファイルです。既存ファイルを上書きせず、
削除・名前変更も編集中の Rig だけに反映します。保存するのは参照、SHA256、
既知の出典情報と音色設定です。機材の校正値と校正スイッチは保存しません。
認証情報を含む URL は使わないでください。公式 .t3kpreset 形式には対応しません。

#### 実入力での試聴と切替（実機再生の許可後のみ）

実入力の `tui --file PATH --rig PATH` に `--library DIR` を追加すると、
通常画面からライブラリを開けます。校正値を指定する場合は
`--full-scale-dbu N` の後に付けます。リフとは併用できません。切替を記録するには末尾に `--diagnostics PATH` を付けます（[切替の診断](#切替の診断)）。

- `i` は従来どおり消音して編集し、停止式で交換します。
- 発音中に `g` で開くと、現在の Rig を鳴らしたまま編集できます。メトロノームは停止します。**音量に注意してください。** 編集中も `m` ですぐに消音できます。
- 編集中の `u` は取り消しです。Esc で変更を破棄して演奏画面に戻ります。サイズ確認や Rig 読み込みの途中でも、取り消した結果は反映されません。
- `p` で適用、`v` で試聴します。`g` で発音を保った場合は、その都度、旧・新 Rig の組み合わせを測定し、処理予算内なら 20 ms でクロスフェードします。
- 切替の準備中に Esc を押すか、フォーカスを失うか、画面が最小サイズを下回ると、準備が完了しても切り替わりません。
- 試聴画面で `y` は確定、`n` は元の Rig と手動バイパス、ゲイン A/B、テンポを復元します。Gapless で試聴中の復帰も改めて評価します。
- 予算超過・未評価・手動バイパス中・消音中は停止式に戻ります。停止式では再開後、演奏画面で `u` を押すまで消音します。候補の検証失敗時は元の Rig を維持します。
  デバイス再開自体に失敗した場合は演奏を終了します。

#### Linux MIDI 入力

実入力 Rig の `--library DIR` 直後に `--midi /dev/snd/midiC番号D番号` を付けると、
指定した ALSA RawMIDI 入力のチャンネル 1 を受信します。省略時は開きません。
未接続・切断時もキーボード操作は続けられます。再接続時は TUI を再起動してください。
デバイス名と割り当ては Rig に保存しません。

| メッセージ | 操作 |
|---|---|
| PC 0〜127 | ライブラリ内の Rig を 0 始まりで選択。起動時のパス順で、新規保存分は末尾に追加。検索条件は無視 |
| CC 80 / 81 | 値 64 以上で次 / 前。端で循環し、一覧外からは先頭 / 末尾へ |
| CC 64 | 64 以上でチューナー ON、未満で OFF |
| CC 20〜27 | Rig の記載順に 1〜8 段目。64 以上で有効、未満でバイパス |
| CC 7 / 11 | 出力 / 入力ゲインを 0〜127 で −60〜+12 dB に設定 |

**ゲインと音色の変更で音量が上がることがあります。** MIDI からミュート解除はできません。
切替は上記の `g` → `p` と同じ判定を行い、停止式では消音して再起動します。
MIDI で Rig を選んだ後、切替の準備中は PC と CC 80 / 81 で選び直せます。
最後の有効な選択だけを適用し、次 / 前は直前に選んだ候補から数えます。
例えば A、B、C の順なら、A の準備中に「次」を2回送ると C に切り替わります。
この間、ゲイン変更など他の MIDI 操作は無視します。
MIDI での切替準備中に `m` を押すと、すでに消音中でも保留中の選択を取り消します。
フェード開始後・手動のライブラリ操作中・試聴中・フォーカス喪失中・小画面では全 MIDI 操作を無視します。
チューナー中は CC 64 だけを受け付けます。
