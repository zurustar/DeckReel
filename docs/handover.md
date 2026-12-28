# DeckReel 次世代版の引き継ぎ

## 現在地

[移植計画](migration-plan.md)の第2段階。現行 Swift 版は変更せず、GUI 専用の次世代版を `next/` で開発中。Mac 実機検証は未着手。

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
