package com.stackracks.app.ui.settings

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.stackracks.api.models.Account
import com.stackracks.api.models.LinkSession
import com.stackracks.api.models.PlaidItem
import com.stackracks.app.server.AccountsRepository
import com.stackracks.app.server.ApiException
import com.stackracks.app.server.userMessage
import com.stackracks.app.ui.Load
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

/** Linking a new bank ([item] null) or logging in to one again, through Plaid Hosted Link. */
data class LinkFlow(
    val item: PlaidItem?,
    val session: LinkSession? = null,
    val starting: Boolean = false,
    val checking: Boolean = false,
    val error: String? = null,
)

/** One bank's sync: running, or what it brought in. */
data class SyncState(val running: Boolean = false, val added: Int? = null, val error: String? = null)

data class UnlinkState(val item: PlaidItem, val saving: Boolean = false, val error: String? = null)

data class AccountsUiState(
    val accounts: Load<List<Account>> = Load.Loading,
    val items: Load<List<PlaidItem>> = Load.Loading,
    /** The server has no Plaid keys, so banks can't be linked. */
    val plaidOff: Boolean = false,
    val link: LinkFlow? = null,
    val syncs: Map<Long, SyncState> = emptyMap(),
    val unlinking: UnlinkState? = null,
    val colorFor: Account? = null,
    val colorError: String? = null,
)

@HiltViewModel
class AccountsViewModel @Inject constructor(private val repo: AccountsRepository) : ViewModel() {
    private val _state = MutableStateFlow(AccountsUiState())
    val state: StateFlow<AccountsUiState> = _state.asStateFlow()
    private var poll: Job? = null

    /** How often to ask whether the owner finished in Plaid (the web app uses 5 s). */
    internal var pollMillis: Long = 5_000

    init {
        loadAccounts()
        loadItems()
    }

    fun retry() {
        _state.update { it.copy(accounts = Load.Loading, items = Load.Loading) }
        loadAccounts()
        loadItems()
    }

    private fun loadAccounts() {
        viewModelScope.launch {
            val r = load { repo.accounts() }
            _state.update { it.copy(accounts = r) }
        }
    }

