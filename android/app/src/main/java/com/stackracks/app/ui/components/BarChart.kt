package com.stackracks.app.ui.components

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.drawText
import androidx.compose.ui.text.rememberTextMeasurer
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.foundation.background
import com.stackracks.app.money.formatDollarsCompact

data class Bar(val cents: Long, val color: Color)

/** One x-axis slot (a month) with one or more bars side by side. */
data class BarGroup(val label: String, val bars: List<Bar>, val description: String)

/**
 * Bars by month with a zero line and compact dollar labels; negative values go below zero.
 * [description] on each group is what a screen reader hears.
 */
@Composable
fun BarChart(groups: List<BarGroup>, modifier: Modifier = Modifier, height: Dp = 200.dp) {
    val measurer = rememberTextMeasurer()
    val axis = MaterialTheme.colorScheme.onSurfaceVariant
    val grid = MaterialTheme.colorScheme.outlineVariant
    Canvas(
        modifier
            .fillMaxWidth()
            .height(height)
            .semantics { contentDescription = groups.joinToString(". ") { it.description } },
    ) {
        val values = groups.flatMap { g -> g.bars.map { it.cents } }
        val max = maxOf(values.maxOrNull() ?: 0L, 0L)
        val min = minOf(values.minOrNull() ?: 0L, 0L)
        val span = (max - min).takeIf { it > 0 } ?: 1L
        val labelStyle = TextStyle(color = axis, fontSize = 10.sp, fontFamily = com.stackracks.app.ui.theme.Oxygen)
        val left = 44.dp.toPx()
        val bottom = 18.dp.toPx()
        val top = 6.dp.toPx()
        val plotH = size.height - bottom - top
        fun y(c: Long) = top + plotH * (max - c).toFloat() / span
        // Axis labels: top, zero, bottom.
        listOf(max, 0L, min).distinct().forEach { v ->
            val t = measurer.measure(formatDollarsCompact(v), labelStyle)
            drawText(t, topLeft = Offset(left - t.size.width - 6.dp.toPx(), y(v) - t.size.height / 2))
            drawLine(if (v == 0L) axis else grid, Offset(left, y(v)), Offset(size.width, y(v)), strokeWidth = 1.dp.toPx())
        }
        if (groups.isEmpty()) return@Canvas
        val slot = (size.width - left) / groups.size
        groups.forEachIndexed { i, g ->
            val inner = slot * 0.7f
            val barW = (inner / g.bars.size).coerceAtMost(28.dp.toPx())
            val start = left + slot * i + (slot - barW * g.bars.size) / 2
            g.bars.forEachIndexed { j, b ->
                val y0 = y(0)
                val y1 = y(b.cents)
                val topY = minOf(y0, y1)
                val h = kotlin.math.abs(y1 - y0)
                if (h > 0) drawRoundRect(b.color, Offset(start + barW * j + 1, topY), Size(barW - 2, h), CornerRadius(3.dp.toPx()))
            }
            val t = measurer.measure(g.label, labelStyle)
            drawText(t, topLeft = Offset(left + slot * i + (slot - t.size.width) / 2, size.height - t.size.height))
        }
    }
}

@Composable
fun ChartLegend(items: List<Pair<Color, String>>) {
    FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(14.dp, Alignment.CenterHorizontally)) {
        items.forEach { (c, label) ->
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                Box(Modifier.size(10.dp).background(c, RoundedCornerShape(2.dp)))
                Text(label, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
    }
}
