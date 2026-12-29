# DeckReel Windows 試作版

以下は現在の Windows 試作版の手順です。今後は[移植計画の共通化方針](../docs/migration-plan.md#共通化の方針)に従い、Windows・macOS ともに FFmpeg と FFprobe の同梱をやめ、アプリ内から初回インストールと更新を行う方式に移行します。

`next/` 内の DeckReel 次世代版には [GNU GPL バージョン3](LICENSE)（`GPL-3.0-only`）を適用します。外部ライブラリや同梱ツールには、それぞれのライセンスが適用されます。

Windows x64、Go 1.27.5、WebView2、デスクトップ版 PowerPoint、VOICEVOX で確認。PowerShell で `next` に移動して実行する。

```powershell
go run ./buildtools
.\work\DeckReel.exe
```

通常ビルドは gyan.dev の FFmpeg release essentials の SHA256 を取得し、変更時だけ ZIP を再取得する。検証後に FFmpeg と FFprobe をアプリに埋め込む。取得済みの依存関係と ZIP を使う場合は `go run ./buildtools -offline`。Go の依存関係もローカルに必要。Node.js、Wails CLI は不要。

VOICEVOX を起動して PPTX と話者を選択し、保存先を確認して「動画を作成」を押す。PowerShell の COM 操作で PowerPoint から画像を取得する。読み辞書は現行版と同じ JSON 配列を指定できる。スライドごとの映像と音声はユーザーのキャッシュディレクトリ内の DeckReel に残る。取り扱いに注意する。

解像度は 1920×1080（初期値）、1280×720、960×540、768×432 から選択する。縦横比は 16:9、フレームレートは 2fps 固定。元の比率が異なる場合は黒い余白を付ける。48 kHz の音声では 24,000 サンプルが1フレームに相当する。読み上げ後に0.5秒を加え、次のフレーム境界まで無音で埋める。空ノートの表示は3秒固定または除外。音声は結合時に AAC に変換する。動画の公開前に使用した音声の規約とクレジットを確認する。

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

## FFmpeg と FFprobe の更新

右上の FFmpeg のバージョンを押し、「更新を確認」を選ぶ。新しいリリースがあれば「更新する」で両方を取得できる。起動時と動画作成時に配布元への通信は行わない。

更新版は `%LOCALAPPDATA%\DeckReel\ffmpeg` に保存する。配布元の SHA256 と照合し、両ツールが指定版として起動できた場合に切り替える。更新は次の動画作成から有効。更新データが失われた場合やチェックサムが不一致の場合は同梱版を使う。DeckReel 本体と他のアプリの FFmpeg は変更しない。

## 単体テスト

Windows の新しい PowerShell で `next` に移動し、次を実行する。ビルド前でも実行できる。Go の依存モジュールを取得した後は外部通信や PowerPoint、VOICEVOX、FFmpeg のインストールは不要。下記の実機テスト用環境変数は設定しない。

```powershell
go test -count=1 -cover ./...
go vet ./...
```

ファイル別に確認する場合は `go test -count=1 -coverprofile=coverage.out ./...` と `go tool cover -func coverage.out` を使う。カバレッジは Go の文を実行した割合。画面操作や動画の見た目は含まない。

テスト用の PPTX はメモリ上で組み立て、音声 API と配布元の応答は模擬する。変換のテストでは外部アプリの呼び出しだけを差し替え、キャッシュの破損、再開、処理中止、出力先の競合を一時フォルダーで検証する。

## 実機テスト

ビルド後、PowerPoint が閉じている状態で実行する。テストでは一時フォルダーに4種類の解像度で動画を生成し、出力形式とキャッシュの再利用を検証する。配布元への接続確認も行う場合は `$env:DECKREEL_CHECK = "1"` を設定する。

```powershell
$result = .\tests\export.ps1
$env:DECKREEL_FIXTURE = $result[0]
$env:DECKREEL_VOICEVOX = "1"
$env:DECKREEL_MOVIE = "1"
$env:DECKREEL_INSTALL_TEST = "1"
go test -tags "production,desktop" -count=1 ./...
```
