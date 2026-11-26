package com.stackracks.app.ui.settings

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.lifecycle.viewmodel.compose.hiltViewModel
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import com.stackracks.api.models.Tag
import com.stackracks.app.server.TagsRepository
import com.stackracks.app.server.userMessage
import com.stackracks.app.ui.Load
import com.stackracks.app.ui.components.ConfirmDialog
import com.stackracks.app.ui.components.EmptyState
import com.stackracks.app.ui.components.ErrorState
import com.stackracks.app.ui.components.FormDialog
import com.stackracks.app.ui.components.LoadingState
import com.stackracks.app.ui.components.SymbolIcon
import com.stackracks.app.ui.components.TitledCard
import com.stackracks.app.ui.components.UiIcon
import com.stackracks.app.ui.components.UiIcons
import com.stackracks.app.ui.transactions.TAG_NAME_MAX
import com.stackracks.app.ui.transactions.cleanTagName
import com.stackracks.app.ui.transactions.countLabel
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

data class TagRename(val tag: Tag, val name: String, val saving: Boolean = false, val error: String? = null)
data class TagDelete(val tag: Tag, val saving: Boolean = false, val error: String? = null)

data class TagsUiState(
    val tags: Load<List<Tag>> = Load.Loading,
    val renaming: TagRename? = null,
    val deleting: TagDelete? = null,
)

/** What deleting a tag does, in words (web deleteMessage). */
fun tagDeleteMessage(t: Tag): String = buildList {
    add("It comes off ${countLabel(t.transactionCount.toInt())}; the transactions stay.")
    if (t.cashEntryCount > 0) add("Its ${countLabel(t.cashEntryCount.toInt(), "cash entry", "cash entries")} will be deleted.")
    add("This can't be undone.")
}.joinToString(" ")

@HiltViewModel
class TagsViewModel @Inject constructor(private val repo: TagsRepository) : ViewModel() {
    private val _state = MutableStateFlow(TagsUiState())
    val state: StateFlow<TagsUiState> = _state.asStateFlow()

    init {
        load()
    }

    fun retry() {
        _state.update { it.copy(tags = Load.Loading) }
        load()
    }

    private fun load() {
        viewModelScope.launch {
            val r = try {
                Load.Ready(repo.tags())
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                Load.Failed(e.userMessage())
            }
            _state.update { it.copy(tags = r) }
        }
    }

    fun startRename(t: Tag) = _state.update { it.copy(renaming = TagRename(t, t.name)) }
    fun setName(v: String) = _state.update { s -> s.copy(renaming = s.renaming?.copy(name = v.take(TAG_NAME_MAX), error = null)) }
    fun cancelRename() = _state.update { if (it.renaming?.saving == true) it else it.copy(renaming = null) }

    fun saveRename() {
        val r = _state.value.renaming ?: return
        val name = cleanTagName(r.name)
        if (name.isEmpty() || r.saving) return
        if (name == r.tag.name) return _state.update { it.copy(renaming = null) }
        _state.update { it.copy(renaming = r.copy(saving = true)) }
        viewModelScope.launch {
            try {
                repo.rename(r.tag.id, name)
                _state.update { it.copy(renaming = null) }
                load()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _state.update { s -> s.copy(renaming = s.renaming?.copy(saving = false, error = e.userMessage())) }
            }
        }
    }

    fun askDelete(t: Tag) = _state.update { it.copy(deleting = TagDelete(t)) }
    fun cancelDelete() = _state.update { if (it.deleting?.saving == true) it else it.copy(deleting = null) }

    fun confirmDelete() {
        val d = _state.value.deleting ?: return
        if (d.saving) return
        _state.update { it.copy(deleting = d.copy(saving = true)) }
        viewModelScope.launch {
            try {
                repo.delete(d.tag.id)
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
fun TagsRoute(contentPadding: PaddingValues, onOpenReport: (Tag) -> Unit, viewModel: TagsViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    TagsScreen(state, contentPadding, viewModel, onOpenReport)
    state.renaming?.let { r ->
        FormDialog(
            title = "Rename tag",
            saveLabel = "Save",
            canSave = cleanTagName(r.name).isNotEmpty(),
            saving = r.saving,
            error = r.error,
            onSave = viewModel::saveRename,
            onDismiss = viewModel::cancelRename,
        ) {
            Text("Its transactions and cash keep the tag under the new name.", style = MaterialTheme.typography.bodyMedium)
            OutlinedTextField(
                value = r.name,
                onValueChange = viewModel::setName,
                label = { Text("Name") },
                singleLine = true,
                enabled = !r.saving,
                keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Words),
                modifier = Modifier.fillMaxWidth(),
            )
        }
    }
    state.deleting?.let { d ->
        ConfirmDialog(
            title = "Delete the tag “${d.tag.name}”?",
            text = tagDeleteMessage(d.tag),
            confirmLabel = "Delete tag",
            saving = d.saving,
            error = d.error,
            onConfirm = viewModel::confirmDelete,
            onDismiss = viewModel::cancelDelete,
        )
    }
}

@Composable
fun TagsScreen(state: TagsUiState, contentPadding: PaddingValues, vm: TagsViewModel?, onOpenReport: (Tag) -> Unit = {}) {
    LazyColumn(Modifier.fillMaxSize().padding(contentPadding), contentPadding = PaddingValues(16.dp, 4.dp, 16.dp, 24.dp)) {
        item {
            TitledCard(
                "Tags",
                subtitle = "Tags group transactions across categories and months, like a trip. Add one by typing a new tag on a transaction. Tap a tag for its report.",
            ) {
                when (val load = state.tags) {
                    Load.Loading -> LoadingState()
                    is Load.Failed -> ErrorState(load.message, { vm?.retry() })
                    is Load.Ready -> {
                        if (load.value.isEmpty()) EmptyState("No tags yet. Edit a transaction and type a tag, or select several on Transactions and tag them together.")
                        load.value.forEachIndexed { i, t ->
                            if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                                Row(
                                    Modifier.weight(1f).clickable(onClickLabel = "Open its report") { onOpenReport(t) }.padding(vertical = 8.dp),
                                    verticalAlignment = Alignment.CenterVertically,
                                    horizontalArrangement = Arrangement.spacedBy(10.dp),
                                ) {
                                    SymbolIcon("sell", MaterialTheme.colorScheme.onSurfaceVariant, size = 18.sp)
                                    Column(Modifier.weight(1f)) {
                                        Text(t.name, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                        Text(
                                            countLabel(t.transactionCount.toInt()) + if (t.cashEntryCount > 0) " · " + countLabel(t.cashEntryCount.toInt(), "cash entry", "cash entries") else "",
                                            style = MaterialTheme.typography.bodySmall,
                                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                                        )
                                    }
                                }
                                IconButton(onClick = { vm?.startRename(t) }) { UiIcon(UiIcons.Edit, "Rename ${t.name}", size = 18.dp, tint = MaterialTheme.colorScheme.onSurfaceVariant) }
                                IconButton(onClick = { vm?.askDelete(t) }) { UiIcon(UiIcons.Delete, "Delete ${t.name}", size = 18.dp, tint = MaterialTheme.colorScheme.onSurfaceVariant) }
                            }
                        }
                    }
                }
            }
        }
    }
}
