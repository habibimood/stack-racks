package com.stackracks.app

import com.stackracks.api.models.Account
import com.stackracks.api.models.AccountType
import com.stackracks.api.models.CashEntry
import com.stackracks.api.models.CashEntryCreate
import com.stackracks.api.models.Category
import com.stackracks.api.models.Goals
import com.stackracks.api.models.MonthBudget
import com.stackracks.api.models.MonthlyReport
import com.stackracks.api.models.PaybackTargetListTargetsInner
import com.stackracks.api.models.Recurring
import com.stackracks.api.models.Settings
import com.stackracks.api.models.Tag
import com.stackracks.api.models.Transaction
import com.stackracks.app.server.ApiException
import com.stackracks.app.server.AuthRepository
import com.stackracks.app.server.FinanceRepository
import com.stackracks.app.ui.Load
import com.stackracks.app.ui.dashboard.DashboardViewModel
import com.stackracks.app.ui.login.LoginViewModel
import com.stackracks.app.ui.transactions.CategoryFilter
import com.stackracks.app.ui.transactions.PaybackMode
import com.stackracks.app.ui.transactions.TransactionsViewModel
import java.io.IOException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

private class FakeAuth : AuthRepository {
    var result: Result<Unit> = Result.success(Unit)
    val calls = mutableListOf<Pair<String, String>>()
    var gate: CompletableDeferred<Unit>? = null
    override suspend fun login(serverUrl: String, password: String) {
        calls += serverUrl to password
        gate?.await()
        result.getOrThrow()
    }
    override suspend fun logout() = Unit
    var logoutAllError: Exception? = null
    var loggedOutAll = false
    override suspend fun logoutAll() {
        logoutAllError?.let { throw it }
        loggedOutAll = true
    }
}

private open class FakeFinance : FinanceRepository {
    val month = mutableListOf<Transaction>()
    val updates = mutableListOf<Pair<Long, JsonObject>>()
    var updateError: Exception? = null
    var monthLoads = 0
    override suspend fun settings(): Settings = settings("Sam")
    override suspend fun accounts(): List<Account> = listOf(account(1, "Checking", AccountType.checking))
    override suspend fun monthBudget(month: String): MonthBudget = throw IOException("offline")
    override suspend fun goals(): Goals = throw ApiException(500, "The server had a problem. Try again.")
    override suspend fun monthlyReport(month: String, months: Int): MonthlyReport = throw IOException("offline")
    override suspend fun recurring(month: String): Recurring = throw IOException("offline")
    override suspend fun monthTransactions(month: String): List<Transaction> {
        monthLoads++
        return this.month.toList()
    }
    override suspend fun categories(): List<Category> = listOf(category(8, "Food"), category(9, "Travel"))
    override suspend fun tags(): List<Tag> = listOf(tag(2, "Vegas"))
    override suspend fun updateTransaction(id: Long, body: JsonObject): Transaction {
        updateError?.let { throw it }
        updates += id to body
        val t = month.first { it.id == id }
        return t.copy(notes = (body["notes"] as? JsonPrimitive)?.content)
    }
    val targets = mutableListOf<PaybackTargetListTargetsInner>()
    var targetLoads = 0
    override suspend fun paybackTargets(id: Long): List<PaybackTargetListTargetsInner> {
        targetLoads++
        return targets.toList()
    }
    val cash = mutableMapOf<Long, MutableList<CashEntry>>()
    val cashCalls = mutableListOf<String>()
    var cashError: Exception? = null
    override suspend fun withdrawalCash(id: Long): List<CashEntry> = cash[id].orEmpty().toList()
    override suspend fun createCashLine(withdrawalId: Long, body: CashEntryCreate): CashEntry {
        cashError?.let { throw it }
        cashCalls += "create $withdrawalId ${body.amountCents} ${body.description} ${body.categoryId} ${body.date}"
        val e = cashEntry(100 + cashCalls.size.toLong(), body.amountCents, body.description, date = body.date, withdrawalId = withdrawalId)
        cash.getOrPut(withdrawalId) { mutableListOf() } += e
        return e
    }
    override suspend fun updateCashEntry(id: Long, body: JsonObject): CashEntry {
        cashCalls += "update $id $body"
        return cash.values.flatten().first { it.id == id }
    }
    override suspend fun deleteCashEntry(id: Long) {
        cashCalls += "delete $id"
        cash.values.forEach { list -> list.removeAll { it.id == id } }
    }
    val bulks = mutableListOf<JsonObject>()
    override suspend fun bulkUpdate(body: JsonObject): Int {
        bulks += body
        return 1
    }
}

class LoginViewModelTest {
    @get:Rule val main = MainDispatcherRule()
    @get:Rule val tmp = TemporaryFolder()

    private val vault = FakeVault(saved = true)
    private val pending = com.stackracks.app.server.PendingEnrollment()

    private fun vm(auth: FakeAuth) = runBlocking {
        LoginViewModel(auth, sessionStore(tmp.root), vault, pending).apply { minSpinnerMillis = 0 }
    }

    @Test fun aTypedLoginReplacesTheSavedPasswordAndOffersFingerprint() {
        val v = vm(FakeAuth())
        v.onPasswordChange("typed-pw")
        v.submit()
        assertNull(vault.stored)
        assertEquals("typed-pw", pending.password.value)
    }

    @Test fun noOfferWithoutAScreenLock() {
        vault.canUse = false
        val v = vm(FakeAuth())
        v.onPasswordChange("typed-pw")
        v.submit()
        assertNull(pending.password.value)
    }

