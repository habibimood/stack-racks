package com.stackracks.app.ui.settings

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Button
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.hilt.lifecycle.viewmodel.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.stackracks.api.models.Category
import com.stackracks.app.ui.Load
import com.stackracks.app.ui.components.ColorDialog
import com.stackracks.app.ui.components.ColorSwatch
import com.stackracks.app.ui.components.ConfirmDialog
import com.stackracks.app.ui.components.EmptyState
import com.stackracks.app.ui.components.ErrorState
import com.stackracks.app.ui.components.FormDialog
import com.stackracks.app.ui.components.IconButtonSwatch
import com.stackracks.app.ui.components.IconDialog
import com.stackracks.app.ui.components.LoadingState
import com.stackracks.app.ui.components.SymbolIcon
import com.stackracks.app.ui.components.TitledCard
import com.stackracks.app.ui.components.UiIcon
import com.stackracks.app.ui.components.UiIcons

/** Settings, Categories: Expenses, Income, Transfers, each opening its list. */
@Composable
fun CategoriesRoute(contentPadding: PaddingValues, onKind: (String) -> Unit, viewModel: CategoriesViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    Column(Modifier.fillMaxSize().padding(contentPadding).padding(16.dp), verticalArrangement = Arrangement.spacedBy(16.dp)) {
        Text(
            "Rename any category and pick its color and icon; they're used everywhere. Categories you create can also change type or be deleted.",
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        when (val load = state.categories) {
            Load.Loading -> LoadingState()
            is Load.Failed -> ErrorState(load.message, viewModel::retry)
            is Load.Ready -> LinkList(
                KINDS.map { k ->
                    val n = load.value.count { it.kind == k.kind }
                    SettingsLink(k.icon, k.title, "$n ${if (n == 1) "category" else "categories"}") { onKind(k.route) }
                },
            )
        }
    }
}

/** One kind's categories: color, icon, name, edit, and delete for custom ones. */
@Composable
fun CategoryKindRoute(contentPadding: PaddingValues, kind: String?, viewModel: CategoriesViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    val info = kindInfo(kind)
    CategoryKindScreen(state, info, contentPadding, viewModel)
    state.form?.let { CategoryFormDialog(it, viewModel) }
    state.deleting?.let { d ->
        ConfirmDialog(
            title = "Delete “${d.category.name}”?",
            text = "This can't be undone. A category can only be deleted once no transactions or rules use it.",
            confirmLabel = "Delete category",
            saving = d.saving,
            error = d.error,
            onConfirm = viewModel::confirmDelete,
            onDismiss = viewModel::cancelDelete,
        )
    }
    state.colorFor?.let { c -> ColorDialog("Color for ${c.name}", c.color, onPick = viewModel::setColor, onDismiss = { viewModel.pickColor(null) }) }
    state.iconFor?.let { c -> IconDialog("Icon for ${c.name}", c.icon, c.color, onPick = viewModel::setIcon, onDismiss = { viewModel.pickIcon(null) }) }
}

@Composable
fun CategoryKindScreen(state: CategoriesUiState, info: KindInfo, contentPadding: PaddingValues, vm: CategoriesViewModel?) {
    LazyColumn(
        Modifier.fillMaxSize().padding(contentPadding),
        contentPadding = PaddingValues(16.dp, 4.dp, 16.dp, 24.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        item {
            TitledCard(
                info.title,
                subtitle = info.description,
                action = {
                    Button(onClick = { vm?.startNew(info.kind) }) {
                        UiIcon(UiIcons.Add, null, size = 18.dp)
                        Text("New", Modifier.padding(start = 4.dp))
                    }
                },
            ) {
                when (val load = state.categories) {
                    Load.Loading -> LoadingState()
                    is Load.Failed -> ErrorState(load.message, { vm?.retry() })
                    is Load.Ready -> {
                        val list = state.of(info.kind)
                        if (list.isEmpty()) EmptyState("No ${info.title.lowercase()} categories yet.")
                        list.forEachIndexed { i, c ->
                            if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                            CategoryRow(c, saving = state.saving == c.id, vm)
                        }
                        state.error?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
                    }
                }
            }
        }
    }
}

@Composable
private fun CategoryRow(c: Category, saving: Boolean, vm: CategoriesViewModel?) {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        ColorSwatch(c.color, "Color for ${c.name}", enabled = !saving) { vm?.pickColor(c) }
        IconButtonSwatch(c.icon, c.color, "Icon for ${c.name}", enabled = !saving) { vm?.pickIcon(c) }
        Column(Modifier.weight(1f)) {
            Text(c.name, style = MaterialTheme.typography.bodyMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (c.defaultName != null && c.defaultName != c.name) {
                Text("Bank name: ${c.defaultName}", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
        }
        if (c.custom) {
            Surface(shape = RoundedCornerShape(50), color = MaterialTheme.colorScheme.surfaceVariant) {
                Text("Custom", Modifier.padding(horizontal = 8.dp), style = MaterialTheme.typography.labelSmall)
            }
        }
        IconButton(onClick = { vm?.startEdit(c) }) { UiIcon(UiIcons.Edit, "Edit ${c.name}", size = 18.dp, tint = MaterialTheme.colorScheme.onSurfaceVariant) }
        if (c.custom) {
            IconButton(onClick = { vm?.askDelete(c) }) { UiIcon(UiIcons.Delete, "Delete ${c.name}", size = 18.dp, tint = MaterialTheme.colorScheme.onSurfaceVariant) }
        }
    }
}

@Composable
private fun CategoryFormDialog(f: CategoryForm, vm: CategoriesViewModel) {
    var pickingColor by remember { mutableStateOf(false) }
    var pickingIcon by remember { mutableStateOf(false) }
    var kindMenu by remember { mutableStateOf(false) }
    val color = f.color ?: "#9ca3af"
    val defaultName = f.category?.defaultName
    FormDialog(
        title = if (f.category == null) "New category" else "Edit category",
        saveLabel = if (f.category == null) "Create" else "Save",
        canSave = f.trimmed.isNotEmpty(),
        saving = f.saving,
        error = f.error,
        onSave = vm::saveForm,
        onDismiss = vm::cancelForm,
    ) {
        Text(
            if (f.category != null) "Transactions and rules in this category follow the change." else "Add your own category to sort transactions the way you think about them.",
            style = MaterialTheme.typography.bodyMedium,
        )
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            ColorSwatch(color, if (f.color == null) "Category color (automatic)" else "Category color", enabled = !f.saving) { pickingColor = true }
            IconButtonSwatch(f.icon, f.color ?: "#9ca3af", "Category icon", enabled = !f.saving) { pickingIcon = true }
            OutlinedTextField(
                value = f.name,
                onValueChange = { v -> vm.updateForm { it.copy(name = v.take(CATEGORY_NAME_MAX)) } },
                label = { Text("Name") },
                placeholder = { Text(defaultName ?: "e.g. Coffee") },
                singleLine = true,
                enabled = !f.saving,
                keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Words),
                modifier = Modifier.weight(1f),
            )
        }
        if (f.builtIn && defaultName != null) {
            Text("The bank calls it $defaultName. Renaming doesn't change which transactions land here.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (f.trimmed != defaultName) {
                TextButton(onClick = { vm.updateForm { it.copy(name = defaultName) } }, enabled = !f.saving) { Text("Reset to $defaultName") }
            }
        }
        val info = KINDS.first { it.kind == f.kind }
        Box {
            OutlinedTextField(
                value = info.label,
                onValueChange = {},
                readOnly = true,
                enabled = !f.saving && !f.builtIn,
                label = { Text("Type") },
                trailingIcon = { SymbolIcon("expand_more", MaterialTheme.colorScheme.onSurfaceVariant) },
                singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
            Box(Modifier.matchParentSize().clickable(enabled = !f.saving && !f.builtIn, role = Role.DropdownList) { kindMenu = true })
            DropdownMenu(expanded = kindMenu, onDismissRequest = { kindMenu = false }) {
                KINDS.forEach { k ->
                    DropdownMenuItem(text = { Text(k.label) }, onClick = {
                        kindMenu = false
                        vm.updateForm { it.copy(kind = k.kind) }
                    })
                }
            }
        }
        Text(info.hint + if (f.builtIn) " Built-in categories keep their type." else "", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
    if (pickingColor) ColorDialog("Category color", color, onPick = { c -> pickingColor = false; vm.updateForm { it.copy(color = c) } }, onDismiss = { pickingColor = false })
    if (pickingIcon) IconDialog("Category icon", f.icon, color, onPick = { i -> pickingIcon = false; vm.updateForm { it.copy(icon = i) } }, onDismiss = { pickingIcon = false })
}
