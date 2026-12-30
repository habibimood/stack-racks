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
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AssistChip
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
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
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.stackracks.api.models.Category
import com.stackracks.api.models.CategoryKind
import com.stackracks.api.models.PaybackTargetListTargetsInner
import com.stackracks.api.models.Tag
import com.stackracks.app.money.formatCents
import com.stackracks.app.money.formatDay
import com.stackracks.app.ui.Load
import com.stackracks.app.ui.components.CategoryBadge
import com.stackracks.app.ui.components.SymbolIcon
import com.stackracks.app.ui.components.UiIcon
import com.stackracks.app.ui.components.UiIcons
import com.stackracks.app.ui.theme.money

/**
 * Edits what the owner may change on a transaction (CLAUDE.md): display name, category
 * (optionally as a merchant rule), tag, notes, and (on money received from a person) what it
 * pays back. Sends only what changed. On a withdrawal, [cash] adds its cash spending.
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
    cash: CashLineHandlers? = null,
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

            if (canBePayback(t)) PaybackSection(edit, onChange)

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
                Button(onClick = onSave, enabled = !edit.saving && !d.paybackBlocked) {
                    if (edit.saving) CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp) else Text("Save")
                }
            }

            if (t.cashWithdrawal && cash != null) CashLinesSection(edit, categories.filter { it.kind == CategoryKind.expense }, cash)
        }
    }
}

/**
 * The cash spending on a withdrawal: what the cash went on, each line in its own category.
 * Changes save right away, apart from the Save button above.
 */
