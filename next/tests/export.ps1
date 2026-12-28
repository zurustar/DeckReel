# Disposable PowerPoint COM probe. Never attach to an existing presentation.
$ErrorActionPreference = 'Stop'
if (Get-Process POWERPNT -ErrorAction SilentlyContinue) { throw 'PowerPoint already running. Skipping probe.' }
$root = (New-Item -ItemType Directory -Path (Join-Path $PSScriptRoot "../work/$([guid]::NewGuid())")).FullName
Write-Output $root
function Test-SlideExport($app, [int]$width) {
    $file = Join-Path $root "$width.pptx"
    $deck = $app.Presentations.Add(0)
    try {
        $deck.PageSetup.SlideHeight = 540
        $deck.PageSetup.SlideWidth = $width
        foreach ($i in 1..3) {
            $slide = $deck.Slides.Add($i, 12)
            $box = $slide.Shapes.AddTextbox(1, 40, 100, 600, 180)
            $box.TextFrame.TextRange.Text = "Slide $i"
            $box.TextFrame.TextRange.Font.Size = 64
            $slide.NotesPage.Shapes.Placeholders.Item(2).TextFrame.TextRange.Text = "Note $i"
            if ($i -eq 2) { $slide.SlideShowTransition.Hidden = -1 }
        }
        $deck.SaveAs($file, 24)
    } finally {
        $deck.Saved = -1
        $deck.Close()
    }
    $deck = $app.Presentations.Open($file, -1, 0, 0)
    try {
        foreach ($slide in $deck.Slides) {
            $i = $slide.SlideIndex
            if ($slide.SlideShowTransition.Hidden) {
                Write-Output "Skipped $i"
                continue
            }
            $png = Join-Path $root "$width-$i.png"
            $slide.Export($png, 'PNG', ($width * 2), 1080)
            Write-Output "Exported $png"
        }
    } finally { $deck.Close() }
}
function Invoke-ExportProbe {
    $app = New-Object -ComObject PowerPoint.Application
    try {
        Write-Output "PowerPoint $($app.Version) build $($app.Build)"
        Test-SlideExport $app 960
        Test-SlideExport $app 720
    } finally {
        if ($app.Presentations.Count -eq 0) { $app.Quit() }
    }
}
Invoke-ExportProbe
