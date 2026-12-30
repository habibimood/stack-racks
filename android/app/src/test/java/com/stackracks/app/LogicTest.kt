package com.stackracks.app

import com.stackracks.api.models.AccountType
import com.stackracks.api.models.CategoryTotal
import com.stackracks.api.models.MonthBudget
import com.stackracks.api.models.MonthBudgetPeriod
import com.stackracks.api.models.MonthBudgetTotals
import com.stackracks.api.models.TagRef
import com.stackracks.api.models.Transaction
import com.stackracks.app.server.ServerUrlCheck
import com.stackracks.app.server.checkServerUrl
import com.stackracks.app.money.formatCents
import com.stackracks.app.money.formatDay
import com.stackracks.app.money.formatMonth
import com.stackracks.app.money.formatShare
import com.stackracks.app.money.monthRange
import com.stackracks.app.money.shiftMonth
import com.stackracks.app.ui.budget.blankBudgets
import com.stackracks.app.ui.budget.shownBudgets
import com.stackracks.app.ui.dashboard.barPercent
import com.stackracks.app.ui.dashboard.greeting
import com.stackracks.app.ui.dashboard.stripAccounts
import com.stackracks.app.ui.dashboard.toSlices
import com.stackracks.app.ui.dashboard.topBudgets
import com.stackracks.app.ui.dashboard.upcomingBills
import com.stackracks.app.ui.goals.GoalCheck
import com.stackracks.app.ui.goals.GoalDraft
import com.stackracks.app.ui.goals.goalInput
import com.stackracks.app.ui.goals.moved
import com.stackracks.app.ui.goals.paceOf
import com.stackracks.app.ui.reports.Heat
import com.stackracks.app.ui.reports.budgetHeat
import com.stackracks.app.ui.reports.heatLabel
import com.stackracks.app.ui.reports.mixHex
import com.stackracks.app.ui.transactions.CashLineDraft
import com.stackracks.app.ui.transactions.CategoryFilter
import com.stackracks.app.ui.transactions.cashLineUpdateBody
import com.stackracks.app.ui.transactions.cashRoom
import com.stackracks.app.ui.transactions.cashSummary
import com.stackracks.app.ui.transactions.isCashLinePart
import com.stackracks.app.ui.transactions.PaybackMode
import com.stackracks.app.ui.transactions.TagChange
import com.stackracks.app.ui.transactions.TransactionDraft
import com.stackracks.app.ui.transactions.canBePayback
import com.stackracks.app.ui.transactions.cleanTagName
import com.stackracks.app.ui.transactions.isPaybackPart
import com.stackracks.app.ui.transactions.matchesCategory
import com.stackracks.app.ui.transactions.matchesSearch
import com.stackracks.app.ui.transactions.paidBackSummary
import com.stackracks.app.ui.transactions.paybackSummary
import com.stackracks.app.ui.transactions.tagChange
import com.stackracks.app.ui.transactions.updateBody
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class MoneyTest {
    @Test fun formatsCents() {
        assertEquals("$0.00", formatCents(0))
        assertEquals("$0.05", formatCents(5))
        assertEquals("-$1,234.56", formatCents(-123_456))
        assertEquals("$1,000,000.00", formatCents(100_000_000))
        assertEquals("$999.99", formatCents(99_999))
        assertEquals("+$12.30", formatCents(1_230, plusSign = true))
        assertEquals("$0.00", formatCents(0, plusSign = true))
        assertEquals("-$0.01", formatCents(-1, plusSign = true))
        // Far beyond a double's exact range: integer math keeps every cent.
        assertEquals("$90,071,992,547,409.93", formatCents(9_007_199_254_740_993))
    }

    @Test fun formatsShares() {
        assertEquals("0%", formatShare(0.0))
        assertEquals("<1%", formatShare(0.004))
        assertEquals("33%", formatShare(1.0 / 3))
        assertEquals("100%", formatShare(1.0))
    }

    @Test fun months() {
        assertEquals("2025-12", shiftMonth("2026-01", -1))
        assertEquals("2027-01", shiftMonth("2026-12", 1))
        assertEquals("November 2026", formatMonth("2026-11"))
        assertEquals("Tue, Nov 3", formatDay("2026-11-03"))
        assertEquals("2026-02-01" to "2026-02-28", monthRange("2026-02"))
        assertEquals("2028-02-01" to "2028-02-29", monthRange("2028-02"))
    }
}

