# DeckReel 次世代版の引き継ぎ

## タスク一覧

[移植計画](migration-plan.md)の第3段階。現行 Swift 版は比較用に維持する。

**次に行う作業**は、Mac でも PowerPoint から PNG を直接出力し、[移植計画の条件](migration-plan.md#powerpoint-連携の境界)を満たせるか実機で検証すること。資料を開く段階と書き出す段階を分けて記録する。資料を開く際のタイムアウトだけでは PNG 直接出力の可否を判断できない。保存ダイアログの初期値の確認は後回し。Windows 実機でも非同梱・キャッシュ廃止後の動作を確認する。

## 解像度と長尺動画の検証

Mac で 4:3 の保存済み PNG と VOICEVOX 0.26.1、導入済み FFmpeg 9.1 を使い、1920×1080・1280×720・960×540・768×432 の全フレーム、黒い余白、音声同期、作業フォルダー削除を確認。768×432 では2本のクリップを交互に120回結合。600秒・1,200フレームで全240区間の結合前後の音声波形の相関は最小 0.9999。240枚の別々のスライドを処理した試験ではない。

この試験では画像出力を保存済み PNG の縮小に差し替えた。Windows は COM で PNG を直接出力する。Mac は PDF 経由で、PNG 直接出力は未確認。今回 Mac の PowerPoint を使った別の再試験では、作業コピーを開いた後に PDF が生成されず、約148秒後に検証用の osascript を停止した。原因は未特定。以前の GUI での 1080p 成功とは区別する。

## スライドキャッシュの廃止

Mac の GUI で `720.pptx` から `720.mp4` を生成。1920×1080、2fps、H.264 と AAC 48 kHz が各5秒。全10フレームで中央の 1440×1080 が 4:3、左右各240ピクセルが黒。前半は Slide 1、後半は Slide 3 で、2.5秒の切り替えは無音区間内。復号した音声は同じノートの `960.mp4` と一致。資料別キャッシュと作業フォルダーの残存なし。

Mac・Windows 共通で、毎回すべての対象スライドを生成する。旧版が保存した MOV と検証用ファイルには触れない。FFmpeg・FFprobe の導入状態も維持する。

単体テストで成功・中止・失敗後の一時フォルダー削除と、再試行時の全件生成を確認。Mac では保存済みの検証画像を使い、実際の VOICEVOX と DeckReel 専用 FFmpeg で 16:9 と 4:3 の資料を各2回変換した。毎回2枚ともエンコードし、一時フォルダーが残らないことを確認した。

## 移植の進捗

| 作業 | 確認済み | 残作業 |
| --- | --- | --- |
| 1. Windows の画像出力 | 16:9・4:3 で非表示スライドを除き PNG を生成 | 既存資料との共存、中止・異常終了 |
| 2. Windows の動画生成 | 同梱廃止前に4解像度で MP4 生成と再実行 | 非同梱版での実機再検証、長尺資料の同期 |
| 3. Mac の画像出力・動画生成 | 両比率で画像出力を検証。GUI で 16:9 と 4:3 の音声付き 1080p MP4 を生成。4:3 はキャッシュ廃止後に確認 | 同じ設定での再実行、残り3解像度と長尺での同期 |
| 両 OS 共通のツール導入 | 同梱廃止、初回導入・更新・復旧を実装。Mac は実配布版で導入と再導入を検証。両 OS 向けにビルド済み | Windows の初回導入と旧版からの移行、両 OS の更新・復旧 |
| 4. 統合判断 | 未着手 | 同じ資料で次世代版の両 OS と現行 Swift 版の画質・スライド順・同期・再試行時の動作を比較 |

## Apple Silicon での検証状況

PowerPoint 16.118.1 の PowerPoint.sdef に save as PNG はあるが、スライド単位で寸法を指定する export コマンドは見つからなかった。検証スクリプトでは open のタイムアウトがあり、PNG の直接出力は未確認。16:9 の3枚（2枚目非表示）から得た2ページの PDF を使い、Go の Core Graphics 実装で 1.png、3.png（各1920×1080）と Note 1、Note 3 の対応を確認した。4:3 は非表示ページを含む合成 PDF で1440×1080の四隅と中央の色を検査した。

その後、DeckReel の render を呼ぶ実機テストで PowerPoint 16.118.1 が作業コピーを開き、PDF 保存、クローズ、PNG 生成まで成功。16:9 は 1920×1080、4:3 は 1440×1080。両方で Slide 1、Slide 3 の文字を画像で確認し、非表示の2枚目は出力されなかった。

再検証には Windows と同じ構成の 960.pptx と 720.pptx を用意し、次を next/ で実行する。PowerPoint が起動する。画像を残す場合のみ DECKREEL_MAC_OUTPUT に空のディレクトリの絶対パスを設定する。

```sh
DECKREEL_MAC_FIXTURE="$PWD/work/probe" go test -count=1 -v -run '^TestMacPowerPoint$' .
```

別途、一時テストで上記 PNG を pipeline.convert に渡し、ローカルの arm64 版 FFmpeg / FFprobe 9.0.2 と VOICEVOX Engine 0.26.1（ずんだもん、スタイル3）を使用。両資料とも 1920×1080、2fps、H.264 と AAC 48 kHz が各5秒。通常の go test ./... と go vet ./... は PowerPoint 不要。

## FFmpeg・FFprobe の導入状況

[共通化の方針](migration-plan.md#共通化の方針)に沿い、両 OS とも非同梱に変更した。初回導入、更新、再導入、破損検出は共通処理。Windows の既存更新版の保存形式を維持した。配布形式の違いとビルド手順は [次世代版 README](../next/README.md) を参照。

Apple Silicon 実機で 9.1 の初回導入、ローカルからの展開、H.264/AAC の短い MP4 生成と検査、ZIP 欠落後の再導入を確認。更新成功・失敗と旧版の維持は模擬テストで確認。Mac のアプリはアドホック署名、Windows x64 は Mac からのクロスビルドまで確認した。上記の PowerPoint・VOICEVOX 検証はこの変更前の結果。

Mac の GUI で初回インストール後にダイアログを閉じるところまで確認済み。実ユーザーの active.json が 9.1 を示し、両 ZIP の SHA256 が配布元の値と一致した。

同じ GUI で `next/work/probe/960.pptx` から `960.mp4` を生成。映像は H.264、1920×1080、2fps、音声は AAC 48 kHz。両方とも5秒。全10フレームの前半5枚は Slide 1、後半5枚は Slide 3。非表示の Slide 2 は含まれず、2.5秒の切り替えは無音区間内だった。


## GUI の改善項目

- 保存先の変更時に、現在の出力先フォルダーとファイル名を両 OS 共通で保存ダイアログに渡すよう修正した。初期値と変更後のパス、キャンセル時の表示維持はテスト済み。OS 標準ダイアログの実表示は未確認。

## GUI での実機確認項目

1. Windows で初回導入を確認する。両 OS の GUI でオフライン再起動、更新成功・失敗、破損時の再導入を同じ手順で確認する。Windows は旧版からの移行も確認する。Mac の配布情報は配布ページのリンクから取得するため、ページ構成変更時には取得処理の確認が必要。
2. GUI で話者選択、クレジット確認、4解像度での 2fps 動画生成、音声同期、全件再生成を確認する。既存資料との共存、中止時のコピーの後処理、Mac の Automation 許可も確認する。両 OS の比較が終わるまで現行 Swift 版は維持する。

## Windows での画像出力検証

Windows PowerPoint 16.0 build 20625 で [COM 検証スクリプト](../next/tests/export.ps1) を実行。16:9 は 1920×1080、4:3 は 1440×1080 の PNG を直接出力できた。両資料とも COM 側で非表示の2枚目を明示的にスキップ。Go で PPTX を読み、1・3枚目の番号とノート、対応する PNG ファイルの有無と実寸を確認した。通常終了時に検証資料を閉じて Quit を呼んだ。既存セッションとの共存や異常終了は未検証。

再検証時は PowerPoint が起動していない状態で、リポジトリ直下から次を実行する。生成資料は Git 管理外の `next/work/` に残る。

```powershell
$result = .\next\tests\export.ps1
$env:DECKREEL_FIXTURE = $result[0]
Set-Location next
go test -v ./...
```

## VOICEVOX の実機確認

Windows で VOICEVOX 0.27.0 を起動し、[Go クライアント](../next/internal/voicevox/client.go)から44人の話者を取得。ずんだもん（ノーマル、スタイル ID 3）で日本語のテスト文を合成し、24 kHz の WAV 応答を確認した。音声はメモリ上のみ。再確認する場合はエンジンを起動し、`next/` で `$env:DECKREEL_VOICEVOX = '1'` を設定して `go test -count=1 -v ./internal/voicevox` を実行する。PPTX からの動画生成と再実行も確認済み。

## Windows で次に行うこと

既存資料との共存、中止・異常終了、長尺資料での同期、出力後の再生・フォルダー表示、音声クレジット記録を確認・整備する。

## Mac 版の前提と参考情報

次世代 Mac 版は Apple Silicon（`darwin/arm64`）専用。アプリ本体と検証に使った FFmpeg・FFprobe は arm64 版。

現行の [PowerPoint.swift](../Sources/DeckReelCore/PowerPoint.swift) と [Media.swift](../Sources/DeckReelCore/Media.swift) を PDF 経由の実装の参考にした。この PDF 経由の実装は暫定。Windows 開発時の移植計画（`7567468`）どおり、PNG 直接出力を優先する。

[Microsoft の説明](https://support.microsoft.com/en-us/powerpoint/export-your-powerpoint-for-mac-presentation-as-a-different-file-format)で確認できたのは手動での PNG 出力とサイズ指定まで。[過去の失敗報告](https://www.macscripter.net/t/applescript-export-powerpoint-slides-to-png-not-working/74809)もあるため、現行バージョンで自動化できるかは未確定。