    @Test fun startsWithTheDebugServerAndNeedsAPassword() {
        val v = vm(FakeAuth())
        assertEquals("http://127.0.0.1:8080", v.state.value.serverUrl)
        assertFalse(v.state.value.canSubmit)
        v.onPasswordChange("pw")
        assertTrue(v.state.value.canSubmit)
    }

    @Test fun badAddressNeverCallsTheServer() {
        val auth = FakeAuth()
        val v = vm(auth)
        v.allowLocalHttp = false
        v.onPasswordChange("pw")
        v.submit()
        assertEquals("Use an https:// address.", v.state.value.serverError)
        assertTrue(auth.calls.isEmpty())
    }

    @Test fun wrongPassword() {
        val auth = FakeAuth().apply { result = Result.failure(ApiException(401, "Wrong password or something")) }
        val v = vm(auth)
        v.onServerUrlChange("finance.example.ts.net/")
        v.onPasswordChange("pw")
        v.submit()
        assertEquals(listOf("https://finance.example.ts.net" to "pw"), auth.calls)
        assertEquals("Error: Incorrect password", v.state.value.error)
        assertFalse(v.state.value.submitting)
    }

    @Test fun unreachableServer() {
        val v = vm(FakeAuth().apply { result = Result.failure(IOException("refused")) })
        v.onPasswordChange("pw")
        v.submit()
        assertEquals("Error: Server is either turned off or unreachable", v.state.value.error)
    }

    @Test fun successClearsThePassword() {
        val auth = FakeAuth().apply { gate = CompletableDeferred() }
        val v = vm(auth)
        v.onPasswordChange("pw")
        v.submit()
        assertTrue(v.state.value.submitting)
        v.submit() // ignored while submitting
        auth.gate!!.complete(Unit)
        assertEquals(1, auth.calls.size)
        assertEquals("", v.state.value.password)
        assertNull(v.state.value.error)
    }
}

class DashboardViewModelTest {
    @get:Rule val main = MainDispatcherRule()

    @Test fun eachCardLoadsOnItsOwn() {
        val v = DashboardViewModel(FakeFinance(), FakeSettings())
        val s = v.state.value
        assertEquals("Sam", (s.settings as Load.Ready).value.displayName)
        assertEquals(1, (s.accounts as Load.Ready).value.size)
        assertTrue(s.budget is Load.Failed)
        assertFalse(s.refreshing)
    }

    @Test fun greetingFollowsANameSavedOnProfile() {
        val settings = FakeSettings()
        val v = DashboardViewModel(FakeFinance(), settings)
        runBlocking { settings.update(com.stackracks.api.models.SettingsUpdate(displayName = "Alex")) }
        assertEquals("Alex", (v.state.value.settings as Load.Ready).value.displayName)
    }
}

class TransactionsViewModelTest {
    @get:Rule val main = MainDispatcherRule()

    private val food = category(8, "Food")
    private fun repo() = FakeFinance().apply {
        month += txn(1, date = "2026-11-02", merchantName = "Cafe", category = food)
        month += txn(2, date = "2026-11-09", merchantName = "Airline")
    }

    @Test fun filtersNewestFirst() {
        val v = TransactionsViewModel(repo())
        assertEquals(listOf(2L, 1L), v.state.value.shown.map { it.id })
        v.onFilterChange(CategoryFilter.Only(8))
        assertEquals(listOf(1L), v.state.value.shown.map { it.id })
        v.onFilterChange(CategoryFilter.All)
        v.onQueryChange("air")
        assertEquals(listOf(2L), v.state.value.shown.map { it.id })
        assertEquals(listOf("Food", "Travel"), v.state.value.pickable.map { it.name })
        assertEquals("Checking ••0000", v.state.value.accountNames[1])
    }

    @Test fun savesOnlyWhatChangedAndUpdatesTheRow() {
        val r = repo()
        val v = TransactionsViewModel(r)
        v.startEdit(r.month[0])
        v.updateDraft { it.copy(notes = "lunch") }
        v.saveEdit()
        assertEquals(listOf(1L to buildJsonObject { put("notes", JsonPrimitive("lunch")) }), r.updates)
        assertNull(v.state.value.editing)
        assertEquals("lunch", (v.state.value.transactions as Load.Ready).value.first { it.id == 1L }.notes)
        assertEquals(1, r.monthLoads) // no reload needed for a note
    }

    @Test fun aPaybackLoadsPurchasesAndSavesThePick() {
        val r = repo()
        val hotel = txn(5, amountCents = -90_000, merchantName = "Hilton")
        r.targets += PaybackTargetListTargetsInner(transaction = hotel, remainingCents = 60_000)
        r.month += zelleIn(3, 30_000)
        val v = TransactionsViewModel(r)

        // Spending offers no payback, so nothing is loaded for it.
        v.startEdit(r.month[0])
        assertNull(v.state.value.editing?.paybackTargets)
        assertEquals(0, r.targetLoads)
        v.cancelEdit()

        v.startEdit(r.month.first { it.id == 3L })
        assertEquals(listOf(5L), (v.state.value.editing?.paybackTargets as Load.Ready).value.map { it.transaction.id })
        v.updateDraft { it.copy(payback = PaybackMode.Purchase) }
        v.saveEdit()
        assertTrue(r.updates.isEmpty()) // no purchase picked yet: the form stays open
        v.updateDraft { it.copy(paybackFor = 5) }
        v.saveEdit()
        assertEquals(listOf(3L to buildJsonObject { put("payback_for_id", JsonPrimitive(5L)) }), r.updates)
        assertEquals(2, r.monthLoads) // other rows change: reloaded
    }