class ServerUrlTest {
    private fun ok(input: String, local: Boolean = false) = (checkServerUrl(input, local) as ServerUrlCheck.Ok).url
    private fun bad(input: String, local: Boolean = false) = checkServerUrl(input, local) is ServerUrlCheck.Invalid

    @Test fun acceptsHttpsAndAddsIt() {
        assertEquals("https://finance.example.ts.net", ok("https://finance.example.ts.net/"))
        assertEquals("https://finance.example.ts.net", ok("  finance.example.ts.net "))
        assertEquals("https://host:8443", ok("https://host:8443"))
    }

    @Test fun plainHttpOnlyToLocalhostInDebug() {
        assertEquals("http://127.0.0.1:8080", ok("http://127.0.0.1:8080", local = true))
        assertEquals("http://localhost:8080", ok("http://localhost:8080/", local = true))
        assertTrue(bad("http://127.0.0.1:8080", local = false))
        assertTrue(bad("http://192.168.1.75:8080", local = true))
    }

    @Test fun rejectsJunkAndPaths() {
        assertTrue(bad(""))
        assertTrue(bad("   "))
        assertTrue(bad("https://host/api"))
        assertTrue(bad("https://host?x=1"))
        assertTrue(bad("ftp://host"))
    }
}

class DashboardLogicTest {
    @Test fun greets() {
        assertEquals("Hello, Sam!", greeting(" Sam "))
        assertEquals("Hello!", greeting(""))
        assertEquals("Hello!", greeting(null))
    }

    @Test fun ordersAccountsAndHidesArchived() {
        val list = listOf(
            account(1, "Card", AccountType.credit_card),
            account(2, "Savings", AccountType.savings),
            account(3, "Old", AccountType.checking, archived = true),
            account(4, "B Checking", AccountType.checking),
            account(5, "A Checking", AccountType.checking),
        )
        assertEquals(listOf("A Checking", "B Checking", "Savings", "Card"), stripAccounts(list).map { it.name })
    }

    @Test fun topBudgetsKeepsServerOrderAndSkipsBlankBudgets() {
        val budget = MonthBudget(
            month = "2026-11", alertPercent = 80,
            period = MonthBudgetPeriod(MonthBudgetPeriod.Status.current, 30, 25), topOver = emptyList(),
            // Server order: largest budget first, then $0, then none.
            categories = listOf(
                budgetLine(category(1, "Rent"), spent = 150_000, budgeted = 150_000),
                budgetLine(category(3, "Food"), spent = 4_000, budgeted = 30_000),
                budgetLine(category(4, "Gym"), spent = 0, budgeted = 5_000),
                budgetLine(category(6, "Gas"), spent = 900, budgeted = 4_000),
                budgetLine(category(7, "Gifts"), spent = 900, budgeted = 0),
                budgetLine(category(2, "Bars"), spent = 4_000, budgeted = null),
            ),
            totals = MonthBudgetTotals(0, 0, 0, 0, 0, 0),
        )
        assertEquals(listOf("Rent", "Food", "Gym"), topBudgets(budget).map { it.category.name })
        assertEquals(listOf("Rent", "Food", "Gym", "Gas"), shownBudgets(budget.categories).map { it.category.name })
        assertEquals(listOf("Gifts", "Bars"), blankBudgets(budget.categories).map { it.category.name })
    }

    @Test fun barPercentCapsAndHandlesZeroBudgets() {
        val c = category(1)
        assertEquals(50f, barPercent(budgetLine(c, spent = 500, budgeted = 1_000)))
        assertEquals(100f, barPercent(budgetLine(c, spent = 5_000, budgeted = 1_000)))
        assertEquals(100f, barPercent(budgetLine(c, spent = 1, budgeted = 0)))
        assertEquals(0f, barPercent(budgetLine(c, spent = -100, budgeted = 1_000)))
        assertEquals(0f, barPercent(budgetLine(c, spent = 100, budgeted = null)))
    }

