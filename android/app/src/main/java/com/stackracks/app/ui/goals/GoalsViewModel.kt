package com.stackracks.app.ui.goals

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.stackracks.api.models.Goal
import com.stackracks.api.models.Goals
import com.stackracks.app.server.GoalsRepository
import com.stackracks.app.server.userMessage
import com.stackracks.app.ui.Load
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** The goal form: [goal] null for a new one. */
data class GoalForm(val goal: Goal?, val draft: GoalDraft, val saving: Boolean = false, val error: String? = null)

data class GoalDelete(val goal: Goal, val saving: Boolean = false, val error: String? = null)

data class GoalsUiState(
    val goals: Load<Goals> = Load.Loading,
    val refreshing: Boolean = false,
    val form: GoalForm? = null,
    val deleting: GoalDelete? = null,
    val reordering: Boolean = false,
    val reorderError: Boolean = false,
)

@HiltViewModel
class GoalsViewModel @Inject constructor(private val repo: GoalsRepository) : ViewModel() {
    private val _state = MutableStateFlow(GoalsUiState())
    val state: StateFlow<GoalsUiState> = _state.asStateFlow()

    init {
        load()
    }

    fun refresh() {
        _state.update { it.copy(refreshing = true) }
        load()
    }

    fun retry() {
        _state.update { it.copy(goals = Load.Loading) }
        load()
    }

    private fun load() {
        viewModelScope.launch {
            val result = try {
                Load.Ready(repo.goals())
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                Load.Failed(e.userMessage())
            }
            _state.update {
                if (result is Load.Failed && it.refreshing && it.goals is Load.Ready) it.copy(refreshing = false)
                else it.copy(goals = result, refreshing = false)
            }
        }
    }

    fun startForm(goal: Goal?) = _state.update { it.copy(form = GoalForm(goal, GoalDraft.of(goal))) }
    fun updateForm(change: (GoalDraft) -> GoalDraft) = _state.update { s -> s.copy(form = s.form?.let { it.copy(draft = change(it.draft), error = null) }) }
    fun cancelForm() = _state.update { if (it.form?.saving == true) it else it.copy(form = null) }

    fun saveForm() {
        val form = _state.value.form ?: return
        if (form.saving) return
        val input = when (val check = goalInput(form.draft)) {
            is GoalCheck.Problem -> return _state.update { it.copy(form = form.copy(error = check.message)) }
            is GoalCheck.Ok -> check.input
        }
        _state.update { it.copy(form = form.copy(saving = true, error = null)) }
        viewModelScope.launch {
            try {
                val goals = if (form.goal == null) repo.create(input) else repo.update(form.goal.id, input)
                _state.update { it.copy(form = null, goals = Load.Ready(goals)) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { s -> s.copy(form = s.form?.copy(saving = false, error = e.userMessage())) }
            }
        }
    }

    fun move(index: Int, delta: Int) {
        val goals = (_state.value.goals as? Load.Ready)?.value ?: return
        if (_state.value.reordering) return
        _state.update { it.copy(reordering = true, reorderError = false) }
        viewModelScope.launch {
            try {
                val updated = repo.reorder(moved(goals.goals, index, delta))
                _state.update { it.copy(goals = Load.Ready(updated), reordering = false) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { it.copy(reordering = false, reorderError = true) }
            }
        }
    }

    fun askDelete(goal: Goal) = _state.update { it.copy(deleting = GoalDelete(goal)) }
    fun cancelDelete() = _state.update { if (it.deleting?.saving == true) it else it.copy(deleting = null) }

    fun confirmDelete() {
        val del = _state.value.deleting ?: return
        if (del.saving) return
        _state.update { it.copy(deleting = del.copy(saving = true)) }
        viewModelScope.launch {
            try {
                repo.delete(del.goal.id)
                _state.update { it.copy(deleting = null) }
                load()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { s -> s.copy(deleting = s.deleting?.copy(saving = false, error = e.userMessage())) }
            }
        }
    }
}
