# PR 8a　TONE3000 公式 API の導入判断

**現在の運用**　モデルは手動で取得し、[ローカルフォルダーから読み込む](rig.md)。公式 API 連携の続き（PR 8f）は保留。以下は再開時のための調査記録。

## Get NAM の再確認（2026-12-18）

[公式 Integration Guide](https://github.com/tone-3000/api)、[API v1 と表示要件](https://www.tone3000.com/api)、[API 規約](https://www.tone3000.com/api/terms)、[一般規約](https://www.tone3000.com/terms)、[プライバシーポリシー](https://www.tone3000.com/privacy) を照合した。以下は従来の調査記録に対する更新。

- Linux デスクトップでシステムブラウザから `http://127.0.0.1:<一時ポート>/callback` に戻す構成は、公式ガイドのループバック例に沿う。ポートの事前登録は不要。FretTTY 用の公開 `client_id` は未確認。実ブラウザや実アカウントでは試していない。
- 認証後の一覧には作者の画像等、読み込んだ段には音色画像とブランド表示が必要。文字による代替、配布区分、相互宣伝、利用者のデータ削除と取得済み素材の保持範囲が未確定。限定一覧の提供だけでは表示条件を満たせないため、おすすめや人気順の一覧は出さない。
- 公式は `model_url` への Bearer 認証を案内している。許可すべき HTTPS 配布先とファイル全体の独立したダイジェストは未確認。`content_hash` が識別するのは NAM の重みであり、配布ファイルの SHA256 として扱わない。引き続き [本番ゲート](../internal/tone3000/transport.go) は無効。実サービス向けの保存処理も用意しない。

[Get NAM の結合試験](../internal/tui/get_nam_test.go) ではブラウザ役と合成 NAM 専用の保存先を注入する。好みはローカルで選び、Select に `format=nam`、`gears=amp-cab`、`architecture=1` を指定。一覧でも A1 を明示する。A2 の互換性は未検証。選択した公開 Tone のみを扱い、タグの一致を理由として表示する。形式・機材・タグは Tone 単位で、同じ作品内では同順位のため公式順を維持する。該当タグがなければ Unknown。人気や名前から音質を推定しない。

確定後にだけ 1 件を要求し、配布元を模した別管理の固定 SHA256 と照合する。保存はテスト用ディレクトリに限り、手動 Keep の検証と帰属記録を通す。My Tones に戻り該当行を選択するだけで再生状態は変えない。リリース版は [手動での試奏と保存](../README.md#play-one-local-file) を使う。

## 以前の調査記録

2026-12-17、#64 マージ後の develop（8d3bbe2）で公開資料を確認。PR 8a の対象は調査と計画。キー発行、認証、API 呼び出し、素材取得、問い合わせは行っていない。

**通常の Linux デスクトップで認証と単一モデル取得は技術的に可能。現行の文字だけの TUI での製品連携は保留する。** TONE3000 の公式サイトで選択しても、読み込んだ段に画像とマークを表示する要件が残る。文字代替の可否が確認できるまで実サービスを有効にしない。以下では公式の条件と FretTTY 側の提案を区別する。

## 利用条件と範囲

[API Terms of Service](https://www.tone3000.com/api/terms)（2026-11-17 発効）と [API の Commercial Terms、Cross-Promotional Guidelines](https://www.tone3000.com/api) に基づく。キー生成または API 利用で規約への同意となる。[一般規約](https://www.tone3000.com/terms)、[プライバシーポリシー](https://www.tone3000.com/privacy)、[共有ガイド](https://www.tone3000.com/guides/tone-sharing-guidelines)も適用される。提供開始前に再確認する。

- 評価・開発は無償。独立開発者として配布する場合、デザインと相互宣伝の条件を満たすと現時点では無償で、通常の事前承認は不要。企業・ブランド製品は商用契約と公開・発表前の審査承認が必要。FretTTY の配布区分は未確定。
- 独立開発の通常経路は Select、Load Tone と限定一覧（お気に入り、取得済み、自作、トレンド、新着）。技術的に呼べる全 API を配布版で使えるとは解釈しない。通常デスクトップの独自全件検索、類似検索、音声送信、学習、有料コンテンツは計画外。
- 利用者本人の認証と明示要求を単位とする。一括取得、スクレイピング、カタログの複製・キャッシュ、無断の先読み・同梱、再配布、アカウント共用、独自ブランドへの置換を行わない。NAM 形式のローカル対応は API 利用と独立している。
- 作者名、メタデータ、個別ライセンスと帰属表示を保つ。必要最小限の利用者データだけを扱い、権限取消・削除要求時に削除する。連携で取得したモデルの保持範囲は要確認。既存の利用者所有ファイルと区別する。
- 製品内に「Powered by TONE3000」を表示する。[公式サイト](https://www.tone3000.com/)へのリンクは製品、README、文書、製品ページなどに掲載できる。公式ロゴを改変せず、無許可で提携・認定を示唆しない。製品ページでのロゴ・利点・リンク、SNS 告知と動画、紹介者による実演、販促媒体での紹介が指針にある。README のみで十分か、該当媒体がない場合の対応は未確認。

## 画面ごとの判断

[Design Requirements の 1〜7](https://www.tone3000.com/api) の配置例には裁量がある。画像やロゴを文字に置き換えられるとの明記は見当たらない。

| 場面 | 公式要件と FretTTY での扱い |
|---|---|
| 入口・初回 | [ライブラリ](../internal/tui/library.go)の段追加・変更から開く。未認証時に利点を紹介し、続行操作から公式 Select に進む。正式ロゴを最初に見せ、短縮マークはその後に使う。紹介文で公式提携をうたえるとは仮定しない。 |
| 一覧 | 認証後の一覧に音色画像、機材名・種類、形式、作者名・アバター、ブランド、ログイン中の利用者名・アバター。お気に入り・自作・取得済みへの導線、常設の Select 導線、抜粋時の追加閲覧リンクが必要。TONE3000 の公式サイトでどこまで満たせるか確認する。 |
| 読み込んだ段 | 音色画像と公式マークを段内に表示。余裕があればタイトル・種類・形式・作者も表示。[38 列 × 10 行の端末](../internal/tui/panel.go)では画像を保証できない。外部ブラウザだけでは段内表示を満たせない。 |
| 詳細 | 一覧と段から開けるようにし、画像、タイトル、機材種別、形式、作者名・アバター、モデル選択を表示。余裕があれば作者の説明も表示。端末内のファイル名一覧だけでは不足する。 |

## 認証と取得の設計案

[API v1 の Authentication、Device Authorization、Select、Load Tone、Models、Types](https://www.tone3000.com/api) を参照。以下のパスは公式サイトの `/api/v1` 配下。

1. 通常はシステムブラウザで `GET /oauth/authorize`。FretTTY 用の公開 `client_id`、登録した戻り先、`response_type=code`、毎回ランダムな `state`、PKCE S256 を使う。サーバー用 secret は配布しない。短命のループバック受信を候補とし、許容 URI とポート条件は登録前に確認する。
2. 初回は `prompt=select_tone`。既知 ID は `prompt=load_tone` と `tone_id`。戻り先と state を検証し、エラー、必須項目の欠落、再使用、期限切れを拒否。メニューバーから閉じると `canceled=true` と認可コードが同時に返る場合がある。FretTTY では取消を優先し、コード交換も Tone 取得も行わない。`POST /oauth/token` にコード、verifier、同一の戻り先、公開 ID、`grant_type=authorization_code` をフォーム送信する。Load では代替 Tone が返り得るため、元の選択を自動置換しない。
3. 初版はトークンをメモリ内だけに限定し、期限切れ後は再認証。コード、トークン、認証 URL、応答本文をログ・診断・設定・Rig に残さない。認証を開始しない限り通信しない。
4. ブラウザ起動またはリダイレクト受信ができない場合のみ Device Authorization を別途検討。`POST /oauth/device_authorization` には公開 `client_id` を送り、PKCE、prompt、redirect_uri を渡さない。利用者に確認先とコードを示し、指定間隔でトークンを照会。保留時は間隔維持、slow_down で 5 秒延長、拒否・期限切れ・取消で終了。通常版の権限制限を回避する用途には使わない。
5. 返却 ID で Tone を確認し、下記の公開条件を満たした場合のみ、`GET /models?tone_id=…&page=…&page_size=…` を利用者操作に合わせてページ送りする。既定 10 件、最大 300 件。NAM は選択と一覧の両方で architecture 省略時に A2 となるため A1 と区別する。モデル選択と同一ファイル内の推論サイズは独立。既定の毎分 100 要求を守り、429 時は待機する。
6. 明示選択した 1 件の `model_url` にのみ Bearer で要求する。送信先を検証し、別オリジンに資格情報を転送しない。Tone 一括 ZIP は承認パートナー専用。取得物はサイズ・形式を検証し、実バイトの SHA256 を算出する。API の `content_hash` は重み・サンプルの識別子で、ファイル SHA256 と兼用しない。
7. 初版候補は `Tone.is_public` が明示的に true の場合に限定し、false・null・欠落時はモデル一覧とファイルを取得しない。非公開の `Tone.url` には共有トークンが含まれ得る。[保存処理](../internal/library/save.go)はクエリ付き source を拒否する。クエリを削って公開 URL とみなさず、安全な公開配布 URL のみを許可し、作者・ライセンス・出典が確認できない場合は取り込まない。保存可否が確定するまで永続化しない。

## PR 分割案と完了条件

| 順序 | 範囲 | 確認すること |
|---|---|---|
| 8a | 公開資料と既存コードの照合 | 表示、配布、保持について未確定事項を記録 |
| 8b | [文字端末の画面案](tone3000-tui.md)と問い合わせ下書き（未送信） | 架空データで入口・段・詳細・再読込を検討。文字代替が認められなければ、画像対応環境限定案の可否を判断。満たせなければ製品への組み込みを保留 |
| 8c | [Select と OAuth のモック試験](../internal/tone3000/select_test.go) | 実サービス接続なし。state 不一致、コード有無両方の取消、期限、再送、ログ漏れ、受信終了をテスト |
| 8d | [Tone 詳細とモデル選択、Load のモック試験](../internal/tone3000/models_test.go) | ページ境界、空一覧、A1/A2、代替 ID、公開状態が不明な場合、401/403/404/429、先頭の自動取得がないこと |
| 8e | [選択した 1 件の取得・出典管理のモック試験](../internal/tone3000/download_test.go) | 中断・破損・容量超過・転送先変更・取消時に結果を返さず、再選択なしで再取得できないことを検証。ファイルや Rig への書き込みは行わない |
| 8f（保留） | [再開条件](local-roadmap.md)を確認後に判断 | 配布条件、公式表示、利用者データ削除、公開 ID と戻り先を再確認。明示操作時のみ通信し、回線断でも既存ローカル演奏・ミュート・終了が独立して動くことを検証 |

通信・認証は DSP、音声 callback、Rig から分離する。Device Authorization は必要になった場合に独立 PR とする。類似検索は個人向け権限の確認後に再評価し、音声送信は送信先・保存の説明と毎回の明示同意を別途必要とする。

### 8b で公式窓口に確認したい事項

問い合わせ先は公式資料記載の support@tone3000.com。送信は別途許可後に行う。

- 文字端末で段の画像・マークを文字と詳細リンクで代替できるか。公式の Tone 型で `images` が null または空の場合の代替表示は何か。画像対応端末限定の場合、再起動後やオフライン時の表示をどう扱うか。
- カタログの閲覧を TONE3000 の公式サイトへ委ね、端末では選択した Tone の詳細表示とモデル選択を行う構成で十分か。初回 Select と既知 ID の Load の使い分け、提携を示唆しない紹介文は適切か。
- 個人 OSS で製品ページを README とする場合の相互宣伝の範囲は何か。
- 明示取得した 1 件と帰属表示用画像をどこまで端末に保持できるか。権限取消をどう検知し、どのデータを削除すべきか。

## PR 8c　ローカルの Select 検証

#66 マージ後の develop（593fe5c）から、表示要件への回答に依存しない認証処理だけを検証した。[実装](../internal/tone3000/select.go)はプレイヤーから参照されず、接続先は HTTP の `127.0.0.1` と明示ポートに限定する。実サービスの URL、実際のキー、ブラウザ起動処理は含まない。問い合わせは未送信で、製品への組み込みは保留中。

- テストの HTTP クライアントがブラウザを代行する。モックの認可サーバーは Select 要求を受けて一時的なループバック受信先にリダイレクトし、コード交換時に verifier から S256 を再計算して照合する。
- 試行ごとに独立した乱数で state と verifier を作る。受信先のホスト・パス・メソッドを確認し、最初の該当コールバックで試行を終了する。state の不一致、欠落、重複、認可コードを伴う取消では交換しない。再送で二重に交換しない。試行全体の上限は暫定 2 分で、呼び出し元が短縮・中断できる。
- トークン交換は環境プロキシとリダイレクトを使わない。応答を 64 KiB に制限し、HTTP 200 でも OAuth エラーを含む応答や Bearer 形式に合わないトークンを拒否する。失敗時は URL や本文をエラーに含めない。成功時の Tone ID、アクセストークン、有効期限はメモリ内だけに保持する。更新トークンは利用しない。

検証にはループバックの待受が必要。外部サービスと音声機器は不要。

```sh
export GOWORK=off GOTOOLCHAIN=local
CGO_ENABLED=0 go test -count=1 -cover ./internal/tone3000
CGO_ENABLED=1 go test -race -count=5 ./internal/tone3000
```

モックの合格からは、実サービスで登録可能な戻り先や実際のブラウザ動作、公式の表示要件への適合は判断できない。

## PR 8d　Tone 詳細、モデル選択、Load Tone のローカル検証

#67 マージ後の develop（5a9990a）から、[認証](../internal/tone3000/select.go)と[候補の管理](../internal/tone3000/models.go)を接続した。8c と同じ検証コマンドを使う。通信先は認証したループバックのモックに限定し、プロキシとリダイレクトを経由しない。ブラウザ役のテストクライアントだけが認可時に指定したコールバックへ戻る。CLI・TUI・Rig への反映、モデル本体の取得、実サービスへの接続、問い合わせ送信は行わない。

1. ID 未指定時は Select、正の ID を指定した場合は Load Tone を使う。PKCE と state の検証は共通。指定 ID と返却 ID が異なる場合は返却された候補の詳細だけを確認し、利用者がその ID を承認するまで一覧を要求しない。元の Rig は変更しない。
2. 返却 ID に対応する公開 Tone のタイトル、作者、説明、機材、形式、ライセンス、出典を扱う。非公開・公開状態不明・出典にクエリを含む場合や、作者・利用条件が欠ける場合はそこで止める。出典 URL にはアクセスしない。
3. [表示案](tone3000-tui.md)に合わせて 1 ページ 3 件とした。NAM は A1 または A2 を指定し、IR はフィルターなし。ページ移動や種類変更で選択を解除する。空一覧も未選択とし、同名でも現在のページのモデル ID で選ぶ。先頭の自動選択も先読みも行わない。
4. メタデータ取得は 1 回 15 秒、応答 1 MiB を暫定上限とし、認証期限や呼び出し元の取消を優先する。401、403、404、429 を区別し、自動再試行しない。HTTP 200 でもエラーが併記された詳細・一覧は拒否する。空一覧は総件数と総ページ数を確認し、欠落や null と区別する。ページ取得に失敗したときは古い候補を残さない。

[モック試験](../internal/tone3000/models_test.go)では代替候補の承認、取消、ページ境界、重複 ID、別 Tone の混入、破損応答、トークンの非表示も確認する。形式名やページの件数・構造は合成応答に基づく。実サービスとの互換性は未確認。モデル取得 URL は保持せず、選択した 1 件の再確認と取得は 8e に分ける。

## PR 8e　選択した 1 件の取得と検証

#68 マージ後の develop（4e2c5f9）から、[取得処理](../internal/tone3000/download.go)をローカルモックに限定して追加した。8c と同じコマンドで[合成 NAM・IR の試験](../internal/tone3000/download_test.go)を実行できる。実サービスへの接続、問い合わせ送信、CLI・TUI・音声経路への組み込みは行っていない。

1. 画面の所有者が操作を直列に処理する。選択済みのモデル ID と確認した ID が一致する場合に限り、選択を 1 回消費する。再送・取消・失敗後は再選択が必要。代替 Tone の承認を省略できない。
2. 公開 Tone の詳細を再確認し、作者名・作者 ID・ライセンス・出典などが変わっていれば中止する。返却された `user_id` と `user.id` が矛盾する場合も拒否する。選択した ID の `GET /api/v1/models/{id}` で Tone ID、モデル ID、名前、アーキテクチャを照合する。モック専用の `/files/{id}` と同一のホスト・ポートを含む完全な URL に一致したときだけ本体を要求する。別の取得先やリダイレクトには追従しない。
3. 本体は NAM 16 MiB、IR 1 MiB を上限に読み、受信したファイルの SHA256 を呼び出し元が別途指定した期待値と照合する。テストではリポジトリの合成 NAM の固定値と、生成した PCM16 WAV の送信前の値を使う。API の `content_hash` は使わない。期待値の欠落・不正時には要求しない。
4. 一致後に [NAM 読み込み](../internal/dsp/nam.go)または [IR 検証](../internal/dsp/ir.go)を行う。IR は用途未指定の短い WAV の範囲。成功時だけ検証済みバイト列、SHA256、Tone とモデルの識別情報、作者、ライセンス、公開配布 URL をメモリ内で返す。認証情報、取得 URL は結果に含めない。結果を fmt で整形しても本体や出典は表示しない。
5. 部分受信、容量超過、取消、形式不正、ハッシュ不一致では結果を返さず自動再試行もしない。ファイルや Rig に書き込む処理がなく、失敗時に一時ファイルの削除も不要。再選択時には先頭から取得する。

モック専用 URL と信頼できる期待値は試験上の前提。実サービスでの配信先、初回取得時にファイル SHA256 を独立して入手できるか、利用者端末での保持条件は未確認。初回に自分で計算した値だけでは配布元との一致を証明できない。公式の表示要件とこれらの条件を確認するまで実サービス接続は保留する。

## Library integration under test

F7 in Library identifies the public TONE3000 source. The release entry reports that integration is unavailable. The test harness injects a browser stand-in and a loopback service, with no credential or download origin in the release configuration.

The mock workflow opens Browse or Load Tone explicitly, confirms a changed Tone ID, and displays public provenance before requesting any models. It requests one page at a time and checks the selected model again on confirmation. The initial fixture workflow requests A1 for NAM and checks the actual downloaded file against the decoder and an independently pinned SHA256. The test fixture enters the F7 stage preview only after a separate staging action. Keep is unavailable for the temporary fixture.

The production enablement decision still depends on a FretTTY publishable client ID, approved origins for authenticated downloads, independent file digests, attribution and distribution requirements, and conditions for retaining and deleting a requested model. A fixed HTTPS transport for API traffic remains behind that gate. Public API documentation and design requirements do not establish approval for a text-only integration or local asset retention.