    @Test fun upcomingBillsFlagsLateOnesFirst() {
        val bills = listOf(bill("a", "2026-12-02"), bill("b", "2026-11-20"), bill("c", "2026-11-30"))
        val up = upcomingBills(bills, today = "2026-11-25")
        assertEquals(listOf("b", "c", "a"), up.map { it.bill.id })
        assertEquals(listOf(true, false, false), up.map { it.late })
    }

    @Test fun slicesShareOnlyPositiveSpending() {
        val totals = listOf(
            CategoryTotal(category(1, "Food"), 3_000, 2),
            CategoryTotal(null, 1_000, 1),
            CategoryTotal(category(2, "Returns"), -500, 1),
        )
        val slices = toSlices(totals)
        assertEquals(listOf("Food", "Uncategorized", "Returns"), slices.map { it.name })
        assertEquals(listOf(0.75, 0.25, 0.0), slices.map { it.share })
    }
}

class TransactionLogicTest {
    private val food = category(8, "Food")
    private val vegas = TagRef(2, "Vegas")

    @Test fun tagChangeIgnoresCaseAndSpaces() {
        assertEquals(TagChange.None, tagChange(null, "  "))
        assertEquals(TagChange.None, tagChange(vegas, " vegas "))
        assertEquals(TagChange.Remove, tagChange(vegas, ""))
        assertEquals(TagChange.Set("New York"), tagChange(null, " New   York "))
        assertEquals(TagChange.Set("Reno"), tagChange(vegas, "Reno"))
        assertEquals("a b", cleanTagName("  a   b  "))
    }

    @Test fun nothingChangedSendsNothing() {
        val t = txn(1, category = food, tag = vegas, notes = "hi", displayName = "Mine")
        assertNull(updateBody(t, TransactionDraft.of(t)))
        assertNull(updateBody(t, TransactionDraft.of(t).copy(notes = " hi ", tag = "VEGAS", name = "Mine ")))
    }

    @Test fun clearingSendsExplicitNulls() {
        val t = txn(1, category = food, tag = vegas, notes = "hi", displayName = "Mine")
        val body = updateBody(t, TransactionDraft.of(t).copy(notes = " ", name = "", tag = ""))
        assertEquals(buildJsonObject {
            put("notes", JsonNull)
            put("display_name", JsonNull)
            put("tag_id", JsonNull)
        }, body)
    }

    @Test fun categoryWithRuleAndNewTag() {
        val t = txn(1, category = food)
        val body = updateBody(t, TransactionDraft.of(t).copy(categoryId = 9, createRule = true, tag = "Trip", notes = "dinner"))
        assertEquals(buildJsonObject {
            put("category_id", JsonPrimitive(9L))
            put("create_rule", JsonPrimitive(true))
            put("notes", JsonPrimitive("dinner"))
            put("tag_name", JsonPrimitive("Trip"))
        }, body)
    }

    @Test fun paybacksAreOfferedOnMoneyReceivedFromPeopleOnly() {
        assertTrue(canBePayback(zelleIn(3, 30_000)))
        assertFalse(canBePayback(txn(1, amountCents = -900)))
        assertFalse(canBePayback(txn(2, amountCents = 500_000, flow = Transaction.Flow.income)))
        val hotel = txn(5, amountCents = -90_000, merchantName = "Hilton")
        // A payback that no longer applies can still be ended.
        assertTrue(canBePayback(zelleIn(3, 30_000, payback = paybackFor(hotel, 0)).copy(flow = Transaction.Flow.excluded)))
    }

