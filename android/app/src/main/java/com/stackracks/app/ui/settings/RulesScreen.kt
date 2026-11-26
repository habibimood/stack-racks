package com.stackracks.app.ui.settings

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.lifecycle.viewmodel.compose.hiltViewModel
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import com.stackracks.api.models.Category
import com.stackracks.api.models.CategoryKind
import com.stackracks.api.models.Rule
import com.stackracks.app.server.CategoryRepository
import com.stackracks.app.server.RulesRepository
import com.stackracks.app.server.userMessage
import com.stackracks.app.ui.Load
import com.stackracks.app.ui.components.ConfirmDialog
import com.stackracks.app.ui.components.EmptyState
import com.stackracks.app.ui.components.ErrorState
import com.stackracks.app.ui.components.LoadingState
import com.stackracks.app.ui.components.TitledCard
import com.stackracks.app.ui.components.UiIcon
import com.stackracks.app.ui.components.UiIcons
import com.stackracks.app.ui.transactions.CategoryPicker
import com.stackracks.app.ui.transactions.countLabel
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class RuleDelete(val rule: Rule, val saving: Boolean = false, val error: String? = null)

data class RulesUiState(
    val rules: Load<List<Rule>> = Load.Loading,
    val categories: List<Category> = emptyList(),
    val saving: Long? = null,
    val error: String? = null,
    val deleting: RuleDelete? = null,
) {
    /** Expense first, then income and transfers, by name (like the category menus elsewhere). */
    val pickable: List<Category>
        get() = categories.sortedWith(compareBy<Category>({ if (it.kind == CategoryKind.expense) 0 else if (it.kind == CategoryKind.income) 1 else 2 }, { it.name.lowercase() }))
}

@HiltViewModel
class RulesViewModel @Inject constructor(
    private val repo: RulesRepository,
    categories: CategoryRepository,
) : ViewModel() {
    private val _state = MutableStateFlow(RulesUiState())
    val state: StateFlow<RulesUiState> = _state.asStateFlow()

    init {
        load()
        viewModelScope.launch { runCatching { categories.categories() }.onSuccess { c -> _state.update { it.copy(categories = c) } } }
    }

    fun retry() {
        _state.update { it.copy(rules = Load.Loading) }
        load()
    }

    private fun load() {
        viewModelScope.launch {
            val r = try {
                Load.Ready(repo.rules())
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                Load.Failed(e.userMessage())
            }
            _state.update { it.copy(rules = r) }
        }
    }

    /** Re-points a rule; its transactions (past and future) follow, except ones set by hand. */
    fun setCategory(rule: Rule, categoryId: Long) {
        if (categoryId == rule.category.id || _state.value.saving != null) return
        _state.update { it.copy(saving = rule.id, error = null) }
        viewModelScope.launch {
            try {
                val updated = repo.setCategory(rule.id, categoryId)
                _state.update { s ->
                    s.copy(saving = null, rules = (s.rules as? Load.Ready)?.value?.map { if (it.id == updated.id) updated else it }?.let { Load.Ready(it) } ?: s.rules)
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { it.copy(saving = null, error = e.userMessage()) }
            }
        }
    }

    fun askDelete(rule: Rule) = _state.update { it.copy(deleting = RuleDelete(rule)) }
    fun cancelDelete() = _state.update { if (it.deleting?.saving == true) it else it.copy(deleting = null) }

    fun confirmDelete() {
        val d = _state.value.deleting ?: return
        if (d.saving) return
        _state.update { it.copy(deleting = d.copy(saving = true)) }
        viewModelScope.launch {
            try {
                repo.delete(d.rule.id)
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

@Composable
fun RulesRoute(contentPadding: PaddingValues, viewModel: RulesViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    RulesScreen(state, contentPadding, viewModel)
    state.deleting?.let { d ->
        ConfirmDialog(
            title = "Delete the rule for “${d.rule.label}”?",
            text = "Its transactions go back to the bank's category. Transactions you categorized by hand keep their category.",
            confirmLabel = "Delete rule",
            saving = d.saving,
            error = d.error,
            onConfirm = viewModel::confirmDelete,
            onDismiss = viewModel::cancelDelete,
        )
    }
}

@Composable
fun RulesScreen(state: RulesUiState, contentPadding: PaddingValues, vm: RulesViewModel?) {
    LazyColumn(Modifier.fillMaxSize().padding(contentPadding), contentPadding = PaddingValues(16.dp, 4.dp, 16.dp, 24.dp)) {
        item {
            TitledCard(
                "Merchant rules",
                subtitle = "A rule puts every transaction from a merchant, past and future, in one category. A category you pick by hand on a transaction still wins.",
            ) {
                when (val load = state.rules) {
                    Load.Loading -> LoadingState()
                    is Load.Failed -> ErrorState(load.message, { vm?.retry() })
                    is Load.Ready -> {
                        if (load.value.isEmpty()) EmptyState("No rules yet. Create one by ticking “Create a rule” when you change a transaction's category.")
                        state.error?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
                        load.value.forEachIndexed { i, r ->
                            if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                            RuleRow(r, state, vm)
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun RuleRow(r: Rule, state: RulesUiState, vm: RulesViewModel?) {
    Column(Modifier.padding(vertical = 6.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(r.label, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text(countLabel(r.transactionCount.toInt()), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            IconButton(onClick = { vm?.askDelete(r) }) { UiIcon(UiIcons.Delete, "Delete rule for ${r.label}", size = 18.dp, tint = MaterialTheme.colorScheme.onSurfaceVariant) }
        }
        // The rule's own category stays pickable even if the list hasn't loaded.
        val choices = state.pickable.ifEmpty { listOf(r.category) }
        CategoryPicker(r.category.id, choices, enabled = state.saving == null) { id -> vm?.setCategory(r, id) }
    }
}
