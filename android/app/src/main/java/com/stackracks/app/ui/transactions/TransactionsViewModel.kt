package com.stackracks.app.ui.transactions

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.stackracks.api.models.Category
import com.stackracks.api.models.CategoryKind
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
)

data class TransactionsUiState(
    val month: String,
    val query: String = "",
    val filter: CategoryFilter = CategoryFilter.All,
    val transactions: Load<List<Transaction>> = Load.Loading,
    val refreshing: Boolean = false,
    val categories: List<Category> = emptyList(),
    val tags: List<Tag> = emptyList(),
    val accountNames: Map<Long, String> = emptyMap(),
    val editing: EditState? = null,
) {
    /** The month's transactions after the search and category filter, newest first. */
    val shown: List<Transaction>
        get() = (transactions as? Load.Ready)?.value.orEmpty()
            .filter { matchesCategory(it, filter) && matchesSearch(it, query) }
            .let(::newestFirst)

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

    fun previousMonth() = goTo(shiftMonth(_state.value.month, -1))
    fun nextMonth() {
        if (!_state.value.isCurrentMonth) goTo(shiftMonth(_state.value.month, 1))
    }

    private fun goTo(month: String) {
        _state.update { it.copy(month = month, transactions = Load.Loading) }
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

    fun startEdit(t: Transaction) = _state.update { it.copy(editing = EditState(t, TransactionDraft.of(t))) }

    fun updateDraft(change: (TransactionDraft) -> TransactionDraft) = _state.update { s ->
        s.copy(editing = s.editing?.let { e -> e.copy(draft = change(e.draft), error = null) })
    }

    fun cancelEdit() = _state.update { if (it.editing?.saving == true) it else it.copy(editing = null) }

    fun saveEdit() {
        val edit = _state.value.editing ?: return
        if (edit.saving) return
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
                // A rule or a new tag can change other rows and the tag list: reload quietly.
                if (body.containsKey("create_rule") || body.containsKey("tag_name")) refresh()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { s -> s.copy(editing = s.editing?.copy(saving = false, error = e.userMessage())) }
            }
        }
    }
}
