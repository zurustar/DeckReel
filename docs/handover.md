# DeckReel 次世代版の引き継ぎ

## 現在地

[移植計画](migration-plan.md)の第3段階を進めている。現行 Swift 版はそのまま残し、[次世代版](../next/README.md)の作業は `next/` 内で進める。Windows x64 では Go 1.27.5、Wails v2、静的 HTML・CSS・JavaScript で GUI を実装し、4解像度での MP4 生成と再実行を確認済み。Mac は PowerPoint からの画像出力と、出力画像からの動画生成を分けて検証済み。

## Apple Silicon での検証状況

PowerPoint 16.118.1 の PowerPoint.sdef に save as PNG はあるが、スライド単位で寸法を指定する export コマンドは見つからなかった。検証スクリプトでは open のタイムアウトがあり、PNG の直接出力は未確認。16:9 の3枚（2枚目非表示）から得た2ページの PDF を使い、Go の Core Graphics 実装で 1.png、3.png（各1920×1080）と Note 1、Note 3 の対応を確認した。4:3 は非表示ページを含む合成 PDF で1440×1080の四隅と中央の色を検査した。

その後、DeckReel の render を呼ぶ実機テストで PowerPoint 16.118.1 が作業コピーを開き、PDF 保存、クローズ、PNG 生成まで成功。16:9 は 1920×1080、4:3 は 1440×1080。両方で Slide 1、Slide 3 の文字を画像で確認し、非表示の2枚目は出力されなかった。

再検証には Windows と同じ構成の 960.pptx と 720.pptx を用意し、次を next/ で実行する。PowerPoint が起動する。画像を残す場合のみ DECKREEL_MAC_OUTPUT に空のディレクトリの絶対パスを設定する。

```sh
DECKREEL_MAC_FIXTURE="$PWD/work/probe" go test -count=1 -v -run '^TestMacPowerPoint$' .
```

別途、一時テストで上記 PNG を pipeline.convert に渡し、ローカルの arm64 版 FFmpeg / FFprobe 9.0.2 と VOICEVOX Engine 0.26.1（ずんだもん、スタイル3）を使用。両資料とも 1920×1080、2fps、H.264 と AAC 48 kHz が各5秒。再実行で各2枚のキャッシュを使用し、初回と同一の MP4 を生成した。通常の go test ./... と go vet ./... は PowerPoint 不要。

次は Mac 用 FFmpeg の取得・同梱・更新を実装し、GUI で通し検証する。配布ビルドはまだ Windows 専用。既存資料との共存、中止時のコピーの後処理、アプリの Automation 許可、4解像度での音声同期は未検証。

## Mac での作業計画（着手時）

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

## Mac 版の前提と参考情報

次世代 Mac 版は Apple Silicon（`darwin/arm64`）専用。Apple Silicon 実機でアプリ本体と同梱する FFmpeg・FFprobe が arm64 で動作することを確認する。

現行の [PowerPoint.swift](../Sources/DeckReelCore/PowerPoint.swift) と [Media.swift](../Sources/DeckReelCore/Media.swift) を参照し、同じテスト資料で AppleScript による PNG 出力を検証する。

[Microsoft の説明](https://support.microsoft.com/en-us/powerpoint/export-your-powerpoint-for-mac-presentation-as-a-different-file-format)で確認できたのは手動での PNG 出力とサイズ指定まで。[過去の失敗報告](https://www.macscripter.net/t/applescript-export-powerpoint-slides-to-png-not-working/74809)もあるため、現行バージョンで自動化できるかは未確定。直接出力に問題があっても、Mac 側だけ PDF 経由を維持できる。