    @Test fun aWithdrawalLoadsAndAddsCashSpending() {
        val r = repo()
        val w = atm(7, 20_000, cashLines = 6_000)
        r.month += w
        r.cash[7] = mutableListOf(cashEntry(9, 6_000, "Taxi", withdrawalId = 7, category = food))
        val v = TransactionsViewModel(r)

        // Other transactions take no cash lines.
        v.startEdit(r.month[0])
        assertNull(v.state.value.editing?.cashLines)
        v.cancelEdit()

        v.startEdit(w)
        assertEquals(listOf(9L), (v.state.value.editing?.cashLines as Load.Ready).value.map { it.id })
        v.cash.startCashLine(null)
        assertEquals("2026-11-10", v.state.value.editing?.cashEdit?.draft?.date) // the withdrawal's date
        v.cash.updateCashLine { it.copy(amount = "140.01", description = " Street food ", categoryId = 8) }
        v.cash.saveCashLine()
        assertTrue(r.cashCalls.isEmpty()) // more than the $140 left
        v.cash.updateCashLine { it.copy(amount = "80") }
        v.cash.saveCashLine()
        assertEquals(listOf("create 7 8000 Street food 8 2026-11-10"), r.cashCalls)
        val e = v.state.value.editing!!
        assertNull(e.cashEdit)
        assertEquals(2, (e.cashLines as Load.Ready).value.size)
        assertEquals(2, r.monthLoads) // reports and rows can change: reloaded

        v.cash.deleteCashLine(e.cashLines.let { (it as Load.Ready).value.first() })
        assertEquals("delete 9", r.cashCalls.last())
        assertEquals(1, (v.state.value.editing?.cashLines as Load.Ready).value.size)
    }

    @Test fun aFailedCashLineKeepsItsFormOpen() {
        val r = repo().apply {
            month += atm(7, 20_000)
            cashError = ApiException(400, "That's more than the withdrawal.")
        }
        val v = TransactionsViewModel(r)
        v.startEdit(r.month.first { it.id == 7L })
        v.cash.startCashLine(null)
        v.cash.updateCashLine { it.copy(amount = "50", description = "Tip", categoryId = 8) }
        v.cash.saveCashLine()
        val c = v.state.value.editing?.cashEdit
        assertEquals("That's more than the withdrawal.", c?.error)
        assertFalse(c!!.saving)
    }

    @Test fun aTagPaybackNeedsATag() {
        val r = repo().apply { month += zelleIn(3, 30_000) }
        val v = TransactionsViewModel(r)
        v.startEdit(r.month.first { it.id == 3L })
        v.updateDraft { it.copy(payback = PaybackMode.Tag) }
        v.saveEdit()
        assertTrue(r.updates.isEmpty())
        assertTrue(v.state.value.editing!!.draft.paybackBlocked)
        v.updateDraft { it.copy(tag = "Trip") }
        v.saveEdit()
        assertEquals(listOf(3L to buildJsonObject {
            put("tag_name", JsonPrimitive("Trip"))
            put("payback_tag", JsonPrimitive(true))
        }), r.updates)
    }

    @Test fun unchangedFormJustCloses() {
        val r = repo()
        val v = TransactionsViewModel(r)
        v.startEdit(r.month[0])
        v.saveEdit()
        assertTrue(r.updates.isEmpty())
        assertNull(v.state.value.editing)
    }

    @Test fun aFailedSaveKeepsTheFormOpenWithTheMessage() {
        val r = repo().apply { updateError = ApiException(400, "Notes are too long.") }
        val v = TransactionsViewModel(r)
        v.startEdit(r.month[0])
        v.updateDraft { it.copy(notes = "x") }
        v.saveEdit()
        val edit = v.state.value.editing!!
        assertEquals("Notes are too long.", edit.error)
        assertFalse(edit.saving)
    }

    @Test fun tagFilterAndSort() {
        val r = repo().apply { month += txn(3, amountCents = -9_000, date = "2026-11-05", tag = com.stackracks.api.models.TagRef(2, "Vegas")) }
        val v = TransactionsViewModel(r)
        v.onTagFilterChange(com.stackracks.app.ui.transactions.TagFilter.Only(2))
        assertEquals(listOf(3L), v.state.value.shown.map { it.id })
        v.onTagFilterChange(com.stackracks.app.ui.transactions.TagFilter.None)
        v.onSortChange(com.stackracks.app.ui.transactions.TransactionSort.Oldest)
        assertEquals(listOf(1L, 2L), v.state.value.shown.map { it.id })
        assertEquals(2, v.state.value.activeFilters)
        v.clearFilters()
        assertEquals(0, v.state.value.activeFilters)
        v.onSortChange(com.stackracks.app.ui.transactions.TransactionSort.CostDesc)
        assertEquals(3L, v.state.value.shown.first().id)
    }

    @Test fun bulkHideIsConfirmedThenSentAndReloads() {
        val r = repo()
        val v = TransactionsViewModel(r)
        v.togglePick(r.month[0])
        v.togglePick(r.month[1])
        assertEquals(2, v.state.value.selected.size)
        v.startBulk(com.stackracks.app.ui.transactions.BulkAction.Hide)
        assertTrue(r.bulks.isEmpty()) // nothing sent before confirming
        v.confirmBulk()
        assertEquals(
            buildJsonObject {
                put("transaction_ids", kotlinx.serialization.json.JsonArray(listOf(JsonPrimitive(2L), JsonPrimitive(1L))))
                put("hidden", JsonPrimitive(true))
            },
            r.bulks.single(),
        )
        assertNull(v.state.value.bulk)
        assertTrue(v.state.value.picked.isEmpty())
        assertEquals(2, r.monthLoads)
    }

