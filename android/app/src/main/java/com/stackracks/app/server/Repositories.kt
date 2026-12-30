package com.stackracks.app.server

import com.stackracks.api.apis.AccountsApi
import com.stackracks.api.apis.AuthApi
import com.stackracks.api.apis.BudgetsApi
import com.stackracks.api.apis.GoalsApi
import com.stackracks.api.apis.RecurringApi
import com.stackracks.api.apis.ReportsApi
import com.stackracks.api.apis.SettingsApi
import com.stackracks.api.apis.TransactionsApi
import com.stackracks.api.models.Account
import com.stackracks.api.models.CashEntry
import com.stackracks.api.models.CashEntryCreate
import com.stackracks.api.models.Category
import com.stackracks.api.models.Goals
import com.stackracks.api.models.LoginRequest
import com.stackracks.api.models.MonthBudget
import com.stackracks.api.models.MonthlyReport
import com.stackracks.api.models.PaybackTargetListTargetsInner
import com.stackracks.api.models.Recurring
import com.stackracks.api.models.Settings
import com.stackracks.api.models.Tag
import com.stackracks.api.models.Transaction
import com.stackracks.app.money.monthRange
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.serialization.json.JsonObject

interface AuthRepository {
    /** Signs in to [serverUrl] (already checked) and stores the session. */
    suspend fun login(serverUrl: String, password: String)

    /** Revokes the session on the server when it can, and always forgets it here. */
    suspend fun logout()

    /** Revokes every session on every device (throws if the server can't be reached), then forgets it here. */
    suspend fun logoutAll()
}

@Singleton
class ApiAuthRepository @Inject constructor(
    private val api: AuthApi,
    private val session: SessionStore,
) : AuthRepository {
    override suspend fun login(serverUrl: String, password: String) {
        session.useServer(serverUrl)
        val res = apiCall { api.login(LoginRequest(password)) }
        session.signIn(serverUrl, res.token, res.expiresAt)
    }

    override suspend fun logoutAll() {
        apiCall { api.logoutAll() }
        session.signOut()
    }

    override suspend fun logout() {
        try {
            apiCall { api.logout() }
        } catch (_: Exception) {
            // Signed out here either way; an unreachable server just keeps the token until it expires.
        } finally {
            session.signOut()
        }
    }
}

/** Everything the screens read and change. The server does the math (CLAUDE.md rule 6). */
interface FinanceRepository {
    suspend fun settings(): Settings
    suspend fun accounts(): List<Account>
    suspend fun monthBudget(month: String): MonthBudget
    suspend fun goals(): Goals
    suspend fun monthlyReport(month: String, months: Int = 6): MonthlyReport
    suspend fun recurring(month: String): Recurring
    suspend fun monthTransactions(month: String): List<Transaction>
    suspend fun categories(): List<Category>
    suspend fun tags(): List<Tag>
    suspend fun updateTransaction(id: Long, body: JsonObject): Transaction

    /** The purchases the money received in transaction [id] can pay back, newest first. */
    suspend fun paybackTargets(id: Long): List<PaybackTargetListTargetsInner>

    /** POST /transactions/bulk; returns how many changed. */
    suspend fun bulkUpdate(body: JsonObject): Int

    /** A withdrawal's cash lines, in the order they fill it. */
    suspend fun withdrawalCash(id: Long): List<CashEntry>
    suspend fun createCashLine(withdrawalId: Long, body: CashEntryCreate): CashEntry
    suspend fun updateCashEntry(id: Long, body: JsonObject): CashEntry
    suspend fun deleteCashEntry(id: Long)
}

@Singleton
class ApiFinanceRepository @Inject constructor(
    private val accountsApi: AccountsApi,
    private val budgetsApi: BudgetsApi,
    private val goalsApi: GoalsApi,
    private val recurringApi: RecurringApi,
    private val reportsApi: ReportsApi,
    private val settingsApi: SettingsApi,
    private val transactionsApi: TransactionsApi,
    private val editApi: TransactionEditApi,
    private val manualApi: ManualApi,
) : FinanceRepository {
    override suspend fun settings() = apiCall { settingsApi.getSettings() }
    override suspend fun accounts() = apiCall { accountsApi.listAccounts() }.accounts
    override suspend fun monthBudget(month: String) = apiCall { budgetsApi.getMonthBudget(month) }
    override suspend fun goals() = apiCall { goalsApi.getGoals() }
    override suspend fun monthlyReport(month: String, months: Int) = apiCall { reportsApi.getMonthlyReport(month, months = months) }
    override suspend fun recurring(month: String) = apiCall { recurringApi.getRecurring(month) }
    override suspend fun categories() = apiCall { transactionsApi.listCategories() }.categories
    override suspend fun tags() = apiCall { transactionsApi.listTags() }.tags

    /** Every page of the month, like the web app's Transactions page. */
    override suspend fun monthTransactions(month: String): List<Transaction> {
        val (from, to) = monthRange(month)
        val all = mutableListOf<Transaction>()
        var cursor: String? = null
        do {
            val page = apiCall {
                transactionsApi.listTransactions(from = from, to = to, limit = 500, cursor = cursor)
            }
            all += page.transactions
            cursor = page.nextCursor
        } while (cursor != null)
        return all
    }

    override suspend fun updateTransaction(id: Long, body: JsonObject) =
        apiCall { editApi.updateTransaction(id, body) }

    override suspend fun paybackTargets(id: Long) = apiCall { transactionsApi.listPaybackTargets(id) }.targets

    override suspend fun bulkUpdate(body: JsonObject): Int = apiCall { editApi.bulkUpdate(body) }.updated

    override suspend fun withdrawalCash(id: Long) = apiCall { transactionsApi.listWithdrawalCash(id) }.cashEntries
    override suspend fun createCashLine(withdrawalId: Long, body: CashEntryCreate) =
        apiCall { transactionsApi.createCashLine(withdrawalId, body) }
    override suspend fun updateCashEntry(id: Long, body: JsonObject) = apiCall { manualApi.updateCashEntry(id, body) }
    override suspend fun deleteCashEntry(id: Long) {
        apiCall { transactionsApi.deleteCashEntry(id) }
    }
}
