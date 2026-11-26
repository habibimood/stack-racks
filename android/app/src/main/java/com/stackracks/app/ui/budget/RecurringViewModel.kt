package com.stackracks.app.ui.budget

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.stackracks.api.models.Recurring
import com.stackracks.app.money.currentMonth
import com.stackracks.app.money.shiftMonth
import com.stackracks.app.server.BudgetRepository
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

data class RecurringUiState(
    val month: String,
    val thisMonth: String,
    val data: Load<Recurring> = Load.Loading,
    /** Bills ticked for "what if I dropped these". */
    val ticked: Set<String> = emptySet(),
    val busy: Boolean = false,
    val error: String? = null,
) {
    val canPrevious: Boolean get() = month > thisMonth
    val canNext: Boolean get() = month < shiftMonth(thisMonth, MONTHS_AHEAD)
}

@HiltViewModel
class RecurringViewModel @Inject constructor(private val repo: BudgetRepository) : ViewModel() {
    private val _state = MutableStateFlow(currentMonth().let { RecurringUiState(month = it, thisMonth = it) })
    val state: StateFlow<RecurringUiState> = _state.asStateFlow()
    private var job: Job? = null

    init {
        load()
    }

    fun previousMonth() {
        if (_state.value.canPrevious) goTo(shiftMonth(_state.value.month, -1))
    }

    fun nextMonth() {
        if (_state.value.canNext) goTo(shiftMonth(_state.value.month, 1))
    }

    private fun goTo(month: String) {
        _state.update { it.copy(month = month, data = if (it.data is Load.Ready) it.data else Load.Loading) }
        load()
    }

    fun retry() {
        _state.update { it.copy(data = Load.Loading) }
        load()
    }

    private fun load() {
        val month = _state.value.month
        job?.cancel()
        job = viewModelScope.launch {
            val result = try {
                Load.Ready(repo.recurring(month))
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                Load.Failed(e.userMessage())
            }
            _state.update { if (it.month == month) it.copy(data = result) else it }
        }
    }

    fun toggle(id: String) = _state.update { it.copy(ticked = if (id in it.ticked) it.ticked - id else it.ticked + id) }
    fun clearTicked() = _state.update { it.copy(ticked = emptySet()) }

    /** "Not a bill" (or undo it); the list reloads either way. */
    fun setDismissed(id: String, dismissed: Boolean) {
        if (_state.value.busy) return
        _state.update { it.copy(busy = true, error = null) }
        viewModelScope.launch {
            try {
                if (dismissed) repo.dismissBill(id) else repo.restoreBill(id)
                _state.update { it.copy(busy = false, ticked = it.ticked - id) }
                load()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { it.copy(busy = false, error = e.userMessage()) }
            }
        }
    }
}