    @Test fun bulkTagRemovalSendsAnExplicitNull() {
        val r = repo()
        val v = TransactionsViewModel(r)
        v.togglePick(r.month[0])
        v.startBulk(com.stackracks.app.ui.transactions.BulkAction.Tag)
        v.confirmBulk()
        assertEquals(kotlinx.serialization.json.JsonNull, r.bulks.single()["tag_id"])
    }

    @Test fun aRuleReloadsTheMonth() {
        val r = repo()
        val v = TransactionsViewModel(r)
        v.startEdit(r.month[1])
        v.updateDraft { it.copy(categoryId = 9, createRule = true) }
        v.saveEdit()
        assertEquals(2, r.monthLoads)
    }

    @Test fun cantGoPastThisMonth() {
        val v = TransactionsViewModel(repo())
        val now = v.state.value.month
        v.nextMonth()
        assertEquals(now, v.state.value.month)
        v.previousMonth()
        assertTrue(v.state.value.month < now)
    }
}

private class FakeReports : com.stackracks.app.server.ReportsRepository {
    val calls = mutableListOf<String>()
    override suspend fun categoryTransactions(month: String, flow: String, categoryId: Long?) =
        com.stackracks.api.models.MonthlyCategoryTransactions(month, com.stackracks.api.models.MonthlyCategoryTransactions.Flow.spending, 1_000, listOf(txn(1))).also {
            calls += "category $month $flow $categoryId"
        }
    override suspend fun tagReport(tagId: Long, accountIds: List<Long>?, includeCash: Boolean): com.stackracks.api.models.TagReport {
        calls += "tag $tagId $accountIds $includeCash"
        return com.stackracks.api.models.TagReport(tag(tagId, "Vegas"), includeCash, 1_000, 0, 1_000, emptyList(), emptyList(), emptyList())
    }
    override suspend fun createCashEntry(tagId: Long, body: com.stackracks.api.models.CashEntryCreate): com.stackracks.api.models.CashEntry {
        calls += "cash ${body.amountCents} ${body.description}"
        return com.stackracks.api.models.CashEntry(1, tagId, body.date, body.amountCents, body.description, body.notes, "", "")
    }
    override suspend fun updateCashEntry(id: Long, body: JsonObject) = throw IOException("offline")
    override suspend fun deleteCashEntry(id: Long) {
        calls += "delete $id"
    }
}

class ReportsViewModelTest {
    @get:Rule val main = MainDispatcherRule()

    @Test fun categoryDrillDownAndDefaultChart() {
        val reports = FakeReports()
        val settings = FakeSettings()
        val v = com.stackracks.app.ui.reports.ReportsViewModel(FakeFinance(), reports, settings)
        assertEquals(com.stackracks.api.models.ReportView.pie, v.state.value.view)
        v.openCategory(com.stackracks.app.ui.dashboard.Slice("uncategorized", "Uncategorized", null, null, 1_000, 1.0))
        assertEquals("category ${v.state.value.month} spending null", reports.calls.last())
        assertTrue(v.state.value.sheet!!.detail is Load.Ready)
        v.setView(com.stackracks.api.models.ReportView.treemap)
        v.saveViewAsDefault()
        assertEquals(com.stackracks.api.models.ReportView.treemap, settings.updates.single().reportView)
        assertEquals(com.stackracks.api.models.ReportView.treemap, v.state.value.savedView)
    }

    @Test fun tagReportKeepsOneAccountAndAddsCash() {
        val reports = FakeReports()
        val v = com.stackracks.app.ui.reports.ReportsViewModel(FakeFinance(), reports, FakeSettings())
        v.setMode(com.stackracks.app.ui.reports.ReportMode.Tags)
        assertEquals("tag 2 null true", reports.calls.last())
        v.toggleAccount(1) // the only account: stays in
        assertTrue(v.state.value.excluded.isEmpty())
        v.toggleCash()
        assertEquals("tag 2 null false", reports.calls.last())
        v.toggleCash()
        v.startCash(null)
        v.updateCash { it.copy(amount = "12.50", description = "Taxi") }
        v.saveCash()
        assertTrue(reports.calls.contains("cash 1250 Taxi"))
        assertNull(v.state.value.cashEdit)
    }
}

private class FakeGoals : com.stackracks.app.server.GoalsRepository {
    var list = listOf(
        com.stackracks.api.models.Goal(1, "Fund", 100_000, null, 1, null, 50_000, 50_000, null, null, null),
        com.stackracks.api.models.Goal(2, "Trip", 50_000, null, 2, null, 0, 50_000, null, null, null),
    )
    val calls = mutableListOf<String>()
    fun summary() = com.stackracks.api.models.Goals(
        "2026-11", 50_000, emptyList(), list, emptyList(),
        com.stackracks.api.models.SavingsFlow("2026-11", 0, 0, 0, 0), emptyList(), 0, 0,
    )
    override suspend fun goals() = summary()
    override suspend fun create(input: com.stackracks.api.models.GoalInput) = summary().also { calls += "create ${input.name} ${input.targetCents}" }
    override suspend fun update(id: Long, input: com.stackracks.api.models.GoalInput) = summary().also { calls += "update $id" }
    override suspend fun delete(id: Long) {
        calls += "delete $id"
    }
    override suspend fun reorder(ids: List<Long>): com.stackracks.api.models.Goals {
        calls += "reorder $ids"
        list = ids.map { id -> list.first { it.id == id } }
        return summary()
    }
}

