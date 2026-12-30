package com.stackracks.app.ui.transactions

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.stackracks.api.models.Category
import com.stackracks.api.models.CashEntry
import com.stackracks.api.models.CategoryKind
import com.stackracks.api.models.PaybackTargetListTargetsInner
import com.stackracks.api.models.Tag
import com.stackracks.api.models.Transaction
import com.stackracks.app.server.FinanceRepository
import com.stackracks.app.server.userMessage
import com.stackracks.app.money.currentMonth
import com.stackracks.app.money.shiftMonth
import com.stackracks.app.ui.Load
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class EditState(
    val transaction: Transaction,
    val draft: TransactionDraft,
    val saving: Boolean = false,
    val error: String? = null,
    /** The purchases a payback can be for; loaded only for money received from people. */
    val paybackTargets: Load<List<PaybackTargetListTargetsInner>>? = null,
    /** A withdrawal's cash lines (CashLines.kt); loaded only when it can take them. */
    val cashLines: Load<List<CashEntry>>? = null,
    val cashEdit: CashLineEdit? = null,
    val cashError: String? = null,
)

/**
 * Starts editing [t]; for money received from a person, loads what it can pay back into the
 * edit, and for a withdrawal, its cash lines.
 */
internal fun startEditing(
    t: Transaction,
    scope: CoroutineScope,
    repo: FinanceRepository,
    cash: CashLineActions,
    update: ((EditState?) -> EditState?) -> Unit,
) {
    val payback = canBePayback(t)
    update {
        EditState(
            t, TransactionDraft.of(t),
            paybackTargets = if (payback) Load.Loading else null,
            cashLines = if (t.cashWithdrawal) Load.Loading else null,
        )
    }
    if (t.cashWithdrawal) cash.load(t)
    if (!payback) return
    scope.launch {
        val loaded = try {
            Load.Ready(repo.paybackTargets(t.id))
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            Load.Failed(e.userMessage())
        }
        update { e -> e?.takeIf { it.transaction.id == t.id }?.copy(paybackTargets = loaded) }
    }
}

/** A bulk change waiting for the owner to confirm it. */
data class BulkState(
    val action: BulkAction,
    val change: BulkChange? = null,
    val saving: Boolean = false,
    val error: String? = null,
)

enum class BulkAction(val title: String) { Category("Change category"), Tag("Change tag"), Hide("Hide transactions") }

data class TransactionsUiState(
    val month: String,
    val query: String = "",
    val filter: CategoryFilter = CategoryFilter.All,
    val tagFilter: TagFilter = TagFilter.All,
    val sort: TransactionSort = TransactionSort.Newest,
    val filtersOpen: Boolean = false,
    /** Picked for a bulk edit (long-press a row). Only rows still shown count. */
    val picked: Set<Long> = emptySet(),
    val bulk: BulkState? = null,
    val transactions: Load<List<Transaction>> = Load.Loading,
    val refreshing: Boolean = false,
    val categories: List<Category> = emptyList(),
    val tags: List<Tag> = emptyList(),
    val accountNames: Map<Long, String> = emptyMap(),
    val editing: EditState? = null,
) {
    /** The month's transactions after the search and filters, in the chosen order. */
    val shown: List<Transaction>
        get() = (transactions as? Load.Ready)?.value.orEmpty()
            .filter { matchesCategory(it, filter) && matchesTag(it, tagFilter) && matchesSearch(it, query) }
            .let { sortTransactions(it, sort) }

    val selected: List<Transaction> get() = if (picked.isEmpty()) emptyList() else shown.filter { it.id in picked }

    /** How many filters differ from the defaults, for the filter button's badge. */
    val activeFilters: Int
        get() = listOf(filter != CategoryFilter.All, tagFilter != TagFilter.All, sort != TransactionSort.Newest).count { it }

    val isCurrentMonth: Boolean get() = month >= currentMonth()

    /** Categories to pick, as on the web: expense first, then income and transfers, by name. */
    val pickable: List<Category>
        get() = categories.sortedWith(compareBy<Category>({ kindOrder(it.kind) }, { it.name.lowercase() }))
}

private fun kindOrder(k: CategoryKind) = when (k) {
    CategoryKind.expense -> 0
    CategoryKind.income -> 1
    else -> 2
}

