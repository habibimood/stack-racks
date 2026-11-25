package com.stackracks.app.ui.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.stackracks.app.R

/** Transactions without a category (same grey as the web app). */
val UncategorizedColor = Color(0xFF9CA3AF)

/** "#f59e0b" to a Color; grey when the server sends something unexpected. */
fun parseHexColor(hex: String?): Color {
    if (hex == null || hex.length != 7 || hex[0] != '#') return UncategorizedColor
    return hex.substring(1).toLongOrNull(16)?.let { Color(0xFF000000 or it) } ?: UncategorizedColor
}

private val Symbols = FontFamily(Font(R.font.material_symbols_rounded))

/**
 * A Material Symbol drawn from the bundled font by its name (a ligature). Names the font
 * doesn't have fall back to the generic icon, as on the web.
 */
@Composable
fun SymbolIcon(name: String?, color: Color, modifier: Modifier = Modifier, size: TextUnit = 20.sp) {
    val icon = name?.takeIf { it in BUNDLED_ICONS || it in UI_ICONS } ?: DEFAULT_ICON
    Text(
        text = icon,
        fontFamily = Symbols,
        fontSize = size,
        lineHeight = size,
        color = color,
        modifier = modifier.clearAndSetSemantics {},
    )
}

/** A category's icon in its color on a soft tint of it. */
@Composable
fun CategoryBadge(icon: String?, colorHex: String?, size: Dp = 36.dp) {
    val color = parseHexColor(colorHex)
    Box(
        modifier = Modifier
            .size(size)
            .clip(CircleShape)
            .background(color.copy(alpha = 0.16f)),
        contentAlignment = Alignment.Center,
    ) {
        SymbolIcon(icon, color, size = (size.value * 0.55f).sp)
    }
}

@Composable
fun LoadingState(modifier: Modifier = Modifier) {
    Box(modifier.fillMaxWidth().padding(24.dp), contentAlignment = Alignment.Center) {
        CircularProgressIndicator(modifier = Modifier.size(28.dp).semantics { contentDescription = "Loading" })
    }
}

@Composable
fun ErrorState(message: String, onRetry: (() -> Unit)?, modifier: Modifier = Modifier) {
    Column(
        modifier.fillMaxWidth().padding(16.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Text(message, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium, textAlign = TextAlign.Center)
        if (onRetry != null) OutlinedButton(onClick = onRetry) { Text("Try again") }
    }
}

@Composable
fun EmptyState(text: String, modifier: Modifier = Modifier) {
    Text(
        text,
        modifier = modifier.fillMaxWidth().padding(vertical = 20.dp),
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        style = MaterialTheme.typography.bodyMedium,
        textAlign = TextAlign.Center,
    )
}

/** A thin progress bar; [percent] 0..100. */
@Composable
fun Meter(percent: Float, color: Color, modifier: Modifier = Modifier, height: Dp = 8.dp) {
    val track = MaterialTheme.colorScheme.surfaceVariant
    Box(
        modifier
            .fillMaxWidth()
            .height(height)
            .clip(RoundedCornerShape(50))
            .background(track),
    ) {
        if (percent > 0f) {
            Box(
                Modifier
                    .fillMaxWidth(percent.coerceIn(0f, 100f) / 100f)
                    .height(height)
                    .clip(RoundedCornerShape(50))
                    .background(color),
            )
        }
    }
}

data class DonutSlice(val color: Color, val share: Double)

/** A donut of shares (0..1) with something in the middle, like the web's category pie. */
@Composable
fun Donut(slices: List<DonutSlice>, modifier: Modifier = Modifier, center: @Composable () -> Unit) {
    Box(modifier, contentAlignment = Alignment.Center) {
        Canvas(Modifier.fillMaxSize()) {
            val stroke = size.minDimension * 0.16f
            val diameter = size.minDimension - stroke
            val topLeft = Offset((size.width - diameter) / 2, (size.height - diameter) / 2)
            val gap = if (slices.count { it.share > 0 } > 1) 1.5f else 0f
            var start = -90f
            for (s in slices) {
                if (s.share <= 0) continue
                val sweep = (s.share * 360).toFloat()
                drawArc(
                    color = s.color,
                    startAngle = start + gap / 2,
                    sweepAngle = (sweep - gap).coerceAtLeast(0.5f),
                    useCenter = false,
                    topLeft = topLeft,
                    size = Size(diameter, diameter),
                    style = Stroke(width = stroke),
                )
                start += sweep
            }
        }
        center()
    }
}

@Composable
fun VSpace(height: Dp) = Spacer(Modifier.height(height))
