# Draw the same timeline glyph used in the title bar, on a navy tile.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Drawing
$bitmap = [System.Drawing.Bitmap]::new(512,512)
$graphics = [System.Drawing.Graphics]::FromImage($bitmap)
$graphics.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::AntiAlias
$shape = [System.Drawing.Drawing2D.GraphicsPath]::new()
$navy = [System.Drawing.SolidBrush]::new([System.Drawing.ColorTranslator]::FromHtml('#121d36'))
$ink = [System.Drawing.Pen]::new([System.Drawing.ColorTranslator]::FromHtml('#0ce0d2'),40)
try {
    $shape.AddArc(4,4,184,184,180,90)
    $shape.AddArc(324,4,184,184,270,90)
    $shape.AddArc(324,324,184,184,0,90)
    $shape.AddArc(4,324,184,184,90,90)
    $shape.CloseFigure()
    $graphics.FillPath($navy, $shape)
    $ink.StartCap = $ink.EndCap = [System.Drawing.Drawing2D.LineCap]::Round
    $graphics.DrawLine($ink,107,101,107,371)
    $graphics.DrawArc($ink,107,311,120,120,90,90)
    $graphics.DrawLine($ink,166,431,412,431)
    $graphics.DrawLine($ink,237,145,375,145)
    $graphics.DrawLine($ink,204,236,331,236)
    $graphics.DrawLine($ink,268,327,394,327)
    $bitmap.Save((Join-Path $PSScriptRoot '../build/appicon.png'),[System.Drawing.Imaging.ImageFormat]::Png)
} finally {
    $ink.Dispose()
    $navy.Dispose()
    $shape.Dispose()
    $graphics.Dispose()
    $bitmap.Dispose()
}
