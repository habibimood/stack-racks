package com.stackracks.app.ui.budget

import com.stackracks.api.models.Bill
import com.stackracks.api.models.BillEntry
import java.time.YearMonth

// Mirrors web/src/lib/recurring.ts.

/** How far ahead the calendar goes (the server allows 12 months). */
const val MONTHS_AHEAD = 12

/** The month as weeks of 7 days, Sunday first; days outside the month are null. */
fun calendarWeeks(month: String): List<List<String?>> {
    val ym = YearMonth.parse(month)
    val first = ym.atDay(1).dayOfWeek.value % 7 // Sunday = 0
    val cells = MutableList<String?>(first) { null }
    for (d in 1..ym.lengthOfMonth()) cells += ym.atDay(d).toString()
    while (cells.size % 7 != 0) cells += null
    return cells.chunked(7)
}

/** Calendar entries grouped by date, in the server's order. */
fun byDate(entries: List<BillEntry>): Map<String, List<BillEntry>> = entries.groupBy { it.date }

data class WhatIf(val count: Int, val monthlyCents: Long, val yearlyCents: Long)

/** What the ticked bills cost: the server's amounts added up. */
fun whatIf(bills: List<Bill>, ticked: Set<String>): WhatIf {
    val picked = bills.filter { it.id in ticked }
    return WhatIf(picked.size, picked.sumOf { it.monthlyCents }, picked.sumOf { it.yearlyCents })
}

/** "Phone, $15.00, due" for screen readers. */
fun describe(e: BillEntry): String {
    val what = if (e.kind == BillEntry.Kind.paycheck) {
        if (e.status == BillEntry.Status.paid) "payday, received" else "payday, ${if (e.status == BillEntry.Status.late) "late" else "expected"}"
    } else e.status.value
    return "${e.name}, ${com.stackracks.app.money.formatCents(e.amountCents)}, $what"
}
