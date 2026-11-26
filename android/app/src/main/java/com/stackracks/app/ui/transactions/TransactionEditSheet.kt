package com.stackracks.app.ui.transactions

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.SheetValue
import androidx.compose.material3.rememberBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.unit.dp
import com.stackracks.api.models.Category
import com.stackracks.api.models.Tag
import com.stackracks.app.money.formatCents
import com.stackracks.app.money.formatDay
import com.stackracks.app.ui.components.CategoryBadge
import com.stackracks.app.ui.components.SymbolIcon
import com.stackracks.app.ui.theme.money

/**
 * Edits what the owner may change on a transaction (CLAUDE.md): display name, category
 * (optionally as a merchant rule), tag, and notes. Sends only what changed.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TransactionEditSheet(
    edit: EditState,
    categories: List<Category>,
    tags: List<Tag>,
    account: String?,
    onChange: ((TransactionDraft) -> TransactionDraft) -> Unit,
    onSave: () -> Unit,
    onDismiss: () -> Unit,
) {
    val t = edit.transaction
    val d = edit.draft
    val sheet = rememberBottomSheetState(
        initialValue = SheetValue.Hidden,
        enabledValues = setOf(SheetValue.Hidden, SheetValue.Expanded),
    )
    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = sheet) {
        Column(
            Modifier
                .fillMaxWidth()
                .imePadding()
                .verticalScroll(rememberScrollState())
                .padding(start = 20.dp, end = 20.dp, bottom = 24.dp),
            verticalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Column {
                Row(verticalAlignment = Alignment.Top) {
                    Text(titleOf(t), Modifier.weight(1f), style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                    Text(
                        formatCents(t.amountCents, plusSign = true),
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.Bold,
                        color = if (t.amountCents > 0) MaterialTheme.money.positive else MaterialTheme.colorScheme.onSurface,
                    )
                }
                Text(
                    listOfNotNull(formatDay(t.date), account, if (t.pending) "Pending" else null).joinToString(" · "),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Text(
                    "Bank: ${bankName(t)}",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }

            OutlinedTextField(
                value = d.name,
                onValueChange = { v -> onChange { it.copy(name = v.take(NAME_MAX)) } },
                label = { Text("Name") },
                placeholder = { Text(t.merchantName ?: t.description) },
                supportingText = { Text("Leave blank to show the bank's name.") },
                singleLine = true,
                enabled = !edit.saving,
                keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Words),
                modifier = Modifier.fillMaxWidth(),
            )

            CategoryPicker(d.categoryId, categories, enabled = !edit.saving) { id -> onChange { it.copy(categoryId = id) } }

            val categoryChanged = d.categoryId != null && d.categoryId != t.category?.id
            if (categoryChanged) {
                Row(verticalAlignment = Alignment.Top) {
                    Checkbox(
                        checked = d.createRule,
                        onCheckedChange = { v -> onChange { it.copy(createRule = v) } },
                        enabled = !edit.saving,
                    )
                    Column(Modifier.padding(top = 12.dp)) {
                        Text("Create a rule for ${bankName(t)}", style = MaterialTheme.typography.bodyMedium)
                        Text(
                            "Every transaction from this merchant, past and future, gets this category.",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
            }

            TagField(d.tag, tags, enabled = !edit.saving) { v -> onChange { it.copy(tag = v) } }

            OutlinedTextField(
                value = d.notes,
                onValueChange = { v -> onChange { it.copy(notes = v.take(NOTES_MAX)) } },
                label = { Text("Notes") },
                minLines = 2,
                maxLines = 6,
                enabled = !edit.saving,
                keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences),
                modifier = Modifier.fillMaxWidth(),
            )

            if (edit.error != null) {
                Text(
                    edit.error,
                    color = MaterialTheme.colorScheme.error,
                    style = MaterialTheme.typography.bodyMedium,
                    modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                )
            }

            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End)) {
                TextButton(onClick = onDismiss, enabled = !edit.saving) { Text("Cancel") }
                Button(onClick = onSave, enabled = !edit.saving) {
                    if (edit.saving) CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp) else Text("Save")
                }
            }
        }
    }
}

@Composable
internal fun CategoryPicker(selectedId: Long?, categories: List<Category>, enabled: Boolean, emptyLabel: String = "Uncategorized", onSelect: (Long) -> Unit) {
    var open by remember { mutableStateOf(false) }
    val selected = categories.firstOrNull { it.id == selectedId }
    Box {
        OutlinedTextField(
            value = selected?.name ?: emptyLabel,
            onValueChange = {},
            readOnly = true,
            enabled = enabled,
            label = { Text("Category") },
            leadingIcon = { Box(Modifier.padding(start = 8.dp)) { CategoryBadge(selected?.icon, selected?.color, size = 26.dp) } },
            trailingIcon = { SymbolIcon("expand_more", MaterialTheme.colorScheme.onSurfaceVariant) },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        // A read-only field swallows taps; this layer opens the menu instead.
        Box(
            Modifier
                .matchParentSize()
                .clickable(enabled = enabled, onClickLabel = "Choose a category", role = Role.DropdownList) { open = true },
        )
        DropdownMenu(expanded = open, onDismissRequest = { open = false }, modifier = Modifier.heightIn(max = 420.dp)) {
            categories.forEach { c ->
                DropdownMenuItem(
                    text = { Text(c.name) },
                    leadingIcon = { CategoryBadge(c.icon, c.color, size = 26.dp) },
                    onClick = {
                        onSelect(c.id)
                        open = false
                    },
                )
            }
        }
    }
}

/** Type a tag; existing ones that match are suggested. A new name creates the tag on save. */
@Composable
internal fun TagField(value: String, tags: List<Tag>, enabled: Boolean, onChange: (String) -> Unit) {
    val typed = cleanTagName(value)
    val suggestions = tags
        .filter { !it.name.equals(typed, ignoreCase = true) && (typed.isEmpty() || it.name.contains(typed, ignoreCase = true)) }
        .sortedByDescending { it.transactionCount }
        .take(6)
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        OutlinedTextField(
            value = value,
            onValueChange = { onChange(it.take(TAG_NAME_MAX)) },
            label = { Text("Tag") },
            placeholder = { Text("No tag. Type to add one, e.g. New York Trip") },
            leadingIcon = { SymbolIcon("sell", MaterialTheme.colorScheme.onSurfaceVariant) },
            trailingIcon = if (value.isNotEmpty() && enabled) {
                { IconButton(onClick = { onChange("") }, modifier = Modifier.semantics { contentDescription = "Clear tag" }) { SymbolIcon("close", MaterialTheme.colorScheme.onSurfaceVariant) } }
            } else null,
            singleLine = true,
            enabled = enabled,
            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Words),
            modifier = Modifier.fillMaxWidth(),
        )
        if (enabled && suggestions.isNotEmpty()) {
            FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                suggestions.forEach { tag -> AssistChip(onClick = { onChange(tag.name) }, label = { Text(tag.name) }) }
            }
        }
    }
}
