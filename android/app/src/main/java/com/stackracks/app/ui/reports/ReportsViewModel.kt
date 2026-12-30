package com.stackracks.app.ui.reports

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.stackracks.api.models.Account
import com.stackracks.api.models.CashEntry
import com.stackracks.api.models.CashEntryCreate
import com.stackracks.api.models.Category
import com.stackracks.api.models.CategoryKind
import com.stackracks.api.models.MonthBudget
import com.stackracks.api.models.MonthlyCategoryTransactions
import com.stackracks.api.models.MonthlyReport
import com.stackracks.api.models.ReportView
import com.stackracks.api.models.SettingsUpdate
import com.stackracks.api.models.Tag
import com.stackracks.api.models.TagReport
import com.stackracks.api.models.Transaction
import com.stackracks.app.money.currentMonth
import com.stackracks.app.money.shiftMonth
import com.stackracks.app.server.FinanceRepository
import com.stackracks.app.server.ReportsRepository
import com.stackracks.app.server.SettingsRepository
import com.stackracks.app.server.userMessage
import com.stackracks.app.ui.Load
import com.stackracks.app.ui.dashboard.Slice
import com.stackracks.app.ui.transactions.EditState
import com.stackracks.app.ui.transactions.CashLineActions
import com.stackracks.app.ui.transactions.CashLineHandlers
import com.stackracks.app.ui.transactions.isCashLinePart
import com.stackracks.app.ui.transactions.startEditing
import com.stackracks.app.ui.transactions.TransactionDraft
import com.stackracks.app.ui.transactions.updateBody
import dagger.hilt.android.lifecycle.HiltViewModel
import java.time.LocalDate
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

enum class ReportMode(val label: String) { Monthly("Monthly"), Tags("By tag") }

/** One category's transactions for the month, opened from the chart or list. */
data class CategorySheet(val slice: Slice, val flow: ReportFlow, val month: String, val detail: Load<MonthlyCategoryTransactions> = Load.Loading)

/** Adding (entry null) or editing a cash entry. */
data class CashEdit(val entry: CashEntry?, val draft: CashDraft, val saving: Boolean = false, val error: String? = null)

data class CashDelete(val entry: CashEntry, val saving: Boolean = false, val error: String? = null)

data class ReportsUiState(
    val mode: ReportMode = ReportMode.Monthly,
    val month: String,
    val flow: ReportFlow = ReportFlow.Spending,
    /** The chart picked here; null = the saved default. */
    val chosenView: ReportView? = null,
    val savedView: ReportView? = null,
    val savingView: Boolean = false,
    val report: Load<MonthlyReport> = Load.Loading,
    val budget: MonthBudget? = null,
    val sheet: CategorySheet? = null,
    val editing: EditState? = null,
    val categories: List<Category> = emptyList(),
    val accounts: List<Account> = emptyList(),
    // By tag
    val tags: Load<List<Tag>> = Load.Loading,
    val tagId: Long? = null,
    val excluded: Set<Long> = emptySet(),
    val includeCash: Boolean = true,
    val tagReport: Load<TagReport>? = null,
    val cashEdit: CashEdit? = null,
    val cashDelete: CashDelete? = null,
) {
    val view: ReportView get() = chosenView ?: savedView ?: ReportView.pie
    val isCurrentMonth: Boolean get() = month >= currentMonth()
    val accountNames: Map<Long, String> get() = accounts.associate { it.id to (it.mask?.let { m -> "${it.name} ••$m" } ?: it.name) }
    val tag: Tag? get() = (tags as? Load.Ready)?.value?.let { list -> list.firstOrNull { it.id == tagId } ?: list.firstOrNull() }
    val included: List<Long> get() = accounts.map { it.id }.filter { it !in excluded }

    /** Budgeted cents per category this month, for the treemap's colors. */
    val budgets: Map<Long, Long?> get() = budget?.categories?.associate { it.category.id to it.budgetedCents }.orEmpty()

    val pickable: List<Category>
        get() = categories.sortedWith(compareBy<Category>({ if (it.kind == CategoryKind.expense) 0 else if (it.kind == CategoryKind.income) 1 else 2 }, { it.name.lowercase() }))
}

