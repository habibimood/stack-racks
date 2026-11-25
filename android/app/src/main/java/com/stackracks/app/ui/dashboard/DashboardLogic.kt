package com.stackracks.app.ui.dashboard

import com.stackracks.api.models.Account
import com.stackracks.api.models.AccountType
import com.stackracks.api.models.Bill
import com.stackracks.api.models.CategoryTotal
import com.stackracks.api.models.Goal
import com.stackracks.api.models.MonthBudget
import com.stackracks.api.models.MonthBudgetCategoriesInner

// Shapes server JSON for the dashboard, mirroring web/src/lib/dashboard.ts. The server does
// the money math (CLAUDE.md rule 6); these only sort, pick, and label.

/** greeting("Sam") == "Hello, Sam!", greeting("") == "Hello!" */
fun greeting(name: String?): String {
    val n = name?.trim().orEmpty()
    return if (n.isEmpty()) "Hello!" else "Hello, $n!"
}

private val TYPE_ORDER = listOf(
    AccountType.checking, AccountType.savings, AccountType.cash, AccountType.credit_card,
    AccountType.loan, AccountType.investment, AccountType.other,
)

/** Open accounts: checking and savings first, then cards and the rest; by name within a type. */
fun stripAccounts(accounts: List<Account>): List<Account> = accounts
    .filter { !it.archived }
    .sortedWith(compareBy<Account>({ TYPE_ORDER.indexOf(it.type).let { i -> if (i < 0) TYPE_ORDER.size else i } }, { it.name }))

fun typeLabel(type: AccountType): String = when (type) {
    AccountType.checking -> "Checking"
    AccountType.savings -> "Savings"
    AccountType.credit_card -> "Credit card"
    AccountType.cash -> "Cash"
    AccountType.investment -> "Investment"
    AccountType.loan -> "Loan"
    else -> "Other"
}

/** "Bank of America · Checking · ••1234" */
fun accountSubtitle(a: Account): String =
    listOfNotNull(a.institution, typeLabel(a.type), a.mask?.let { "••$it" }).joinToString(" · ")

/** The month's biggest spending categories, largest first (nothing spent left out). */
fun topSpends(b: MonthBudget, count: Int = 3): List<MonthBudgetCategoriesInner> = b.categories
    .filter { it.spentCents > 0 }
    .sortedWith(compareByDescending<MonthBudgetCategoriesInner> { it.spentCents }.thenBy { it.category.name })
    .take(count)

/** How full a category's budget bar is, 0..100. */
fun barPercent(c: MonthBudgetCategoriesInner): Float {
    val budget = c.budgetedCents ?: return 0f
    if (c.spentCents <= 0) return 0f
    if (budget == 0L) return 100f
    return (c.spentCents.toDouble() / budget * 100).coerceAtMost(100.0).toFloat()
}

/** 0..100, whole percent. */
fun goalPercent(g: Goal): Int =
    if (g.targetCents > 0) Math.round(g.savedCents.toDouble() / g.targetCents * 100).toInt().coerceAtMost(100) else 0

data class UpcomingBill(val bill: Bill, val late: Boolean)

/** Bills by next expected date, soonest first; one whose date passed unpaid is late (and first). */
fun upcomingBills(bills: List<Bill>, today: String, count: Int = 5): List<UpcomingBill> = bills
    .map { UpcomingBill(it, late = it.nextDate < today) }
    .sortedWith(compareBy<UpcomingBill>({ it.bill.nextDate }, { it.bill.name }))
    .take(count)

fun cadenceLabel(c: Bill.Cadence): String = when (c) {
    Bill.Cadence.weekly -> "Every week"
    Bill.Cadence.biweekly -> "Every 2 weeks"
    Bill.Cadence.monthly -> "Monthly"
    Bill.Cadence.quarterly -> "Every 3 months"
    Bill.Cadence.semiannual -> "Every 6 months"
    Bill.Cadence.yearly -> "Yearly"
    else -> "Recurring" // a cadence newer than this app
}

data class Slice(
    val key: String,
    val name: String,
    val colorHex: String?,
    val icon: String?,
    val amountCents: Long,
    /** Share of the drawable total, 0..1; 0 for net-negative categories (refunds beat spending). */
    val share: Double,
)

/** One slice per category, largest first, like web toSlices. */
fun toSlices(totals: List<CategoryTotal>): List<Slice> {
    val drawable = totals.sumOf { maxOf(it.amountCents, 0L) }
    return totals
        .map {
            Slice(
                key = it.category?.id?.toString() ?: "uncategorized",
                name = it.category?.name ?: "Uncategorized",
                colorHex = it.category?.color,
                icon = it.category?.icon,
                amountCents = it.amountCents,
                share = if (drawable > 0 && it.amountCents > 0) it.amountCents.toDouble() / drawable else 0.0,
            )
        }
        .sortedByDescending { it.amountCents }
}