    @Test fun paybackSendsOnlyWhatChanges() {
        val hotel = txn(5, amountCents = -90_000, merchantName = "Hilton")
        val money = zelleIn(3, 30_000)
        val draft = TransactionDraft.of(money)
        assertEquals(PaybackMode.None, draft.payback)
        assertNull(updateBody(money, draft.copy(payback = PaybackMode.Purchase))) // nothing picked yet
        assertEquals(buildJsonObject { put("payback_for_id", JsonPrimitive(5L)) }, updateBody(money, draft.copy(payback = PaybackMode.Purchase, paybackFor = 5)))

        val linked = zelleIn(3, 30_000, payback = paybackFor(hotel, 30_000), countedCents = 0)
        val ld = TransactionDraft.of(linked)
        assertEquals(PaybackMode.Purchase, ld.payback)
        assertEquals(5L, ld.paybackFor)
        assertNull(updateBody(linked, ld))
        assertEquals(buildJsonObject { put("payback_for_id", JsonNull) }, updateBody(linked, ld.copy(payback = PaybackMode.None)))
        assertEquals(buildJsonObject {
            put("tag_name", JsonPrimitive("Trip"))
            put("payback_tag", JsonPrimitive(true))
        }, updateBody(linked, ld.copy(payback = PaybackMode.Tag, tag = "Trip")))

        // Spending never sends payback fields.
        assertNull(updateBody(hotel, TransactionDraft.of(hotel).copy(payback = PaybackMode.Tag)))
    }

    @Test fun paybackSummaries() {
        val hotel = txn(5, amountCents = -90_000, merchantName = "Hilton", date = "2026-11-10")
        assertEquals("\$250.00 of Hilton (Tue, Nov 10) · \$50.00 kept as received", paybackSummary(zelleIn(3, 30_000, payback = paybackFor(hotel, 25_000), countedCents = 5_000)))
        assertEquals("For Hilton (Tue, Nov 10) · not counted right now", paybackSummary(zelleIn(3, 30_000, payback = paybackFor(hotel, 0))))
        assertNull(paybackSummary(zelleIn(3, 30_000)))
        assertEquals("\$900.00 · \$600.00 paid back · your share \$300.00", paidBackSummary(txn(5, amountCents = -90_000, paidBackCents = 60_000, countedCents = -30_000)))
        assertNull(paidBackSummary(hotel))
        assertTrue(isPaybackPart(zelleIn(3, 30_000, payback = paybackFor(hotel, 30_000)).copy(flow = Transaction.Flow.spending)))
        assertFalse(isPaybackPart(txn(7, amountCents = 1_500)))
    }

    @Test fun cashLinesSumUpAndFit() {
        val w = atm(7, 20_000, cashLines = 14_000)
        assertEquals("\$200.00 · \$140.00 accounted for · \$60.00 left", cashSummary(w))
        assertNull(cashSummary(atm(8, 20_000)))
        val lines = listOf(cashEntry(1, 6_000, "Taxi", withdrawalId = 7), cashEntry(2, 8_000, "Food", withdrawalId = 7))
        assertEquals(6_000L, cashRoom(w, lines))
        // Someone paid back $50 of it: only $150 can be cash spending.
        assertEquals(1_000L, cashRoom(atm(7, 20_000, paidBack = 5_000), lines))
        assertEquals("\$200.00 · \$50.00 paid back · your share \$150.00", paidBackSummary(atm(7, 20_000, cashLines = 14_000, paidBack = 5_000)))

        val d = CashLineDraft.new(w)
        assertEquals(w.date, d.date)
        assertFalse(d.valid(6_000))
        val ok = d.copy(amount = "60", description = "Tip", categoryId = 8)
        assertTrue(ok.valid(6_000))
        assertFalse(ok.valid(5_999))
        assertEquals("At most \$59.99.", ok.amountError(5_999))
        assertEquals("Enter an amount like 12.50.", ok.copy(amount = "6x").amountError(6_000))
        assertNull(ok.copy(amount = "").amountError(6_000))
        assertFalse(ok.copy(categoryId = null).valid(6_000))

        val taxi = cashEntry(1, 6_000, "Taxi", date = "2026-11-29", withdrawalId = 7, category = food)
        assertNull(cashLineUpdateBody(taxi, CashLineDraft.of(taxi)))
        assertEquals(buildJsonObject {
            put("amount_cents", JsonPrimitive(7_000L))
            put("category_id", JsonPrimitive(9L))
        }, cashLineUpdateBody(taxi, CashLineDraft.of(taxi).copy(amount = "70.00", categoryId = 9)))
        assertTrue(isCashLinePart(w.copy(cashLine = com.stackracks.api.models.CashLineRef(1, "Taxi", "2026-11-29"))))
        assertFalse(isCashLinePart(w))
    }

