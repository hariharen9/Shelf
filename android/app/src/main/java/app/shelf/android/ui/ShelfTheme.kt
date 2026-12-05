package app.shelf.android.ui

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

object ShelfColors {
    val Bg = Color(0xFF0B0B0C)
    val SurfaceDeep = Color(0xFF101013)
    val Surface = Color(0xFF141417)
    val SurfaceAlt = Color(0xFF1B1B20)
    val Border = Color(0xFF27272E)
    val Text = Color(0xFFF4F4F5)
    val Muted = Color(0xFFA1A1AA)
    val Accent = Color(0xFFF97316)
    val AccentSoft = Color(0x24F97316)
    val Live = Color(0xFF22C55E)
    val Danger = Color(0xFFEF4444)

    // File-type badge accents matching Web/Desktop UI
    val PdfRed = Color(0xFFE5584A)
    val ZipAmber = Color(0xFFF59E0B)
    val VidTeal = Color(0xFF3FAE8C)
    val AudPurple = Color(0xFFA855F7)
    val CodeBlue = Color(0xFF3B82F6)
}

private val DarkScheme = darkColorScheme(
    primary = ShelfColors.Accent,
    onPrimary = Color.Black,
    secondary = ShelfColors.SurfaceAlt,
    onSecondary = ShelfColors.Text,
    background = ShelfColors.Bg,
    onBackground = ShelfColors.Text,
    surface = ShelfColors.Surface,
    onSurface = ShelfColors.Text,
    surfaceVariant = ShelfColors.SurfaceAlt,
    onSurfaceVariant = ShelfColors.Muted,
    outline = ShelfColors.Border,
    error = ShelfColors.Danger
)

@Composable
fun ShelfTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = DarkScheme,
        content = content
    )
}
