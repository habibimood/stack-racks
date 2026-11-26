package com.stackracks.app.ui.budget

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.stackracks.api.models.BudgetBuilder
import com.stackracks.api.models.BudgetGroup
import com.stackracks.api.models.BudgetTemplate
import com.stackracks.api.models.CategoryUpdate
import com.stackracks.app.server.BudgetRepository
import com.stackracks.app.server.CategoryRepository
import com.stackracks.app.server.GoalsRepository
import com.stackracks.app.server.userMessage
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

data class BuilderUiState(
    val data: Load<BudgetBuilder> = Load.Loading,
    /** True while a new answer for a changed template or income is on its way. */
    val refreshing: Boolean = false,
    val template: BudgetTemplate? = null,
    val income: IncomeChoice? = null,
    val amounts: Amounts = emptyMap(),
    /** The amounts are the budgets as they stand, not a template's suggestions. */
    val editing: Boolean = false,
    val appliedKey: String? = null,
    val allMonths: Boolean = false,
    val goalsNeedCents: Long = 0,
    val movingCategory: Long? = null,
    val moveError: String? = null,
    val saving: Boolean = false,
    val saveError: String? = null,
    /** Set once saved, so the page can close. */
    val saved: Boolean = false,
) {
    val builder: BudgetBuilder? get() = (data as? Load.Ready)?.value
    val totals: PlanTotals get() = planTotals(builder?.categories.orEmpty(), amounts)
    val incomeNow: Long? get() = builder?.let { b -> income?.let { incomeCents(b, it) } }
    val blocked: Boolean get() = totals.invalid.isNotEmpty() || incomeNow == null
}

/**
 * The budget builder (web /budgets/builder): pick income and a template, adjust each
 * category's amount, and save. With budgets already set it opens on them; only picking a
 * template replaces them.
 */
@HiltViewModel
class BuilderViewModel @Inject constructor(
    private val budgets: BudgetRepository,
    private val categories: CategoryRepository,
    goals: GoalsRepository,
) : ViewModel() {
    private val _state = MutableStateFlow(BuilderUiState())
    val state: StateFlow<BuilderUiState> = _state.asStateFlow()
    private var requestIncome: Long? = null
    private var job: Job? = null

    init {
        fetch()
        viewModelScope.launch { runCatching { goals.goals() }.onSuccess { g -> _state.update { it.copy(goalsNeedCents = g.neededThisMonthCents) } } }
    }

    fun retry() {
        _state.update { it.copy(data = Load.Loading) }
        fetch()
    }

    private fun fetch() {
        val template = _state.value.template
        val income = requestIncome
        _state.update { it.copy(refreshing = true) }
        job?.cancel()
        job = viewModelScope.launch {
            try {
                apply(budgets.builder(template, income))
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { if (it.builder != null) it.copy(refreshing = false) else it.copy(data = Load.Failed(e.userMessage()), refreshing = false) }
            }
        }
    }

    /** Fills the amounts the way the web page does when the server answers. */
    private fun apply(b: BudgetBuilder) {
        val s = _state.value
        val key = suggestionKey(b)
        var next = s.copy(data = Load.Ready(b), refreshing = false)
        if (key != s.appliedKey) {
            val first = s.income == null
            val sameTemplate = s.appliedKey?.substringBefore(':') == b.template.value
            next = next.copy(appliedKey = key)
            if (first && hasBudgets(b)) {
                next = next.copy(amounts = currentAmounts(b), editing = true)
            } else if (!(s.editing && sameTemplate)) {
                next = next.copy(amounts = suggestedAmounts(b), editing = false)
            }
            if (first) {
                next = next.copy(income = initialIncome(b), template = b.template)
                requestIncome = b.incomeCents
            }
        }
        _state.value = next
    }

    fun setTemplate(t: BudgetTemplate) {
        if (t == _state.value.template) return
        _state.update { it.copy(template = t) }
        fetch()
    }

    /** [commit] false while typing an amount, so each keystroke doesn't ask the server. */
    fun setIncome(choice: IncomeChoice, commit: Boolean = true) {
        _state.update { it.copy(income = choice) }
        val b = _state.value.builder ?: return
        val cents = incomeCents(b, choice)
        if (commit && cents != null && cents != requestIncome) {
            requestIncome = cents
            fetch()
        }
    }

    fun commitIncome() = _state.value.income?.let { setIncome(it, commit = true) }

    fun setAmount(categoryId: Long, value: String) = _state.update { it.copy(amounts = it.amounts + (categoryId to value)) }

    fun refill() {
        val b = _state.value.builder ?: return
        _state.update { it.copy(amounts = suggestedAmounts(b), editing = false) }
    }

    fun setAllMonths(all: Boolean) = _state.update { it.copy(allMonths = all) }

    /** Moves a category to another group (saved at once, like the web's group menu). */
    fun moveCategory(categoryId: Long, group: BudgetGroup) {
        _state.update { it.copy(movingCategory = categoryId, moveError = null) }
        viewModelScope.launch {
            try {
                categories.update(categoryId, CategoryUpdate(budgetGroup = group))
                _state.update { it.copy(movingCategory = null) }
                fetch()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { it.copy(movingCategory = null, moveError = e.userMessage()) }
            }
        }
    }

    fun save() {
        val s = _state.value
        val b = s.builder ?: return
        if (s.blocked || s.saving) return
        val template = s.template ?: b.template
        val body = builderSaveBody(template, s.incomeNow, budgetsToSave(b.categories, s.amounts, s.allMonths), s.allMonths)
        _state.update { it.copy(saving = true, saveError = null) }
        viewModelScope.launch {
            try {
                budgets.saveBuilder(body)
                _state.update { it.copy(saving = false, saved = true) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { it.copy(saving = false, saveError = e.userMessage()) }
            }
        }
    }
}
