package com.stackracks.app.ui.budget

import com.stackracks.api.models.CategoryTotal
import com.stackracks.api.models.MonthBudget
import com.stackracks.api.models.MonthBudgetCategoriesInner
import com.stackracks.api.models.MonthBudgetPeriod
import com.stackracks.api.models.MonthlyReportAccountsInner
import com.stackracks.api.models.ReportTotals
import com.stackracks.app.money.formatCents
import com.stackracks.app.money.parseDollars
import com.stackracks.app.ui.dashboard.Slice
import com.stackracks.app.ui.dashboard.toSlices
import com.stackracks.app.ui.reports.Heat

// Mirrors web/src/lib/budgets.ts and budget-charts.ts: phrasing and proportions only. The
// server does the budget math (CLAUDE.md rule 6).

typealias CategoryBudget = MonthBudgetCategoriesInner

/** joinNames(listOf("A", "B", "C")) == "A, B and C" */
fun joinNames(names: List<String>): String =
    if (names.size <= 1) names.joinToString("") else names.dropLast(1).joinToString(", ") + " and " + names.last()

fun budgeted(categories: List<CategoryBudget>) = categories.filter { it.budgetedCents != null }
fun unbudgeted(categories: List<CategoryBudget>) = categories.filter { it.budgetedCents == null }

data class BudgetSummary(val over: Boolean, val headline: String, val detail: String? = null)

/** The banner over a month's budgets; null when nothing is budgeted. */
fun summarize(b: MonthBudget): BudgetSummary? {
    val t = b.totals
    if (b.categories.none { it.budgetedCents != null }) return null
    val status = b.period.status
    if (status == MonthBudgetPeriod.Status.future) return BudgetSummary(false, "You've budgeted ${formatCents(t.budgetedCents)} for this month.")
    val soFar = if (status == MonthBudgetPeriod.Status.current) "So far you are" else "You are"
    if (t.remainingCents < 0) {
        val top = b.topOver.map { "${it.category.name} (${formatCents(it.overCents)} over)" }
        val detail = if (top.isEmpty()) null else "Your top spend ${if (top.size == 1) "category is" else "categories are"} ${joinNames(top)}."
        return BudgetSummary(true, "$soFar ${formatCents(-t.remainingCents)} over budget.", detail)
    }
    val lead = if (status == MonthBudgetPeriod.Status.current) "" else "Congrats! "
    return BudgetSummary(false, "$lead$soFar ${formatCents(t.remainingCents)} under budget.")
}

/** "At this pace…" for the current month. */
fun projectionText(b: MonthBudget): String? {
    if (b.period.status != MonthBudgetPeriod.Status.current) return null
    val p = b.totals.projectedInBudgetedCents
    val budget = b.totals.budgetedCents
    val diff = p - budget
    val tail = when {
        diff > 0 -> ", ${formatCents(diff)} over"
        diff < 0 -> ", ${formatCents(-diff)} under"
        else -> ", right on budget"
    }
    return "At this pace you'll spend ${formatCents(p)} of your ${formatCents(budget)} budget by month-end$tail."
}

enum class BudgetScope(val label: String) {
    FromNow("Every month from now on"),
    ThisMonth("This month only"),
    AllMonths("All months, including past"),
}

/** Past months can't take a "from now on" budget: it wouldn't change them. */
fun scopesFor(status: MonthBudgetPeriod.Status): List<BudgetScope> =
    if (status == MonthBudgetPeriod.Status.past) listOf(BudgetScope.ThisMonth, BudgetScope.AllMonths) else BudgetScope.entries

/** Share of the budget used, rounded down; null without a budget (or over a $0 one). */
fun usedPercent(c: CategoryBudget): Int? {
    val budget = c.budgetedCents ?: return null
    if (budget == 0L) return if (c.spentCents > 0) null else 0
    return (maxOf(c.spentCents, 0L) * 100 / budget).toInt()
}

/** The flag on a budget row, or null. */
fun usageBadge(c: CategoryBudget): String? {
    if (c.alert == MonthBudgetCategoriesInner.Alert.none) return null
    val pct = usedPercent(c)
    val over = (c.remainingCents ?: 0) < 0
    return when {
        c.alert == MonthBudgetCategoriesInner.Alert.near -> "$pct% used"
        over -> if (pct == null) "Over budget" else "Over budget · $pct%"
        else -> "100% used"
    }
}

const val MAX_BUDGET_CENTS = 1_000_000_000L

/** The amount typed in the budget form, or null when it isn't valid. */
fun budgetCents(amount: String): Long? = parseDollars(amount)?.takeIf { it <= MAX_BUDGET_CENTS }

/** One slice per account with spending, largest first, in the account's color. */
fun accountSlices(accounts: List<MonthlyReportAccountsInner>): List<Slice> {
    val spending = accounts.filter { it.spendingCents != 0L }
    val drawable = spending.sumOf { maxOf(it.spendingCents, 0L) }
    return spending.map {
        Slice(it.accountId.toString(), it.name, it.color, null, it.spendingCents, if (drawable > 0 && it.spendingCents > 0) it.spendingCents.toDouble() / drawable else 0.0)
    }.sortedByDescending { it.amountCents }
}

data class IncomeSplit(val incomeCents: Long, val spentCents: Long, val savedCents: Long, val rate: Double?, val slices: List<Slice>)

/** Where the month's income went: spent or saved. */
fun incomeSplit(t: ReportTotals): IncomeSplit {
    val income = t.incomeCents
    val spent = maxOf(t.spendingCents, 0L)
    val saved = income - spent
    val rate = if (income > 0) saved.toDouble() / income else null
    fun slice(key: String, name: String, color: String, cents: Long, total: Long) =
        Slice(key, name, color, null, cents, if (total > 0 && cents > 0) cents.toDouble() / total else 0.0)
    val slices = when {
        income <= 0 -> emptyList()
        saved >= 0 -> listOf(slice("spent", "Spent", Heat.OVER, spent, income), slice("saved", "Saved", Heat.UNDER, saved, income))
        else -> listOf(slice("spent", "Spent", Heat.OVER, spent, spent))
    }
    return IncomeSplit(income, spent, saved, rate, slices)
}

data class OtherLine(val slice: Slice, val budgetRow: CategoryBudget?)

/** Spending outside the budgeted categories, largest first. */
fun otherSpending(spending: List<CategoryTotal>, categories: List<CategoryBudget>): List<OtherLine> {
    val rows = categories.associateBy { it.category.id }
    return toSlices(spending)
        .filter { s ->
            val id = s.key.toLongOrNull()
            s.amountCents != 0L && (id == null || rows[id]?.budgetedCents == null)
        }
        .map { s -> OtherLine(s, s.key.toLongOrNull()?.let { rows[it] }) }
}

/** A row as a chart slice, to open its transactions. */
fun sliceOf(c: CategoryBudget) = Slice(c.category.id.toString(), c.category.name, c.category.color, c.category.icon, c.spentCents, 0.0)
