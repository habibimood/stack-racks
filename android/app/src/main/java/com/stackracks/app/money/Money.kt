package com.stackracks.app.money

import java.time.LocalDate
import java.time.YearMonth
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlin.math.abs
import kotlin.math.roundToInt

// Money is Long cents everywhere (CLAUDE.md rule 1). This is the display edge: the only place
// cents become a dollar string, using integer math so no amount passes through a float.

/** formatCents(-123456) == "-$1,234.56"; with [plusSign], positive amounts get a "+". */
fun formatCents(cents: Long, plusSign: Boolean = false): String {
    // abs(Long.MIN_VALUE) overflows; no real amount is near it.
    val magnitude = abs(cents)
    val whole = magnitude / 100
    val rest = magnitude % 100
    val sign = when {
        cents < 0 -> "-"
        cents > 0 && plusSign -> "+"
        else -> ""
    }
    return "$sign$" + groupThousands(whole) + "." + rest.toString().padStart(2, '0')
}

private fun groupThousands(n: Long): String {
    val digits = n.toString()
    val out = StringBuilder()
    digits.forEachIndexed { i, c ->
        if (i > 0 && (digits.length - i) % 3 == 0) out.append(',')
        out.append(c)
    }
    return out.toString()
}

/** Whole-percent label for a chart share; "<1%" for tiny non-zero shares. */
fun formatShare(share: Double): String = when {
    share <= 0.0 -> "0%"
    share < 0.01 -> "<1%"
    else -> "${(share * 100).roundToInt()}%"
}

// Calendar months as the API uses them: "YYYY-MM". Dates are "YYYY-MM-DD", no time zone.

private val MONTH = DateTimeFormatter.ofPattern("yyyy-MM", Locale.US)
private val MONTH_NAME = DateTimeFormatter.ofPattern("MMMM yyyy", Locale.US)
private val DAY_NAME = DateTimeFormatter.ofPattern("EEE, MMM d", Locale.US)
private val TODAY_NAME = DateTimeFormatter.ofPattern("EEEE, MMMM d", Locale.US)

fun currentMonth(today: LocalDate = LocalDate.now()): String = YearMonth.from(today).format(MONTH)

/** shiftMonth("2026-01", -1) == "2025-12" */
fun shiftMonth(month: String, delta: Int): String = YearMonth.parse(month, MONTH).plusMonths(delta.toLong()).format(MONTH)

/** formatMonth("2026-11") == "November 2026" */
fun formatMonth(month: String): String = YearMonth.parse(month, MONTH).format(MONTH_NAME)

/** formatDay("2026-11-03") == "Tue, Nov 3" */
fun formatDay(date: String): String = LocalDate.parse(date).format(DAY_NAME)

/** "Wednesday, November 25" */
fun formatToday(today: LocalDate = LocalDate.now()): String = today.format(TODAY_NAME)

/** monthRange("2026-02") == ("2026-02-01", "2026-02-28"), inclusive. */
fun monthRange(month: String): Pair<String, String> {
    val ym = YearMonth.parse(month, MONTH)
    return ym.atDay(1).toString() to ym.atEndOfMonth().toString()
}

private val DOLLARS = Regex("""^\$?\s*(\d{1,3}(?:,\d{3})+|\d*)(?:\.(\d{0,2}))?$""")

/**
 * What the owner typed, in cents, with integer math only: "1,234.5" -> 123450. Null for
 * anything that isn't a plain amount (negatives, more than two decimals, letters, empty).
 * Mirrors web parseDollars.
 */
fun parseDollars(input: String): Long? {
    val m = DOLLARS.matchEntire(input.trim()) ?: return null
    val whole = m.groupValues[1].replace(",", "")
    val frac = m.groupValues[2]
    if (whole.isEmpty() && frac.isEmpty()) return null
    if (whole.length > 13) return null
    return (whole.ifEmpty { "0" }.toLong()) * 100 + frac.padEnd(2, '0').toLong()
}

/** The plain editable form of an amount: centsToInput(50000) == "500.00". */
fun centsToInput(cents: Long): String {
    val magnitude = abs(cents)
    return (if (cents < 0) "-" else "") + (magnitude / 100) + "." + (magnitude % 100).toString().padStart(2, '0')
}
