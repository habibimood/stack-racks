package com.stackracks.app.ui.dashboard

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.stackracks.api.models.Account
import com.stackracks.api.models.MonthBudget
import com.stackracks.api.models.MonthlyReport
import com.stackracks.api.models.Recurring
import com.stackracks.api.models.Settings
import com.stackracks.app.server.FinanceRepository
import com.stackracks.app.server.SettingsRepository
import com.stackracks.app.server.userMessage
import com.stackracks.app.money.currentMonth
import com.stackracks.app.ui.Load
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class DashboardUiState(
    val month: String,
    val refreshing: Boolean = false,
    val settings: Load<Settings> = Load.Loading,
    val accounts: Load<List<Account>> = Load.Loading,
    val budget: Load<MonthBudget> = Load.Loading,
    val report: Load<MonthlyReport> = Load.Loading,
    val recurring: Load<Recurring> = Load.Loading,
)

/** Home: each card loads on its own, so one failure doesn't blank the rest. */
@HiltViewModel
class DashboardViewModel @Inject constructor(
    private val repo: FinanceRepository,
    private val settingsRepo: SettingsRepository,
) : ViewModel() {
    private val _state = MutableStateFlow(DashboardUiState(month = currentMonth()))
    val state: StateFlow<DashboardUiState> = _state.asStateFlow()

    init {
        refresh(showSpinners = true)
        // A name saved on Profile shows in the greeting right away.
        viewModelScope.launch {
            settingsRepo.settings.collect { s -> if (s != null) _state.update { it.copy(settings = Load.Ready(s)) } }
        }
    }

    /** Reloads every card. Pull-to-refresh keeps what's shown until the new data arrives. */
    fun refresh(showSpinners: Boolean = false) {
        if (_state.value.refreshing) return
        val month = currentMonth()
        _state.update {
            if (showSpinners) DashboardUiState(month = month, refreshing = true) else it.copy(month = month, refreshing = true)
        }
        viewModelScope.launch {
            listOf(
                async { load({ settingsRepo.load() }) { s, v -> s.copy(settings = v) } },
                async { load({ repo.accounts() }) { s, v -> s.copy(accounts = v) } },
                async { load({ repo.monthBudget(month) }) { s, v -> s.copy(budget = v) } },
                async { load({ repo.monthlyReport(month) }) { s, v -> s.copy(report = v) } },
                async { load({ repo.recurring(month) }) { s, v -> s.copy(recurring = v) } },
            ).awaitAll()
            _state.update { it.copy(refreshing = false) }
        }
    }

    private suspend fun <T> load(fetch: suspend () -> T, put: (DashboardUiState, Load<T>) -> DashboardUiState) {
        val result: Load<T> = try {
            Load.Ready(fetch())
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            Load.Failed(e.userMessage())
        }
        _state.update { put(it, result) }
    }
}
