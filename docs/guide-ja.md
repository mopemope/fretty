# FretTTY の起動方法と操作の早見表

[初めて使うとき](../README.ja.md) · [音作り](#音を作って保存する) · [練習と録音](#練習と録音) · [ライブ](#ライブと機材の移行) · [AI 連携](#ai-と音を探す) · [コマンド一覧と詳細手順（英語）](commands.md)

まず **音を出すかどうか** で起動方法を選びます。以下は[インストール](../README.ja.md#インストール)済みの場合です。手元でビルドした場合は `fretty` を `./bin/fretty` に、ファイル名は自分のファイルに置き換えてください。

## 音を出さずに試す

初回は、手元の NAM や IR を置いたフォルダーを `./tones` の代わりに指定します。[設定ファイルで素材フォルダーを指定した後](configuration.md#top-level-settings)は、一覧表示の `--dir ./tones` とオフライン編集の `--library` 直後の `./tones` を省略できます。

| やりたいこと | 操作 |
|---|---|
| 画面に慣れる | `fretty tui --demo` を起動して **u**。メーターが動きます。[デモの音色](demo.md)は終了時に消えます。 |
| 設定と機器名を点検する | `fretty doctor` でビルドや保存先、`fretty config paths` で設定ファイルと探索先を確認。`fretty config validate --playback` は機器名の書式と入力チャンネル番号の範囲も検査します。接続と実際のチャンネル数は別途確認してください。 |
| NAM ファイルを検査する | `fretty model check --file ./clean.nam` で形式、周波数、処理方式を確認。サイズ可変モデルでは末尾に `--size smallest` または `--size full` を付けて[読み込みを比較](models.md#check-a-capture-offline)できます。 |
| 素材を探す | `fretty library list --dir ./tones --filter 'kind:nam name:clean'` で名前に clean を含む NAM を一覧表示。[条件の指定方法](rig.md#search-and-history) |
| 自分の素材で音色を組む | `fretty tui --library ./tones` で[オフライン編集](rig.md#make-a-saved-tone)。空の Rig で **1** はキャビネット込みの NAM、**2** はヘッドの NAM とキャビネットの IR を組み合わせます。**F8** で経路を確認し、**s** で別名保存します。 |
| 保存した音色を検査する | `fretty rig check --file ./lead.toml --sound` で出力を測定。`fretty rig compare ./clean.toml ./lead.toml` で[音量やオーバーサンプリングの差](rig.md#compare-rigs-and-nam-oversampling)を確認します。 |

**引数がわからないとき**は `fretty --help` で全体を、`fretty help tui` や `fretty help tone match` で必要なコマンドの順番を確認します。Amp／Play では **?** で現在のキー、**F1** で移動先を表示し、**Ctrl+K** でコマンドを検索できます。Library では **?** → **/** でキーを検索します。文字入力の前にミュートしてください。

## ギターや録音を鳴らす

**ここからの起動例は実際に音声機器を開きます。** 毎回[接続・音量・ミュートの確認](../README.ja.md#演奏を始める)を済ませてください。TUI は起動後に出力先と無音を確認し、ギター入力では PRE も確認します。**u** でミュート解除、**m** でミュート、**q** で終了します。未保存の変更がある場合は確認画面で対応を選びます。

| 開始する音 | コマンド |
|---|---|
| 設定ファイルの音。`model_file` が空ならモデルなし | `fretty tui` |
| 指定した NAM を一度試す | `fretty tui --model ./clean.nam` |
| NAM と初期入出力ゲインをまとめた [Preset](configuration.md#write-a-preset) | `fretty tui --preset clean-preset.toml` |
| エフェクトなども保存した Rig | `fretty tui --rig ./lead.toml` |
| 演奏中に Rig や曲を切り替える | `fretty tui --rig ./lead.toml --library` |
| ステージ済みの AI 候補 | `fretty tui --ai` |
| ギターの代わりに合成フレーズを使う | `fretty tui --preset clean-preset.toml --riff` |
| 同じフレーズで NAM を比較する | `fretty tui --riff --compare A.nam B.nam`。**c** で切り替え。[倍率の比較](playing.md#compare)もできます。 |

表の `clean-preset.toml` は `preset_dir` に置いた例です。作業ディレクトリのファイルを使うには `./clean-preset.toml` と指定します。機器設定ファイルを指定するときは `fretty tui --file ./audio.toml --rig ./lead.toml` の順です。Preset、Rig、リアンプ、NAM 比較では機器設定側の `model_file` を空にします。[設定項目とパスの基準](configuration.md)

画面を使わず行単位で操作する場合、`fretty bypass` には `model_file` が空の設定を使い、部屋鳴りも切る場合は `room_percent = 0` にします。`fretty nam` は設定済みの NAM を使います。どちらも実機を開きます。**Muted** の表示を待ち、無音と出力先を確認してください。`unmute`、`mute`、`quit` をそれぞれ小文字で入力し Enter で確定します。[診断中のマーカー](commands.md#line-controls)は `mark` です。

## 音を作って保存する

以下は通常のギター入力（`--library`、`--diagnostics`、`--oversample` を付けずに起動）の Amp で使う初期設定のキーです。**Ctrl+G** で[表示とキー割り当て](amp.md#display-and-shortcut-preferences)を変更できます。

Amp／Play の **Ctrl+K** で操作を検索できます。アンプのゲインは `amp gain`、Drive のゲインは `drive gain` で選べます。検索画面が開いたことを確認して入力してください。**Search unavailable** が出たら Esc で閉じます。

1. **素材を選ぶ。** 通常の Amp で **Ctrl+F** を押すか、**o** で [My Tones](models.md#find-a-sound) を開いてから **/** を押します。検索を Enter で確定して一覧に戻り、選んだ音色を Enter で読み込みます。音が変わったらミュート状態とレベルを再確認します。
2. **音量と音質を調整する。** ↑/↓ で INPUT または OUTPUT、**1〜5** で Gate、GAIN、Bass、Middle、Treble を選び、←/→ で調整します。Gate は **1** → Enter でオン・オフを切り替えます。**a** は [Gain A/B](amp.md#gain-ab)、**z** は[保存前の変更と元の音の比較](amp.md#compare-the-whole-tone)、**Shift+P** と **Shift+R** は [Presence と Resonance](amp.md#presence-and-resonance) です。[Gate の自動測定](playing.md#set-gate-from-your-playing)は **Ctrl+L** です。
3. **経路を変える。** 対応する Amp では **p** でペダル、**n** でアンプ、**c** でキャビネットを選択。INPUT／OUTPUT で Enter を押すと [Chain](amp.md#chain)、**x** で各段の [Mix](amp.md#mix) を調整できます。**6 / 7 / 8** は順にペダル・アンプ・キャビネットのオンとオフを切り替えます。**b** は一時的な全体バイパスです。
4. **FX を加える。** **F5** で [Delay・Compressor・Chorus・Drive・Tremolo](amp.md#digital-delay-compressor-and-chorus) を順に編集。編集画面では **a** でそのエフェクトの A/B を比較し、ミュート中に **f** で[プリセット](amp.md#fx-presets)を選べます。**4 Drive** はアンプ前の歪みです。Gain で歪み、Tone で高域、Level で音量、Mix で原音との比率を調整します。**5 Tremolo** は左右の音量を同時に揺らします。Rate で速さ、Depth で深さ、Shape で波形を調整します。**Shift+B** はペダルボード、**Shift+T** はタップテンポです。
5. **変更を残す。** Amp では **Ctrl+Z** で取り消し、**Ctrl+Y** でやり直し。保存済み Rig は **s** → ファイル名を確認 → **y** で上書き、**Shift+S** は別名保存です。単体 NAM からは **s** で [Rig として保存](amp.md#save-the-current-amp-sound-as-a-rig)します。元の NAM と IR は引き続き必要です。

**録音を続けたまま FX を切り替える**には、全体バイパスを解除した Amp／Play で INPUT または OUTPUT を選び、**Alt+1〜5** を使います。F5 で編集画面を開くと録音が止まります。録音中・保存中はペダルボードを開けません。

**反復と残響を調整する**には、F5 の Delay で **Damping** を上げると、繰り返すごとに高域が減衰します。POST と Keep Dry を併用する Rig は **Quick switch** をオンにすると、ライブ切替で最初の反復を待たずに原音へフェードできます。ライブ共通の残響は [機器設定](configuration.md#audio-settings) の `room_percent` で量、`room_decay_ms` で減衰時間、`room_pre_delay_ms` で残響が始まるまでの追加時間を調整します。

[MIDI Learn](midi.md#midi-learn) では **Amp Gain**、**Delay Mix**、**Chorus Mix**、**Chorus Depth** にペダルを割り当てられます。割り当てた後、←/→ で下限、−/+ で上限を設定します。

### Library で細かく編集する

**2つのキャビネットを混ぜる**には、オフラインの空の Rig で **3 Dual Cab** を押し、ヘッドの NAM、左のモノ IR、右のモノ IR の順に選びます。アンプは分岐前に1回だけ処理します。途中で Esc を押すと選択を取り消せます。**c** でパンや極性を調整し、**s** で Rig を保存します。保存した Rig を Amp で開き、[**x Mix**](amp.md#mix) で各 Cab の MIX を 100% に保ったまま OUT を調整すると、2つの音の比率を変えられます。

実機の `--rig … --library` では **i** でミュートして Library を開きます。**↑/↓ はファイル、←/→ は編集中の段**を選びます。NAM や IR は **+** で追加、Enter で選択中の段を置き換えます。Rig や Preset を読み込むと下書きの全段が入れ替わります。**x** は下書きから選択中の段を削除します。

- **F2** で探索先、**F3** で除外理由、**F5** で再スキャン。**F6** は[同じフォルダーの候補比較](rig.md#compare-folder-variants)、**F9** は[近い音の検索](rig.md#find-similar-nams)です。
- **n** で NAM の役割、**z** で NAM のサイズまたは [IR の役割](room-ir.md)、**j** で[ピッチ](pitch-shift.md)を編集します。**w** で左右の分岐を設定し、**c** で[左右のミックス](branch-mixer.md)を調整できます。[役割・分岐の一覧](rig.md#stage-roles-and-routing)
- **v** で試聴し、**y** で採用、**n** で元に戻します。**p** は直接適用です。Amp の未保存の編集を置き換える場合は、別名保存・破棄・キャンセルを選びます。伴奏中は先に **m** でミュートします。同じ音色を適用しても未保存のままです。試聴と適用は実機入力時のみ使えます。この起動方法では Amp から直接上書きできません。**i** で Library を開き、**s** で別名保存します。未保存の Amp を終了確認から保存する場合も別名保存になります。

## 練習と録音

Rhythm と Practice は **?** で操作一覧を開き、Esc で元の画面に戻ります。Practice で WAV を読み込んだ後は Tab で操作案内を切り替えます。ピーク消去は **Shift+X**、ループのリセットは **r** です。

| 目的 | 操作 |
|---|---|
| 調弦する | **t** で [Tuner](playing.md#tuner)。**F6** で調弦セットを選び、**s** で設定を保存します。**a** で切り替える自動弦送りは保存されません。ギターの音を半音・全音下げるときは Amp の **j** で [Tone Down](pitch-shift.md#tone-down) を使います。 |
| リズムに合わせる | **F10** で [Rhythm](playing.md#click)。音量を確認して **u** でミュートを解除し、**k** でクリック、4/4 では **d** でドラムを開始・停止します。 |
| WAV の一部を繰り返す | 実機入力の Amp／Play で **Ctrl+P** → **o** → ファイル指定。**u** → Space で再生し、**a** で開始点を決めると停止します。Space で再開し、250 ms 以上先で **b** を押して終点を決め、Space で反復します。**− / +** は速度、**z / x** は30秒以内のループの音程、**d** はディレイのテンポ追従です。[加速・カウントイン・区間保存](practice.md) |
| 演奏を録る | Amp でミュートを解除してから[録音](playing.md#recording)します。**v** でステレオ、**Shift+V** で加工前の入力（DI）、**Alt+V** で両方。**v** で停止し、保存完了を待ちます。 |
| 保存した音を聴く | `fretty recording list` で保存先を確認。`TAKE.wav` をステレオ録音のパスに置き換え、[出力を確認](../README.ja.md#ギターを鳴らす)してから `fretty recording play --file TAKE.wav` を実行します。出力先の表示を確認し、Enter を押さずに **u** で[一度だけ再生](playing.md#listen-to-a-saved-take)。**m** または **q** で終了します。 |
| 同じ演奏で Rig を比較する | [録音した DI に別の Rig を適用](#同じ演奏で音色を比べる)します。ステレオ録音だけでは比較できません。 |
| 好みを振り返る | [ブラインド試聴](#同じ演奏で音色を比べる)で好みを記録したら、`fretty profile show` で[好みの傾向](playing.md#personal-tone-profile)を確認できます。 |

**Ctrl+P は画面で意味が変わります。** Library では検索履歴や最近の選択を消去する確認が開きます。**y** で確定すると元に戻せません。Esc でキャンセルできます。練習するときは実機入力の Amp／Play で押してください。

### 練習した3周を聴き比べる

[接続と音量の確認](../README.ja.md#ギターを鳴らす)を済ませてから **Ctrl+P** で Practice を開き、伴奏の A/B 区間を指定します。**m** でミュートします。加速中なら **g** を押して +0% に戻します。現在の速度で1周30秒以内にしてください。

1. **v** で録音を準備します。区間と速度を確認し、**u** で録音を開始します。カウントインは最初の1回だけです。
2. 3周で自動的にミュートします。途中で **m** を押したりフォーカスを失ったりしても、弾き終えた周は残ります。
3. **1 / 2 / 3** で周を選び、**Space** で1回だけ聴きます。伴奏、クリック、機器用 Room を除いた処理後のギターが対象です。再生中の入力音も混ざりません。
4. ミュート中に **s** を押すと選択した周だけをステレオ PCM16 WAV に保存します。保存先は `fretty recording list` で確認できます。**Esc** で戻り、未保存の周を破棄する場合だけ **y** で確定します。

[テイク比較](practice.md#compare-three-guitar-takes)の試聴用 −18 dB と端のフェードは保存に含めません。ミュート中に **t** で[ピッキングのタイミング](practice.md#check-pick-timing)を確認できます。機器の往復遅延は自動測定しません。測定済みの値を **[** / **]** で 0〜200 ms に設定すると、分析時だけ補正します。録音波形は変わりません。アプリを終了すると未保存の周は消えます。

### 同じ演奏で音色を比べる

**測定だけなら音声デバイスは開きません。** 端末で `fretty recording compare` を実行します。設定ファイルを指定する場合は `--config PATH` を付けます。

1. ↑/↓ で DI を含む録音を選びます。テンポ同期のディレイを使う場合は、録音を選ぶ画面で `[` / `]` を使って BPM を調整してから **Enter** を押します。
2. ↑/↓ と **Enter** で基準の Rig（A）、次に比較する Rig（B）を選びます。一覧には設定の `rig_dir`、未設定なら現在のディレクトリの Rig が表示されます。次の選択では B だけが入れ替わります。
3. **Tab** で測定値とパスを確認し、もう一度 **Tab** で戻ります。**Mix + DI** の場合は **m** で録音時のステレオ音を測定の基準にできます。試聴の対象は A と B のままです。測定だけで終えるには **q** を押します。

**試聴するときは、先に[接続と音量を確認](../README.ja.md#ギターを鳴らす)してください。** Linux の cgo 対応ビルドと、`model_file` が空のデバイス設定が必要です。

1. 音量を合わせるには **l**（小文字の L）で Match LUFS を、名前を隠して順番をランダムにするには **b** で Blind をオンにします。好みを記録するときは両方をオンにします。
2. **p** で実機のステレオ出力を開きます。開始時はミュート、出力は −18 dB です。**u** でループ再生し、**c** で切り替えます。試聴中の **m** はミュートです。次の **u** で先頭から再生します。
3. 好みを記録する場合は、切り替え中と無音部分を除いて両方を各400 ms 以上聴きます。名前を表示する前に、好きな方を再生した状態で **f** を押し、**y** で確定します。記録は試聴1回につき1件までです。
4. **q** で選択画面に戻ります。別の B を試すには Blind をオフにして次の Rig を選びます。A や録音を変えるには **r** で一覧を読み直します。

**自分のDIを繰り返しながら音作り**する場合は、[再生前の確認](../README.md#play-through-your-own-hardware)を済ませ、小音量にします。`fretty recording compare` でDIとRig Aを選び、Bを選ぶ前に **e** を押します。直接開くには `fretty tui --reamp take.di.wav clean.toml --edit` を使います。ステレオ出力だけを開き、ミュートで始まります。

- **u** でループを開始し、AmpやFXを調節します。**m** でミュートし、次の **u** で冒頭から再生します。
- 変更後にAmpで **z** を押すとミュートし、最後に読み込み・保存した状態をA、編集中の状態をBとして計算します。**u** で試聴を始め、**z** で位置を保ったまま切り替えます。**Esc** でミュートして編集に戻ります。
- **s** で保存、**Shift+S** で別名保存です。比較用の音量補正とモニターの−18 dBは保存されません。[ループ端の処理と比較の詳細](playing.md#edit-a-rig-over-a-di-loop)も確認してください。

パスを直接指定する場合は、[オフライン測定の `rig compare --dry`](rig.md#compare-rigs-and-nam-oversampling) と[試聴用の `tui --reamp`](playing.md#choose-paths-on-the-command-line) を使い分けます。

## Cab をモノで確認する

Library で左右の分岐を作り、**c** で[ミキサー](branch-mixer.md#check-mono-compatibility)を開きます。ライブ中は先にミュートします。**Tab** で極性を試す側を選び、**c** で内蔵リフ、**d** で選択済みの DI を使います。`fretty recording select-di` の選択は30分有効で、DI の利用を許可した MCP セッションにも共有されます。`fretty recording clear-di` で解除できます。

現在の設定、Auto Align 切替、片側の極性反転、両方を切り替えた場合を比較します。左右が同じ音なら Mono dB は 0、完全に打ち消し合うと −Inf です。**b** で6帯域のモノ化によるレベル差を表示し、↑↓ で候補を比較できます。全体では目立たない帯域の落ち込みを確認してください。もう一度 **b** で一覧に戻ります。**Enter** でミキサーに戻してから、もう一度 **Enter** で下書きに反映します。**Esc** で比較を中止できます。

## 余韻を含めて WAV に書き出す

```sh
fretty rig compare --dry ./take.di.wav --tail-ms 2000 ./clean.toml ./lead.toml
fretty rig render --dry ./take.di.wav --tail-ms 2000 ./lead.toml
fretty rig render --dry ./take.di.wav --tail-ms 2000 --out ./lead.wav ./lead.toml
```

`--tail-ms` は演奏後に無音を入力する長さです。既定は 0 で、最大 5000 ms です。元の演奏と余韻のピークを別々に確認できます。**full** は境目を含む全体のピークです。Delay が有効で Mix が 0 より大きい場合、**Beyond** は指定した長さの先をさらに1反復分だけ検査します。両チャンネルのどちらかで −60 dBFS 以上の音を検出すると警告します。検査分はファイルに含めません。それより後の残響は判定できません。ループ試聴でも `--tail-ms` を末尾に指定できます。`--bpm` も使う場合はその直前に置きます。

`rig render` は機器を開きません。`--out` を付けたときだけ [48 kHz ステレオ float32 WAV](rig.md#render-a-di-to-wav) を新規作成します。Rig 内の残響は含まれます。試聴用の音量補正やループ端のフェードはかからないので、ピークを確認してください。

## ライブと機材の移行

- **本番中の切り替え**には、スキャン済みの Rig を `--rig … --library` で開きます。Amp の **F11** で [Rig スロット](rig.md#rig-slots)、**F12** で演奏画面、**F6** で [Show](performance.md) を開きます。Show の Tab でシーン、曲順、[MIDI Learn](midi.md#midi-learn) を切り替えます。ペダルの操作を登録するには、起動時に `--library` の後に `--midi DEVICE` を追加し、使用する ALSA RawMIDI 入力を指定します。
- **事前点検**には `fretty show check --all` を使います。音量も調べるには末尾に `--sound` を追加します。機器は開きません。[切り替えが止まるとき](performance.md#when-a-song-switch-stops)
- **曲間の切替予行**は `fretty show check --all --sound --transitions --wrap` で実行できます。最終曲から先頭への移動が不要なら `--wrap` を外します。シーンの呼び出し、要ミュート、再読込の候補、参照エラーを曲番号ごとに表示します。
- **切替時の負荷**は `fretty show check --transitions --probe --oversample auto` で調べられます。[予行の結果](performance.md#rehearse-transitions-offline)には実際に適用した倍率を表示します。20 ms はフェード部分の長さで、選曲から音が出るまでの時間は本番の状況に左右されます。
- **別のマシンへの移行**では、[Rig と参照素材](rig.md#move-rigs-to-another-machine)、[Show とスロット](performance.md#transfer-a-show)を分けて準備します。復元前に `--check` で内容を確認してください。
- **音切れを調べる**ときは、対応する起動コマンドの末尾に `--diagnostics` と新しい出力先を指定します。演奏中に **Ctrl+O** で印を付け、終了後に `fretty diagnostics summary session.json` で[保存した診断結果](bench.md#saved-diagnostics)を読みます。v5/v6では各印の直前2秒を同じストリームに絞って表示します。末尾に `--before-ms 750` を付けると750ミリ秒に変更できます。処理時間の超過と開始間隔の伸びは別々の手掛かりです。印はキーを押した時刻なので、音切れの発生時刻や原因は断定できません。

## AI と音を探す

[OpenCode の日本語ガイド](opencode-ja.md)では、アーティストや曲を手掛かりに候補を探し、参照 WAV や自分の DI で比較し、試奏後の感想で調整する手順を説明しています。AI を使わずに [CLI で候補を測定](tone.md#cli-reference)することもできます。

[追加のアクセス権](tone.md#optional-mcp-access)は用途ごとに選びます。候補を送信したら、通常の Amp では **Shift+A** で一覧を開き、Enter でミュートしたまま読み込みます。**w** で次の案へ切り替えます。Library の **F4** は編集中の下書きだけを変えます。曲名とパートで[候補を保存](opencode-ja.md#曲名とパートで音色を保存して呼び出す)しても、演奏用の Rig として使うには別途保存が必要です。
