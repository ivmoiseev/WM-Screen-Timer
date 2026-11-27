# Generated application icon for WM Screen Timer (Webcast Master).
Add-Type -AssemblyName System.Drawing
$sizes = @(16, 20, 24, 32, 48, 64, 128, 256)
$images = foreach ($size in $sizes) {
    $bitmap = [Drawing.Bitmap]::new($size, $size)
    $graphics = [Drawing.Graphics]::FromImage($bitmap)
    $graphics.SmoothingMode = [Drawing.Drawing2D.SmoothingMode]::AntiAlias
    $graphics.ScaleTransform($size / 64.0, $size / 64.0)
    $background = [Drawing.SolidBrush]::new([Drawing.Color]::FromArgb(19, 28, 47))
    $white = [Drawing.Pen]::new([Drawing.Color]::FromArgb(246, 249, 255), 4.5)
    $accent = [Drawing.Pen]::new([Drawing.Color]::FromArgb(84, 232, 210), 5.5)
    $white.StartCap = $white.EndCap = [Drawing.Drawing2D.LineCap]::Round
    $accent.StartCap = $accent.EndCap = [Drawing.Drawing2D.LineCap]::Round
    try {
        $graphics.FillEllipse($background, 1, 1, 62, 62)
        $graphics.DrawLine($white, 27, 11, 37, 11)
        $graphics.DrawLine($white, 32, 11, 32, 16)
        $graphics.DrawArc($white, 15, 17, 34, 34, 4, 278)
        $graphics.DrawArc($accent, 15, 17, 34, 34, 282, 82)
        $graphics.DrawLines($white, [Drawing.PointF[]]@(
            [Drawing.PointF]::new(32, 24),
            [Drawing.PointF]::new(32, 34),
            [Drawing.PointF]::new(39, 38)
        ))
        $stream = [IO.MemoryStream]::new()
        try {
            $bitmap.Save($stream, [Drawing.Imaging.ImageFormat]::Png)
            @{ Size = $size; Bytes = $stream.ToArray() }
        } finally { $stream.Dispose() }
    } finally {
        $accent.Dispose()
        $white.Dispose()
        $background.Dispose()
        $graphics.Dispose()
        $bitmap.Dispose()
    }
}
$file = [IO.File]::Create((Join-Path $PSScriptRoot 'wm-screen-timer.ico'))
$writer = [IO.BinaryWriter]::new($file)
try {
    $writer.Write([UInt16]0)
    $writer.Write([UInt16]1)
    $writer.Write([UInt16]$images.Count)
    $offset = 6 + 16 * $images.Count
    foreach ($image in $images) {
        $dimension = [byte]($image.Size % 256)
        $writer.Write($dimension)
        $writer.Write($dimension)
        $writer.Write([UInt16]0)
        $writer.Write([UInt16]1)
        $writer.Write([UInt16]32)
        $writer.Write([UInt32]$image.Bytes.Length)
        $writer.Write([UInt32]$offset)
        $offset += $image.Bytes.Length
    }
    foreach ($image in $images) { $writer.Write([byte[]]$image.Bytes) }
} finally { $writer.Dispose() }
