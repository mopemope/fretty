# OpenCode で NAM の音を作って FretTTY にロードする

初回だけ OpenCode に FretTTY を登録します。次回からは **OpenCode に音を頼む → FretTTY で Shift+A → Enter** でロードできます。FretTTY をまだ開いていない場合は `fretty tui --ai` で候補一覧から始められます。

**これから NAM を入手する場合**も、手順1でインストールと入出力の設定を済ませ、手順2で OpenCode に登録すれば、[ダウンロードした NAM で音を作る](#ダウンロードした-nam-で音を作る)に進めます。ライブラリ登録は不要です。

## 1. 手元の NAM を確認する

[Linux 版のインストール](../README.md#install-on-linux)と入出力の設定を済ませてください。実際に弾くには音声対応ビルドが必要です。まず端末で次を実行します。ここでは音は出ません。

```sh
command -v fretty
fretty version
printf '%s\n' '{}' | fretty tone guide --json
```

- `candidates` に名前があれば準備完了です。`要確認` でも次に進めます。
- `model_dir_unset` や `model_dir_missing` でも Downloads の NAM は試せます。ライブラリを使う場合は `fretty config paths` で設定ファイルを探し、TOML の `[audio]` より上の `model_dir` に既存の NAM フォルダを指定します。相対パスの起点は設定ファイルの場所です。
- `no_nam` なら、次の手順で OpenCode を設定してから検索リンクを頼みます。

## 2. OpenCode に登録する

[OpenCode v2 の MCP 設定](https://opencode.ai/docs/mcp-servers/)を使います。音作りに使うプロジェクトのディレクトリで実行してください。すでに `fretty` が登録されている場合は追加を省略し、設定内容だけ確認します。

```sh
opencode mcp add fretty -- "$(command -v fretty)" mcp --stdio --allow-stage
opencode mcp list
opencode
```

`fretty` が `connected` になれば接続完了です。一覧が空なら、同じディレクトリで起動した OpenCode 内で `/mcps` を開いて確認します。設定やバイナリを更新した場合は再接続してください。

有効なツールは `tools/list` で一度に取得できます。FX の各項目と範囲は `tone_plan` と `tone_fx` の `variants` で確認します。評価・マッチング・送信のスキーマでは FX と調整履歴を簡略表示します。調整項目は `tone_refine`、目標は `tone_shape` で確認し、提案された音色案はそのまま渡します。`tone_fx` の `base` には元の案を1つ、FX・ギター・好みに応じた提案の `target` には `tone_target` が返した目標を使います。省略表示された項目もサーバー側で検証し、未知の項目は拒否します。対応する MCP バージョン（2025-06-18、2025-11-25）では、どちらもページ送りは不要です。全機能を有効にした場合も、64 KiB の行バッファに余裕が残るように応答サイズをテストしています。

手動で設定する場合は、プロジェクトの `opencode.json` に次の項目を追加します。既存の設定は残し、実行ファイルのパスは手順1の結果に置き換えてください。

```json
{
  "mcp": {
    "servers": {
      "fretty": {
        "type": "local",
        "command": ["/home/alex/.local/bin/fretty", "mcp", "--stdio", "--allow-stage"]
      }
    }
  }
}
```

`--allow-stage` を付けると、AI が候補を一時保存できるようになります。検索と測定だけなら外してください。MCP は音声デバイスを開きません。モデル名などは OpenCode の利用先に渡ることがあります。デバイス名、フルパス、録音はチャットに貼る必要がありません。

## 3. OpenCode に音を頼む

### アーティストや曲名から音を作る

> 架空楽団の「空色時計」のスタジオ版、間奏のギターソロに近い音を作って。手元の NAM で比較して、まだ AI タブには送らないで。

普段の会話から始められます。専用コマンドを使う場合は、空白を含む名前を引用符で囲みます。アーティスト指定ではアーティスト、年代、パートの順、曲指定では曲名、アーティスト、パート、年代の順で入力します。各引数は省略できます。

```text
/fretty:artist-tone "Example Band" 1990s リード
/fretty:song-tone 空色時計 架空楽団 ソロ スタジオ版
```

AI が機材の根拠と推測を分け、`tone_target` で音の方向を整理します。曲名とアーティスト名は文脈として扱い、`tone_recommend` が手元の NAM の機材名やタグ、既定では合成 DI に対する応答から最大3件を提案します。FretTTY は外部検索や音源取得を行いません。記号の多い名前は簡略化してください。

例えば「Auto NAM を使い、GAIN を +3 dB、Level trim オン、NAM 2倍で候補を比べて」と頼めます。`tone_recommend` では `{"target":{"style":"bright"},"auto_nam":true,"amp_knob_db":3,"amp_level_trim":true,"nam_factor":2,"tail_ms":500}` のように[測定条件](#測定条件を指定する)を渡します。メタデータの絞り込みは変えず、同じ条件で各候補を測って採点します。音色の特徴量には演奏区間を使い、指定した余韻でクリップした候補も推薦から除外します。NAM 単体や Head と IR の比較で `drive_2x` や `bpm` を指定してもエフェクトは追加されません。

候補の点数は今回の比較での目安です。原曲との一致率は分かりません。気に入った候補を選び、Cab の有無を確認してください。Head の場合は IR も指定します。選んだアンプと `tone_target` の `target` を一緒に `tone_guide` に渡します。エフェクトは [目標音色からの自動提案](#目標音色からエフェクトを提案する) を確認してから比較できます。ピックアップは手動で切り替えます。[推薦方法の詳細](tone.md#start-with-an-artist-or-song)も参照してください。

> メタル系で低域を締めて、中域は前に、高域は滑らかに。フラットと比べて、指定と逆に動いた帯域も教えて。

`target` を使うと、フラット、ゲインと EQ を調整した最大2案の順に測定結果が返ります。[Auto NAM](#測定条件を指定する) で入力ゲインの変化が逆向きまたはゼロになる案は除外します。`target_check` は音量差を除いた帯域の変化を、希望と同じ方向（`aligned`）、逆方向（`opposite`）、変化なし（`unchanged`）、比較不能（`unavailable`）で示します。歪みの量や聴感は試奏で確認してください。`style` だけを使う場合は従来どおりプリセット2案、フラットの順です。

### Head とキャビネット IR の組み合わせを選ぶ

> ソロ用に、候補の Head 2台と手元のキャビネット IR を組み合わせて比較して。高域が滑らかで中域が前に出る順に3案を見せて。まだ AI タブには送らないで。

AI が `tone_search` で IR を探します。Head かどうかの記録がない場合はアンプの種類を確認し、どの WAV がキャビネット用かを伝えます。キャビネット込みの Full Rig、部屋の響き用の IR、Downloads の素材は対象外です。

`tone_recommend` に同じ `target` と確認済みの `heads`、`cabs` を各1〜4件渡すと、既定では最大16通りを同じ合成 DI とフラットな設定で測定します。上位3件には同じ Head と異なる IR が入ることもあります。機材名などは Head、音の特徴は IR を通した後の出力で評価します。得点は今回の候補内で比較してください。

モノで使う場合は「モノ合成で無音になる組み合わせを除いて、音量差と位相も確認して」と伝えます。`tone_recommend` の `heads`、`cabs` と同じ階層に `"require_mono":true` を指定すると、左右の平均が完全に無音の組み合わせを採点前に除外します。`rejected` の理由は `mono_cancelled` で、`skipped` に含まれます。省略時と `false` ではステレオの順位を維持します。いずれも採点には左右の音を使います。

各候補の `cab_levels` で、演奏区間のステレオ実効値 `rms`、1位との音量差 `vs_top_rms_db`、モノ合成後の `mono_rms` とステレオからの変化 `mono_db` を確認できます。完全相殺時は `mono_cancelled` が真になり、`mono_db` は省略されます。片側が無音なら左右相関 `correlation` は省略されます。`negative_correlation` が真でも左右の音量差で音が残る場合があるため、部分的な減衰は除外せず警告します。帯域別の確認には [Rig の音声検査](rig.md#offline-sound-check) を使います。

選んだ候補の `guide` には指定した測定条件も入ります。これを `tone_guide` に渡すと、希望を反映した設定と測定結果を確認できます。クリップやファイル変更などで除外された組み合わせは `rejected` の候補番号と理由で確認できます。[JSON 入力例と採点方法](tone.md#recommend-head-and-cabinet-combinations)も参照してください。

### 曲名とパートで音色を保存して呼び出す

OpenCode の起動引数に `--allow-songs` を追加して MCP を再接続します。例えば `["mcp","--stdio","--allow-songs","--allow-stage"]` です。AI タブへの一時送信を使わない場合は `--allow-stage` を外せます。

> 今の2番の音を、架空楽団の「空色時計」のソロ用として保存して。バッキングの設定はそのままにして。

> 前に保存した「空色時計」のソロを呼び出して、中域を 1 dB 上げた案と比較して。まだ上書きしないで。

`tone_song_save` は選んだ案の NAM と IR の参照、Gain、EQ、Gate、エフェクトを記録します。曲名とパートは必須です。同名曲を区別するにはアーティスト名も指定します。ライブラリにある素材を使ってください。試奏中に手動で変えた値は提案に反映されません。

`tone_song_find` は部分一致で検索し、`tone_song_load` は選んだ音色の素材を再確認します。上書きと `tone_song_delete` による削除は、対象のパートと最新の版を確認してから個別に依頼してください。Rig、Scene、Setlist、素材ファイルは変更しません。

`song_changed` が出たら、再検索して現在の版を確認します。`songs_unavailable` で「変更は反映済みだが、クラッシュ時に失われる可能性がある」と表示された場合も、保存や削除を繰り返す前に `tone_song_find` で結果を確認してください。

**保存した音色は24時間後も残ります。** 保存は最大256件です。`--allow-songs` を有効にすると、ホストから保存した項目の一覧取得と変更が可能になり、曲名などが AI の利用先に渡ることがあります。通常の `tone_history` には曲名が含まれません。[保存先と入出力例](tone.md#save-and-recall-song-parts)も参照してください。

### ダウンロードした NAM で音を作る

**すでにダウンロード済みなら、下の「入手した後の依頼」から始められます。** 新しく探すときは、OpenCode に次のように頼みます。

> fretty の tone_discover で、JCM800 のクランチを探す TONE3000 のリンクを出して。キャビネット込みの NAM を試したい。

1. 表示された検索リンクをブラウザで開きます。リンクは検索用で、個々のモデルの品質や互換性はまだ確認されていません。
2. 配布元の説明と利用条件を確認し、**Amp+Cab / Full Rig** のキャプチャを1つ選びます。自分で `.nam` をダウンロードし、ダウンロードフォルダの直下に置きます。ZIP は自分で展開してください。
3. **入手した後の依頼**を OpenCode に送ります。次の例では、ファイル名を実際の名前に置き換えてください。

> fretty の tone_downloads で、今ダウンロードした「JCM800 Crunch.nam」を確認して。配布元でキャビネット込みと確認済みです。互換性があれば tone_prepare で今回の比較案を AI タブに送ってください。ライブラリへの登録と再生はしないで。

ファイル名が分からないときは「tone_downloads で最近の NAM と互換性を見せて」と頼み、一覧から選びます。**新しい順に最大10件**が対象です。ファイル名は AI に渡る場合があります。フルパス、ID、SHA256 を自分で入力する必要はありません。

| 表示 | 次にすること |
|---|---|
| `compatible` | オフライン検査に成功。ファイルと Cab の有無を確認して候補の準備を依頼します。 |
| `incompatible` / `unreadable` | ダウンロードの完了、ファイル形式、対応サンプルレートを確認します。 |
| `check_import` | 配布元とファイルに付属する登録記録を確認します。 |
| `no_downloads` / `downloads_unavailable` | ダウンロード先を確認します。FretTTY は `XDG_DOWNLOAD_DIR`、XDG のダウンロード設定、最後に `~/Downloads` の順に探します。 |

サンプル間を含むピーク（`true_peak`）が1以上の案や無音の案は送信から外れます。AI タブでは残った案の `stage_slot` を確認してください。全案が除外されると新しい `batch` は発行されません。

**AI タブへの送信完了**を確認したら、[手順4](#4-ロードして聴き比べる)へ進みます。元ファイルはコピーされません。名前や内容を変えた場合、移動した場合、最新10件から外れた場合は再選択が必要です。長く使う場合は [My Tones に保管](models.md#keep-a-model-in-the-library)して、保管した NAM で改めて候補を作ってください。

### ライブラリの NAM で音を作る

名前が分かる場合は、次の例の `Sunset Clean` を手元の表示名に置き換えます。

> fretty の tone_prepare で「Sunset Clean」を準備して。今回の候補を AI タブに送ることを許可します。再生と Rig の保存は自分でします。

候補が1件だけで、表示名が完全一致し、Amp+Cab と記録済みなら、この依頼だけで候補が届きます。名前が分からなければ、音のイメージから始められます。

> fretty で、指弾きに合う温かいクリーンを探して。手元の NAM を優先し、完全に一致しない場合も代替候補を見せて。

候補を見て、配布元の説明と照らし合わせて返答します。

> 2番の NAM にします。配布元でキャビネット込みと確認しました。tone_prepare で今回の候補を AI タブに送ってください。

- **Amp+Cab / Full Rig** はキャビネット込みです。別の IR は不要です。
- **Head** の場合は「ヘッド単体です。手元の Cab IR を一覧にして」と頼み、使う IR を選びます。不明なら配布元で確認します。
- 毎回聞かれる場合は、[Keep in My Tones](models.md#keep-a-model-in-the-library) で保管するときに Amp+Cab か Head を記録してください。チャットでの回答だけではファイルに記録されません。
- AI が返すピークやクリップ数は合成リフの測定結果です。スタイルを指定しない場合は基準設定、低域 −2 dB、高域 −2 dB の最大3案です。検索した NAM の番号と、設定案の番号は別です。

**AI タブへの送信完了**は、`tone_prepare` または `tone_stage` の結果に新しい `batch` があることで確認できます。

### 自分のギターを登録する

まず別の端末で、手持ちのギターを登録します。名前だけでも使えます。具体的なモデル名を使う場合も、普段使うピックアップや弾いた印象を添えると、改造やコイル分割を反映できます。

```sh
fretty guitar set "ストラト"
fretty guitar set "テレキャス" --pickup single --position bridge --tone bright
fretty guitar set "Gibson Les Paul Standard" --pickup humbucker --output high
fretty guitar list
fretty guitar use "テレキャス"
```

`set` は登録と選択を同時に行います。同名の場合、指定しなかった項目も含めて入れ替わります。最大24件です。同じギターで複数の設定を残すには「ストラト neck」「ストラト bridge」のように別名で登録します。`list` の `*` が選択中です。`use` には大文字小文字も含めて同じ名前を渡します。

OpenCode の起動引数を `["mcp","--stdio","--allow-guitar"]` にして再接続します。以降はギターを持ち替えたら `use` で切り替えるだけです。**my-guitar-tone** を選ぶか、次のように頼みます。

> 登録したギターでクランチを作って。ゲインは固定して、ギターに合わせた案と元の音を比べて。まだ AI タブに送らないで。

AI は `tone_guitar` で選択中のギターを確認します。目標の音源で使われたピックアップとは区別します。アンプと基準案を選んだ後、次の表を上から見て最初に該当する調整を1つだけ、1 dB 幅で試します。

| 任意の登録項目 | 比較する設定 |
|---|---|
| `--output high` / `low` | NAM IN の設定値を下げる / 上げる。`normal` なら次の項目へ |
| `--tone bright` / `dark` | 高域を下げる / 上げる。`balanced` なら EQ 提案を省略 |
| `--position neck` / `bridge` | 低域 / 高域を下げる。`middle` なら次の項目へ |
| `--pickup single` / `humbucker` / `p90` | 中域を上げる / 低域を下げる / 中域を下げる |
| 名前にストラト、テレキャス、レスポールのいずれかを含む場合 | 順に中域を上げる / 高域を下げる / 低域を下げる |

NAM 単体とヘッド＋Cab の候補選びにもギターを反映できます。`tone_guitar {}` で確認した ID を `tone_recommend` に渡します。過去のブラインド比較も使うときだけ `--allow-profile` を追加し、次のように指定します。好みだけを使う場合は `guitar_id` を省きます。

```json
{"target":{"style":"crunch"},"guitar_id":"ABCDEFGHIJKLMNOPQRSTUVWXYZ","use_profile":true}
```

目標とスタイルで決まる帯域を優先し、空いた帯域ではギターの補正方向、次に明確な投票傾向を使います。初期候補は変えず、同じ役割の候補間でそれぞれ最大 ±0.5 点を加味します。`guitar_bias` と `profile_bias` が方向、`guitar_score` と `profile_score` が各候補への加点・減点です。0 点は省略します。合計点で並べるため、僅差のときは別の帯域の好みで順位が変わります。出力の強弱は候補決定後の IN 調整で使います。選択が変わったら再確認してください。

名前の判定は日英の単語単位です。提案は聴き比べの出発点です。モデルの仕様や配線を断定せず、判別できない場合は名前を会話に使い、追加情報を確認します。固定したつまみや対象帯域の目標に反する変更は見送ります。測定後に他の帯域も確認し、目標とは逆に動いた場合は転送用の案を返しません。[呼び出し例と戻り値](tone.md#my-guitar)も参照してください。

**Auto NAM の注意表示**　`amp_gain_db` は先頭段の NAM IN です。本体の Amp Gain ノブや Level trim とは別です。IN が 0 dB のときだけ[自動入力補正](../README.md#optional-live-guitar-processing)が働くことがあります。0 dB とそれ以外の候補を比べる場合は `hints` に注意が出ます。[測定条件](#測定条件を指定する)に `auto_nam` を指定すると補正の適用結果を確認できます。

例えば 0 dB のときに −4 dB の補正が効いていると、IN を −1 dB に変えた時点で補正が外れ、実効入力は 3 dB 上がります。演奏前にミュートした状態で補正表示を確認してください。IN を固定したいときは調整ごとに `"locked":["amp_gain_db"]` を指定します。

通常の測定には合成入力を使います。ギターの音そのものを再現する機能ではありません。実際の音で比べるには `--allow-di` も付け、[そのギターのドライ録音を選択](#自分の演奏でアンプと設定を相談する)し、使用を依頼します。ギターを替えても DI は自動で替わりません。

登録先は通常 `~/.local/share/fretty/guitars/` です。選択中の名前と登録項目は、同じ保存先を使う全ての `--allow-guitar` 付きセッションから読め、外部 AI に渡る場合があります。シリアル番号などは含めないでください。`fretty guitar off` で登録を残して選択を解除できます。1件削除するには `fretty guitar remove "テレキャス" --yes` を使います。

### 音色の好みを活かす

[リアンプの手順と機材の確認](playing.md#reamp-a-di)に沿って、保存した Rig を2つ指定し、`--match-loudness --blind` を併用します。**c** で両方を聴き、名前を表示する前に好きな側で **f** を押します。ミュート後に **y** で記録、**n** でキャンセルします。記録せずに正体だけ確認する場合は **f** を押さずに **Enter** を使います。

`fretty profile show` で低域、中域、高域、クレストファクター（ピークと実効値の比）の傾向を確認できます。各項目で差が 0.5 dB 以上の比較だけを数え、3件以上かつ同方向が3分の2以上で傾向を表示します。直近100件の差の方向だけをローカルに保持します。最後の1件を取り消すには `fretty profile undo`、すべて消去するには `fretty profile clear --yes` を使います。

AI と共有する場合は起動引数を `["mcp","--stdio","--allow-profile"]` にして再起動します。ホスト経由で集計値と提案が外部 AI に送られる場合があります。`my-tone-profile` プロンプトか、次の依頼を使います。

> tone_profile で私の傾向を確認して。直前の設定を基準に、一番はっきりした傾向を試せる EQ の変更を1つだけ提案して。差が曖昧なら変更しなくていい。まだ送らないで。

集計だけなら `tone_profile` に `{}` を渡します。提案を試すときは、たとえば `{"suggest":{"edit_id":"ABCDEFGHIJKL","locked":["bass_db"],"target":{"style":"warm"}}}` の編集 ID を共有したものに置き換えます。`base` または `batch` と `stage_slot` の組でも指定できます。固定するつまみと現在の目標を毎回伝えてください。

低域・中域・高域のうち、目標に反する方向や固定したつまみを除いて票差が最大の帯域を 1 dB だけ動かし、元の音と比べます。`profile_change` で変更内容を、`vs_reference` で測定差を確認します。傾向が不明な場合や、別の帯域も含めて測定結果が目標に反した場合は `no_profile_suggestion` が返ります。自分の DI を使うときだけ `--allow-di` を有効にし、`tone_di_analyze` の `di.selection_id` を `suggest.selection_id` に渡します。

録音の利用と AI タブへの送信には、それぞれ別の許可が必要です。好みの集計だけで設定が変わることはありません。

### 自分の演奏でアンプと設定を相談する

1. OpenCode の fretty 起動引数を `["mcp","--stdio","--allow-di"]` に変更して再起動します。AI タブへの送信も使う場合だけ `--allow-stage` を追加します。
2. 標準入力と標準出力を端末につないで `fretty recording select-di` を実行し、[Shift+V または Alt+V で録音した DI](playing.md#reamp-a-di) を UTC 日時と長さで選びます。選択は30分間有効です。空のまま Enter を押した場合や、一覧表示後のファイル変更・無効なサンプルが検出された場合は、前の選択を維持します。
3. `my-playing-tone` プロンプトを選ぶか、次のように依頼します。

> 選択した DI を tone_di_analyze で確認して。「Sunset Clean」を基準に、低域が少し締まって弱音も残るアンプを探したい。tone_di_evaluate で同じ演奏を使い、アンプを比べてから設定を詰めて。数値と試聴のポイントを教えて。まだ送らないで。

自分の演奏で NAM やヘッド＋Cab を順位付けするには、`tone_di_analyze` で確認した `di.selection_id` を `tone_recommend` に渡します。例は `{"target":{"style":"crunch"},"selection_id":"ABCDEFGHIJKLMNOPQRSTUVWXYZ"}` です。登録ギター、好み、測定条件やペアのモノ互換性検査も併用できます。録音が変更・失効した場合や入力が無音・クリップの場合は中止します。

候補の `performance` で演奏全体の音量を基準にした低・中・高域のバランスと、取得できた場合の強弱差 `contrast_db` を確認します。出力で強音・弱音の比較区間の一方が無音になった候補は除外します。アタックやサステインは採点しません。ID を省略した推薦と `tone_guide`、`tone_stage` は合成 DI を使います。

アンプを固定する場合は「アンプはそのままで Bass と Middle を少し変えて、元の案と比べて」と指定します。比較には同じキャビネット構成を使います。キャビネット込みの場合はその違いも含まれます。`tone_similar` は合成 DI での候補選びです。自分の演奏での結果には `di.source` に `selected_di` が入ります。

入力がクリップしている場合や無音の場合は、別の録音を選んでください。強弱差が取れない場合は、同じフレーズを弱く、強く繰り返した5〜15秒ほどの DI が役立ちます。強弱の数値は時間帯ごとの音量差です。奏法や上手さは判定しません。

**相談を終えたら `fretty recording clear-di` で解除できます。** 同じユーザーと保存先の `--allow-di` 付き全セッションに選択が共有されます。録音音声やファイル名は MCP に返しません。集計値や機材モデルの情報はホスト経由で外部 AI に送られる場合があります。解除しても録音本体や送信済みの会話は消えません。

承認後の `tone_stage` は元の設定案を合成リフで再確認し、設定だけを AI タブに渡します。DI の録音や測定結果は渡しません。[測定仕様](tone.md#compare-on-my-playing)

### 目標の音色に近づける

> 今の候補を基準に、別の候補「Sunset Clean」を目標にして tone_match で比べて。アンプとキャビネットは変えずに、EQ と Gain の提案と調整前後の差を教えて。まだ適用しないで。

`match-tone` からも開始できます。基準と目標にはライブラリ内の音色案を指定します。既定は同じ合成 DI での比較です。自分の演奏を使うには `--allow-di` を有効にし、録音を選んで「選択した DI で tone_di_match を使って」と伝えます。差は候補から目標を引いた値で、音量差は評価から除きます。改善がなければ元の案だけを返します。[入力例と評価方法](tone.md#tone-matching)も参照してください。

`tone_match`、`tone_di_match`、`tone_match_wav` は `base` と同じ階層に[測定条件](#測定条件を指定する)を指定できます。例は `"auto_nam":true,"amp_knob_db":3,"amp_level_trim":true,"nam_factor":2` です。基準案・目標案・探索中の全候補を同じ条件で測り、IN ごとに Auto NAM を判定します。参照 WAV は録音のまま比較します。音色の距離は演奏区間で計算し、指定した余韻でクリップした候補も除外します。

「IN と最終 EQ は固定し、独立 GAIN、Presence、Resonance で近づけて」と依頼できます。3つのマッチングツールで `base`（WAV の場合は `bases` も可）と同じ階層に `"fit_amp":true,"locked":["amp_gain_db","bass_db","middle_db","treble_db"]` を追加します。IN は `amp_gain_db`、独立 GAIN は `gain_db`、残りは `presence_db` と `resonance_db` で個別に固定できます。Level trim、Gate、FX は維持します。`amp_knob_db` と `amp_level_trim` は 0 や false でも併用できません。

既定では最終 EQ と IN を ±3 dB、次に ±1 dB で探索します。`fit_amp` を有効にすると、既定の探索結果から独立 GAIN、Presence、Resonance を同じ刻みで試します。同じ入力・測定条件・固定項目なら、候補ごとに既定の探索結果を維持し、距離が縮まった場合だけ更新します。すべての組み合わせを調べるわけではありません。

追加測定は最大12回で、合計は1組あたり最大30回、WAV では候補ごとに最大29回です。`match.fit_amp` は探索の指定を示すため、アンプ側の調整を採用しなかった場合も true になります。改善幅と各案の `amp_controls` を確認してください。調整値は案に残ります。再評価や送信には `fit_amp` と `locked` を渡しません。

共通条件は `effective_render`、補正量・遅延・余韻は `match` 内の `before_render`、`after_render`、`target_render` に必要に応じて表示されます。複数の基準案では `wav_matches[].match` を確認します。録音の目標には `target_render` は付きません。再評価では条件を付け直し、承認後の送信には `plan_result` だけを渡してください。

### 参照 WAV に近づける

利用権限のあるギター単独の WAV を用意します。48 kHz、モノラルまたはステレオ、0.25〜30 秒、PCM16・PCM24・float32 に対応しています。

**起動したまま見本を切り替える場合**は、OpenCode の起動引数を `["mcp","--stdio","--allow-reference"]` に変更して一度だけ再接続します。手元の端末で次のように選びます。別の WAV を選ぶときは同じコマンドを新しいファイル名で実行します。

```sh
fretty tone select-reference target.wav
```

> 選択したギター単独の見本の1秒から4秒までを使って、さっきの NAM 3つを比較して。調整前後の差と、どの候補が一番近かったかを教えて。まだ AI タブには送らないで。

`match-wav` プロンプトからも開始できます。`tone_reference` が返す `reference_id` を使って `tone_match_wav` が比較します。区間は `start_ms` 以上 `end_ms` 未満で、最短250 msです。候補は最大3件で、調整後の距離が小さい順に並びます。フルミックスは他の楽器の影響を受けるため、`source` に `full_mix` を指定して参考値として扱います。

選択は同じユーザーと保存先の `--allow-reference` 付きセッションで30分間共有されます。終了後は `fretty tone clear-reference` で解除してください。音声やパスをツールに渡す必要はありません。ローカルの選択記録には解除・再選択までパスなどが残ります。固定の見本を使う場合は従来の `--reference target.wav` も使えます。固定モードではホストに起動引数が見えます。

**自分の演奏で比較する場合**は、起動引数に `--allow-di` を追加し、`fretty recording select-di` で同じ演奏のドライ録音を選びます。「選択した DI を使って」と指定すると、`tone_di_analyze` の `selection_id` を使います。指定しないときは合成 DI を使います。見本全体か指定区間と開始位置・フレーム数をそろえてください。自動で位置は合わせません。

CLI では [入力例](tone.md#match-a-reference-wav) の `base.json` を用意して次のように実行します。

```sh
fretty tone match --json --reference target.wav --dry dry.wav < base.json
```

### 手元の NAM から似た音を探す

> 「Sunset Clean」に近い音で、もう少し低音が締まっていて、ピッキングの強弱が出る NAM を探して。tone_search で基準を確認してから tone_similar の tighter_responsive で全ページを調べて、上位3件の違いを教えて。まだ送らないで。

`similar-tones` プロンプトでも開始できます。基準にはローカル NAM の `id` と `sha256` を渡します。`query` は候補だけを絞ります。1ページにつき最大16件を測定し、`next_offset` があれば次の `offset` に指定します。全ページの `distance_db` が小さい順に並べ、`vs_reference` で実際の変化の向きと大きさを確認します。

`reference` と同じ階層に毎ページ同じ[測定条件](#測定条件を指定する)を渡すと、基準と全候補に適用されます。`tone_similar` ではクリップした応答も距離順に並びます。`true_peak` と、余韻を指定した場合は `tail.full_true_peak` も確認してください。

同じ合成 DI を NAM 単体に通し、低・中・高域、パームミュート時の低域、強弱の差、余韻、ピークと実効値の比を比べます。外付け IR や Rig の設定は含みません。キャビネットの有無やクリップ数も確認してください。[目標と指標の定義](tone.md#find-similar-local-nams)

### ジャンルや音のイメージから候補を作る

OpenCode には、使いたい NAM と、弾きたいフレーズや音の希望を一緒に伝えます。まず設定だけ見たい場合は、読み取り専用で試せます。

> 手元の「Sunset Clean」で、ジャズ向けに高域を丸くして、弱い音の余韻を残したい。fretty の tone_guide と tone_evaluate で2案と基準音を比べ、Gain、EQ、Gate の違いを教えて。まだ送らないで。

そのまま試すなら「今の比較案を tone_stage で AI タブに送って」と頼みます。最初から送ってよい場合は、次のように一度で頼めます。

> Downloads にある「JCM800 Crunch.nam」はキャビネット込みと確認済みです。刻みがはっきりしたメタル向けにしたい。tone_downloads で確認して、互換性があれば tone_prepare の style に metal を指定し、今回の比較案を AI タブに送って。登録と再生はしないで。

OpenCode が希望に近い `style` を選びます。`query` は NAM の検索用です。たとえば登録済みの NAM なら `{"query":"JCM800 Crunch","style":"metal"}` と指定します。候補から選び直すときや Downloads の場合は、`query` を外して確認済みの `amp` と同じ `style` を渡します。

| 音の希望 | style | 比較する2案 |
|---|---|---|
| 澄んだクリーン | `clean` | Clear / Soft |
| 温かく丸い音 | `warm` | Round / Mellow |
| きらびやかな高域 | `bright` | Chime / Sparkle |
| 軽い歪み | `crunch` | Bite / Thick |
| ブルース | `blues` | Edge / Velvet |
| ジャズ | `jazz` | Hollow / Dark |
| ファンクのカッティング | `funk` | Snap / Cut |
| ロック | `rock` | Punch / Body |
| ハードロック | `hard_rock` | Drive / Riff |
| メタル | `metal` | Tight / Scoop |
| リード | `lead` | Focus / Smooth |

たとえば `metal` は同じ NAM で次の3案を比較します。数値は dB です。AI タブの **IN** は NAM に入る前の Gain、**EQ** は最終段の低域 / 中域 / 高域、**G** は Gate の閾値です。

| 案 | IN | EQ | G | 聴きどころ |
|---|---:|---|---:|---|
| Tight | +3 | −2 / −1 / +1 | −48 | 低域を抑えた刻みの輪郭 |
| Scoop | +2 | 0 / −3 / +2 | −48 | 中域を引いたときの厚みと抜け |
| 基準 | 0 | 0 / 0 / 0 | OFF | NAM 自体の音 |

候補は固定の出発点です。歪み方は NAM と入力レベルによって変わります。実際に届いた案は `stage_slot` で確認してください。

### 試奏した感想から音を調整する

`after-playing` プロンプトを選ぶか、試した案と、残したいところ、気になるところを伝えます。

> 直前に AI タブに送った2番を弾いた。歪みはこのまま。高域が刺さってバンドの中で埋もれる。ディレイも少し深い。元の音と比べて。まだ送らないで。

OpenCode は `tone_history` の `batch` と `stage_slot` で試した案を特定し、感想を `harsh`、`buried`、`too_much_delay` に対応させて `tone_feedback` に渡します。1回に調整できるのは別々の項目を最大3つです。上の例では同じ NAM と IR のまま、高域を下げ、中域を上げ、ディレイの Mix を減らします。オフのエフェクトは追加しません。

「アンプの Presence を下げ、Resonance を上げて。入力と歪みは固定して」なら、選んだ案に `"issues":["too_much_presence","too_little_resonance"],"locked":["amp_gain_db","gain_db","drive"]` を指定します。アンプ側の各つまみは 0 dB からも調整できます。最終 EQ、Level trim、Drive はこの例では変わりません。

| つまみ | 下げる | 上げる |
|---|---|---|
| NAM IN | `too_distorted` | `too_clean` |
| 独立 GAIN | `too_much_amp_gain` | `too_little_amp_gain` |
| Presence | `too_much_presence` | `too_little_presence` |
| Resonance | `too_much_resonance` | `too_little_resonance` |
| Drive ペダル | `too_much_drive` | `too_little_drive` |

IN と独立 GAIN を同時に逆方向へ動かす感想は受け付けません。同じ方向に動かす場合は、Auto NAM の補正を含む合計ゲインで方向を判定します。

元の案、控えめの案、強めの案の順で、設定値と合成リフの測定結果を比較できます。調整範囲によっては控えめの案だけが返ります。合成リフの左右の波形が先の案と完全に一致した調整は省きます。全案で変化がなければ `no_measurable_change` が返り、送信する案はありません。実際の演奏では差が出る場合があります。

自分の演奏で試すには、`--allow-di` を有効にして `fretty recording select-di` で録音を選び、「選択した DI で、ゲインは固定して高域を少し抑えて」と伝えます。ライブラリ内の素材が対象です。`tone_di_analyze` の `di.selection_id` を `tone_feedback` に渡すと、その演奏で調整の効果を判定します。録音を変更した場合や期限が切れた場合は選択を確認して再分析します。ID を省略した場合と AI タブへの送信時の再検査には合成リフを使います。

AI タブから読み込んで手動調整した音は、Amp で **Shift+A** を押し、**y** で共有します。選択行に関係なく、現在読み込んでいる音の設定が対象です。表示された12文字の ID を「編集 ID は ABCDEFGHIJKL。高域を少し抑えて」のように伝えると、`tone_feedback` が `edit_id` でその設定を基準にします。共有は30分間有効で、再共有すると前の ID は無効になります。AI タブの **x** で取り消せます。

> 編集 ID は ABCDEFGHIJKL。設定を変えずに 96 BPM で測定して。まだ保存も送信もしないで。

この場合は `tone_evaluate` に `{"edit_id":"ABCDEFGHIJKL","bpm":96}` を渡すと、共有した音だけを合成リフで測定できます。ID は実際に表示された値に置き換えます。BPM などの測定条件は省略できます。`issues` や `plans` は混ぜず、v5 では測定用の `amp_knob_db` と `amp_level_trim` も省きます。期限切れや取り消しで `edit_unavailable` が返ったら、改めて共有してください。

測定だけでは履歴も曲別保存も変わりません。ライブラリの素材なら、保存の許可を得てから `tone_song_save` の `base` に `plan_result.plans[0]` を渡せます。AI タブへの送信は別途許可を得て、成功した `plan_result` だけを `tone_stage` に渡します。送信に成功すると新しいセットが履歴に入ります。編集 ID のままでは送信できません。

共有するのは設定と素材の参照だけです。録音やファイル名は含みません。入力・出力トリムの変更、0 dB で有効な Gate、Mix が 0 の有効な Drive、Depth が 0 の有効な Tremolo など再現できない設定があると共有を止めます。以前の履歴で代用せず、表示された理由を確認してください。

> 控えめの案を基準に、もう少しだけ低音の膨らみを抑えて。今回の比較だけ AI タブに送って。

次の調整では選んだ `plan_result.plans` の1件を `base` にします。送信には `--allow-stage` と明示的な許可が必要です。`tone_stage` に渡すのは成功した `plan_result` だけです。

### 変更したくないつまみを固定する

> NAM 入力とディレイはそのままで、高域の刺さりを抑えて。次の調整でもこの2つは固定して。

AI は毎回 `"locked":["amp_gain_db","delay"]` を渡します。NAM IN（`amp_gain_db`）、独立 GAIN（`gain_db`）、`presence_db`、`resonance_db` は個別に固定できます。最終 EQ の低・中・高域、Gate の閾値のほか、コンプレッサー、Drive、ディレイ、コーラス、Tremolo、Room はグループごとに固定できます。明示した調整と固定が矛盾すると `locked_control` が返り、その回の調整は行いません。自動 FX 提案と音色マッチングでは固定した項目を変更対象から外します。固定はリクエストごとに指定するもので、TUI の操作や保存済みの設定には影響しません。

### 気に入った案をもとに音を詰める

「IN と Drive は固定し、独立 GAIN だけ 1 dB、2 dB 下げて比較して」なら、確認したバッチ ID と試奏番号を使って `tone_refine` に次のように渡します。

```json
{"batch":"BATCH_ID","stage_slot":2,"field":"gain_db","deltas_db":[-1,-2],"locked":["amp_gain_db","drive"]}
```

`field` は `presence_db`、`resonance_db` にも変更できます。調整幅は ±1〜3 dB の整数で、異なる値を最大2つ指定できます。独立 GAIN は ±12 dB、各帯域は ±6 dB までです。範囲外の案があると全体を取り消します。

元の案を先頭に残し、調整履歴は最大8回です。アンプ側を調整した案は名前付きスタイルの設定値を引き継いだカスタム案になります。調整後の値は v5 の `amp_controls` に反映済みです。すべて中立なら FX の有無で v3 または v4 に戻ります。Level trim は維持します。v5 を含む比較では一時指定の `amp_knob_db` と `amp_level_trim` を省きます。

> 直前の2番を基準に、低音を締めて中域を前に出したい。tone_shape の tighter で軽めと強めの2案を作り、tone_evaluate で元の案と比べて。音量差と音色の変化を分けて教えて。まだ AI タブには送らないで。

`tone_shape` は同じ NAM、Cab、Gate と調整履歴を引き継ぎ、元の案を先頭に残します。直前の案なら `base`、AI タブに送った案なら `batch` と `stage_slot` で選びます。

Auto NAM を使う場合は `tone_shape` と再評価の両方に `"auto_nam":true` を指定します。`tone_shape` が受け取る測定条件はこの1項目だけです。`cleaner` と `more_drive` は補正後に IN の変化が逆向き、またはゼロになる案を除きます。全案が該当する場合は `gain_direction_conflict` で止まります。後から `tone_evaluate` または `tone_di_evaluate` で案が絞られた場合は、承認後にその結果の `plan_result` だけを送信します。

| 希望 | goal | 同時に動かす項目 |
|---|---|---|
| 低音を締めて前に出す | `tighter` | 低域 ↓ 中域 ↑ |
| 高域の角を丸める | `warmer` | 高域 ↓ 中域 ↑ |
| 明るく軽くする | `brighter` | 低域 ↓ 高域 ↑ |
| 厚みを出す | `fuller` | 低域 ↑ 中域 ↑ |
| 歪みを減らして高域を出す | `cleaner` | NAM IN 設定値 ↓ 高域 ↑ |
| 低域を抑えて歪みを増やす | `more_drive` | 低域 ↓ NAM IN 設定値 ↑ |

標準では元の案から各項目を 1 dB、2 dB 動かした案を作ります。`amounts_db` で 1〜3 dB の整数を重複なく1つか2つ指定できます。設定範囲を超えると全案が取り消されるので、調整幅を小さくしてください。

測定結果の `settings` は調整後の設定値です。`vs_reference` の `rms_db` は全体の音量差、`low_balance_db`、`mid_balance_db`、`high_balance_db` は全体のRMSをそろえたときの帯域ごとの差です。たとえば、テスト用の合成 NAM で Tight の Gate を −50 dB にして `tighter` を 2 dB 指定すると、全体は約 +0.23 dB、低域は約 −0.68 dB、中域は約 +0.68 dB でした。結果は NAM によって変わります。比較の基準は `reference_candidate` で確認できます。

**余韻が切れる場合**は、同じ案で Gate の閾値を下げて試します。Gate が有効な案だけ調整できます。

> 直前の Tight を基準に、tone_refine で gate_threshold_db だけ −2 dB と −3 dB に調整して。−48、−50、−51 dB の比較を tone_stage で今回だけ送って。

**複数の値を自分で決める場合**は、次のように頼みます。

> 同じ NAM と IR のまま tone_plan の version 3 で Gain +1、低域 −1、中域 +2、高域 −2 dB、Gate −60 dB の案と、Gate だけ OFF の案を作って。tone_evaluate で測定して、今回は AI タブに送ってください。

### 目標音色からエフェクトを提案する

> この曲のソロをイメージして、伸びのあるリードにしたい。ディレイとコーラスを自動で提案して。元の音と控えめな案、強めの案を比較して、まだ AI タブには送らないで。

AI がアーティストや曲のパートから音の特徴を整理し、`tone_target` が `fx_suggestion` に提案理由と設定値を返します。例えば標準の `lead` にディレイを指定すると、380 ms で Mix 8% と 15% の案になります。数値は試すための初期値です。実際の使用機材や原曲の設定を特定する機能はありません。

- 種類を指定しなければ、サステインや強弱、スタイルから提案します。根拠が足りないときは元の音を保ちます。
- `effects` に `drive`、`tremolo`、`delay`、`chorus`、`compressor`、`room`、`reverb` から最大4項目を指定すると、その種類だけを調整します。Room と Reverb はどちらか一方です。Cab とは別のローカル IR を確認してから使用します。
- 使う音色を決めたら、`tone_fx` に `base` と `tone_target` が返した `target` を渡します。履歴からも選べます。元の案と同じ設定は重複を省き、結果を `tone_evaluate` で比較します。

[JSON 入力例と提案の規則](tone.md#suggest-effects-from-a-target)も参照してください。

### Drive と Tremolo を使う

> アンプの入力はそのままで、Drive の Tight で低域を締めて。薄いトレモロも加えた案を元の音と比べて。まだ送らないで。

`tone_target` で `{"style":"rock","bass":"tight","effects":["drive","tremolo"]}` を指定し、返った `target` を選んだ `base` と一緒に `tone_fx` に渡します。Drive と Tremolo は明示したときに提案します。Tight は歪ませる前のエフェクト音だけにかかり、原音側は変えません。Tremolo は左右を同じ周期で変調します。新しい設定を使う前に MCP と TUI の両方を同じ更新版で起動してください。

- Drive は `gain_db`、`tone_hz`、`level_db`、`mix_percent`（整数 1〜100）を指定します。`tight_hz` は省略か 0 でオフ、60〜180 Hz で有効です。Delay などの `mix` は 0 より大きく 1 以下の比率です。
- Tremolo は `rate_hz`（0.1〜15）と `depth_percent`（整数 1〜100）が必須です。`shape_percent`（0〜100）は省略できます。どちらも `enabled` は `true` にします。
- 試奏後の `tone_feedback` では `too_much_drive` でペダルの Gain を、`drive_too_bright` で Tone だけを、`too_much_tremolo` で Depth を下げます。ペダル全体を固定するなら `locked` に `drive` や `tremolo` を追加します。
- NAM IN の設定値を下げるには `tone_feedback` の `too_distorted`、上げるには `too_clean` を使います。`tone_shape` の `more_drive` は NAM IN の設定値を上げ、同時に低域を下げます。いずれも Drive ペダルの設定は変えません。

### エフェクトを比較する

> 前のソロ用の2番を基準に、380 ms のディレイを Mix 18%、Feedback 25% でかけた案と、そこに薄くコーラスを加えた案を比較して。Gain と EQ はそのままで、まだ AI タブには送らないで。

`tone_fx` は選んだ案の NAM、Cab、Gain、EQ、Gate を保ち、元の音と変更案を最大2つ返します。手動の `variants` では各案に残したいエフェクトも含めて指定します。すべて外す場合は `{}` を使います。結果を `tone_evaluate` に渡し、指定した測定条件があれば `plans` と同じ階層に追加します。送信を承認したときだけ `tone_stage` を使います。最初から設定値を指定する場合は `tone_plan` の version 4 で `fx` を指定できます。

コンプレッサー、コーラス、ディレイに加えて Drive、Tremolo、手元で用途を確認した Room / Reverb 用 IR も指定できます。Cab 用とは別の IR を選んでください。本体の Room 設定は変わりません。テンポ同期ディレイは測定時に指定 BPM（既定は120）、演奏時にセッションのテンポを使います。曲に合わせて固定したい場合は ms で指定してください。[設定例と項目一覧](tone.md#compare-effects)も参照してください。

### アンプ設定を音色案に保存する

> IN は 0 dB のまま、独立 GAIN を +3 dB、Level trim をオン、Presence を −2 dB、Resonance を +1 dB にして v5 の音色案に保存して。まず測定だけして。

`tone_plan` の各案で `"version":5` と `"amp_controls":{"gain_db":3,"level_trim":true,"presence_db":-2,"resonance_db":1}` を指定します。`amp_gain_db` は先頭段の IN です。独立 GAIN は −12〜+12 dB の整数、Level trim は真偽値です。省略したつまみは 0 またはオフです。すべて中立なら従来の v3 または FX 付きの v4 を使います。v1〜v4 に `amp_controls` は追加できません。v5 では最終 EQ、Gate、空でない FX を併用できます。応答全体のバージョンは 1 のままです。

[Presence と Resonance](amp.md#presence-and-resonance) はそれぞれ −6〜+6 dB の整数です。Presence は約 3.2 kHz、Resonance は約 110 Hz に作用します。アンプのウェット出力にかかるので、後段の Cab や最終 EQ とは別に調整できます。これらだけを保存するときは `"amp_controls":{"presence_db":-2}` のように指定します。試奏時はミュート中に **Shift+P** と **Shift+R** で確認できます。

履歴・曲別保存・AI タブ・F4 には使用中の値だけを引き継ぎます。v5 を含む比較では測定専用の `amp_knob_db` と `amp_level_trim` は 0 や false でも併用できません。ほかの測定条件を指定して `per_plan_amp` が真なら、共通のゲイン欄は上書きなしを示します。実際の値は各案の `amp_controls` で確認します。試奏一覧でも GAIN と trim の2行が案別の確認1行にまとまります。

### 測定条件を指定する

合成リフや選択 DI で自動入力補正を試すには、`plans` と同じ階層に `"auto_nam":true` を追加します。ローカルの `audio.auto_nam_dbu` を使うので、録音時と入力ゲインが一致する場合に指定してください。DI のピークから基準値は推定できません。機器の基準値を直接送る必要はありません。モデルの基準値と適用された補正量が分かると、機器の基準値は逆算できます。

`effective_render.auto_nam` が有効でも、補正は候補ごとに変わります。`measurements[].input_trim` で適用状況、`auto_nam_db` で補正量を確認します。機器が 0 dBu、モデルが 4 dBu、IN が 0 dB なら −4 dB です。手動 IN、基準値の欠落、モデル側の範囲外の値、+12 dB の上限超過では補正は 0 dB です。機器側の基準値が −40〜+40 dBu の範囲外なら `config_error` となり測定できません。補正が適用されて差がゼロなら Auto と表示します。

> 同じ案を Drive の通常処理と2倍処理で測って。音量と音色の変化を分けて教えて。まだ送らないで。

`"auto_nam":true` のときは `nam_input_gain_db` で IN、自動補正、独立 GAIN の合計を確認できます。Level trim は推論後に効きます。例えば IN が 0 dB で補正が −4 dB のとき、IN を −1 dB に下げると補正が外れ、実際の入力ゲインは 3 dB 上がります。歪みの聞こえ方はモデルにも依存します。

`tone_guide` の測定、`tone_shape`、`tone_feedback`、`tone_guitar` の `suggest` は、自動提案した IN 変更が補正で逆向きになる案と差がゼロになる案を除外します。音色の方向指定、感想やギターの提案では選択 DI でも同じ判定です。候補を絞ったガイドは基準音が先頭です。全案が該当すると `gain_direction_conflict`（ギターでは `no_guitar_suggestion`）となり、送信用の案は返りません。既定条件の `tone_prepare` でやり直さず、IN を固定します。共有編集から続ける場合は、同じ `edit_id` を `tone_evaluate` に渡し、成功時の `plan_result.plans[0]` を `base` にします。独立 GAIN が固定されていなければ、`tone_refine` で `gain_db` だけを変えた案を比較します。測定専用のゲイン指定は省いてください。手動指定、`tone_refine`、音色マッチングは従来どおりなので、測定値を確認して選びます。

[独立した Amp GAIN](amp.md#amp-gain) は `plans` と同じ階層で `"amp_knob_db":5,"amp_level_trim":true` のように指定します。ノブは −12〜+12 dB の整数で、NAM の直前に効きます。音色案の `amp_gain_db`（IN）、前段のペダル、Auto NAM の判定は変わりません。Level trim はノブの半分を逆方向にウェット出力へ適用し、この例では `effective_render.amp_level_trim_db` が −2.5 dB になります。音量差は別途確認してください。異なるノブ設定は呼び出しを分けて比較し、試奏時は本体で設定します。

新しい `edit_id` では独立 GAIN と Level trim を IN と分けて共有し、Presence と Resonance も保存します。旧版で共有した編集は GAIN が IN に合算されている場合があるので、再共有してください。

`tone_evaluate` で同じ案を2回測り、2回目は `plans` と同じ階層に `"drive_2x":true` を追加します。全候補で [Drive の2倍処理](rig.md#drive-quality) による固定遅延を補正します。NAM は別に指定しなければ1倍で、Drive がオフの案はオフのままです。

[NAM のオーバーサンプリング](architecture.md#nam-oversampling) は `nam_factor` に 1、2、4 のいずれかを指定します。同じ案を倍率ごとに別の呼び出しで測ります。指定倍率で処理を準備できない場合、倍率を落とさず、評価の `measurements[]` には `prepare_failed` が出ます。マッチングでは基準案・目標案の測定失敗は `no_comparable_audio`、探索中の準備失敗は `invalid_rig` となり、その組み合わせの案は返しません。オフライン測定では自動選択や実機の負荷判定を行いません。演奏時に適用された倍率は本体で確認してください。

`nam_factor` 指定時の `measurements[].oversample_delay_frames` は演奏区間・DI・余韻の測定前に補正した固定遅延です。NAM 2倍・4倍はどちらも 48 フレーム、Drive 2倍を併用すると合計 96 フレームです。Delay の音楽的な遅延 `delay_frames` とは別です。例えば `plans` と同じ階層に `"nam_factor":4,"drive_2x":true,"auto_nam":true,"amp_knob_db":3,"amp_level_trim":true` を加えて組み合わせを試せます。

テンポ同期ディレイは `"bpm":96` のように40〜240の整数で測定できます。指定時は有効な Delay の `measurements[].delay_frames` に実際の遅延フレーム数が出ます。96 BPM の付点8分なら22,500フレーム（468.75 ms）です。同期しない Delay の時間、合成リフや DI の再生速度、演奏中のテンポは変わりません。

余韻も確認するには `tail_ms` に0〜5000の整数を指定します（既定は0）。例として `"drive_2x":true,"bpm":96,"tail_ms":2000` を追加すると、リフまたは DI の終了後に2秒間の無音を入力して処理を続けます。

- `measurements[].tail` の `true_peak` は余韻だけのトゥルーピーク、`clip_samples` は左右合計のクリップ数、`end_peak` は末尾50 ms（短い場合は余韻全体）のサンプルピークです。
- `tail.full_true_peak` は演奏と余韻の境界を含み、クリップ判定と試聴レベルの計算に使います。波形の一致判定には余韻も含め、RMS・LUFS・帯域・区間の比較には元の演奏区間を使います。
- `tail_ms` が正で、Delay が有効かつ Mix が正のときだけ、指定した余韻の後もディレイ1回分（`probe_frames`）を別に調べます。`beyond_peak`（無音なら省略）や `tail.end_peak` が大きいときは、余韻を長くして再測定してください。

`tone_recommend` の `recommendation.matches[]`、`tone_similar` の `similarity.reference` と `similarity.matches[]` で、各モデルの `input_trim`、`auto_nam_db`、`oversample_delay_frames`、`tail` を指定に応じて確認できます。`tone_guide` で測定条件を指定するには `amp` が必要です。`render` の中の各項目を `amp` と同じ階層に渡すと、`target` がない場合もその場で測定します。再評価では `plan_result` の中の `plans` と同じ階層に条件を追加します。

`tone_di_evaluate`、`tone_compare`、`tone_feedback` でも同様に指定できます。`tone_guitar` と `tone_profile` では `suggest` 内に指定します。条件は毎回渡してください。

測定結果の `render` には指定した条件だけが、`effective_render` には全候補の測定に使った条件が既定値を含めて入ります。例えば `"bpm":96` だけを指定すると、`effective_render` は `{"nam_factor":1,"auto_nam":false,"amp_knob_db":0,"amp_level_trim":false,"amp_level_trim_db":0,"drive_2x":false,"bpm":96,"tail_ms":0}` です。既定は Auto NAM オフ、GAIN 0 dB、Level trim オフ、NAM 1倍、Drive 1倍、120 BPM、余韻 0 ms です。`false` や `0` も明示した場合は指定として扱い、何も指定しなければ従来どおり測定条件のレポートを省略します。

測定条件を指定したら、送信を承認する前に `stage_check.changed` の項目について、測定値の設定 `effective_render` と送信前検査の設定 `stage_check.defaults` を比較します。例えば 96 BPM だけを指定すると `["bpm"]` が返り、付点8分の Delay は送信前検査で 22,500 から 18,000 フレームに短くなります。同期しない Delay は変わりません。

差分は7つの指定項目が対象で、計算値の `amp_level_trim_db` は数えません。空の配列なら設定は同じです。選択 DI で比較した場合も、送信前検査の入力は合成リフ（`stage_check.source` が `synthetic_riff`）です。この表示だけでは再測定しません。送信前に音量も確かめるには、元の音色案を条件なしで `tone_evaluate` に渡します。

測定条件は `plan_result` や演奏中の設定には保存されません。承認後に `tone_stage` に渡すのは測定条件を付ける前の音色案です。送信時は既定条件で再測定します。`tone_prepare` にも測定条件を渡さないでください。

### 試奏前に確認する設定

> 採用した比較の audition_check を使って、ミュート中にどこを確認するか、測定時の値と並べて教えて。まだ送らないで。

v1〜v4 で測定条件を1つでも指定すると、比較結果の `audition_check` に6項目が並びます。`setting` は項目名、`target` は `effective_render` の値、`verify` は確認方法です。本体の現在値の取得や変更は行いません。送信する音色案には含めず、選んだ比較結果を手元に残します。条件を省略したときは上記の既定値と照合してください。

| 項目 | ミュート中に確認すること |
|---|---|
| `auto_nam` | 選んだ案の入力補正と本体の表示、先頭段の IN。測定時にオフでも本体ではローカル設定により補正がかかる場合があります。 |
| `amp_knob_db` | [Amp GAIN](amp.md#amp-gain) は AI タブでのロードと F4 での置換で 0 dB になります。共有時に IN に合算済みのゲインを重ねないでください。 |
| `amp_level_trim` | どちらもオフで始まります。GAIN の ↕ 表示を確認します。 |
| `nam_factor` | AI タブでは1倍で始まります。保存した Rig の2倍・4倍処理は1倍に戻る場合があるため MODEL 欄で確認します。 |
| `drive_2x` | AI タブは1倍、F4 は[下書きの設定](rig.md#drive-quality)を維持します。2倍処理は Drive がオフでも遅延が増えます。 |
| `bpm` | 同期 Delay を使う場合は F10 Rhythm のテンポを確認します。 |

本体の INPUT、OUTPUT、内蔵 Room は測定に含まれないため別途確認します。`tail_ms` はオフライン測定を続ける時間なので本体での設定は不要です。

### アンプ本体との違い

MCP の音色案は NAM 1段と必要な Cab、任意の Room / Reverb IR を直列につなぎます。Gate → Compressor → Drive → PRE Delay → NAM と IR → Chorus → POST Delay → Tremolo → 最終 EQ の順です。Delay は PRE と POST のどちらか一方です。

測定は 48 kHz、既定では Drive も NAM も1倍で、演奏時の入出力ノブや内蔵 Room は含みません。[Drive 2倍処理](rig.md#drive-quality)、Pitch、段ごとの EQ・Mix、並列接続やキャリブレーションは Rig 側で設定します。AI タブは新しい Rig を組み、Library の F4 は下書きの Drive 2倍設定を引き継ぎます。帯域ごとのモノ化による減衰は保存した Rig の [音声検査](rig.md#offline-sound-check)で確認できます。余韻を含む音声を書き出すには [DI レンダリング](rig.md#render-a-di-to-wav)を使います。

### 別々に作った案を聴き比べる前に

> tone_history で AI タブに送った直近2セットを見せて。前のセットの2番を基準に、最新セットの3番と tone_compare で比べて。パームミュートの低域が音量差を差し引いても減ったか知りたい。まだ送らないで。

会話を変えても、24時間以内に送った案を新しい順に確認できます。標準は3セット、最大8セットです。同じ一覧で `asset_group` が一致する案は NAM と Cab が共通です。設定の異なる2〜3案を選びます。いま `tone_shape` で作った未送信の案も混ぜられます。

`focus` に `palm` を指定すると、リフ全体に加えてパームミュート区間だけの差も分かります。`soft`（弱い音）、`hard`（強い音）、`bright`（高音）、`chord`（コード）、`silence`（無音入力）も選べます。区間の片方が無音なら、その区間の dB 差は表示されません。`loudness_trim_db` は全体のラウドネスをそろえるための減衰量の目安です。自動では適用されません。

実際に聴く案が決まったら「今の比較結果の `plan_result` だけを `tone_stage` で AI タブに送って」と頼みます。選んだ順に最終設定をまとめた新しいセットが届きます。調整履歴を引き継いで音を詰めるには、元のセットと番号を指定してください。

## 4. ロードして聴き比べる

1. [実機の起動前確認](../README.md#play-through-your-own-hardware)に従い、接続先を確認し、物理音量を下げ、DIRECT MONITOR と LOOPBACK を両方 OFF にします。
2. 別の端末で `fretty tui --ai` を実行します。ここで実際の音声デバイスがミュート状態で開きます。すでに Amp 画面にいる場合は **m** でミュートして **Shift+A** を押します。AI タブを開いたまま新しい提案が届いた場合は **F5** で更新します。
3. 最初は最新セットが開きます。`[` で古いセット、`]` で新しいセットへ移動します。F5 でも選択は変わりません。期限切れなら F5 で更新して別のセットを選びます。NAM 名と設定を確認し、**↑ / ↓** で選んで **Enter** を押します。先頭の案なら **Enter** だけです。切り替える前に必要な編集は保存してください。
4. **Muted** 表示と無音を確認し、軽く弾いて **PRE** を確認します。入力がクリップする場合はインターフェイスの入力ゲインを下げます。問題なければ **u** で音を出します。
5. **w** でロード済みセット内の次の案と比較します。ファイルや役割、クレジット、Gate、アンプ設定、FX、Room／Reverb の Mix が変わるときはミュートして読み直します。先頭の IN と Bass・Middle・Treble の上昇分だけを足して 3 dB を超えるときも同様です。手順4の確認を繰り返します。素材の変更が表示されたら **Shift+A** → **F5** で再確認します。気に入ったら **s** で Rig として保存し、終了時は **m** で無音を確認して **q** を押します。

Library の **F4** で候補を下書きに取り込めます。試奏と保存は別の操作です。差分表の ΔIN は先頭段の入力、ΔEQ は最終 EQ の変化量です。取り込める v5 の候補は、表の下にスロット番号と GAIN、trim、PRES（Presence）、RES（Resonance）が並びます。この4項目は保存した値です。下にスクロールしてセット ID と素材を照合できます。置き換えの確認画面でも選んだ案の設定を確認してください。

取り込むと v5 は保存したアンプ設定、旧形式は GAIN 0 dB、Level trim オフになります。別スロットと NAM のサイズは既定に戻ります。切替先だけに値がある場合、補償だけがオンの場合、サイズが `smallest` の場合も確認が出ます。**n** または **Esc** で中止、**y** で置き換え、取り込み後は下書きで **u** を押すと元に戻せます。

もう少し調整したいときは、OpenCode にこう頼めます。

> 直前に AI タブへ送った2番の設定を基準に、同じ NAM と IR のまま高域をさらに 1 dB、2 dB 下げた案を作って。tone_refine と tone_stage で今回の比較用に送ってください。

新しい提案は自動で音を変えません。**Shift+A → Enter** で基準の音をロードし、**w** で調整案へ進みます。

## うまくいかないとき

- **tone_prepare が見つからない**場合は、実行ファイルが新しいか、`--allow-stage` があるかを確認します。既定は16ツールです。`--allow-stage` で2ツール、`--allow-songs` で4ツール、`--allow-di` で3ツール、`--allow-profile` と `--allow-guitar` で各1ツール増えます。参照 WAV は `--reference WAV` で1ツール、または `--allow-reference` で2ツール増えます。
- **No AI proposals** の場合は、OpenCode と FretTTY が同じユーザー、XDG 設定、キャッシュを使っているか確認します。候補は24時間有効です。Library セッションでは [F4 で下書きに取り込む](tone.md#optional-f4-handoff)方式になります。
- **unavailable** の場合は、ファイルの移動や変更を確認します。Downloads の場合は `tone_downloads` で選び直してから、もう一度準備します。
