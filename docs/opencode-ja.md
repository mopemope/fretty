# OpenCode で NAM の音を作って FretTTY にロードする

初回だけ OpenCode に FretTTY を登録します。次回からは **OpenCode に音を頼む → FretTTY で Shift+A → Enter** でロードできます。FretTTY をまだ開いていない場合は `fretty tui --ai` で候補一覧から始められます。

## 1. 手元の NAM を確認する

[Linux 版のインストール](../README.md#install-on-linux)と入出力の設定を済ませてください。実際に弾くには音声対応ビルドが必要です。まず端末で次を実行します。ここでは音は出ません。

```sh
command -v fretty
fretty version
printf '%s\n' '{}' | fretty tone guide --json
```

- `candidates` に名前があれば準備完了です。`要確認` でも次に進めます。
- `model_dir_unset` や `model_dir_missing` なら `fretty config paths` で設定ファイルを探し、TOML の `[audio]` より上の `model_dir` に既存の NAM フォルダを指定します。相対パスの起点は設定ファイルの場所です。
- `no_nam` なら [NAM の入手と保管](../README.md#keep-a-model-in-the-library)を確認してください。Downloads に置いただけのファイルは MCP の検索対象に入りません。配布元で条件を確認し、自分で入手したファイルを用意します。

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

名前が分かる場合は、次の例の `Sunset Clean` を手元の表示名に置き換えます。

> fretty の tone_prepare で「Sunset Clean」を準備して。今回の候補を AI タブに送ることを許可します。再生と Rig の保存は自分でします。

候補が1件だけで、表示名が完全一致し、Amp+Cab と記録済みなら、この依頼だけで候補が届きます。名前が分からなければ、音のイメージから始められます。

> fretty で、指弾きに合う温かいクリーンを探して。手元の NAM を優先し、完全に一致しない場合も代替候補を見せて。

候補を見て、配布元の説明と照らし合わせて返答します。

> 2番の NAM にします。配布元でキャビネット込みと確認しました。tone_prepare で今回の候補を AI タブに送ってください。

- **Amp+Cab / Full Rig** はキャビネット込みです。別の IR は不要です。
- **Head** の場合は「ヘッド単体です。手元の Cab IR を一覧にして」と頼み、使う IR を選びます。不明なら配布元で確認します。
- 毎回聞かれる場合は、[Keep in My Tones](../README.md#keep-a-model-in-the-library) で保管するときに Amp+Cab か Head を記録してください。チャットでの回答だけではファイルに記録されません。
- AI が返すピークやクリップ数は合成リフの測定結果です。初回の比較は原音設定、低域 −2 dB、高域 −2 dB の最大3案です。検索した NAM の番号と、設定案の番号は別です。

**AI タブへの送信完了**を確認します。候補を検索しただけでは届きません。エージェントは `batch` が返った場合にだけ完了と判断できます。

## 4. ロードして聴き比べる

1. [実機の起動前確認](../README.md#play-through-your-own-hardware)に従い、接続先を確認し、物理音量を下げ、DIRECT MONITOR と LOOPBACK を両方 OFF にします。
2. 別の端末で `fretty tui --ai` を実行します。ここで実際の音声デバイスがミュート状態で開きます。すでに Amp 画面にいる場合は **m** でミュートして **Shift+A** を押します。AI タブを開いたまま新しい提案が届いた場合は **F5** で更新します。
3. 最新の候補一覧で NAM 名と設定を確認し、**↑ / ↓** で選んで **Enter** を押します。先頭の案なら **Enter** だけです。切り替える前に必要な編集は保存してください。
4. **Muted** 表示と無音を確認し、軽く弾いて **PRE** を確認します。入力がクリップする場合はインターフェイスの入力ゲインを下げます。問題なければ **u** で音を出します。
5. **w** で次の案と比較します。条件によっては再びミュートされるので、同じ確認を繰り返します。気に入ったら **s** で Rig として保存し、終了時は **m** で無音を確認して **q** を押します。

もう少し調整したいときは、OpenCode にこう頼めます。

> 直前に AI タブへ送った2番の設定を基準に、同じ NAM と IR のまま高域をさらに 1 dB、2 dB 下げた案を作って。tone_refine と tone_stage で今回の比較用に送ってください。

新しい提案は自動で音を変えません。**Shift+A → Enter** で基準の音をロードし、**w** で調整案へ進みます。

## うまくいかないとき

- **tone_prepare が見つからない**場合は、実行ファイルが新しいか、`--allow-stage` があるかを確認します。読み取り専用では5ツール、受け渡し有効時は7ツールです。
- **No AI proposals** の場合は、OpenCode と FretTTY が同じユーザー、XDG 設定、キャッシュを使っているか確認します。候補は24時間有効です。Library セッションでは [F4 で下書きに取り込む](tone.md#optional-f4-handoff)方式になります。
- **unavailable** の場合は、ファイルの移動や変更を確認し、もう一度検索して準備します。
