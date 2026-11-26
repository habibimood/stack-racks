package com.stackracks.app.server

import com.stackracks.api.apis.AccountsApi
import com.stackracks.api.apis.PlaidApi
import com.stackracks.api.models.Account
import com.stackracks.api.models.AccountUpdate
import com.stackracks.api.models.LinkSession
import com.stackracks.api.models.PlaidItem
import com.stackracks.api.models.SyncResult
import javax.inject.Inject
import javax.inject.Singleton

/** Accounts and the banks linked through Plaid (Settings, Accounts). */
interface AccountsRepository {
    suspend fun accounts(): List<Account>
    suspend fun setColor(id: Long, color: String): Account
    suspend fun items(): List<PlaidItem>

    /** Starts Plaid Hosted Link: a new bank, or logging in again to [itemId]. */
    suspend fun startLink(itemId: Long?): LinkSession

    /** Asks the server whether the owner finished in Plaid (it polls Plaid itself). */
    suspend fun completeLink(sessionId: Long): LinkSession
    suspend fun sync(itemId: Long): SyncResult
    suspend fun unlink(itemId: Long)
}

@Singleton
class ApiAccountsRepository @Inject constructor(
    private val accounts: AccountsApi,
    private val plaid: PlaidApi,
) : AccountsRepository {
    override suspend fun accounts() = apiCall { accounts.listAccounts() }.accounts
    override suspend fun setColor(id: Long, color: String) = apiCall { accounts.updateAccount(id, AccountUpdate(color = color)) }
    override suspend fun items() = apiCall { plaid.listPlaidItems() }.items
    override suspend fun startLink(itemId: Long?) = apiCall { if (itemId == null) plaid.startPlaidLink() else plaid.startPlaidRelink(itemId) }
    override suspend fun completeLink(sessionId: Long) = apiCall { plaid.completePlaidLink(sessionId) }
    override suspend fun sync(itemId: Long) = apiCall { plaid.syncPlaidItem(itemId) }
    override suspend fun unlink(itemId: Long) {
        apiCall { plaid.deletePlaidItem(itemId) }
    }
}
