package com.stackracks.app.server

import com.stackracks.api.apis.ReportsApi
import com.stackracks.api.apis.TransactionsApi
import com.stackracks.api.models.CashEntry
import com.stackracks.api.models.CashEntryCreate
import com.stackracks.api.models.MonthlyCategoryTransactions
import com.stackracks.api.models.TagReport
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.serialization.json.JsonObject

/** The Reports page: a category's transactions for a month, and tag reports with cash. */
interface ReportsRepository {
    /** [categoryId] null = Uncategorized. [flow] is "spending" or "income". */
    suspend fun categoryTransactions(month: String, flow: String, categoryId: Long?): MonthlyCategoryTransactions

    /** [accountIds] null = every account. */
    suspend fun tagReport(tagId: Long, accountIds: List<Long>?, includeCash: Boolean): TagReport
    suspend fun createCashEntry(tagId: Long, body: CashEntryCreate): CashEntry
    suspend fun updateCashEntry(id: Long, body: JsonObject): CashEntry
    suspend fun deleteCashEntry(id: Long)
}

@Singleton
class ApiReportsRepository @Inject constructor(
    private val reports: ReportsApi,
    private val transactions: TransactionsApi,
    private val manual: ManualApi,
) : ReportsRepository {
    override suspend fun categoryTransactions(month: String, flow: String, categoryId: Long?) =
        apiCall { manual.monthlyCategoryTransactions(month, flow, categoryId?.toString() ?: "none") }

    override suspend fun tagReport(tagId: Long, accountIds: List<Long>?, includeCash: Boolean) =
        apiCall { reports.getTagReport(tagId, accountIds, includeCash) }

    override suspend fun createCashEntry(tagId: Long, body: CashEntryCreate) = apiCall { transactions.createCashEntry(tagId, body) }
    override suspend fun updateCashEntry(id: Long, body: JsonObject) = apiCall { manual.updateCashEntry(id, body) }
    override suspend fun deleteCashEntry(id: Long) {
        apiCall { transactions.deleteCashEntry(id) }
    }
}
