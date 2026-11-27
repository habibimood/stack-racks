package com.stackracks.app.ui.reports

import com.stackracks.api.models.CashEntry
import com.stackracks.api.models.TagReport
import com.stackracks.app.money.formatShare
import com.stackracks.app.ui.dashboard.Slice
import com.stackracks.app.ui.dashboard.toSlices
import com.stackracks.app.ui.transactions.countLabel
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject

// Mirrors web/src/lib/report-chart.ts and tags.ts: colors, labels, and proportions only.
// The server does the money math (CLAUDE.md rule 6).

enum class ReportFlow(val api: String, val label: String) { Spending("spending", "Expenses"), Income("income", "Income") }

/** Treemap tile colors, like a market heatmap: grey on budget, green under, red over. */
object Heat {
    const val NEUTRAL = "#414554"
    const val NO_BUDGET = "#565b68"
    const val UNDER = "#22c55e"
    const val OVER = "#ef4444"
}

data class BudgetHeat(val fill: String, /** spent / budgeted; +Inf over a $0 budget; null without a budget. */ val ratio: Double?)

private const val FULL_AT = 0.5

fun budgetHeat(spentCents: Long, budgetedCents: Long?): BudgetHeat {
    if (budgetedCents == null) return BudgetHeat(Heat.NO_BUDGET, null)
    val ratio = when {
        budgetedCents > 0 -> spentCents.toDouble() / budgetedCents
        spentCents > 0 -> Double.POSITIVE_INFINITY
        else -> 0.0
    }
    if (ratio > 1) {
        val t = max(0.35, min((ratio - 1) / FULL_AT, 1.0))
        return BudgetHeat(mixHex(Heat.NEUTRAL, Heat.OVER, t), ratio)
    }
    val t = max(0.2, min((1 - ratio) / FULL_AT, 1.0))
    return BudgetHeat(mixHex(Heat.NEUTRAL, Heat.UNDER, t), ratio)
}

fun incomeHeat(share: Double, maxShare: Double): String =
    mixHex(Heat.NEUTRAL, Heat.UNDER, if (maxShare > 0) 0.3 + 0.7 * (share / maxShare) else 0.3)

/** "82% of budget", "Over budget" for a $0 budget, "No budget". */
fun heatLabel(h: BudgetHeat): String = when {
    h.ratio == null -> "No budget"
    h.ratio.isInfinite() -> "Over budget"
    else -> "${(h.ratio * 100).roundToInt()}% of budget"
}

fun mixHex(a: String, b: String, t: Double): String {
    fun parse(h: String) = listOf(1, 3, 5).map { h.substring(it, it + 2).toInt(16) }
    val pa = parse(a)
    val pb = parse(b)
    return "#" + pa.indices.joinToString("") { i -> (pa[i] + (pb[i] - pa[i]) * t).roundToInt().toString(16).padStart(2, '0') }
}

data class Tile(val key: String, val name: String, val amountCents: Long, val fill: String, val detail: String)

/** Tiles for the drawable slices; spending tiles colored by budget, income by share. */
fun toTiles(slices: List<Slice>, flow: ReportFlow, budgets: Map<Long, Long?>): List<Tile> {
    val drawn = slices.filter { it.share > 0 }
    val maxShare = drawn.maxOfOrNull { it.share } ?: 0.0
    return drawn.map { s ->
        if (flow == ReportFlow.Spending) {
            val h = budgetHeat(s.amountCents, s.key.toLongOrNull()?.let { budgets[it] })
            Tile(s.key, s.name, s.amountCents, h.fill, heatLabel(h))
        } else {
            Tile(s.key, s.name, s.amountCents, incomeHeat(s.share, maxShare), "${formatShare(s.share)} of income")
        }
    }
}

data class Rect(val x: Float, val y: Float, val w: Float, val h: Float)

/**
 * Squarified treemap (Bruls et al.): lays [weights] (largest first) into a w x h box with
 * tiles as close to square as it can. Returns one rect per weight, in order.
 */
