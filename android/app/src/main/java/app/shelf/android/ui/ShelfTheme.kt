package app.shelf.android.ui

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color

object ShelfColors {
    val Bg = Color(0xFF0B0B0A)
    val SurfaceDeep = Color(0xFF0F0F0E)
    val Surface = Color(0xFF131312)
    val SurfaceAlt = Color(0xFF1A1A18)
    val Border = Color(0xFF262521)
    val Border2 = Color(0xFF35342F)
    val Text = Color(0xFFECEAE4)
    val Muted = Color(0xFF8D8B82)
    val Faint = Color(0xFF5A5952)
    val Accent = Color(0xFFFF6A2C)

    val Live = Color(0xFF46C07F)
    val Warn = Color(0xFFE0A23C)
    val Danger = Color(0xFFEA5A5A)

    // File-type badge accents
    val PdfRed = Color(0xFFE5584A)
    val ZipAmber = Color(0xFFE0A23C)
    val VidTeal = Color(0xFF3FAE8C)
    val AudPurple = Color(0xFFA855F7)
    val CodeBlue = Color(0xFFC9B99A)
    val NoteGold = Color(0xFFE0B45F)
    val ImgCoral = Color(0xFFE07A4A)

    val AccentSwatches = listOf(
        0xFFFF6A2CL,
        0xFFF2B134L,
        0xFF7FD35EL,
        0xFFFF5F7EL,
        0xFFD9C9A3L
    )
}

val LocalShelfAccent = staticCompositionLocalOf { Color(0xFFFF6A2C) }

@Composable
fun shelfAccent(): Color = LocalShelfAccent.current

@Composable
fun ShelfTheme(
    accent: Color = Color(0xFFFF6A2C),
    content: @Composable () -> Unit
) {
    val scheme = darkColorScheme(
        primary = accent,
        onPrimary = Color(0xFF1A0D05),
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
    CompositionLocalProvider(LocalShelfAccent provides accent) {
        MaterialTheme(
            colorScheme = scheme,
            content = content
        )
    }
}