class GoalsViewModelTest {
    @get:Rule val main = MainDispatcherRule()

    @Test fun formValidatesThenSaves() {
        val repo = FakeGoals()
        val v = com.stackracks.app.ui.goals.GoalsViewModel(repo)
        v.startForm(null)
        v.saveForm()
        assertEquals("Give the goal a name.", v.state.value.form!!.error)
        v.updateForm { it.copy(name = "Car", amount = "8000") }
        v.saveForm()
        assertEquals(listOf("create Car 800000"), repo.calls)
        assertNull(v.state.value.form)
    }

    @Test fun reorderAndDelete() {
        val repo = FakeGoals()
        val v = com.stackracks.app.ui.goals.GoalsViewModel(repo)
        v.move(1, -1)
        assertEquals("reorder [2, 1]", repo.calls.last())
        assertEquals(listOf(2L, 1L), (v.state.value.goals as Load.Ready).value.goals.map { it.id })
        v.askDelete(repo.list[0])
        v.confirmDelete()
        assertEquals("delete 2", repo.calls.last())
        assertNull(v.state.value.deleting)
    }
}

private class FakeBudgets : com.stackracks.app.server.BudgetRepository {
    val calls = mutableListOf<String>()
    var month = MonthBudget(
        month = "2026-11", alertPercent = 80,
        period = com.stackracks.api.models.MonthBudgetPeriod(com.stackracks.api.models.MonthBudgetPeriod.Status.current, 30, 10),
        topOver = emptyList(), categories = listOf(budgetLine(category(1, "Food"), 5_000, 10_000).copy(defaultCents = 10_000)),
        totals = com.stackracks.api.models.MonthBudgetTotals(10_000, 5_000, 5_000, 5_000, 0, 15_000),
    )
    override suspend fun month(month: String) = this.month
    override suspend fun history(month: String, months: Int) = emptyList<com.stackracks.api.models.BudgetHistoryMonthsInner>()
    override suspend fun setDefault(categoryId: Long, cents: Long, allMonths: Boolean) {
        calls += "default $categoryId $cents $allMonths"
    }
    override suspend fun setOverride(categoryId: Long, month: String, cents: Long) {
        calls += "override $categoryId $month $cents"
    }
    override suspend fun clearDefault(categoryId: Long) {
        calls += "clear default $categoryId"
    }
    override suspend fun clearOverride(categoryId: Long, month: String) {
        calls += "clear override $categoryId"
    }
    var makeBuilder: (com.stackracks.api.models.BudgetTemplate?, Long?) -> com.stackracks.api.models.BudgetBuilder = { _, _ -> throw IOException("offline") }
    val saves = mutableListOf<JsonObject>()
    override suspend fun builder(template: com.stackracks.api.models.BudgetTemplate?, incomeCents: Long?): com.stackracks.api.models.BudgetBuilder {
        calls += "builder ${template?.value} $incomeCents"
        return makeBuilder(template, incomeCents)
    }
    override suspend fun saveBuilder(body: JsonObject) {
        saves += body
    }
    override suspend fun recurring(month: String): Recurring = throw IOException("offline")
    override suspend fun dismissBill(id: String) {
        calls += "dismiss $id"
    }
    override suspend fun restoreBill(id: String) {
        calls += "restore $id"
    }
}

class BudgetViewModelTest {
    @get:Rule val main = MainDispatcherRule()

    private fun vm(b: FakeBudgets) = com.stackracks.app.ui.budget.BudgetViewModel(b, FakeFinance(), FakeGoals(), FakeReports())

    @Test fun budgetFormScopes() {
        val b = FakeBudgets()
        val v = vm(b)
        val row = b.month.categories[0]
        v.startEdit(row)
        assertEquals(com.stackracks.app.ui.budget.BudgetScope.FromNow, v.state.value.form!!.scope)
        v.updateForm { it.copy(amount = "abc") }
        v.saveForm()
        assertTrue(v.state.value.form!!.touched)
        assertTrue(b.calls.isEmpty())
        v.updateForm { it.copy(amount = "250", scope = com.stackracks.app.ui.budget.BudgetScope.ThisMonth) }
        v.saveForm()
        assertEquals("override 1 ${v.state.value.month} 25000", b.calls.last())
        v.startEdit(row)
        v.updateForm { it.copy(amount = "300", scope = com.stackracks.app.ui.budget.BudgetScope.AllMonths) }
        v.saveForm()
        assertEquals("default 1 30000 true", b.calls.last())
        v.startEdit(row)
        v.removeDefault()
        assertEquals("clear default 1", b.calls.last())
        assertNull(v.state.value.form)
    }
}

private class FakeCategories : com.stackracks.app.server.CategoryRepository {
    val calls = mutableListOf<String>()
    var list = listOf(category(1, "Rent"), category(2, "Fun"))
    override suspend fun categories() = list
    override suspend fun create(body: com.stackracks.api.models.CategoryCreate) = category(9, body.name).also { calls += "create ${body.name}" }
    override suspend fun update(id: Long, body: com.stackracks.api.models.CategoryUpdate): com.stackracks.api.models.Category {
        calls += "update $id ${body.name} ${body.budgetGroup?.value} ${body.color} ${body.icon}"
        return list.first { it.id == id }.let { it.copy(name = body.name ?: it.name) }
    }
    override suspend fun delete(id: Long) {
        calls += "delete $id"
    }
}