    @Test fun ruleOnlyWithACategoryChange() {
        val t = txn(1, category = food)
        assertNull(updateBody(t, TransactionDraft.of(t).copy(createRule = true)))
    }

    @Test fun searchAndCategoryFilter() {
        val a = txn(1, merchantName = "Starbucks", category = food, notes = "with Sam")
        val b = txn(2, name = "ZELLE TO X", tag = vegas)
        assertTrue(matchesSearch(a, "STAR") && matchesSearch(a, "sam") && !matchesSearch(b, "star"))
        assertTrue(matchesSearch(b, "vegas") && matchesSearch(b, "bank text 2") && matchesSearch(b, " "))
        assertEquals(listOf(a), listOf(a, b).filter { matchesCategory(it, CategoryFilter.Only(8)) })
        assertEquals(listOf(b), listOf(a, b).filter { matchesCategory(it, CategoryFilter.None) })
        assertEquals(2, listOf(a, b).count { matchesCategory(it, CategoryFilter.All) })
    }
}

class BulkLogicTest {
    @Test fun summariesSayWhatWillHappen() {
        val food = category(1, "Food")
        val list = listOf(txn(1, category = food), txn(2, tag = TagRef(1, "Trip")))
        assertEquals(
            "Put 2 transactions in Food? 1 transaction will change; the rest are already there.",
            com.stackracks.app.ui.transactions.bulkSummary(list, com.stackracks.app.ui.transactions.BulkChange.Category(1, "Food")),
        )
        assertEquals(
            "Tag 2 transactions “Vegas”? 1 transaction will lose another tag.",
            com.stackracks.app.ui.transactions.bulkSummary(list, com.stackracks.app.ui.transactions.BulkChange.Tag(" Vegas ")),
        )
        assertEquals(
            "Remove the tag from 2 transactions? 1 transaction have one.",
            com.stackracks.app.ui.transactions.bulkSummary(list, com.stackracks.app.ui.transactions.BulkChange.Tag("")),
        )
    }
}

class ReportLogicTest {
    @Test fun parsesDollarsWithIntegerMath() {
        assertEquals(123450L, com.stackracks.app.money.parseDollars("1,234.5"))
        assertEquals(1999L, com.stackracks.app.money.parseDollars("$19.99"))
        assertEquals(50L, com.stackracks.app.money.parseDollars(".5"))
        assertNull(com.stackracks.app.money.parseDollars("-5"))
        assertNull(com.stackracks.app.money.parseDollars("1.234"))
        assertNull(com.stackracks.app.money.parseDollars(""))
        assertEquals("500.00", com.stackracks.app.money.centsToInput(50_000))
    }

    @Test fun heatAndLabels() {
        assertEquals("No budget", heatLabel(budgetHeat(500, null)))
        assertEquals("Over budget", heatLabel(budgetHeat(500, 0)))
        assertEquals("50% of budget", heatLabel(budgetHeat(500, 1_000)))
        assertEquals(Heat.OVER, budgetHeat(2_000, 1_000).fill)
        assertEquals("#414554", mixHex("#414554", "#22c55e", 0.0))
    }

    @Test fun squarifyFillsTheBox() {
        val rects = com.stackracks.app.ui.reports.squarify(listOf(6.0, 6.0, 4.0, 3.0, 2.0, 2.0, 1.0), 600f, 400f)
        assertEquals(7, rects.size)
        assertEquals(600f * 400f, rects.sumOf { (it.w * it.h).toDouble() }.toFloat(), 1f)
        assertTrue(rects.all { it.x >= -0.01f && it.y >= -0.01f && it.x + it.w <= 600.01f && it.y + it.h <= 400.01f })
    }

    @Test fun cashEditSendsOnlyWhatChanged() {
        val e = cashEntry(1, 1_250, "Taxi", date = "2026-11-01", tagId = 2, notes = "airport")
        val d = com.stackracks.app.ui.reports.CashDraft.of(e)
        assertNull(com.stackracks.app.ui.reports.cashUpdateBody(e, d))
        assertEquals(
            buildJsonObject { put("amount_cents", JsonPrimitive(1_500L)); put("notes", JsonNull) },
            com.stackracks.app.ui.reports.cashUpdateBody(e, d.copy(amount = "15", notes = " ")),
        )
    }
}

