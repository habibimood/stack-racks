package com.stackracks.app

import com.stackracks.api.models.Account
import com.stackracks.api.models.AccountType
import com.stackracks.api.models.Balance
import com.stackracks.api.models.Bill
import com.stackracks.api.models.BudgetGroup
import com.stackracks.api.models.CashEntry
import com.stackracks.api.models.CashLineRef
import com.stackracks.api.models.Category
import com.stackracks.api.models.CategoryKind
import com.stackracks.api.models.MonthBudgetCategoriesInner
import com.stackracks.api.models.Payback
import com.stackracks.api.models.PaybackTarget
import com.stackracks.api.models.ReportView
import com.stackracks.api.models.Settings
import com.stackracks.api.models.Tag
import com.stackracks.api.models.TagRef
import com.stackracks.api.models.Transaction

// Made-up test data only (never real financial data; SKILLS.md).

fun category(id: Long, name: String = "Cat $id", kind: CategoryKind = CategoryKind.expense) = Category(
    id = id, name = name, kind = kind, plaidPrimary = null, custom = false, defaultName = null,
    color = "#22c55e", budgetGroup = BudgetGroup.wants, icon = "category",
)

fun txn(
    id: Long,
    amountCents: Long = -1_000,
    date: String = "2026-11-10",
    name: String = "Txn $id",
    category: Category? = null,
    tag: TagRef? = null,
    displayName: String? = null,
    merchantName: String? = null,
    notes: String? = null,
    flow: Transaction.Flow = Transaction.Flow.spending,
    payback: Payback? = null,
    countedCents: Long = amountCents,
    paidBackCents: Long = 0,
    cashWithdrawal: Boolean = false,
    cashLinesCents: Long = 0,
    cashLine: CashLineRef? = null,
) = Transaction(
    id = id, accountId = 1, date = date, amountCents = amountCents, name = displayName ?: merchantName ?: name,
    description = "BANK TEXT $id", category = category,
    categorySource = if (category == null) null else Transaction.CategorySource.bank,
    categoryOverridden = false, ruleId = null, hidden = false, tag = tag, pending = false,
    flow = flow, countedCents = countedCents, paidBackCents = paidBackCents, payback = payback,
    cashWithdrawal = cashWithdrawal, cashLinesCents = cashLinesCents, cashLine = cashLine, transferMatchId = null, removed = false, source = Transaction.Source.plaid,
    createdAt = "2026-11-10T00:00:00Z", updatedAt = "2026-11-10T00:00:00Z",
    merchantName = merchantName, displayName = displayName, notes = notes,
)

fun account(id: Long, name: String, type: AccountType, cents: Long? = 10_000, archived: Boolean = false) = Account(
    id = id, name = name, type = type, institution = "Test Bank", openingBalanceCents = 0, openingBalanceDate = null,
    color = "#123456", archived = archived, archivedAt = null, createdAt = "", updatedAt = "", linked = true,
    plaidItemId = 1, mask = "0000", balance = Balance(currentCents = cents, availableCents = null, limitCents = null, asOf = ""),
)

fun settings(name: String = "") = Settings(reportView = ReportView.pie, budgetAlertPercent = 80, displayName = name, updatedAt = "")

fun tag(id: Long, name: String, count: Long = 1) = Tag(id = id, name = name, transactionCount = count, cashEntryCount = 0, createdAt = "", updatedAt = "")

fun budgetLine(cat: Category, spent: Long, budgeted: Long?) = MonthBudgetCategoriesInner(
    category = cat, defaultCents = budgeted, overrideCents = null, budgetedCents = budgeted, spentCents = spent,
    remainingCents = budgeted?.minus(spent), projectedCents = spent,
    alert = MonthBudgetCategoriesInner.Alert.none, transactionCount = 1,
)

fun bill(id: String, next: String, name: String = "Bill $id") = Bill(
    id = id, name = name, category = null, cadence = Bill.Cadence.monthly, occurrences = 3, typicalCents = 1_500,
    varies = false, monthlyCents = 1_500, yearlyCents = 18_000, firstDate = "2026-08-01", lastDate = "2026-11-01",
    lastCents = 1_500, nextDate = next,
)

/** Money received from a person (a Zelle in). */
fun zelleIn(id: Long, cents: Long, tag: TagRef? = null, payback: Payback? = null, countedCents: Long = cents) = txn(
    id, amountCents = cents, name = "Zelle $id", tag = tag, payback = payback, countedCents = countedCents,
    flow = if (payback != null && payback.appliedCents > 0) Transaction.Flow.payback else Transaction.Flow.transfer_external,
)

fun paybackFor(target: Transaction, applied: Long) = Payback(
    forTransaction = PaybackTarget(id = target.id, name = target.name, date = target.date, amountCents = target.amountCents),
    tag = false, appliedCents = applied, parts = emptyList(),
)

fun cashEntry(
    id: Long,
    cents: Long,
    description: String,
    date: String = "2026-11-28",
    tagId: Long? = null,
    withdrawalId: Long? = null,
    category: Category? = null,
    applied: Long = if (withdrawalId != null) cents else 0,
    notes: String? = null,
) = CashEntry(
    id = id, tagId = tagId, withdrawalId = withdrawalId, category = category, date = date, amountCents = cents,
    appliedCents = applied, description = description, notes = notes, createdAt = "", updatedAt = "",
)

/** A cash withdrawal from checking, with cashLines already counted. */
fun atm(id: Long, cents: Long, cashLines: Long = 0, paidBack: Long = 0) = txn(
    id, amountCents = -cents, name = "ATM $id", cashWithdrawal = true, cashLinesCents = cashLines,
    paidBackCents = paidBack, countedCents = -cents + paidBack + cashLines,
)
