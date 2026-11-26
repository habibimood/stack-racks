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

/** Whole-dollar chart label: formatDollarsCompact(123456) == "$1.2K". */
fun formatDollarsCompact(cents: Long): String {
    val dollars = abs(cents) / 100
    val sign = if (cents < 0) "-" else ""
    fun one(v: Long, unit: Long, suffix: String): String {
        val tenths = (v * 10 + unit / 2) / unit // rounded to one decimal
        return if (tenths % 10 == 0L) "${tenths / 10}$suffix" else "${tenths / 10}.${tenths % 10}$suffix"
    }
    val body = when {
        dollars >= 1_000_000 -> one(dollars, 1_000_000, "M")
        dollars >= 1_000 -> one(dollars, 1_000, "K")
        else -> dollars.toString()
    }
    return "$sign$$body"
}

private val SHORT_MONTH = DateTimeFormatter.ofPattern("MMM", Locale.US)

/** shortMonth("2026-11") == "Nov" */
fun shortMonth(month: String): String = YearMonth.parse(month, MONTH).format(SHORT_MONTH)

private val COMPLETED_DAY = DateTimeFormatter.ofPattern("MMM d, yyyy", Locale.US)

/** formatLongDay("2026-11-03T…") == "Nov 3, 2026" (the date part of a timestamp). */
fun formatLongDay(timestamp: String): String = LocalDate.parse(timestamp.take(10)).format(COMPLETED_DAY)

/** "just now", "5 minutes ago", "yesterday", "3 days ago" (web formatAgo). */
fun formatAgo(timestamp: String, now: java.time.Instant = java.time.Instant.now()): String {
    val ms = runCatching { java.time.Duration.between(java.time.OffsetDateTime.parse(timestamp).toInstant(), now).toMillis() }.getOrNull() ?: return ""
    val day = 86_400_000L
    val hour = 3_600_000L
    val minute = 60_000L
    return when {
        ms < minute -> "just now"
        ms >= day -> (ms / day).let { if (it == 1L) "yesterday" else "$it days ago" }
        ms >= hour -> (ms / hour).let { if (it == 1L) "1 hour ago" else "$it hours ago" }
        else -> (ms / minute).let { if (it == 1L) "1 minute ago" else "$it minutes ago" }
    }
}
