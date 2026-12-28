# DeckReel Windows 試作版

Windows x64、Go 1.27.5、WebView2、デスクトップ版 PowerPoint、VOICEVOX で確認。PowerShell で `next` に移動して実行する。

```powershell
go run ./buildtools
.\work\DeckReel.exe
```

通常ビルドは gyan.dev の FFmpeg release essentials の SHA256 を取得し、変更時だけ ZIP を再取得する。検証後に FFmpeg と FFprobe をアプリに埋め込む。取得済みの依存関係と ZIP を使う場合は `go run ./buildtools -offline`。Go の依存関係もローカルに必要。Node.js、Wails CLI は不要。

VOICEVOX を起動して PPTX と話者を選択し、保存先を確認して「動画を作成」を押す。PowerShell の COM 操作で PowerPoint から画像を取得する。読み辞書は現行版と同じ JSON 配列を指定できる。スライドごとの映像と音声はユーザーのキャッシュディレクトリ内の DeckReel に残る。取り扱いに注意する。

解像度は 1920×1080（初期値）、1280×720、960×540、768×432 から選択する。縦横比は 16:9、フレームレートは 2fps 固定。元の比率が異なる場合は黒い余白を付ける。48 kHz の音声では 24,000 サンプルが1フレームに相当する。読み上げ後に0.5秒を加え、次のフレーム境界まで無音で埋める。空ノートの表示は3秒固定または除外。音声は結合時に AAC に変換する。動画の公開前に使用した音声の規約とクレジットを確認する。

## 実機テスト

ビルド後、PowerPoint が閉じている状態で実行する。テストでは一時フォルダーに4種類の解像度で動画を生成し、出力形式とキャッシュの再利用を検証する。

```powershell
$result = .\tests\export.ps1
$env:DECKREEL_FIXTURE = $result[0]
$env:DECKREEL_VOICEVOX = "1"
$env:DECKREEL_MOVIE = "1"
go test -tags "production,desktop" -count=1 ./...
```