@HiltViewModel
class ReportsViewModel @Inject constructor(
    private val finance: FinanceRepository,
    private val reports: ReportsRepository,
    private val settings: SettingsRepository,
    private val link: ReportLink = ReportLink(),
) : ViewModel() {
    private val _state = MutableStateFlow(ReportsUiState(month = currentMonth()))
    val state: StateFlow<ReportsUiState> = _state.asStateFlow()
    private var monthJob: Job? = null
    private var tagJob: Job? = null

    init {
        viewModelScope.launch {
            settings.settings.collect { s -> if (s != null) _state.update { it.copy(savedView = s.reportView) } }
        }
        viewModelScope.launch { runCatching { settings.load() } }
        loadMonth()
        loadLookups()
        viewModelScope.launch {
            link.tag.collect { id ->
                if (id != null) {
                    link.consumed()
                    _state.update { it.copy(mode = ReportMode.Tags, tagId = id) }
                    if (_state.value.tags is Load.Ready) loadTagReport() else loadTags()
                }
            }
        }
        viewModelScope.launch {
            link.month.collect { month ->
                if (month != null) {
                    link.monthConsumed()
                    _state.update { it.copy(mode = ReportMode.Monthly) }
                    if (month != _state.value.month) goTo(month)
                }
            }
        }
    }

    fun setMode(mode: ReportMode) {
        _state.update { it.copy(mode = mode) }
        if (mode == ReportMode.Tags && _state.value.tags !is Load.Ready) loadTags()
    }

    fun setFlow(flow: ReportFlow) = _state.update { it.copy(flow = flow) }
    fun setView(view: ReportView) = _state.update { it.copy(chosenView = view) }

    /** Saves the chart picked here as the default (Profile shows the same setting). */
    fun saveViewAsDefault() {
        val view = _state.value.view
        _state.update { it.copy(savingView = true) }
        viewModelScope.launch {
            runCatching { settings.update(SettingsUpdate(reportView = view)) }
            _state.update { it.copy(savingView = false) }
        }
    }

    fun previousMonth() = goTo(shiftMonth(_state.value.month, -1))
    fun nextMonth() {
        if (!_state.value.isCurrentMonth) goTo(shiftMonth(_state.value.month, 1))
    }

    private fun goTo(month: String) {
        _state.update { it.copy(month = month, report = Load.Loading, budget = null, sheet = null) }
        loadMonth()
    }

    fun retry() {
        _state.update { it.copy(report = Load.Loading) }
        loadMonth()
    }

    private fun loadMonth() {
        val month = _state.value.month
        monthJob?.cancel()
        monthJob = viewModelScope.launch {
            launch {
                val budget = runCatching { finance.monthBudget(month) }.getOrNull()
                _state.update { if (it.month == month) it.copy(budget = budget) else it }
            }
            val result = load { finance.monthlyReport(month) }
            _state.update { if (it.month == month) it.copy(report = result) else it }
        }
    }

    private fun loadLookups() {
        viewModelScope.launch { runCatching { finance.categories() }.onSuccess { c -> _state.update { it.copy(categories = c) } } }
        viewModelScope.launch { runCatching { finance.accounts() }.onSuccess { a -> _state.update { it.copy(accounts = a.filter { x -> !x.archived }) } } }
    }

    // Category drill-down

    fun openCategory(slice: Slice) {
        val s = _state.value
        val sheet = CategorySheet(slice, s.flow, s.month)
        _state.update { it.copy(sheet = sheet) }
        loadSheet(sheet)
    }

    fun closeCategory() = _state.update { it.copy(sheet = null) }

    private fun loadSheet(sheet: CategorySheet) {
        viewModelScope.launch {
            val id = if (sheet.slice.key == "uncategorized") null else sheet.slice.key.toLong()
            val result = load { reports.categoryTransactions(sheet.month, sheet.flow.api, id) }
            _state.update { s -> if (s.sheet?.slice?.key == sheet.slice.key && s.sheet.month == sheet.month) s.copy(sheet = s.sheet.copy(detail = result)) else s }
        }
    }

    // Editing a transaction from a report (category and the rest, like the web)

    /** Cash lines on the withdrawal being edited; a change reloads what's showing. */
    private val cashActions = CashLineActions(
        viewModelScope, finance,
        current = { _state.value.editing },
        update = { change -> _state.update { it.copy(editing = change(it.editing)) } },
        onSaved = ::reloadShowing,
    )
    val cash: CashLineHandlers get() = cashActions

    private fun reloadShowing() {
        loadMonth()
        _state.value.sheet?.let(::loadSheet)
        if (_state.value.mode == ReportMode.Tags) loadTagReport()
    }

    fun startEdit(t: Transaction) {
        // A report's copy for one cash line is edited on its withdrawal, from the month's list.
        if (isCashLinePart(t)) return
        startEditing(t, viewModelScope, finance, cashActions) { change -> _state.update { it.copy(editing = change(it.editing)) } }
        if (_state.value.tags !is Load.Ready) loadTags()
    }

    fun updateDraft(change: (TransactionDraft) -> TransactionDraft) = _state.update { s ->
        s.copy(editing = s.editing?.let { e -> e.copy(draft = change(e.draft), error = null) })
    }

    fun cancelEdit() = _state.update { if (it.editing?.saving == true) it else it.copy(editing = null) }

    fun saveEdit() {
        val edit = _state.value.editing ?: return
        if (edit.saving || edit.draft.paybackBlocked) return
        val body = updateBody(edit.transaction, edit.draft) ?: return _state.update { it.copy(editing = null) }
        _state.update { it.copy(editing = edit.copy(saving = true)) }
        viewModelScope.launch {
            try {
                finance.updateTransaction(edit.transaction.id, body)
                _state.update { it.copy(editing = null) }
                // Totals may move: reload what's showing.
                loadMonth()
                _state.value.sheet?.let(::loadSheet)
                if (_state.value.mode == ReportMode.Tags) loadTagReport()
                if (body.containsKey("tag_name")) loadTags()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { s -> s.copy(editing = s.editing?.copy(saving = false, error = e.userMessage())) }
            }
        }
    }

    // By tag

    fun retryTags() = loadTags()

    private fun loadTags() {
        viewModelScope.launch {
            val result = load { finance.tags() }
            _state.update { it.copy(tags = result) }
            if (result is Load.Ready) loadTagReport()
        }
    }

    fun pickTag(id: Long) {
        _state.update { it.copy(tagId = id) }
        loadTagReport()
    }

    /** Leaves an account out of (or back in) the report; at least one stays in. */
    fun toggleAccount(id: Long) {
        val s = _state.value
        val on = id !in s.excluded
        if (on && s.included.size == 1) return
        _state.update { it.copy(excluded = if (on) it.excluded + id else it.excluded - id) }
        loadTagReport()
    }

    fun toggleCash() {
        _state.update { it.copy(includeCash = !it.includeCash) }
        loadTagReport()
    }

    fun retryTagReport() = loadTagReport()

    private fun loadTagReport() {
        val s = _state.value
        val tag = s.tag ?: return
        val accounts = if (s.excluded.isEmpty()) null else s.included
        _state.update { it.copy(tagReport = it.tagReport.takeIf { r -> r is Load.Ready && r.value.tag.id == tag.id } ?: Load.Loading) }
        tagJob?.cancel()
        tagJob = viewModelScope.launch {
            val result = load { reports.tagReport(tag.id, accounts, s.includeCash) }
            _state.update { it.copy(tagReport = result) }
        }
    }

    fun startCash(entry: CashEntry?) = _state.update {
        it.copy(cashEdit = CashEdit(entry, entry?.let(CashDraft::of) ?: CashDraft.new(LocalDate.now().toString())))
    }

    fun updateCash(change: (CashDraft) -> CashDraft) = _state.update { s -> s.copy(cashEdit = s.cashEdit?.let { it.copy(draft = change(it.draft), error = null) }) }

    fun cancelCash() = _state.update { if (it.cashEdit?.saving == true) it else it.copy(cashEdit = null) }

    fun saveCash() {
        val s = _state.value
        val edit = s.cashEdit ?: return
        val tag = s.tag ?: return
        val d = edit.draft
        if (!d.valid || edit.saving) return
        val entry = edit.entry
        if (entry != null && cashUpdateBody(entry, d) == null) return _state.update { it.copy(cashEdit = null) }
        _state.update { it.copy(cashEdit = edit.copy(saving = true)) }
        viewModelScope.launch {
            try {
                if (entry == null) {
                    reports.createCashEntry(tag.id, CashEntryCreate(d.date, d.cents!!, d.description.trim(), d.notes.trim().ifEmpty { null }))
                } else {
                    reports.updateCashEntry(entry.id, cashUpdateBody(entry, d)!!)
                }
                _state.update { it.copy(cashEdit = null) }
                loadTagReport()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { st -> st.copy(cashEdit = st.cashEdit?.copy(saving = false, error = e.userMessage())) }
            }
        }
    }

    fun askDeleteCash(entry: CashEntry) = _state.update { it.copy(cashDelete = CashDelete(entry)) }
    fun cancelDeleteCash() = _state.update { if (it.cashDelete?.saving == true) it else it.copy(cashDelete = null) }

    fun confirmDeleteCash() {
        val del = _state.value.cashDelete ?: return
        if (del.saving) return
        _state.update { it.copy(cashDelete = del.copy(saving = true)) }
        viewModelScope.launch {
            try {
                reports.deleteCashEntry(del.entry.id)
                _state.update { it.copy(cashDelete = null) }
                loadTagReport()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { st -> st.copy(cashDelete = st.cashDelete?.copy(saving = false, error = e.userMessage())) }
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