@HiltViewModel
class TransactionsViewModel @Inject constructor(
    private val repo: FinanceRepository,
) : ViewModel() {
    private val _state = MutableStateFlow(TransactionsUiState(month = currentMonth()))
    val state: StateFlow<TransactionsUiState> = _state.asStateFlow()
    private var monthJob: Job? = null

    init {
        loadMonth()
        loadLookups()
    }

    fun onQueryChange(q: String) = _state.update { it.copy(query = q) }
    fun onFilterChange(f: CategoryFilter) = _state.update { it.copy(filter = f) }
    fun onTagFilterChange(f: TagFilter) = _state.update { it.copy(tagFilter = f) }
    fun onSortChange(s: TransactionSort) = _state.update { it.copy(sort = s) }
    fun clearFilters() = _state.update { it.copy(filter = CategoryFilter.All, tagFilter = TagFilter.All, sort = TransactionSort.Newest) }
    fun showFilters(open: Boolean) = _state.update { it.copy(filtersOpen = open) }

    fun togglePick(t: Transaction) = _state.update {
        it.copy(picked = if (t.id in it.picked) it.picked - t.id else it.picked + t.id)
    }
    fun clearPicked() = _state.update { it.copy(picked = emptySet()) }

    fun startBulk(action: BulkAction) = _state.update {
        it.copy(bulk = BulkState(action, change = if (action == BulkAction.Hide) BulkChange.Hide else if (action == BulkAction.Tag) BulkChange.Tag("") else null))
    }
    fun setBulkChange(change: BulkChange) = _state.update { s -> s.copy(bulk = s.bulk?.copy(change = change, error = null)) }
    fun cancelBulk() = _state.update { if (it.bulk?.saving == true) it else it.copy(bulk = null) }

    /** Sends the confirmed change, then reloads the month (hidden rows drop out). */
    fun confirmBulk() {
        val s = _state.value
        val bulk = s.bulk ?: return
        val change = bulk.change ?: return
        if (bulk.saving || s.selected.isEmpty()) return
        val body = bulkBody(s.selected.map { it.id }, change)
        _state.update { it.copy(bulk = bulk.copy(saving = true, error = null)) }
        viewModelScope.launch {
            try {
                repo.bulkUpdate(body)
                _state.update { it.copy(bulk = null, picked = emptySet()) }
                refresh()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { st -> st.copy(bulk = st.bulk?.copy(saving = false, error = e.userMessage())) }
            }
        }
    }

    fun previousMonth() = goTo(shiftMonth(_state.value.month, -1))
    fun nextMonth() {
        if (!_state.value.isCurrentMonth) goTo(shiftMonth(_state.value.month, 1))
    }

    private fun goTo(month: String) {
        _state.update { it.copy(month = month, transactions = Load.Loading, picked = emptySet()) }
        loadMonth()
    }

    fun refresh() {
        _state.update { it.copy(refreshing = true) }
        loadMonth()
        loadLookups()
    }

    fun retry() {
        _state.update { it.copy(transactions = Load.Loading) }
        loadMonth()
        loadLookups()
    }

    private fun loadMonth() {
        val month = _state.value.month
        monthJob?.cancel()
        monthJob = viewModelScope.launch {
            val result = try {
                Load.Ready(repo.monthTransactions(month))
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                Load.Failed(e.userMessage())
            }
            _state.update {
                if (it.month != month) it
                // A failed pull-to-refresh keeps the list that's shown.
                else if (result is Load.Failed && it.refreshing && it.transactions is Load.Ready) it.copy(refreshing = false)
                else it.copy(transactions = result, refreshing = false)
            }
        }
    }

    /** Categories, tags, and account names. The list still shows if these fail. */
    private fun loadLookups() {
        viewModelScope.launch {
            runCatching { repo.categories() }.onSuccess { c -> _state.update { it.copy(categories = c) } }
        }
        viewModelScope.launch {
            runCatching { repo.tags() }.onSuccess { t -> _state.update { it.copy(tags = t) } }
        }
        viewModelScope.launch {
            runCatching { repo.accounts() }.onSuccess { list ->
                _state.update { s -> s.copy(accountNames = list.associate { it.id to (it.mask?.let { m -> "${it.name} ••$m" } ?: it.name) }) }
            }
        }
    }

    /** Cash lines on the withdrawal being edited; a change reloads the month quietly. */
    private val cashActions = CashLineActions(
        viewModelScope, repo,
        current = { _state.value.editing },
        update = { change -> _state.update { it.copy(editing = change(it.editing)) } },
        onSaved = ::refresh,
    )
    val cash: CashLineHandlers get() = cashActions

    fun startEdit(t: Transaction) =
        startEditing(t, viewModelScope, repo, cashActions) { change -> _state.update { it.copy(editing = change(it.editing)) } }

    fun updateDraft(change: (TransactionDraft) -> TransactionDraft) = _state.update { s ->
        s.copy(editing = s.editing?.let { e -> e.copy(draft = change(e.draft), error = null) })
    }

    fun cancelEdit() = _state.update { if (it.editing?.saving == true) it else it.copy(editing = null) }

    fun saveEdit() {
        val edit = _state.value.editing ?: return
        if (edit.saving || edit.draft.paybackBlocked) return
        val body = updateBody(edit.transaction, edit.draft)
        if (body == null) return _state.update { it.copy(editing = null) }
        _state.update { it.copy(editing = edit.copy(saving = true, error = null)) }
        viewModelScope.launch {
            try {
                val updated = repo.updateTransaction(edit.transaction.id, body)
                _state.update { s ->
                    val list = (s.transactions as? Load.Ready)?.value?.map { if (it.id == updated.id) updated else it }
                    s.copy(editing = null, transactions = list?.let { Load.Ready(it) } ?: s.transactions)
                }
                // A rule, a new tag, or a payback can change other rows and the tag list: reload quietly.
                if (body.containsKey("create_rule") || body.containsKey("tag_name") ||
                    body.containsKey("payback_for_id") || body.containsKey("payback_tag")
                ) refresh()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { s -> s.copy(editing = s.editing?.copy(saving = false, error = e.userMessage())) }
            }
        }
    }
}
