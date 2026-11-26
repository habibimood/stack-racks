package com.stackracks.app.ui.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.stackracks.app.money.formatCents
import com.stackracks.app.ui.reports.Tile
import com.stackracks.app.ui.reports.squarify

/** Tiles sized by amount and colored by [Tile.fill]; tap one to open it. */
@Composable
fun Treemap(tiles: List<Tile>, onSelect: (String) -> Unit, modifier: Modifier = Modifier, height: Dp = 300.dp) {
    val measurer = rememberTextMeasurer()
    Canvas(
        modifier
            .fillMaxWidth()
            .height(height)
            .semantics { contentDescription = "Squares chart: " + tiles.joinToString { "${it.name} ${formatCents(it.amountCents)}" } }
            .pointerInput(tiles) {
                detectTapGestures { p ->
                    val rects = squarify(tiles.map { it.amountCents.toDouble() }, size.width.toFloat(), size.height.toFloat())
                    val i = rects.indexOfFirst { p.x >= it.x && p.x <= it.x + it.w && p.y >= it.y && p.y <= it.y + it.h }
                    if (i >= 0) onSelect(tiles[i].key)
                }
            },
    ) {
        val rects = squarify(tiles.map { it.amountCents.toDouble() }, size.width, size.height)
        val gap = 2.dp.toPx()
        rects.forEachIndexed { i, r ->
            val t = tiles[i]
            val w = (r.w - gap).coerceAtLeast(0f)
            val h = (r.h - gap).coerceAtLeast(0f)
            drawRoundRect(parseHexColor(t.fill), Offset(r.x + gap / 2, r.y + gap / 2), Size(w, h), CornerRadius(6.dp.toPx()))
            val pad = 6.dp.toPx()
            if (w > 48.dp.toPx() && h > 34.dp.toPx()) {
                val maxW = (w - pad * 2).toInt().coerceAtLeast(1)
                val name = measurer.measure(t.name, TextStyle(color = Color.White, fontSize = 12.sp, fontWeight = FontWeight.Bold, fontFamily = com.stackracks.app.ui.theme.Oxygen), overflow = TextOverflow.Ellipsis, maxLines = 1, constraints = Constraints(maxWidth = maxW))
                drawText(name, topLeft = Offset(r.x + gap / 2 + pad, r.y + gap / 2 + pad))
                val amount = measurer.measure(formatCents(t.amountCents), TextStyle(color = Color.White.copy(alpha = 0.9f), fontSize = 11.sp, fontFamily = com.stackracks.app.ui.theme.Oxygen), maxLines = 1, overflow = TextOverflow.Ellipsis, constraints = Constraints(maxWidth = maxW))
                if (h > 50.dp.toPx()) drawText(amount, topLeft = Offset(r.x + gap / 2 + pad, r.y + gap / 2 + pad + name.size.height))
            }
        }
    }
}