fun squarify(weights: List<Double>, w: Float, h: Float): List<Rect> {
    val total = weights.sum()
    if (weights.isEmpty() || total <= 0) return emptyList()
    val scale = w * h / total
    val areas = weights.map { it * scale }
    val out = ArrayList<Rect>(areas.size)
    var x = 0f
    var y = 0f
    var rw = w
    var rh = h
    var i = 0
    fun worst(row: List<Double>, side: Double): Double {
        val s = row.sum()
        val mx = row.max()
        val mn = row.min()
        return max(side * side * mx / (s * s), s * s / (side * side * mn))
    }
    while (i < areas.size) {
        val side = min(rw, rh).toDouble()
        val row = mutableListOf(areas[i])
        var j = i + 1
        while (j < areas.size && worst(row + areas[j], side) <= worst(row, side)) {
            row += areas[j]
            j++
        }
        val sum = row.sum()
        if (rw >= rh) {
            val colW = (sum / rh).toFloat()
            var yy = y
            row.forEach { a ->
                val th = (a / colW).toFloat()
                out += Rect(x, yy, colW, th)
                yy += th
            }
            x += colW
            rw -= colW
        } else {
            val rowH = (sum / rw).toFloat()
            var xx = x
            row.forEach { a ->
                val tw = (a / rowH).toFloat()
                out += Rect(xx, y, tw, rowH)
                xx += tw
            }
            y += rowH
            rh -= rowH
        }
        i = j
    }
    return out
}

const val CASH_COLOR = "#84cc16"

/** Each category's share of a tag (plus cash), largest first, like web tagReportSlices. */
fun tagReportSlices(report: TagReport): List<Slice> {
    val rows = toSlices(report.categories.filter { it.amountCents != 0L }).toMutableList()
    if (report.includeCash && report.cashCents > 0) rows += Slice("cash", "Cash", CASH_COLOR, "payments", report.cashCents, 0.0)
    val drawable = rows.sumOf { max(it.amountCents, 0L) }
    return rows
        .map { it.copy(share = if (drawable > 0 && it.amountCents > 0) it.amountCents.toDouble() / drawable else 0.0) }
        .sortedByDescending { it.amountCents }
}

/** The line under each slice: "2 transactions", or the cash entries for Cash. */
fun tagSliceDetails(report: TagReport): Map<String, String> =
    report.categories.associate { (it.category?.id?.toString() ?: "uncategorized") to countLabel(it.transactionCount) } +
        ("cash" to countLabel(report.cashEntries.size, "cash entry", "cash entries"))

/** The cash entry form, as typed. */
data class CashDraft(val amount: String, val date: String, val description: String, val notes: String) {
    val cents: Long? get() = com.stackracks.app.money.parseDollars(amount)
    val amountError: Boolean get() = amount.isNotBlank() && (cents == null || cents!! <= 0)
    val valid: Boolean get() = date.isNotEmpty() && (cents ?: 0) > 0 && description.isNotBlank()

    companion object {
        fun new(today: String) = CashDraft("", today, "", "")
        fun of(e: CashEntry) = CashDraft(com.stackracks.app.money.centsToInput(e.amountCents), e.date, e.description, e.notes.orEmpty())
    }
}

/** The PATCH body for what changed (notes cleared with an explicit null), or null if nothing did. */
fun cashUpdateBody(e: CashEntry, d: CashDraft): JsonObject? {
    val cents = d.cents ?: return null
    val notes = d.notes.trim().ifEmpty { null }
    val body = buildJsonObject {
        if (d.date != e.date) put("date", JsonPrimitive(d.date))
        if (cents != e.amountCents) put("amount_cents", JsonPrimitive(cents))
        if (d.description.trim() != e.description) put("description", JsonPrimitive(d.description.trim()))
        if (notes != e.notes) put("notes", notes?.let(::JsonPrimitive) ?: JsonNull)
    }
    return body.takeIf { it.isNotEmpty() }
}
