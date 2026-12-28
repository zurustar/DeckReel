# DeckReel 次世代版の引き継ぎ

## 現在地

[移植計画](migration-plan.md)の第3段階に着手する。現行 Swift 版はそのまま残し、[次世代版](../next/README.md)の作業は `next/` 内で進める。Windows x64 では Go 1.27.5、Wails v2、静的 HTML・CSS・JavaScript で GUI を実装し、4解像度での MP4 生成と再実行を確認済み。Mac 実機検証は未着手。

## Mac で最初に行うこと

1. Apple Silicon の Mac で PowerPoint のバージョンと AppleScript 辞書を確認する。検証資料は Git 管理外なので、16:9 と 4:3 の各3枚にスライド番号とノートを入れ、2枚目を非表示にして用意する。PNG の直接出力、実寸、順序、無人操作を調べる。難しければ下記の PDF 経由を試す。
2. `next/` で `go test ./internal/...` を実行して共通部分を確認する。現時点でアプリ全体は Windows 専用。`renderer_windows.go` の `render`、`command`、`publishNew` に対応する macOS 実装を追加し、既存資料と出力ファイルを保護する。
3. `buildtools/main.go`、`internal/fftools`、`bundle.go`、`main.go`、`pipeline.go`、`update.go` にある Windows 専用の取得先・実行ファイル名・同梱と更新処理を整理する。Mac 用の arm64 版を検証してから利用する。テストのキャッシュ隔離も Windows の LocalAppData 指定に依存している点に注意する。
4. 実機で 2fps、4解像度、音声同期、話者選択、クレジット確認、差分再生成を確認し、結果をここに追記する。両 OS での比較が終わるまでは既存 Swift 版を移動・削除しない。

Windows PowerPoint 16.0 build 20625 で [COM 検証スクリプト](../next/tests/export.ps1) を実行。16:9 は 1920×1080、4:3 は 1440×1080 の PNG を直接出力できた。両資料とも COM 側で非表示の2枚目を明示的にスキップ。Go で PPTX を読み、1・3枚目の番号とノート、対応する PNG ファイルの有無と実寸を確認した。通常終了時に検証資料を閉じて Quit を呼んだ。既存セッションとの共存や異常終了は未検証。

再検証時は PowerPoint が起動していない状態で、リポジトリ直下から次を実行する。生成資料は Git 管理外の `next/work/` に残る。

```powershell
$result = .\next\tests\export.ps1
$env:DECKREEL_FIXTURE = $result[0]
Set-Location next
go test -v ./...
```

## VOICEVOX の実機確認

Windows で VOICEVOX 0.27.0 を起動し、[Go クライアント](../next/internal/voicevox/client.go)から44人の話者を取得。ずんだもん（ノーマル、スタイル ID 3）で日本語のテスト文を合成し、24 kHz の WAV 応答を確認した。音声はメモリ上のみ。再確認する場合はエンジンを起動し、`next/` で `$env:DECKREEL_VOICEVOX = '1'` を設定して `go test -count=1 -v ./internal/voicevox` を実行する。PPTX からの動画生成と再実行時のキャッシュ利用も確認済み。

## Windows で次に行うこと

既存資料との共存、中止・異常終了、長尺資料での同期、出力後の再生・フォルダー表示、音声クレジット記録を確認・整備する。

## Mac が使えるようになったら

次世代 Mac 版は Apple Silicon（`darwin/arm64`）専用。Apple Silicon 実機でアプリ本体と同梱する FFmpeg・FFprobe が arm64 で動作することを確認する。

現行の [PowerPoint.swift](../Sources/DeckReelCore/PowerPoint.swift) と [Media.swift](../Sources/DeckReelCore/Media.swift) を参照し、同じテスト資料で AppleScript による PNG 出力を検証する。

[Microsoft の説明](https://support.microsoft.com/en-us/powerpoint/export-your-powerpoint-for-mac-presentation-as-a-different-file-format)で確認できたのは手動での PNG 出力とサイズ指定まで。[過去の失敗報告](https://www.macscripter.net/t/applescript-export-powerpoint-slides-to-png-not-working/74809)もあるため、現行バージョンで自動化できるかは未確定。直接出力に問題があっても、Mac 側だけ PDF 経由を維持できる。
