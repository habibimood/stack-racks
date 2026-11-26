package com.stackracks.app.ui.theme

import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Typography
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import com.stackracks.app.R

// The web app's palette (web/src/index.css, converted from oklch): grey surfaces, never flat
// white; red and green as the accent pair (CLAUDE.md UI direction). The accent (primary) is the
// Stack Racks logo green.

/** The logo's green: buttons, the selected nav item, switches. */
val Brand = Color(0xFF0DA740)

/** Red = spending / over budget, green = income / under budget. */
@Immutable
data class MoneyColors(val positive: Color, val negative: Color)

private val LightMoney = MoneyColors(positive = Color(0xFF0E8C41), negative = Color(0xFFD73431))
private val DarkMoney = MoneyColors(positive = Color(0xFF47C86E), negative = Color(0xFFFB605C))

val LocalMoneyColors = staticCompositionLocalOf { LightMoney }

private val Light: ColorScheme = lightColorScheme(
    primary = Brand,
    onPrimary = Color.White,
    secondary = Color(0xFF60636A),
    onSecondary = Color(0xFFF2F3F5),
    secondaryContainer = Color(0xFFDBDCE0),
    onSecondaryContainer = Color(0xFF14161B),
    background = Color(0xFFE5E6E9),
    onBackground = Color(0xFF14161B),
    surface = Color(0xFFE5E6E9),
    onSurface = Color(0xFF14161B),
    surfaceVariant = Color(0xFFDBDCE0),
    onSurfaceVariant = Color(0xFF60636A),
    surfaceContainerLowest = Color(0xFFF2F3F5),
    surfaceContainerLow = Color(0xFFF2F3F5),
    surfaceContainer = Color(0xFFF2F3F5),
    surfaceContainerHigh = Color(0xFFEBECEF),
    surfaceContainerHighest = Color(0xFFDBDCE0),
    outline = Color(0xFFCCCED2),
    outlineVariant = Color(0xFFCCCED2),
    error = Color(0xFFDC2627),
    onError = Color.White,
)

private val Dark: ColorScheme = darkColorScheme(
    primary = Brand,
    onPrimary = Color.White,
    secondary = Color(0xFF9B9EA5),
    onSecondary = Color(0xFF23252A),
    secondaryContainer = Color(0xFF373B41),
    onSecondaryContainer = Color(0xFFEDEEF0),
    background = Color(0xFF23252A),
    onBackground = Color(0xFFEDEEF0),
    surface = Color(0xFF23252A),
    onSurface = Color(0xFFEDEEF0),
    surfaceVariant = Color(0xFF373B41),
    onSurfaceVariant = Color(0xFF9B9EA5),
    surfaceContainerLowest = Color(0xFF2C2F35),
    surfaceContainerLow = Color(0xFF2C2F35),
    surfaceContainer = Color(0xFF2C2F35),
    surfaceContainerHigh = Color(0xFF32353B),
    surfaceContainerHighest = Color(0xFF373B41),
    outline = Color(0xFF3D4046),
    outlineVariant = Color(0xFF3D4046),
    error = Color(0xFFF75D59),
    onError = Color(0xFF23252A),
)

/** Oxygen (SIL OFL), bundled so the app never contacts Google for fonts. */
val Oxygen = FontFamily(
    Font(R.font.oxygen_light, FontWeight.Light),
    Font(R.font.oxygen_regular, FontWeight.Normal),
    Font(R.font.oxygen_bold, FontWeight.Bold),
)

private fun Typography.withFont(family: FontFamily): Typography {
    fun TextStyle.f() = copy(fontFamily = family)
    return copy(
        displayLarge = displayLarge.f(), displayMedium = displayMedium.f(), displaySmall = displaySmall.f(),
        headlineLarge = headlineLarge.f(), headlineMedium = headlineMedium.f(), headlineSmall = headlineSmall.f(),
        titleLarge = titleLarge.f(), titleMedium = titleMedium.f(), titleSmall = titleSmall.f(),
        bodyLarge = bodyLarge.f(), bodyMedium = bodyMedium.f(), bodySmall = bodySmall.f(),
        labelLarge = labelLarge.f(), labelMedium = labelMedium.f(), labelSmall = labelSmall.f(),
    )
}

private val AppTypography = Typography().withFont(Oxygen)

@Composable
fun StackRacksTheme(dark: Boolean = isSystemInDarkTheme(), content: @Composable () -> Unit) {
    CompositionLocalProvider(LocalMoneyColors provides if (dark) DarkMoney else LightMoney) {
        MaterialTheme(colorScheme = if (dark) Dark else Light, typography = AppTypography, content = content)
    }
}

/** Shortcut: `MaterialTheme.money.negative`. */
val MaterialTheme.money: MoneyColors
    @Composable get() = LocalMoneyColors.current
