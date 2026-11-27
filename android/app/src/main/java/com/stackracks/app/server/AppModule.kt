package com.stackracks.app.server

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.preferencesDataStoreFile
import com.stackracks.api.apis.AccountsApi
import com.stackracks.api.apis.AlertsApi
import com.stackracks.api.apis.AuthApi
import com.stackracks.api.apis.BudgetsApi
import com.stackracks.api.apis.GoalsApi
import com.stackracks.api.apis.InsightsApi
import com.stackracks.api.apis.PlaidApi
import com.stackracks.api.apis.RecurringApi
import com.stackracks.api.apis.ReportsApi
import com.stackracks.api.apis.SettingsApi
import com.stackracks.api.apis.TransactionsApi
import dagger.Binds
import dagger.Module
import dagger.Provides
import dagger.hilt.InstallIn
import dagger.hilt.android.qualifiers.ApplicationContext
import dagger.hilt.components.SingletonComponent
import java.util.concurrent.TimeUnit
import javax.inject.Qualifier
import javax.inject.Singleton
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.serialization.json.JsonObject
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import retrofit2.Response
import retrofit2.Retrofit
import retrofit2.converter.kotlinx.serialization.asConverterFactory
import retrofit2.http.Body
import retrofit2.http.GET
import retrofit2.http.PATCH
import retrofit2.http.POST
import retrofit2.http.PUT
import retrofit2.http.Path
import retrofit2.http.Query

/** A scope that lives as long as the app, for work that must finish after a screen closes. */
@Qualifier
@Retention(AnnotationRetention.BINARY)
annotation class AppScope

/**
 * PATCH /transactions/{id} with a hand-built body. The generated model can't send an explicit
 * `null` (to clear a name or remove a tag): kotlinx.serialization drops nulls equal to defaults.
 */
interface TransactionEditApi {
    @PATCH("api/v1/transactions/{transactionId}")
    suspend fun updateTransaction(
        @Path("transactionId") transactionId: Long,
        @Body body: JsonObject,
    ): Response<com.stackracks.api.models.Transaction>

    @POST("api/v1/transactions/bulk")
    suspend fun bulkUpdate(@Body body: JsonObject): Response<com.stackracks.api.models.BulkUpdateResult>
}

/**
 * Calls the generated client can't make: the category filter here is a number or "none"
 * (generated as an empty class), and clearing a cash entry's notes needs an explicit null.
 */
interface ManualApi {
    @GET("api/v1/reports/monthly/transactions")
    suspend fun monthlyCategoryTransactions(
        @Query("month") month: String,
        @Query("flow") flow: String,
        @Query("category_id") categoryId: String,
    ): Response<com.stackracks.api.models.MonthlyCategoryTransactions>

    /** A budget of null clears it, so the body is built by hand. */
    @PUT("api/v1/budgets/builder")
    suspend fun saveBudgetBuilder(@Body body: JsonObject): Response<com.stackracks.api.models.BudgetBuilderSaved>

    @PATCH("api/v1/cash-entries/{cashEntryId}")
    suspend fun updateCashEntry(
        @Path("cashEntryId") cashEntryId: Long,
        @Body body: JsonObject,
    ): Response<com.stackracks.api.models.CashEntry>
}

@Module
@InstallIn(SingletonComponent::class)
object AppModule {
    @Provides
    @Singleton
    @AppScope
    fun appScope(): CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    @Provides
    @Singleton
    fun dataStore(@ApplicationContext context: Context): DataStore<Preferences> =
        PreferenceDataStoreFactory.create { context.preferencesDataStoreFile("session") }

    // No logging interceptor: requests carry the token and responses carry financial data
    // (CLAUDE.md rule 3).
    @Provides
    @Singleton
    fun okHttp(session: SessionStore): OkHttpClient = OkHttpClient.Builder()
        .addInterceptor(ServerInterceptor(session))
        .addInterceptor(AuthInterceptor(session))
        .connectTimeout(10, TimeUnit.SECONDS)
        .readTimeout(30, TimeUnit.SECONDS)
        .build()

    @Provides
    @Singleton
    fun retrofit(client: OkHttpClient): Retrofit = Retrofit.Builder()
        .baseUrl("http://127.0.0.1/") // replaced per request by ServerInterceptor
        .client(client)
        .addConverterFactory(ApiJson.asConverterFactory("application/json".toMediaType()))
        .build()

    @Provides fun authApi(r: Retrofit): AuthApi = r.create(AuthApi::class.java)
    @Provides fun accountsApi(r: Retrofit): AccountsApi = r.create(AccountsApi::class.java)
    @Provides fun budgetsApi(r: Retrofit): BudgetsApi = r.create(BudgetsApi::class.java)
    @Provides fun goalsApi(r: Retrofit): GoalsApi = r.create(GoalsApi::class.java)
    @Provides fun recurringApi(r: Retrofit): RecurringApi = r.create(RecurringApi::class.java)
    @Provides fun reportsApi(r: Retrofit): ReportsApi = r.create(ReportsApi::class.java)
    @Provides fun settingsApi(r: Retrofit): SettingsApi = r.create(SettingsApi::class.java)
    @Provides fun transactionsApi(r: Retrofit): TransactionsApi = r.create(TransactionsApi::class.java)
    @Provides fun transactionEditApi(r: Retrofit): TransactionEditApi = r.create(TransactionEditApi::class.java)
    @Provides fun manualApi(r: Retrofit): ManualApi = r.create(ManualApi::class.java)
    @Provides fun insightsApi(r: Retrofit): InsightsApi = r.create(InsightsApi::class.java)
    @Provides fun plaidApi(r: Retrofit): PlaidApi = r.create(PlaidApi::class.java)
    @Provides fun alertsApi(r: Retrofit): AlertsApi = r.create(AlertsApi::class.java)
}

@Module
@InstallIn(SingletonComponent::class)
abstract class BindingsModule {
    @Binds abstract fun tokenCipher(impl: KeystoreTokenCipher): TokenCipher
    @Binds abstract fun auth(impl: ApiAuthRepository): AuthRepository
    @Binds abstract fun finance(impl: ApiFinanceRepository): FinanceRepository
    @Binds abstract fun settings(impl: ApiSettingsRepository): SettingsRepository
    @Binds abstract fun reports(impl: ApiReportsRepository): ReportsRepository
    @Binds abstract fun goals(impl: ApiGoalsRepository): GoalsRepository
    @Binds abstract fun budgets(impl: ApiBudgetRepository): BudgetRepository
    @Binds abstract fun categories(impl: ApiCategoryRepository): CategoryRepository
    @Binds abstract fun accounts(impl: ApiAccountsRepository): AccountsRepository
    @Binds abstract fun rules(impl: ApiRulesRepository): RulesRepository
    @Binds abstract fun tags(impl: ApiTagsRepository): TagsRepository
    @Binds abstract fun vault(impl: KeystorePasswordVault): PasswordVault
}
