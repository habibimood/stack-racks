package com.stackracks.app

import com.stackracks.api.apis.AccountsApi
import com.stackracks.api.apis.AuthApi
import com.stackracks.api.apis.BudgetsApi
import com.stackracks.api.apis.GoalsApi
import com.stackracks.api.apis.RecurringApi
import com.stackracks.api.apis.ReportsApi
import com.stackracks.api.apis.SettingsApi
import com.stackracks.api.apis.TransactionsApi
import com.stackracks.app.server.ApiAuthRepository
import com.stackracks.app.server.ApiFinanceRepository
import com.stackracks.app.server.ApiJson
import com.stackracks.app.server.AuthInterceptor
import com.stackracks.app.server.ManualApi
import com.stackracks.app.server.ServerInterceptor
import com.stackracks.app.server.TransactionEditApi
import com.stackracks.app.money.currentMonth
import com.stackracks.app.money.shiftMonth
import java.io.File
import kotlinx.coroutines.runBlocking
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory

/**
 * Opt-in check that every response the app reads decodes into the generated models, against a
 * running backend with a PRACTICE database (never the real one):
 *
 *   $env:PF_CONTRACT_URL = "http://127.0.0.1:8081"
 *   $env:PF_CONTRACT_PASSWORD_FILE = "<file holding the practice password>"
 *   .\gradlew.bat :app:testDebugUnitTest --tests "*ContractTest*"
 *
 * Read-only: it logs in and loads; it changes nothing. Skipped when the variables aren't set.
 */
class ContractTest {
    @get:Rule val tmp = TemporaryFolder()

    @Test fun everyScreenDecodes() = runBlocking {
        val url = System.getenv("PF_CONTRACT_URL")
        val passwordFile = System.getenv("PF_CONTRACT_PASSWORD_FILE")
        assumeTrue("PF_CONTRACT_URL not set", !url.isNullOrBlank() && !passwordFile.isNullOrBlank())

        val store = sessionStore(tmp.root)
        val r = Retrofit.Builder()
            .baseUrl("http://127.0.0.1/")
            .client(OkHttpClient.Builder().addInterceptor(ServerInterceptor(store)).addInterceptor(AuthInterceptor(store)).build())
            .addConverterFactory(ApiJson.asConverterFactory("application/json".toMediaType()))
            .build()
        ApiAuthRepository(r.create(AuthApi::class.java), store)
            .login(url!!.trimEnd('/'), File(passwordFile!!).readText().trim())

        val repo = ApiFinanceRepository(
            r.create(AccountsApi::class.java), r.create(BudgetsApi::class.java), r.create(GoalsApi::class.java),
            r.create(RecurringApi::class.java), r.create(ReportsApi::class.java), r.create(SettingsApi::class.java),
            r.create(TransactionsApi::class.java), r.create(TransactionEditApi::class.java), r.create(ManualApi::class.java),
        )
        val month = currentMonth()
        // Counts only: no names or amounts in test output.
        println("settings ok: ${repo.settings().reportView}")
        println("accounts: ${repo.accounts().size}")
        println("categories: ${repo.categories().size}, tags: ${repo.tags().size}")
        println("budget categories: ${repo.monthBudget(month).categories.size}")
        println("goals: ${repo.goals().goals.size}")
        println("report slices: ${repo.monthlyReport(month).spendingByCategory.size}")
        println("bills: ${repo.recurring(month).bills.size}")
        for (m in listOf(month, shiftMonth(month, -1), shiftMonth(month, -2))) {
            println("transactions $m: ${repo.monthTransactions(m).size}")
        }
    }
}
