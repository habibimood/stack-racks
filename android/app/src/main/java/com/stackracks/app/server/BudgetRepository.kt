package com.stackracks.app.server

import com.stackracks.api.apis.BudgetsApi
import com.stackracks.api.apis.RecurringApi
import com.stackracks.api.models.BudgetAmount
import com.stackracks.api.models.BudgetBuilder
import com.stackracks.api.models.BudgetDefaultAmount
import com.stackracks.api.models.BudgetHistoryMonthsInner
import com.stackracks.api.models.BudgetTemplate
import com.stackracks.api.models.MonthBudget
import com.stackracks.api.models.Recurring
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.serialization.json.JsonObject

/** Budgets, the builder, and recurring bills (the Budget tab and its pages). */
interface BudgetRepository {
    suspend fun month(month: String): MonthBudget
    suspend fun history(month: String, months: Int = 12): List<BudgetHistoryMonthsInner>

    /** A recurring budget from [month]'s month on, or for all months. */
    suspend fun setDefault(categoryId: Long, cents: Long, allMonths: Boolean)
    suspend fun setOverride(categoryId: Long, month: String, cents: Long)
    suspend fun clearDefault(categoryId: Long)
    suspend fun clearOverride(categoryId: Long, month: String)

    suspend fun builder(template: BudgetTemplate?, incomeCents: Long?): BudgetBuilder
    /** PUT /budgets/builder with a hand-built body (null amounts clear budgets). */
    suspend fun saveBuilder(body: JsonObject)

    suspend fun recurring(month: String): Recurring
    suspend fun dismissBill(id: String)
    suspend fun restoreBill(id: String)
}

@Singleton
class ApiBudgetRepository @Inject constructor(
    private val budgets: BudgetsApi,
    private val recurringApi: RecurringApi,
    private val manual: ManualApi,
) : BudgetRepository {
    override suspend fun month(month: String) = apiCall { budgets.getMonthBudget(month) }
    override suspend fun history(month: String, months: Int) = apiCall { budgets.getBudgetHistory(month, months) }.months

    override suspend fun setDefault(categoryId: Long, cents: Long, allMonths: Boolean) {
        val from = if (allMonths) BudgetDefaultAmount.AppliesFrom.all_months else BudgetDefaultAmount.AppliesFrom.this_month
        apiCall { budgets.setBudgetDefault(categoryId, BudgetDefaultAmount(cents, from)) }
    }

    override suspend fun setOverride(categoryId: Long, month: String, cents: Long) {
        apiCall { budgets.setBudgetOverride(categoryId, month, BudgetAmount(cents)) }
    }

    override suspend fun clearDefault(categoryId: Long) {
        apiCall { budgets.clearBudgetDefault(categoryId) }
    }

    override suspend fun clearOverride(categoryId: Long, month: String) {
        apiCall { budgets.clearBudgetOverride(categoryId, month) }
    }

    override suspend fun builder(template: BudgetTemplate?, incomeCents: Long?) = apiCall { budgets.getBudgetBuilder(template, incomeCents) }

    override suspend fun saveBuilder(body: JsonObject) {
        apiCall { manual.saveBudgetBuilder(body) }
    }

    override suspend fun recurring(month: String) = apiCall { recurringApi.getRecurring(month) }
    override suspend fun dismissBill(id: String) {
        apiCall { recurringApi.dismissBill(id) }
    }
    override suspend fun restoreBill(id: String) {
        apiCall { recurringApi.restoreBill(id) }
    }
}