class BuilderViewModelTest {
    @get:Rule val main = MainDispatcherRule()

    private fun row(id: Long, group: com.stackracks.api.models.BudgetGroup, current: Long?, suggested: Long?) =
        com.stackracks.api.models.BudgetBuilderCategoriesInner(category(id, "Cat $id").copy(budgetGroup = group), current, 0, 0, 0, 3, suggested)

    private fun sample(template: com.stackracks.api.models.BudgetTemplate, current: Long?) = com.stackracks.api.models.BudgetBuilder(
        month = "2026-11", historyMonths = 6, template = template, savedTemplate = null, incomeCents = 500_000, targets = null,
        income = com.stackracks.api.models.BudgetBuilderIncome(null, 500_000, 500_000, 500_000, 0, emptyList()),
        categories = listOf(row(1, com.stackracks.api.models.BudgetGroup.needs, current, 250_000), row(2, com.stackracks.api.models.BudgetGroup.wants, 20_000, 150_000)),
    )

    @Test fun opensOnCurrentBudgetsAndOnlyATemplateReplacesThem() {
        val repo = FakeBudgets().apply { makeBuilder = { t, _ -> sample(t ?: com.stackracks.api.models.BudgetTemplate.none, 100_000) } }
        val v = com.stackracks.app.ui.budget.BuilderViewModel(repo, FakeCategories(), FakeGoals())
        assertTrue(v.state.value.editing)
        assertEquals("1000.00", v.state.value.amounts[1L])
        v.setTemplate(com.stackracks.api.models.BudgetTemplate._50_30_20)
        assertEquals("builder 50_30_20 500000", repo.calls.last())
        assertEquals("2500.00", v.state.value.amounts[1L])
        assertFalse(v.state.value.editing)
    }

    @Test fun savesOnlyChangesAndClearsWithNull() {
        val repo = FakeBudgets().apply { makeBuilder = { t, _ -> sample(t ?: com.stackracks.api.models.BudgetTemplate.none, 100_000) } }
        val v = com.stackracks.app.ui.budget.BuilderViewModel(repo, FakeCategories(), FakeGoals())
        v.setAmount(1, "")
        v.setAmount(2, "bad")
        assertTrue(v.state.value.blocked)
        v.save()
        assertTrue(repo.saves.isEmpty())
        v.setAmount(2, "200")
        v.save()
        val body = repo.saves.single()
        assertEquals("this_month", (body["applies_from"] as JsonPrimitive).content)
        assertEquals(
            kotlinx.serialization.json.JsonArray(listOf(buildJsonObject { put("category_id", JsonPrimitive(1L)); put("amount_cents", kotlinx.serialization.json.JsonNull) })),
            body["budgets"],
        )
        assertTrue(v.state.value.saved)
    }

    @Test fun movingACategoryRefetches() {
        val repo = FakeBudgets().apply { makeBuilder = { t, _ -> sample(t ?: com.stackracks.api.models.BudgetTemplate.none, null) } }
        val cats = FakeCategories()
        val v = com.stackracks.app.ui.budget.BuilderViewModel(repo, cats, FakeGoals())
        val before = repo.calls.size
        v.moveCategory(1, com.stackracks.api.models.BudgetGroup.wants)
        assertEquals("update 1 null wants null null", cats.calls.single())
        assertEquals(before + 1, repo.calls.size)
    }
}

class RecurringViewModelTest {
    @get:Rule val main = MainDispatcherRule()

    @Test fun monthsStayWithinAYearAndDismissReloads() {
        val repo = FakeBudgets()
        val v = com.stackracks.app.ui.budget.RecurringViewModel(repo)
        assertFalse(v.state.value.canPrevious)
        repeat(20) { v.nextMonth() }
        assertEquals(com.stackracks.app.money.shiftMonth(v.state.value.thisMonth, 12), v.state.value.month)
        v.toggle("a")
        v.setDismissed("a", true)
        assertEquals("dismiss a", repo.calls.last())
        assertTrue(v.state.value.ticked.isEmpty())
        v.setDismissed("a", false)
        assertEquals("restore a", repo.calls.last())
    }
}

class ProfileViewModelTest {
    @get:Rule val main = MainDispatcherRule()
    @get:Rule val tmp = TemporaryFolder()

    private fun prefs() = com.stackracks.app.server.AppPrefs(
        androidx.datastore.preferences.core.PreferenceDataStoreFactory.create { java.io.File(tmp.root, "prefs.preferences_pb") },
    )

    @Test fun savesNameAndAlertAndValidates() {
        val settings = FakeSettings()
        val v = com.stackracks.app.ui.settings.ProfileViewModel(settings, prefs(), FakeVault())
        assertEquals("Sam", v.state.value.nameText)
        v.setName("  Alex ")
        v.saveName()
        assertEquals("Alex", settings.updates.last().displayName)
        assertEquals("Alex", v.state.value.settings!!.displayName)
        v.setAlert("100")
        assertNull(v.state.value.alertValue)
        v.saveAlert()
        assertEquals(1, settings.updates.size)
        v.setAlert("75")
        v.saveAlert()
        assertEquals(75, settings.updates.last().budgetAlertPercent)
        v.setReportView(com.stackracks.api.models.ReportView.treemap)
        assertEquals(com.stackracks.api.models.ReportView.treemap, settings.updates.last().reportView)
    }
}

