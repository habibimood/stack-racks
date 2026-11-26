package com.stackracks.app.ui.budget

import com.stackracks.api.models.BudgetBuilder
import com.stackracks.api.models.BudgetBuilderCategoriesInner
import com.stackracks.api.models.BudgetGroup
import com.stackracks.api.models.BudgetTemplate
import com.stackracks.api.models.RecurringDeposit
import com.stackracks.app.money.centsToInput
import com.stackracks.app.money.parseDollars
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject

// Mirrors web/src/lib/budget-builder.ts. Suggestions and targets come from the server; this
// only adds up what's typed for display and picks what to send.

typealias BuilderCategory = BudgetBuilderCategoriesInner

val GROUPS = listOf(BudgetGroup.needs, BudgetGroup.wants, BudgetGroup.savings)

fun groupLabel(g: BudgetGroup) = when (g) {
    BudgetGroup.needs -> "Needs"
    BudgetGroup.wants -> "Wants"
    else -> "Savings"
}

data class TemplateOption(val value: BudgetTemplate, val label: String, val description: String)

val TEMPLATES = listOf(
    TemplateOption(BudgetTemplate._50_30_20, "50/30/20", "50% needs, 30% wants, 20% savings."),
    TemplateOption(BudgetTemplate._70_20_10, "70/20/10", "70% needs, 20% wants, 10% savings."),
    TemplateOption(BudgetTemplate.zero_based, "Zero-based", "Each category starts at its 6-month average."),
    TemplateOption(BudgetTemplate.none, "None", "Start from your current budgets."),
)

enum class IncomeSource { Planned, Recurring, Average3, Average6, LastMonth, Custom }

data class IncomeChoice(val source: IncomeSource, val deposits: List<Boolean>, val custom: String)

/** Like the server's own default: planned, else recurring, else the 3-month average. */
fun initialIncome(b: BudgetBuilder): IncomeChoice {
    val i = b.income
    val source = when {
        i.plannedCents != null -> IncomeSource.Planned
        i.recurringMonthlyCents > 0 -> IncomeSource.Recurring
        else -> IncomeSource.Average3
    }
    return IncomeChoice(source, i.recurringDeposits.map { true }, i.plannedCents?.let(::centsToInput).orEmpty())
}

/** The monthly income a choice adds up to; null while a typed amount is invalid. */
fun incomeCents(b: BudgetBuilder, c: IncomeChoice): Long? {
    val i = b.income
    return when (c.source) {
        IncomeSource.Planned -> i.plannedCents ?: 0
        IncomeSource.Recurring -> i.recurringDeposits.withIndex().sumOf { (k, d) -> if (c.deposits.getOrElse(k) { false }) d.monthlyCents else 0L }
        IncomeSource.Average3 -> i.average3Cents
        IncomeSource.Average6 -> i.average6Cents
        IncomeSource.LastMonth -> i.lastMonthCents
        IncomeSource.Custom -> parseDollars(c.custom)
    }
}

fun cadenceLabel(c: RecurringDeposit.Cadence): String = when (c) {
    RecurringDeposit.Cadence.weekly -> "Weekly"
    RecurringDeposit.Cadence.biweekly -> "Every 2 weeks"
    RecurringDeposit.Cadence.monthly -> "Monthly"
    else -> c.value
}

/** Typed amounts per category id: "" = no budget. */
typealias Amounts = Map<Long, String>

fun suggestedAmounts(b: BudgetBuilder): Amounts = b.categories.associate { it.category.id to (it.suggestedCents?.let(::centsToInput) ?: "") }
fun currentAmounts(b: BudgetBuilder): Amounts = b.categories.associate { it.category.id to (it.currentBudgetCents?.let(::centsToInput) ?: "") }
fun hasBudgets(b: BudgetBuilder) = b.categories.any { it.currentBudgetCents != null }

/** Which server answer the amounts were filled from: percent templates depend on income. */
fun suggestionKey(b: BudgetBuilder): String =
    if (b.template == BudgetTemplate._50_30_20 || b.template == BudgetTemplate._70_20_10) "${b.template.value}:${b.incomeCents}" else b.template.value

sealed interface AmountCheck {
    data object Blank : AmountCheck
    data object Invalid : AmountCheck
    data class Cents(val cents: Long) : AmountCheck
}

fun amountCheck(input: String?): AmountCheck {
    val s = input.orEmpty().trim()
    if (s.isEmpty()) return AmountCheck.Blank
    val cents = parseDollars(s) ?: return AmountCheck.Invalid
    return if (cents > MAX_BUDGET_CENTS) AmountCheck.Invalid else AmountCheck.Cents(cents)
}

private fun AmountCheck.centsOrNull() = (this as? AmountCheck.Cents)?.cents

data class PlanTotals(val groups: Map<BudgetGroup, Long>, val budgetedCents: Long, val invalid: Set<Long>)

fun planTotals(categories: List<BuilderCategory>, amounts: Amounts): PlanTotals {
    val groups = GROUPS.associateWith { 0L }.toMutableMap()
    val invalid = mutableSetOf<Long>()
    for (c in categories) {
        when (val a = amountCheck(amounts[c.category.id])) {
            AmountCheck.Invalid -> invalid += c.category.id
            is AmountCheck.Cents -> groups[c.category.budgetGroup] = (groups[c.category.budgetGroup] ?: 0) + a.cents
            AmountCheck.Blank -> Unit
        }
    }
    return PlanTotals(groups, groups.values.sum(), invalid)
}

/**
 * The budgets to send: from this month on, only those that differ from their current budget;
 * for all months, every category with an amount or a budget. Null clears a budget.
 */
fun budgetsToSave(categories: List<BuilderCategory>, amounts: Amounts, allMonths: Boolean): List<Pair<Long, Long?>> =
    categories.mapNotNull { c ->
        val check = amountCheck(amounts[c.category.id])
        if (check == AmountCheck.Invalid) return@mapNotNull null
        val cents = check.centsOrNull()
        val changed = cents != c.currentBudgetCents
        val relevant = cents != null || c.currentBudgetCents != null
        if (if (allMonths) relevant else changed) c.category.id to cents else null
    }

fun builderSaveBody(template: BudgetTemplate, incomeCents: Long?, budgets: List<Pair<Long, Long?>>, allMonths: Boolean): JsonObject = buildJsonObject {
    put("applies_from", JsonPrimitive(if (allMonths) "all_months" else "this_month"))
    put("template", JsonPrimitive(template.value))
    put("planned_income_cents", incomeCents?.let(::JsonPrimitive) ?: JsonNull)
    put(
        "budgets",
        JsonArray(budgets.map { (id, cents) -> buildJsonObject { put("category_id", JsonPrimitive(id)); put("amount_cents", cents?.let(::JsonPrimitive) ?: JsonNull) } }),
    )
}

/** No spending in the history, no budget, nothing typed. */
fun isUnused(c: BuilderCategory, amount: String?): Boolean =
    c.transactionCount == 0 && c.currentBudgetCents == null && amount.orEmpty().isBlank()
