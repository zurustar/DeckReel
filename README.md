# DeckReel v0.3.0

PowerPoint のスライドと発表者ノートから、VOICEVOX のナレーション付き MP4 を作成するデスクトップアプリです。Windows x64 と Apple Silicon Mac に対応します。

## ビルドと起動

v0.3.0 はソースコードで配布します。[リリースページ](https://github.com/zurustar/DeckReel/releases/tag/v0.3.0) の「Source code (zip)」を展開するか、`git clone --branch v0.3.0 https://github.com/zurustar/DeckReel.git` で取得してください。旧 Mac 版から移行する場合も Go でビルドします。CLI はありません。

Go 1.27.5 を使います。Mac では Xcode Command Line Tools も必要です。リポジトリのルートで次を実行してください。

```sh
go run ./buildtools
```

| 環境 | 起動するファイル | 補足 |
| --- | --- | --- |
| Windows x64 | `dist/DeckReel.exe` | WebView2 が必要です。 |
| Apple Silicon Mac | `dist/DeckReel.app` | ローカル検証用にアドホック署名します。 |

Go の依存関係が揃っていれば `GOPROXY=off` の環境で `go run ./buildtools -offline` を使えます。Node.js、Wails CLI は不要です。

## 動画を作成する

デスクトップ版 PowerPoint と VOICEVOX を用意してください。FFmpeg と FFprobe は同梱していません。初回は「配布版を確認」→「インストール」を選びます。既存の有効な更新版がある場合はそのまま使えます。

VOICEVOX を起動して PPTX と話者を選択し、保存先を確認して「動画を作成」を押す。Windows は PowerShell の COM 操作で画像を取得し、Mac は AppleScript で書き出した PDF を Core Graphics で画像化する。読み辞書は旧 Swift 版と同じ JSON 配列を指定できる。動画を作成するたびに対象スライドすべての映像と音声を作り直す。作業中は一時的にディスク容量を使い、完了・中止・エラー時に作業フォルダーを削除する。強制終了時には一時ファイルが残る場合がある。旧版のスライドキャッシュは読み込まず、自動削除もしない。

解像度は 1920×1080（初期値）、1280×720、960×540、768×432 から選択する。縦横比は 16:9、フレームレートは 2fps 固定。元の比率が異なる場合は黒い余白を付ける。48 kHz の音声では 24,000 サンプルが1フレームに相当する。読み上げ後に0.5秒を加え、次のフレーム境界まで無音で埋める。各スライドの読み上げの前にも0.5秒の無音を入れ、スライドの表示より先に音声が始まらないようにする。各スライドの長さは音声の長さから計算する。空ノートの表示は3秒固定または除外。音声は結合時に AAC に変換する。動画の公開前に使用した音声の規約とクレジットを確認する。

## 音声クレジットの確認

「動画を作成」を押すと、動画に含めるスライドのテキストに選択した話者の表記（例 `VOICEVOX:ずんだもん`）があるか確認する。見つからない場合は表記忘れを防ぐために確認画面を表示する。利用規約への適合は判定しない。表記例をコピーする、設定に戻る、そのまま動画を作成する、のいずれかを選べる。元の資料には書き込まない。

空白や全角コロンの違いは許容する。発表者ノートや非表示・除外対象のスライドは検索しない。画像やマスター内の文字、実際の表示位置や読みやすさは判定できない。公開前に [VOICEVOX の案内](https://voicevox.hiroshiba.jp/qa/) と各話者の規約を確認する。

## 読み辞書

「読み辞書」の「書き方」で例をコピーし、UTF-8 の JSON ファイルに保存する。「JSON を選択」で読み込む。

```json
[
  {"from": "API", "to": "エーピーアイ"},
  {"from": "生成AI", "to": "せいせいエーアイ"}
]
```

上から順に大文字・小文字を区別して文字列を置換する。空の from は使えない。置換結果も次の規則の対象になる。元のノートと VOICEVOX の辞書は変更しない。

## FFmpeg と FFprobe の導入・更新

起動時にローカルの保存データを検証し、使用中の版を右上に表示する。未導入・破損時はインストール画面が開く。更新する場合は右上のバージョンを押し、「更新を確認」→「更新する」を選ぶ。起動時や動画作成時に配布元への通信は行わない。

Windows は [gyan.dev](https://www.gyan.dev/ffmpeg/builds/) の共通 ZIP、Mac は [Martin Riedl](https://ffmpeg.martin-riedl.de/) の arm64 安定版 ZIP 2件を取得する。配布元の SHA256、両ツールの起動とバージョン、libx264 の有無を確認してから切り替える。更新失敗時は有効な旧版を維持する。システムや他のアプリの FFmpeg は変更しない。

保存先は Windows が `%LOCALAPPDATA%\DeckReel\ffmpeg`、Mac が `~/Library/Caches/DeckReel/ffmpeg`。この ffmpeg フォルダーを削除した場合は再インストールが必要。

## 単体テスト

リポジトリのルートで、次を実行する。ビルド前でも実行できる。Go の依存モジュールを取得した後は外部通信や PowerPoint、VOICEVOX、FFmpeg のインストールは不要。下記の実機テスト用環境変数は設定しない。

```powershell
go test -count=1 -cover ./...
go vet ./...
```

ファイル別に確認する場合は `go test -count=1 -coverprofile=coverage.out ./...` と `go tool cover -func coverage.out` を使う。カバレッジは Go の文を実行した割合。画面操作や動画の見た目は含まない。

テスト用の PPTX はメモリ上で組み立て、音声 API と配布元の応答は模擬する。変換のテストでは外部アプリの呼び出しだけを差し替え、全件再生成、一時ファイルの削除、処理中止、出力先の競合を一時フォルダーで検証する。

別の資料や保存先を選ぶと上書きのチェックは解除される。Node.js がある場合は `node --test tests/overwrite.cjs` で画面の上書き許可の引き継ぎを検査できる。

## 実機テスト

両 OS で環境変数 `DECKREEL_INSTALL_TEST=1` を設定し、`go test -count=1 -v -run TestInstallArchive ./internal/app` で一時フォルダーへの初回導入、短い動画の生成、再導入を検証できる。配布元への通信が発生する。

### 4解像度と音声同期の検査

`TestMovie` は 4:3 の `720.pptx`（白地に Slide 1〜3、2枚目は非表示、1・3枚目に読み上げノート）を使う。VOICEVOX を起動しておく。次は Mac で以前の検証画像を使う例。画像フォルダーには `720-1.png` と `720-3.png` を用意する。

```sh
DECKREEL_FIXTURE="$PWD/work/probe" DECKREEL_IMAGES="$PWD/work/images" \
DECKREEL_INSTALLED=1 DECKREEL_MOVIE=1 DECKREEL_LONG=1 \
go test -count=1 -v -run '^TestMovie$' ./internal/app
```

- `DECKREEL_IMAGES` を省略すると PowerPoint から実際に画像を取得する。指定時は保存済み画像を各解像度に合わせるため、PowerPoint 連携の検証は含まれない。
- `DECKREEL_INSTALLED=1` は DeckReel 専用の導入済みツールを使う。省略時は配布元から一時フォルダーに取得する。
- `DECKREEL_LONG=1` は最終回の結合リストを120回繰り返す。全フレームを元画像と比較し、各区間の音声を結合前の波形と照合する。
- 各読み上げ区間について、結合前の PCM の先頭0.5秒が無音であることと、長さが WAV から計算したフレーム数に一致することも検査する。長い原稿での余分な無音を確認するには、検証用 `720.pptx` の1枚目のノートを40秒以上の原稿に差し替える。短いクリップの繰り返しだけではこの不具合を検出できない。

### 画質の比較

Mac の PDF 経由と Windows の直接出力を同じ資料で比べる。資料は16:9の4枚で、3枚目は非表示。

- 1枚目：3840×2160 の画像（同心円の縞模様、細い縞）
- 2枚目：グラデーション、影、光彩、ぼかし、半透明、透過 PNG
- 4枚目：日本語と各 OS 固有のフォント、存在しないフォント、8〜40pt の文字、細線

1. どちらかの OS で、16:9 の白紙の PPTX を元に `quality.pptx` を作る。もう一方の OS には同じファイルを複写する。

   ```sh
   DECKREEL_QUALITY_BASE="$PWD/work/probe/960.pptx" DECKREEL_QUALITY_OUT="$PWD/work/quality" \
   go test -count=1 -v -run '^TestQualityFixture$' ./tests
   ```

2. 各 OS で製品と同じ `render` を使い、1920×1080 の `1.png`・`2.png`・`4.png` を空のフォルダーに保存する。PowerPoint が起動する。Windows では `-tags "production,desktop"` を付ける。

   ```sh
   DECKREEL_QUALITY_DECK="$PWD/work/quality/quality.pptx" DECKREEL_QUALITY_OUTPUT="$PWD/work/quality/mac-pdf" \
   go test -count=1 -v -run '^TestRenderQuality$' ./internal/app
   ```

3. 画像フォルダーを1か所に集めて比べる。最初のフォルダーを基準とする。各画像の PSNR と、差が最も大きい 32 ピクセル四方の位置を表示する。比較先のフォルダーには、差分図（`diff-*.png`）と3か所を2倍に拡大した切り抜き（`crops-*.png`）を書き出す。

   ```sh
   DECKREEL_COMPARE="$PWD/work/quality/mac-direct,$PWD/work/quality/mac-pdf,$PWD/work/quality/win-direct" \
   DECKREEL_COMPARE_OUT="$PWD/work/quality/cmp" go test -count=1 -v -run '^TestCompareRenders$' ./tests
   ```

Windows では画質比較用の資料を作成後、リポジトリ直下で `.\tests\coexist.ps1` を実行すると、編集中の同一資料との共存を確認できる。検証専用の複製を開いて未保存の変更を加え、画像出力後もその資料と編集内容が残り、保存済みファイルの内容が変わっていないことを検査する。

以下は Windows 用。PowerPoint が閉じている状態で実行する。テストでは一時フォルダーに4種類の解像度で動画を生成し、出力形式と再実行を検証する。動画の実機テストも配布元からツールを取得する。

```powershell
$result = .\tests\export.ps1
$env:DECKREEL_FIXTURE = $result[0]
$env:DECKREEL_VOICEVOX = "1"
$env:DECKREEL_MOVIE = "1"
$env:DECKREEL_INSTALL_TEST = "1"
go test -tags "production,desktop" -count=1 ./...
```

## リポジトリ構成

| ディレクトリ | 内容 |
| --- | --- |
| `cmd/deckreel/` | アプリのエントリーポイント |
| `internal/app/` | Wails との連携、動画生成、PowerPoint 連携、ツール更新 |
| `internal/fftools/`、`internal/pptx/`、`internal/voicevox/` | 配布ファイルの検証、資料の解析、音声合成 |
| `frontend/` | 画面と埋め込み対象の定義 |
| `buildtools/` | 両 OS 向けのビルド処理 |
| `tests/` | 画面や PowerPoint の検証。Go の単体テストは対象パッケージ内に配置 |
| `docs/` | 移植計画、引き継ぎメモ |
| `dist/`、`work/` | アプリの出力先と検証用の作業場所。どちらも Git 管理外 |

## 開発資料とライセンス

[作業ルール](AGENTS.md)・[移植計画](docs/migration-plan.md)・[検証状況と残作業](docs/handover.md)

旧 `next/` の Go・Wails 版が現在の開発対象です。従来の Swift 版（GUI・CLI）とそのビルド手順は Git 履歴にあります。`git show 2d2aa6d:README.md` で当時の説明を参照できます。

DeckReel には [GNU GPL バージョン3](LICENSE)（`GPL-3.0-only`）を適用します。外部ライブラリや外部ツールには、それぞれのライセンスが適用されます。