@Composable
private fun CashLinesSection(edit: EditState, expenses: List<Category>, cash: CashLineHandlers) {
    val t = edit.transaction
    val lines = (edit.cashLines as? Load.Ready)?.value.orEmpty()
    val room = cashRoom(t, lines)
    val c = edit.cashEdit
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        HorizontalDivider()
        Text("Cash spending", style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.Bold)
        Text(
            "What you spent this cash on. Each line counts in its category in this withdrawal's month; the rest stays in ${t.category?.name ?: "its category"}. Saved right away.",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        when (val l = edit.cashLines) {
            null, Load.Loading -> Text("Loading cash spending\u2026", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            is Load.Failed -> Text("Couldn't load the cash spending. ${l.message}", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
            is Load.Ready -> Unit
        }
        lines.forEach { e ->
            if (c?.entry?.id == e.id) {
                CashLineForm(c, room + e.amountCents, expenses, cash)
            } else {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    CategoryBadge(e.category?.icon, e.category?.color, size = 26.dp)
                    Column(Modifier.weight(1f)) {
                        Text(e.description, style = MaterialTheme.typography.bodyMedium)
                        val counted = when {
                            e.appliedCents >= e.amountCents -> ""
                            e.appliedCents == 0L -> " · not counted right now"
                            else -> " · ${formatCents(e.appliedCents)} counted"
                        }
                        Text(
                            "${e.category?.name ?: "Uncategorized"} · ${formatDay(e.date)}$counted",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    Text(formatCents(-e.amountCents, plusSign = true), style = MaterialTheme.typography.bodyMedium)
                    IconButton(onClick = { cash.startCashLine(e) }, enabled = c == null) {
                        UiIcon(UiIcons.Edit, "Edit ${e.description}", size = 18.dp, tint = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    IconButton(onClick = { cash.deleteCashLine(e) }, enabled = c == null) {
                        UiIcon(UiIcons.Delete, "Delete ${e.description}", size = 18.dp, tint = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
        }
        edit.cashError?.let {
            Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall, modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite })
        }
        if (c != null && c.entry == null) {
            CashLineForm(c, room, expenses, cash)
        } else if (c == null) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(
                    if (room > 0) "${formatCents(room)} not accounted for" else "All of it is accounted for.",
                    Modifier.weight(1f),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                OutlinedButton(onClick = { cash.startCashLine(null) }, enabled = room > 0 && edit.cashLines is Load.Ready) { Text("Add cash spending") }
            }
        }
    }
}

@Composable
private fun CashLineForm(c: CashLineEdit, room: Long, expenses: List<Category>, cash: CashLineHandlers) {
    val d = c.draft
    val amountError = d.amountError(room)
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(
                value = d.amount,
                onValueChange = { v -> cash.updateCashLine { it.copy(amount = v) } },
                label = { Text("Amount spent") },
                placeholder = { Text("0.00") },
                isError = amountError != null,
                supportingText = amountError?.let { { Text(it) } },
                singleLine = true,
                enabled = !c.saving,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal),
                modifier = Modifier.weight(1f),
            )
            OutlinedTextField(
                value = d.date,
                onValueChange = { v -> cash.updateCashLine { it.copy(date = v.take(10)) } },
                label = { Text("Date") },
                placeholder = { Text("YYYY-MM-DD") },
                singleLine = true,
                enabled = !c.saving,
                modifier = Modifier.weight(1f),
            )
        }
        OutlinedTextField(
            value = d.description,
            onValueChange = { v -> cash.updateCashLine { it.copy(description = v.take(100)) } },
            label = { Text("What for") },
            placeholder = { Text("e.g. Taxi") },
            singleLine = true,
            enabled = !c.saving,
            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences),
            modifier = Modifier.fillMaxWidth(),
        )
        CategoryPicker(d.categoryId, expenses, enabled = !c.saving, emptyLabel = "Pick a category") { id -> cash.updateCashLine { it.copy(categoryId = id) } }
        c.error?.let {
            Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall, modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite })
        }
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End)) {
            TextButton(onClick = cash::cancelCashLine, enabled = !c.saving) { Text("Cancel") }
            Button(onClick = cash::saveCashLine, enabled = !c.saving && d.valid(room)) {
                if (c.saving) CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp) else Text(if (c.entry == null) "Add" else "Save")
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

/**
 * "Payback for": nothing, a purchase picked from the server's list (searchable), or the tag.
 * The server decides how much applies; this only picks.
 */
@Composable
private fun PaybackSection(edit: EditState, onChange: ((TransactionDraft) -> TransactionDraft) -> Unit) {
    val d = edit.draft
    val tagName = cleanTagName(d.tag)
    var open by remember { mutableStateOf(false) }
    val label = when (d.payback) {
        PaybackMode.None -> "Not a payback"
        PaybackMode.Purchase -> "A purchase"
        PaybackMode.Tag -> if (tagName.isEmpty()) "Its tag" else "The tag \u201c$tagName\u201d"
    }
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Box {
            OutlinedTextField(
                value = label,
                onValueChange = {},
                readOnly = true,
                enabled = !edit.saving,
                label = { Text("Payback for") },
                trailingIcon = { SymbolIcon("expand_more", MaterialTheme.colorScheme.onSurfaceVariant) },
                supportingText = {
                    Text(
                        when (d.payback) {
                            PaybackMode.Purchase -> "Lowers that purchase in its own month. Anything over what is left stays received money."
                            PaybackMode.Tag -> "Lowers the tag's spending, split across its categories, in this month."
                            PaybackMode.None -> "Money received from a person counts in cash flow, not as income."
                        },
                    )
                },
                singleLine = true,
                modifier = Modifier.fillMaxWidth(),
            )
            Box(
                Modifier
                    .matchParentSize()
                    .clickable(enabled = !edit.saving, onClickLabel = "Choose what this pays back", role = Role.DropdownList) { open = true },
            )
            DropdownMenu(expanded = open, onDismissRequest = { open = false }) {
                DropdownMenuItem(text = { Text("Not a payback") }, onClick = { onChange { it.copy(payback = PaybackMode.None) }; open = false })
                DropdownMenuItem(text = { Text("A purchase") }, onClick = { onChange { it.copy(payback = PaybackMode.Purchase) }; open = false })
                DropdownMenuItem(
                    text = { Text(if (tagName.isEmpty()) "Its tag (add a tag first)" else "The tag \u201c$tagName\u201d") },
                    enabled = tagName.isNotEmpty(),
                    onClick = { onChange { it.copy(payback = PaybackMode.Tag) }; open = false },
                )
            }
        }
        if (d.paybackBlocked) {
            Text("A tag payback needs a tag.", color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
        }
        if (d.payback == PaybackMode.Purchase) {
            PurchasePicker(edit.paybackTargets, d.paybackFor, enabled = !edit.saving) { id -> onChange { it.copy(paybackFor = id) } }
        }
    }
}

/** At most this many purchases are listed; searching narrows the rest. */
private const val PURCHASES_SHOWN = 40

@Composable
private fun PurchasePicker(
    targets: Load<List<PaybackTargetListTargetsInner>>?,
    selected: Long?,
    enabled: Boolean,
    onSelect: (Long) -> Unit,
) {
    var query by remember { mutableStateOf("") }
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        OutlinedTextField(
            value = query,
            onValueChange = { query = it },
            label = { Text("Search purchases") },
            leadingIcon = { SymbolIcon("search", MaterialTheme.colorScheme.onSurfaceVariant) },
            singleLine = true,
            enabled = enabled,
            modifier = Modifier.fillMaxWidth(),
        )
        when (targets) {
            null, Load.Loading -> Text("Loading purchases\u2026", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            is Load.Failed -> Text("Couldn't load purchases. ${targets.message}", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
            is Load.Ready -> {
                val shown = targets.value.filter { matchesSearch(it.transaction, query) }
                if (shown.isEmpty()) {
                    Text(
                        if (query.isBlank()) "No purchases to pick from." else "No purchase matches.",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                shown.take(PURCHASES_SHOWN).forEach { o ->
                    val p = o.transaction
                    Row(
                        Modifier
                            .fillMaxWidth()
                            .selectable(selected = p.id == selected, enabled = enabled, role = Role.RadioButton) { onSelect(p.id) }
                            .padding(vertical = 6.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        RadioButton(selected = p.id == selected, onClick = null, enabled = enabled)
                        Column(Modifier.weight(1f)) {
                            Text(titleOf(p), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
                            Text(formatDay(p.date), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        Column(horizontalAlignment = Alignment.End) {
                            Text(formatCents(p.amountCents), style = MaterialTheme.typography.bodyMedium)
                            if (o.remainingCents != -p.amountCents) {
                                Text("${formatCents(o.remainingCents)} left", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                        }
                    }
                }
            }
        }
    }
}