class GoalsLogicTest {
    private fun goal(id: Long, month: String? = null, needed: Long? = null, projected: String? = null, onTrack: Boolean? = null) =
        com.stackracks.api.models.Goal(id, "Goal $id", 100_000, month, id, null, 40_000, 60_000, needed, projected, onTrack)

    @Test fun paceLines() {
        assertEquals("On track for March 2027. Needs $100.00 a month to reach it by June 2027.", paceOf(goal(1, "2027-06", 10_000, "2027-03", true)).text)
        assertEquals("No recent contributions. Needs $100.00 a month to reach it by June 2027.", paceOf(goal(1, "2027-06", 10_000)).text)
        assertEquals("No recent contributions to project from.", paceOf(goal(1)).text)
    }

    @Test fun formChecksAndMoves() {
        assertEquals("Give the goal a name.", (goalInput(GoalDraft(" ", "5", "")) as GoalCheck.Problem).message)
        val ok = goalInput(GoalDraft("Trip", "4,999.99", "")) as GoalCheck.Ok
        assertEquals(499_999L, ok.input.targetCents)
        assertNull(ok.input.targetMonth)
        assertEquals(listOf(2L, 1L, 3L), moved(listOf(goal(1), goal(2), goal(3)), 1, -1))
        assertEquals("$1.2K", com.stackracks.app.money.formatDollarsCompact(123_456))
        assertEquals("-$50", com.stackracks.app.money.formatDollarsCompact(-5_000))
    }
}

class BudgetLogicTest {
    private val food = category(1, "Food")
    private val gas = category(2, "Gas")

    private fun month(status: MonthBudgetPeriod.Status, remaining: Long) = MonthBudget(
        month = "2026-11", alertPercent = 80, period = MonthBudgetPeriod(status, 30, 15),
        topOver = listOf(com.stackracks.api.models.MonthBudgetTopOverInner(food, 2_000)),
        categories = listOf(budgetLine(food, 12_000, 10_000), budgetLine(gas, 3_000, null)),
        totals = MonthBudgetTotals(budgetedCents = 10_000, spentCents = 15_000, spentInBudgetedCents = 10_000 - remaining, remainingCents = remaining, unbudgetedSpendingCents = 3_000, projectedInBudgetedCents = 24_000),
    )

    @Test fun summary() {
        val over = com.stackracks.app.ui.budget.summarize(month(MonthBudgetPeriod.Status.current, -2_000))!!
        assertEquals("So far you are $20.00 over budget.", over.headline)
        assertEquals("Your top spend category is Food ($20.00 over).", over.detail)
        assertEquals("Congrats! You are $5.00 under budget.", com.stackracks.app.ui.budget.summarize(month(MonthBudgetPeriod.Status.past, 500))!!.headline)
        assertEquals("A, B and C", com.stackracks.app.ui.budget.joinNames(listOf("A", "B", "C")))
    }

    @Test fun otherLinesAndIncomeSplit() {
        val lines = com.stackracks.app.ui.budget.otherSpending(
            listOf(CategoryTotal(food, 12_000, 2), CategoryTotal(gas, 3_000, 1), CategoryTotal(null, 500, 1)),
            month(MonthBudgetPeriod.Status.current, 0).categories,
        )
        assertEquals(listOf("2", "uncategorized"), lines.map { it.slice.key })
        assertEquals(2L, lines[0].budgetRow!!.category.id)
        val split = com.stackracks.app.ui.budget.incomeSplit(com.stackracks.api.models.ReportTotals(10_000, 6_000, 4_000, 0, 0, 4_000))
        assertEquals(0.4, split.rate!!, 1e-9)
        assertEquals(listOf("spent", "saved"), split.slices.map { it.key })
    }
}