private class FakeAccounts : com.stackracks.app.server.AccountsRepository {
    val calls = mutableListOf<String>()
    var itemsError: Exception? = null
    var sessionStatus = com.stackracks.api.models.LinkSession.Status.pending
    val item = com.stackracks.api.models.PlaidItem(4, null, "Test Bank", com.stackracks.api.models.PlaidItem.Status.ok, null, null, "", 2)
    fun session(status: com.stackracks.api.models.LinkSession.Status) = com.stackracks.api.models.LinkSession(
        7, com.stackracks.api.models.LinkSession.Mode.add, status, java.net.URI("https://example.com/link"), "2026-11-26T12:00:00Z", null, null,
    )
    override suspend fun accounts() = listOf(account(1, "Checking", AccountType.checking))
    override suspend fun setColor(id: Long, color: String) = account(id, "Checking", AccountType.checking).copy(color = color).also { calls += "color $id $color" }
    override suspend fun items(): List<com.stackracks.api.models.PlaidItem> {
        itemsError?.let { throw it }
        return listOf(item)
    }
    override suspend fun startLink(itemId: Long?) = session(com.stackracks.api.models.LinkSession.Status.pending).also { calls += "start $itemId" }
    override suspend fun completeLink(sessionId: Long) = session(sessionStatus).also { calls += "complete $sessionId" }
    override suspend fun sync(itemId: Long) = com.stackracks.api.models.SyncResult(3, 0, 0, 0, item).also { calls += "sync $itemId" }
    override suspend fun unlink(itemId: Long) {
        calls += "unlink $itemId"
    }
}

class AccountsViewModelTest {
    @get:Rule val main = MainDispatcherRule()

    @Test fun plaidNotConfiguredIsNotAnError() {
        val repo = FakeAccounts().apply { itemsError = ApiException(503, "Plaid isn't configured.", "plaid_not_configured") }
        val v = com.stackracks.app.ui.settings.AccountsViewModel(repo)
        assertTrue(v.state.value.plaidOff)
        assertTrue(v.state.value.items is Load.Ready)
    }

    @Test fun linkFlowStartsThenCompletes() {
        val repo = FakeAccounts()
        val v = com.stackracks.app.ui.settings.AccountsViewModel(repo).apply { pollMillis = Long.MAX_VALUE }
        v.startLinkFlow(null)
        v.continueLink()
        assertEquals("start null", repo.calls.last())
        assertEquals(com.stackracks.api.models.LinkSession.Status.pending, v.state.value.link!!.session!!.status)
        repo.sessionStatus = com.stackracks.api.models.LinkSession.Status.completed
        v.checkNow()
        assertEquals("complete 7", repo.calls.last())
        assertEquals(com.stackracks.api.models.LinkSession.Status.completed, v.state.value.link!!.session!!.status)
        v.closeLink()
        assertNull(v.state.value.link)
    }

    @Test fun syncColorAndUnlink() {
        val repo = FakeAccounts()
        val v = com.stackracks.app.ui.settings.AccountsViewModel(repo)
        v.sync(repo.item)
        assertEquals(3, v.state.value.syncs[4]!!.added)
        v.pickColor(account(1, "Checking", AccountType.checking))
        v.setColor("#EF4444")
        assertEquals("color 1 #ef4444", repo.calls.last())
        v.askUnlink(repo.item)
        v.confirmUnlink()
        assertEquals("unlink 4", repo.calls.last())
        assertNull(v.state.value.unlinking)
    }
}

class CategoriesViewModelTest {
    @get:Rule val main = MainDispatcherRule()

    @Test fun createEditAndQuickColor() {
        val repo = FakeCategories()
        val v = com.stackracks.app.ui.settings.CategoriesViewModel(repo)
        assertEquals(2, v.state.value.of(com.stackracks.api.models.CategoryKind.expense).size)
        v.startNew(com.stackracks.api.models.CategoryKind.expense)
        v.saveForm() // blank name: nothing sent
        assertTrue(repo.calls.isEmpty())
        v.updateForm { it.copy(name = " Coffee ") }
        v.saveForm()
        assertEquals("create Coffee", repo.calls.last())
        v.startEdit(repo.list[0])
        v.saveForm() // unchanged: just closes
        assertNull(v.state.value.form)
        assertEquals(1, repo.calls.size)
        v.startEdit(repo.list[0])
        v.updateForm { it.copy(name = "Housing") }
        v.saveForm()
        assertEquals("update 1 Housing null null null", repo.calls.last())
        v.pickColor(repo.list[1])
        v.setColor("#EF4444")
        assertEquals("update 2 null null #ef4444 null", repo.calls.last())
    }
}

private class FakeRules : com.stackracks.app.server.RulesRepository {
    val calls = mutableListOf<String>()
    var list = listOf(com.stackracks.api.models.Rule(3, "Coffee Shop", category(1, "Rent"), 4, "", ""))
    override suspend fun rules() = list
    override suspend fun setCategory(id: Long, categoryId: Long) = list.first().copy(category = category(categoryId, "Fun")).also { calls += "set $id $categoryId" }
    override suspend fun delete(id: Long) {
        calls += "delete $id"
        list = emptyList()
    }
}

class RulesViewModelTest {
    @get:Rule val main = MainDispatcherRule()

    @Test fun repointAndDelete() {
        val repo = FakeRules()
        val v = com.stackracks.app.ui.settings.RulesViewModel(repo, FakeCategories())
        val r = repo.list.first()
        v.setCategory(r, 1) // same category: nothing sent
        assertTrue(repo.calls.isEmpty())
        v.setCategory(r, 2)
        assertEquals("set 3 2", repo.calls.last())
        assertEquals(2L, (v.state.value.rules as Load.Ready).value.first().category.id)
        v.askDelete(r)
        v.confirmDelete()
        assertEquals("delete 3", repo.calls.last())
        assertTrue((v.state.value.rules as Load.Ready).value.isEmpty())
    }
}

