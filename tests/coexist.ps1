# Run from the repository root after TestQualityFixture. Never edit the fixture itself.
$ErrorActionPreference = 'Stop'
$dir = (New-Item -ItemType Directory -Path "work/quality/coexist-$([guid]::NewGuid())").FullName
$source = Join-Path $dir "test-$([guid]::NewGuid()).pptx"
[IO.File]::Copy((Resolve-Path 'work/quality/quality.pptx').Path, $source)
$before = (Get-FileHash -LiteralPath $source).Hash
$app = New-Object -ComObject PowerPoint.Application
$deck = $app.Presentations.Open($source, 0, 0, 0)
$oldDeck = $env:DECKREEL_QUALITY_DECK
$oldOutput = $env:DECKREEL_QUALITY_OUTPUT
try {
    $box = $deck.Slides.Item(1).Shapes.AddTextbox(1, 10, 10, 300, 50)
    $box.TextFrame.TextRange.Text = 'DeckReel unsaved edit'
    if ($deck.Saved -ne 0) { throw 'Expected unsaved changes before export' }
    $env:DECKREEL_QUALITY_DECK = $source
    $env:DECKREEL_QUALITY_OUTPUT = $dir
    go test -tags 'production,desktop' -count=1 -v -run '^TestRenderQuality$' ./internal/app
    if ($LASTEXITCODE) { throw 'Export failed' }
    if ($source -notin @($app.Presentations | ForEach-Object { $_.FullName })) {
        throw 'Export closed the original test presentation'
    }
    if ($deck.Saved -ne 0 -or $box.TextFrame.TextRange.Text -ne 'DeckReel unsaved edit' -or
        (Get-FileHash -LiteralPath $source).Hash -ne $before) { throw 'Original test presentation changed' }
    Write-Output "PowerPoint $($app.Version) build $($app.Build) preserved the unsaved edit"
} finally {
    $env:DECKREEL_QUALITY_DECK = $oldDeck
    $env:DECKREEL_QUALITY_OUTPUT = $oldOutput
    try {
        if ($deck.FullName -eq $source) {
            $deck.Saved = -1
            $deck.Close()
        }
    } catch { Write-Warning "Test presentation no longer accessible: $_" }
}