class RecurringLogicTest {
    @Test fun calendarStartsOnSunday() {
        val weeks = com.stackracks.app.ui.budget.calendarWeeks("2026-11")
        assertEquals("2026-11-01", weeks[0][0]) // November 1, 2026 is a Sunday
        assertEquals(5, weeks.size)
        assertNull(weeks.last().last())
        val feb = com.stackracks.app.ui.budget.calendarWeeks("2026-02")
        assertEquals(listOf(null, null, null, null, null, null, null).size, feb[0].size)
        assertEquals("2026-02-01", feb[0][0])
    }

    @Test fun whatIfAddsTheServersAmounts() {
        val bills = listOf(bill("a", "2026-12-01"), bill("b", "2026-12-05"))
        val w = com.stackracks.app.ui.budget.whatIf(bills, setOf("b"))
        assertEquals(1, w.count)
        assertEquals(bills[1].yearlyCents, w.yearlyCents)
    }
}

class TagReportLogicTest {
    private fun report(includeCash: Boolean, cash: Long, categories: List<CategoryTotal>) = com.stackracks.api.models.TagReport(
        tag(2, "Vegas"), includeCash, categories.sumOf { it.amountCents }, cash, categories.sumOf { it.amountCents } + cash, categories, emptyList(),
        if (cash > 0) listOf(cashEntry(9, cash, "Taxi", date = "2026-11-04", tagId = 2)) else emptyList(),
    )

    @Test fun categoriesAndCashShareTheTotal() {
        val r = report(true, 2_000, listOf(CategoryTotal(category(4, "Travel"), 6_000, 2), CategoryTotal(null, 2_000, 1)))
        val slices = com.stackracks.app.ui.reports.tagReportSlices(r)
        assertEquals(listOf("4", "uncategorized", "cash"), slices.map { it.key })
        assertEquals(listOf(0.6, 0.2, 0.2), slices.map { it.share })
        val details = com.stackracks.app.ui.reports.tagSliceDetails(r)
        assertEquals("2 transactions", details["4"])
        assertEquals("1 cash entry", details["cash"])
    }

    @Test fun cashLeftOutAndRefundOnlyCategoriesAtZero() {
        val r = report(false, 0, listOf(CategoryTotal(category(4), 5_000, 1), CategoryTotal(category(5), -500, 1), CategoryTotal(category(6), 0, 2)))
        val slices = com.stackracks.app.ui.reports.tagReportSlices(r)
        assertEquals(listOf("4" to 1.0, "5" to 0.0), slices.map { it.key to it.share })
    }
}

class NotifyLogicTest {
    private fun alert(kind: com.stackracks.api.models.Alert.Kind, name: String, amount: Long, budget: Long? = null, percent: Long? = null, date: String? = null, key: String = "k", count: Long? = null) =
        com.stackracks.api.models.Alert(key, kind, name, amount, budget, percent, date, if (budget != null) "2026-11" else null, count)

    private val today = java.time.LocalDate.of(2026, 11, 24) // a Tuesday

    @Test fun budgetMessages() {
        val near = com.stackracks.app.notify.alertMessage(alert(com.stackracks.api.models.Alert.Kind.budget_near, "Dining", 8_250, 10_000, 82), today)!!
        assertEquals("Dining is at 82% of its budget", near.title)
        assertEquals("$82.50 of $100.00 spent this month.", near.body)
        val over = com.stackracks.app.notify.alertMessage(alert(com.stackracks.api.models.Alert.Kind.budget_reached, "Gas", 6_400, 5_000, 128), today)!!
        assertEquals("Gas is $14.00 over budget", over.title)
        val exact = com.stackracks.app.notify.alertMessage(alert(com.stackracks.api.models.Alert.Kind.budget_reached, "Gas", 5_000, 5_000, 100), today)!!
        assertEquals("Gas has used its whole budget", exact.title)
    }