    private fun loadItems() {
        viewModelScope.launch {
            try {
                val items = repo.items()
                _state.update { it.copy(items = Load.Ready(items), plaidOff = false) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: ApiException) {
                if (e.code == "plaid_not_configured") _state.update { it.copy(items = Load.Ready(emptyList()), plaidOff = true) }
                else _state.update { it.copy(items = Load.Failed(e.userMessage())) }
            } catch (e: Exception) {
                _state.update { it.copy(items = Load.Failed(e.userMessage())) }
            }
        }
    }

    // Colors

    fun pickColor(a: Account?) = _state.update { it.copy(colorFor = a, colorError = null) }

    fun setColor(color: String) {
        val a = _state.value.colorFor ?: return
        _state.update { it.copy(colorFor = null) }
        if (color.equals(a.color, ignoreCase = true)) return
        viewModelScope.launch {
            try {
                val updated = repo.setColor(a.id, color.lowercase())
                _state.update { s -> s.copy(accounts = (s.accounts as? Load.Ready)?.value?.map { if (it.id == updated.id) updated else it }?.let { Load.Ready(it) } ?: s.accounts) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { it.copy(colorError = e.userMessage()) }
            }
        }
    }

    // Linking

    fun startLinkFlow(item: PlaidItem?) = _state.update { it.copy(link = LinkFlow(item)) }

    fun closeLink() {
        poll?.cancel()
        val done = _state.value.link?.session?.status == LinkSession.Status.completed
        _state.update { it.copy(link = null) }
        if (done) {
            loadAccounts()
            loadItems()
        }
    }

    /** Asks the server for a Plaid link; the screen then opens it in the browser. */
    fun continueLink() {
        val flow = _state.value.link ?: return
        if (flow.starting) return
        _state.update { it.copy(link = flow.copy(starting = true, error = null)) }
        viewModelScope.launch {
            try {
                val session = repo.startLink(flow.item?.id)
                _state.update { s -> s.copy(link = s.link?.copy(session = session, starting = false)) }
                startPolling()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { s -> s.copy(link = s.link?.copy(starting = false, error = e.userMessage())) }
            }
        }
    }

    /** "Start again" after a failed or expired link. */
    fun restartLink() {
        poll?.cancel()
        _state.update { s -> s.copy(link = s.link?.let { LinkFlow(it.item) }) }
    }

    private fun startPolling() {
        poll?.cancel()
        poll = viewModelScope.launch {
            while (isActive && _state.value.link?.session?.status == LinkSession.Status.pending) {
                delay(pollMillis)
                check()
            }
        }
    }

    /** "I'm done", coming back to the app, or the timer: ask whether the link finished. */
    fun checkNow() {
        viewModelScope.launch { check() }
    }

    private suspend fun check() {
        val session = _state.value.link?.session ?: return
        if (session.status != LinkSession.Status.pending || _state.value.link?.checking == true) return
        _state.update { s -> s.copy(link = s.link?.copy(checking = true, error = null)) }
        try {
            val next = repo.completeLink(session.id)
            _state.update { s -> s.copy(link = s.link?.copy(session = next, checking = false)) }
            if (next.status == LinkSession.Status.completed) {
                loadAccounts()
                loadItems()
            }
        } catch (e: CancellationException) {
            _state.update { s -> s.copy(link = s.link?.copy(checking = false)) }
            throw e
        } catch (e: Exception) {
            _state.update { s -> s.copy(link = s.link?.copy(checking = false, error = e.userMessage())) }
        }
    }

    // Sync and unlink

    fun sync(item: PlaidItem) {
        if (_state.value.syncs[item.id]?.running == true) return
        _state.update { it.copy(syncs = it.syncs + (item.id to SyncState(running = true))) }
        viewModelScope.launch {
            val next = try {
                val r = repo.sync(item.id)
                _state.update { s -> s.copy(items = (s.items as? Load.Ready)?.value?.map { if (it.id == r.item.id) r.item else it }?.let { Load.Ready(it) } ?: s.items) }
                loadAccounts()
                SyncState(added = r.added)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                SyncState(error = e.userMessage())
            }
            _state.update { it.copy(syncs = it.syncs + (item.id to next)) }
        }
    }

    fun askUnlink(item: PlaidItem) = _state.update { it.copy(unlinking = UnlinkState(item)) }
    fun cancelUnlink() = _state.update { if (it.unlinking?.saving == true) it else it.copy(unlinking = null) }

    fun confirmUnlink() {
        val u = _state.value.unlinking ?: return
        if (u.saving) return
        _state.update { it.copy(unlinking = u.copy(saving = true)) }
        viewModelScope.launch {
            try {
                repo.unlink(u.item.id)
                _state.update { it.copy(unlinking = null) }
                loadItems()
                loadAccounts()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { s -> s.copy(unlinking = s.unlinking?.copy(saving = false, error = e.userMessage())) }
            }
        }
    }

    private suspend fun <T> load(fetch: suspend () -> T): Load<T> = try {
        Load.Ready(fetch())
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Load.Failed(e.userMessage())
    }
}

/** Why a link didn't finish (web failureText). */
fun failureText(s: LinkSession): String {
    if (s.status == LinkSession.Status.expired) return "The link expired before you finished. Start again to get a new one."
    return when (s.errorCode) {
        "USER_EXITED" -> "Plaid was closed before you finished."
        "ALREADY_LINKED" -> "That bank is already linked. Each bank can be linked once; use Sync now on it instead."
        else -> "Plaid couldn't finish${s.errorCode?.let { " ($it)" } ?: ""}. Try again in a few minutes."
    }
}
