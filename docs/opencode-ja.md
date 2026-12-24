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

### 手元の NAM から似た音を探す

> 「Sunset Clean」に近い音で、もう少し低音が締まっていて、ピッキングの強弱が出る NAM を探して。tone_search で基準を確認してから tone_similar の tighter_responsive で全ページを調べて、上位3件の違いを教えて。まだ送らないで。

`similar-tones` プロンプトでも開始できます。基準にはローカル NAM の `id` と `sha256` を渡します。`query` は候補だけを絞ります。1ページにつき最大16件を測定し、`next_offset` があれば次の `offset` に指定します。全ページの `distance_db` が小さい順に並べ、`vs_reference` で実際の変化の向きと大きさを確認します。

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

### 気に入った案をもとに音を詰める

> 直前の2番を基準に、低音を締めて中域を前に出したい。tone_shape の tighter で軽めと強めの2案を作り、tone_evaluate で元の案と比べて。音量差と音色の変化を分けて教えて。まだ AI タブには送らないで。

`tone_shape` は同じ NAM、Cab、Gate と調整履歴を引き継ぎ、元の案を先頭に残します。直前の案なら `base`、AI タブに送った案なら `batch` と `stage_slot` で選びます。

| 希望 | goal | 同時に動かす項目 |
|---|---|---|
| 低音を締めて前に出す | `tighter` | 低域 ↓ 中域 ↑ |
| 高域の角を丸める | `warmer` | 高域 ↓ 中域 ↑ |
| 明るく軽くする | `brighter` | 低域 ↓ 高域 ↑ |
| 厚みを出す | `fuller` | 低域 ↑ 中域 ↑ |
| 歪みを減らして高域を出す | `cleaner` | NAM 入力 ↓ 高域 ↑ |
| 低域を抑えて歪みを増やす | `more_drive` | 低域 ↓ NAM 入力 ↑ |

標準では元の案から各項目を 1 dB、2 dB 動かした案を作ります。`amounts_db` で 1〜3 dB の整数を重複なく1つか2つ指定できます。設定範囲を超えると全案が取り消されるので、調整幅を小さくしてください。

測定結果の `settings` は調整後の設定値です。`vs_reference` の `rms_db` は全体の音量差、`low_balance_db`、`mid_balance_db`、`high_balance_db` は全体のRMSをそろえたときの帯域ごとの差です。たとえば、テスト用の合成 NAM で Tight の Gate を −50 dB にして `tighter` を 2 dB 指定すると、全体は約 +0.23 dB、低域は約 −0.68 dB、中域は約 +0.68 dB でした。結果は NAM によって変わります。比較の基準は `reference_candidate` で確認できます。

**余韻が切れる場合**は、同じ案で Gate の閾値を下げて試します。Gate が有効な案だけ調整できます。

> 直前の Tight を基準に、tone_refine で gate_threshold_db だけ −2 dB と −3 dB に調整して。−48、−50、−51 dB の比較を tone_stage で今回だけ送って。

**複数の値を自分で決める場合**は、次のように頼みます。

> 同じ NAM と IR のまま tone_plan の version 3 で Gain +1、低域 −1、中域 +2、高域 −2 dB、Gate −60 dB の案と、Gate だけ OFF の案を作って。tone_evaluate で測定して、今回は AI タブに送ってください。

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
5. **w** でロード済みセット内の次の案と比較します。NAM や IR、Gate 設定が変わる場合や、Gain と EQ の上昇分の合計が 3 dB を超える場合は、再びミュートされます。手順4の確認を繰り返します。気に入ったら **s** で Rig として保存し、終了時は **m** で無音を確認して **q** を押します。

Library の **F4** は候補を draft に入れる操作です。Amp での試奏や Rig の保存とは別です。

もう少し調整したいときは、OpenCode にこう頼めます。

> 直前に AI タブへ送った2番の設定を基準に、同じ NAM と IR のまま高域をさらに 1 dB、2 dB 下げた案を作って。tone_refine と tone_stage で今回の比較用に送ってください。

新しい提案は自動で音を変えません。**Shift+A → Enter** で基準の音をロードし、**w** で調整案へ進みます。

## うまくいかないとき

- **tone_prepare が見つからない**場合は、実行ファイルが新しいか、`--allow-stage` があるかを確認します。読み取り専用では11ツール、受け渡し有効時は13ツールです。
- **No AI proposals** の場合は、OpenCode と FretTTY が同じユーザー、XDG 設定、キャッシュを使っているか確認します。候補は24時間有効です。Library セッションでは [F4 で下書きに取り込む](tone.md#optional-f4-handoff)方式になります。
- **unavailable** の場合は、ファイルの移動や変更を確認します。Downloads の場合は `tone_downloads` で選び直してから、もう一度準備します。