    @Test fun billAndBankMessages() {
        val due = com.stackracks.app.notify.alertMessage(alert(com.stackracks.api.models.Alert.Kind.bill_due, "Netflix", 1_549, date = "2026-11-26"), today)!!
        assertEquals("Netflix ($15.49) is due Thursday", due.title)
        assertEquals("Netflix ($15.49) is due tomorrow", com.stackracks.app.notify.alertMessage(alert(com.stackracks.api.models.Alert.Kind.bill_due, "Netflix", 1_549, date = "2026-11-25"), today)!!.title)
        val late = com.stackracks.app.notify.alertMessage(alert(com.stackracks.api.models.Alert.Kind.bill_late, "Rent", 120_000, date = "2026-11-02"), today)!!
        assertEquals("Rent looks late", late.title)
        assertEquals("Expected Nov 2 ($1,200.00); no payment has shown up yet.", late.body)
        assertEquals("Chase needs you to log in again", com.stackracks.app.notify.alertMessage(alert(com.stackracks.api.models.Alert.Kind.bank_login, "Chase", 0), today)!!.title)
        assertEquals(null, com.stackracks.app.notify.alertMessage(alert(com.stackracks.api.models.Alert.Kind.unknown_default_open_api, "?", 0), today))
    }

    @Test fun syncMessagesOpenTransactions() {
        val k = com.stackracks.api.models.Alert.Kind.sync_complete
        val many = com.stackracks.app.notify.alertMessage(alert(k, "", 0, count = 12), today)!!
        assertEquals("Your accounts synced", many.title)
        assertEquals("12 new transactions posted. Tap to see them.", many.body)
        assertEquals("1 new transaction posted. Tap to see it.", com.stackracks.app.notify.alertMessage(alert(k, "", 0, count = 1), today)!!.body)
        assertEquals("No new transactions.", com.stackracks.app.notify.alertMessage(alert(k, "", 0, count = 0), today)!!.body)
        assertEquals(com.stackracks.app.notify.NotifyType.Synced, com.stackracks.app.notify.typeOf(k))
        assertEquals(com.stackracks.app.notify.OpenTarget.Transactions, com.stackracks.app.notify.targetOf(com.stackracks.app.notify.NotifyType.Synced))
    }

    @Test fun monthlyReportTiming() {
        assertEquals("2026-10", com.stackracks.app.notify.reportMonth(java.time.LocalDate.of(2026, 11, 1)))
        assertEquals("2025-12", com.stackracks.app.notify.reportMonth(java.time.LocalDate.of(2026, 1, 1)))
        assertEquals("Your October report is ready", com.stackracks.app.notify.monthlyReportMessage("2026-10").title)
        fun t(y: Int, mo: Int, d: Int, h: Int, mi: Int) = java.time.LocalDateTime.of(y, mo, d, h, mi)
        assertEquals(t(2026, 12, 1, 9, 0), com.stackracks.app.notify.nextReportTime(t(2026, 11, 24, 15, 0)))
        assertEquals(t(2026, 11, 1, 9, 0), com.stackracks.app.notify.nextReportTime(t(2026, 11, 1, 8, 59)))
        assertEquals(t(2026, 12, 1, 9, 0), com.stackracks.app.notify.nextReportTime(t(2026, 11, 1, 9, 0)))
        assertEquals(t(2027, 1, 1, 9, 0), com.stackracks.app.notify.nextReportTime(t(2026, 12, 31, 23, 0)))
    }

    @Test fun onlyNewSwitchedOnAlerts() {
        val list = listOf(
            alert(com.stackracks.api.models.Alert.Kind.budget_near, "Dining", 1, 2, 50, key = "a"),
            alert(com.stackracks.api.models.Alert.Kind.bill_due, "Netflix", 1, date = "2026-11-25", key = "b"),
            alert(com.stackracks.api.models.Alert.Kind.bank_login, "Chase", 0, key = "c"),
            alert(com.stackracks.api.models.Alert.Kind.unknown_default_open_api, "?", 0, key = "d"),
        )
        val on = setOf(com.stackracks.app.notify.NotifyType.Budget, com.stackracks.app.notify.NotifyType.Banks)
        assertEquals(listOf("c"), com.stackracks.app.notify.newAlerts(list, setOf("a"), on).map { it.key })
    }

    @Test fun shownKeysExpire() {
        val day = today.toEpochDay()
        val stored = setOf("${day - 70}|old", "${day - 10}|recent")
        val updated = com.stackracks.app.notify.updateShown(stored, listOf("new"), today)
        assertEquals(setOf("${day - 10}|recent", "$day|new"), updated)
        assertEquals(setOf("recent", "new"), com.stackracks.app.notify.shownKeys(updated))
    }
}
