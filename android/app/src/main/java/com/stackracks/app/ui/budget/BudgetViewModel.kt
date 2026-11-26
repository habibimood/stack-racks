package com.stackracks.app.ui.budget

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.stackracks.api.models.BudgetHistoryMonthsInner
import com.stackracks.api.models.Goals
import com.stackracks.api.models.MonthBudget
import com.stackracks.api.models.MonthBudgetPeriod
import com.stackracks.api.models.MonthlyReport
import com.stackracks.app.money.centsToInput
import com.stackracks.app.money.currentMonth
import com.stackracks.app.money.shiftMonth
import com.stackracks.app.server.BudgetRepository
import com.stackracks.app.server.FinanceRepository
import com.stackracks.app.server.GoalsRepository
import com.stackracks.app.server.ReportsRepository
import com.stackracks.app.server.userMessage
import com.stackracks.app.ui.Load
import com.stackracks.app.ui.dashboard.Slice
import com.stackracks.app.ui.reports.CategorySheet
import com.stackracks.app.ui.reports.ReportFlow
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** Setting or removing one category's budget. */
data class BudgetForm(
    val row: CategoryBudget,
    val status: MonthBudgetPeriod.Status,
    val amount: String,
    val scope: BudgetScope,
    val touched: Boolean = false,
    val saving: Boolean = false,
    val error: String? = null,
) {
    val cents: Long? get() = budgetCents(amount)
    val invalid: Boolean get() = cents == null
}

enum class HistoryView(val label: String) { Income("Income vs spending"), Budget("Budget") }

data class BudgetUiState(
    val month: String,
    val today: String,
    val budget: Load<MonthBudget> = Load.Loading,
    val report: Load<MonthlyReport> = Load.Loading,
    val goals: Goals? = null,
    val historyView: HistoryView = HistoryView.Income,
    /** The last 12 months up to now; they stay put while the month changes. */
    val trend: Load<MonthlyReport> = Load.Loading,
    val history: Load<List<BudgetHistoryMonthsInner>> = Load.Loading,
    val form: BudgetForm? = null,
    val otherOpen: Boolean = false,
    val sheet: CategorySheet? = null,
    val accountNames: Map<Long, String> = emptyMap(),
) {
    val isCurrentMonth: Boolean get() = month >= today
}

@HiltViewModel
class BudgetViewModel @Inject constructor(
    private val budgets: BudgetRepository,
    private val finance: FinanceRepository,
    private val goalsRepo: GoalsRepository,
    private val reports: ReportsRepository,
) : ViewModel() {
    private val _state = MutableStateFlow(currentMonth().let { BudgetUiState(month = it, today = it) })
    val state: StateFlow<BudgetUiState> = _state.asStateFlow()
    private var monthJob: Job? = null

    init {
        loadMonth()
        loadHistory()
        viewModelScope.launch { runCatching { goalsRepo.goals() }.onSuccess { g -> _state.update { it.copy(goals = g) } } }
        viewModelScope.launch {
            runCatching { finance.accounts() }.onSuccess { list ->
                _state.update { s -> s.copy(accountNames = list.associate { it.id to (it.mask?.let { m -> "${it.name} ••$m" } ?: it.name) }) }
            }
        }
    }

    fun previousMonth() = goTo(shiftMonth(_state.value.month, -1))
    fun nextMonth() {
        if (!_state.value.isCurrentMonth) goTo(shiftMonth(_state.value.month, 1))
    }

    fun goTo(month: String) {
        _state.update { it.copy(month = month, budget = Load.Loading, report = Load.Loading) }
        loadMonth()
    }

    fun retry() = goTo(_state.value.month)

    private fun loadMonth() {
        val month = _state.value.month
        monthJob?.cancel()
        monthJob = viewModelScope.launch {
            launch {
                val r = load { finance.monthlyReport(month) }
                _state.update { if (it.month == month) it.copy(report = r) else it }
            }
            val b = load { budgets.month(month) }
            _state.update { if (it.month == month) it.copy(budget = b) else it }
        }
    }

    fun setHistoryView(v: HistoryView) = _state.update { it.copy(historyView = v) }

    fun retryHistory() = loadHistory()

    private fun loadHistory() {
        val today = _state.value.today
        viewModelScope.launch {
            val t = load { finance.monthlyReport(today, months = 12) }
            _state.update { it.copy(trend = t) }
        }
        viewModelScope.launch {
            val h = load { budgets.history(today, 12) }
            _state.update { it.copy(history = h) }
        }
    }

    // Transactions behind a row

    fun openCategory(slice: Slice) {
        val sheet = CategorySheet(slice, ReportFlow.Spending, _state.value.month)
        _state.update { it.copy(sheet = sheet, otherOpen = false) }
        viewModelScope.launch {
            val id = slice.key.toLongOrNull()
            val result = load { reports.categoryTransactions(sheet.month, "spending", id) }
            _state.update { s -> if (s.sheet?.slice?.key == slice.key) s.copy(sheet = s.sheet.copy(detail = result)) else s }
        }
    }

    fun closeCategory() = _state.update { it.copy(sheet = null) }
    fun showOther(open: Boolean) = _state.update { it.copy(otherOpen = open) }

    // The budget form

    fun startEdit(row: CategoryBudget) {
        val status = (_state.value.budget as? Load.Ready)?.value?.period?.status ?: MonthBudgetPeriod.Status.current
        // A month that already has a one-off budget most likely gets edited as one.
        val scope = if (row.overrideCents != null || status == MonthBudgetPeriod.Status.past) BudgetScope.ThisMonth else BudgetScope.FromNow
        _state.update { it.copy(otherOpen = false, form = BudgetForm(row, status, row.budgetedCents?.let(::centsToInput).orEmpty(), scope)) }
    }

    fun updateForm(change: (BudgetForm) -> BudgetForm) = _state.update { s -> s.copy(form = s.form?.let { change(it).copy(error = null) }) }
    fun cancelForm() = _state.update { if (it.form?.saving == true) it else it.copy(form = null) }

    fun saveForm() {
        val form = _state.value.form ?: return
        if (form.saving) return
        val cents = form.cents ?: return _state.update { it.copy(form = form.copy(touched = true)) }
        val id = form.row.category.id
        val month = _state.value.month
        submit(form) {
            when (form.scope) {
                BudgetScope.ThisMonth -> budgets.setOverride(id, month, cents)
                BudgetScope.FromNow -> budgets.setDefault(id, cents, allMonths = false)
                BudgetScope.AllMonths -> budgets.setDefault(id, cents, allMonths = true)
            }
        }
    }

    fun removeOverride() {
        val form = _state.value.form ?: return
        submit(form) { budgets.clearOverride(form.row.category.id, _state.value.month) }
    }

    fun removeDefault() {
        val form = _state.value.form ?: return
        submit(form) { budgets.clearDefault(form.row.category.id) }
    }

    private fun submit(form: BudgetForm, call: suspend () -> Unit) {
        if (form.saving) return
        _state.update { it.copy(form = form.copy(saving = true, touched = true)) }
        viewModelScope.launch {
            try {
                call()
                _state.update { it.copy(form = null) }
                loadMonth()
                loadHistory()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { s -> s.copy(form = s.form?.copy(saving = false, error = e.userMessage())) }
            }
        }
    }

    /** After the builder saves: show the new budgets. */
    fun reload() {
        loadMonth()
        loadHistory()
    }

    private suspend fun <T> load(fetch: suspend () -> T): Load<T> = try {
        Load.Ready(fetch())
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        Load.Failed(e.userMessage())
    }
}