private class FakeTags : com.stackracks.app.server.TagsRepository {
    val calls = mutableListOf<String>()
    var list = listOf(tag(2, "Vegas").copy(cashEntryCount = 2))
    override suspend fun tags() = list
    override suspend fun rename(id: Long, name: String) = list.first().copy(name = name).also { calls += "rename $id $name" }
    override suspend fun delete(id: Long) {
        calls += "delete $id"
    }
}

class TagsViewModelTest {
    @get:Rule val main = MainDispatcherRule()

    @Test fun renameCleansTheNameAndDeleteSaysWhatGoes() {
        val repo = FakeTags()
        val v = com.stackracks.app.ui.settings.TagsViewModel(repo)
        val t = repo.list.first()
        v.startRename(t)
        v.setName("  Las   Vegas ")
        v.saveRename()
        assertEquals("rename 2 Las Vegas", repo.calls.last())
        assertEquals(
            "It comes off 1 transaction; the transactions stay. Its 2 cash entries will be deleted. This can't be undone.",
            com.stackracks.app.ui.settings.tagDeleteMessage(t),
        )
        v.askDelete(t)
        v.confirmDelete()
        assertEquals("delete 2", repo.calls.last())
    }

    @Test fun aTagLinkOpensItsReport() {
        val link = com.stackracks.app.ui.reports.ReportLink()
        val v = com.stackracks.app.ui.reports.ReportsViewModel(FakeFinance(), FakeReports(), FakeSettings(), link)
        link.openTag(2)
        assertEquals(com.stackracks.app.ui.reports.ReportMode.Tags, v.state.value.mode)
        assertEquals(2L, v.state.value.tag!!.id)
        assertNull(link.tag.value)
    }
}

class AppGateTest {
    @get:Rule val main = MainDispatcherRule()
    @get:Rule val tmp = TemporaryFolder()

    private fun app(auth: FakeAuth, vault: FakeVault, store: com.stackracks.app.server.SessionStore, pending: com.stackracks.app.server.PendingEnrollment = com.stackracks.app.server.PendingEnrollment()) =
        com.stackracks.app.ui.AppViewModel(store, auth, FakeSettings(), vault, pending, com.stackracks.app.ui.reports.ReportLink())

    @Test fun unlockWithAValidSessionJustOpens() = runBlocking {
        val store = sessionStore(tmp.root).apply { signIn("http://127.0.0.1:8080", "tok", "2099-01-01T00:00:00Z") }
        val auth = FakeAuth()
        val v = app(auth, FakeVault(saved = true), store)
        assertTrue(v.gate.value.locked)
        v.unlock()
        assertFalse(v.gate.value.locked)
        assertTrue(auth.calls.isEmpty())
    }

    @Test fun unlockWithoutASessionLogsInWithTheSavedPassword() = runBlocking {
        val auth = FakeAuth()
        val v = app(auth, FakeVault(saved = true), sessionStore(tmp.root))
        v.unlock()
        assertEquals(listOf("http://127.0.0.1:8080" to "saved-pw"), auth.calls)
        assertFalse(v.gate.value.locked)
    }

    @Test fun aChangedPasswordDropsTheSavedOne() = runBlocking {
        val auth = FakeAuth().apply { result = Result.failure(ApiException(401, "Wrong password")) }
        val vault = FakeVault(saved = true)
        val v = app(auth, vault, sessionStore(tmp.root))
        v.unlock()
        assertNull(vault.stored)
        assertTrue(v.gate.value.usePassword)
        assertEquals("Your password changed. Log in with the new one.", v.gate.value.notice)
    }

    @Test fun cancelStaysOnTheUnlockScreenAndNewFingerprintsNeedThePassword() = runBlocking {
        val vault = FakeVault(saved = true).apply { next = com.stackracks.app.server.UnlockResult.Cancelled }
        val v = app(FakeAuth(), vault, sessionStore(tmp.root))
        v.unlock()
        assertTrue(v.gate.value.locked)
        assertFalse(v.gate.value.unlocking)
        vault.next = com.stackracks.app.server.UnlockResult.Invalidated
        v.unlock()
        assertTrue(v.gate.value.usePassword)
    }

    @Test fun logoutEverywhereNeedsTheServer() = runBlocking {
        val auth = FakeAuth().apply { logoutAllError = IOException("offline") }
        val vault = FakeVault(saved = true)
        val v = app(auth, vault, sessionStore(tmp.root))
        assertEquals("Can't reach the server. Check that it's running and your phone can reach it.", v.logoutEverywhere())
        assertEquals("saved-pw", vault.stored) // nothing changed here
        auth.logoutAllError = null
        assertNull(v.logoutEverywhere())
        assertTrue(auth.loggedOutAll)
        assertNull(vault.stored)
    }

    @Test fun offerSavesAndLogoutForgets() = runBlocking {
        val vault = FakeVault()
        val pending = com.stackracks.app.server.PendingEnrollment().apply { offer("typed-pw") }
        val v = app(FakeAuth(), vault, sessionStore(tmp.root), pending)
        assertTrue(v.offer.value)
        v.acceptOffer()
        assertEquals("typed-pw", vault.stored)
        assertNull(pending.password.value)
        v.logout()
        assertNull(vault.stored)
    }
}
