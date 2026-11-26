package com.stackracks.app.ui.budget

import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.lifecycle.viewmodel.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.stackracks.api.models.BudgetBuilder
import com.stackracks.api.models.BudgetGroup
import com.stackracks.api.models.BudgetTemplate
import com.stackracks.app.money.formatCents
import com.stackracks.app.ui.Load
import com.stackracks.app.ui.components.CategoryBadge
import com.stackracks.app.ui.components.ErrorState
import com.stackracks.app.ui.components.LoadingState
import com.stackracks.app.ui.components.SymbolIcon
import com.stackracks.app.ui.components.TitledCard
import com.stackracks.app.ui.components.UiIcon
import com.stackracks.app.ui.components.UiIcons
import com.stackracks.app.ui.theme.money

@Composable
fun BuilderRoute(contentPadding: PaddingValues, onDone: (saved: Boolean) -> Unit, viewModel: BuilderViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    LaunchedEffect(state.saved) { if (state.saved) onDone(true) }
    BuilderScreen(state, contentPadding, viewModel, onCancel = { onDone(false) })
}

@Composable
fun BuilderScreen(state: BuilderUiState, contentPadding: PaddingValues, vm: BuilderViewModel?, onCancel: () -> Unit = {}) {
    Box(Modifier.fillMaxSize().padding(contentPadding)) {
        when (val load = state.data) {
            Load.Loading -> LoadingState()
            is Load.Failed -> ErrorState(load.message, { vm?.retry() })
            is Load.Ready -> {
                val b = load.value
                val income = state.income ?: return@Box
                LazyColumn(
                    Modifier.fillMaxSize(),
                    contentPadding = PaddingValues(16.dp, 4.dp, 16.dp, 24.dp),
                    verticalArrangement = Arrangement.spacedBy(14.dp),
                ) {
                    item {
                        Text(
                            (if (state.editing) "Change any budget below, or pick a template to start over." else "Pick your monthly income and a template, then adjust each category.") +
                                " Leave a category blank to give it no budget; its spending counts under “Other”.",
                            style = MaterialTheme.typography.bodyMedium,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                    item { IncomeCard(b, income, vm) }
                    item { TemplateCard(b, state, vm) }
                    GROUPS.forEach { g -> item(key = g.value) { GroupCard(g, b, state, vm) } }
                    item { SummaryCard(state, vm, onCancel) }
                }
            }
        }
    }
}

@Composable
private fun IncomeCard(b: BudgetBuilder, income: IncomeChoice, vm: BuilderViewModel?) {
    val i = b.income
    val months = b.historyMonths
    val options = buildList {
        if (i.plannedCents != null) add(Triple(IncomeSource.Planned, "Your saved income", i.plannedCents!!))
        if (i.recurringDeposits.isNotEmpty()) add(Triple(IncomeSource.Recurring, "Recurring deposits", incomeCents(b, income.copy(source = IncomeSource.Recurring)) ?: 0))
        add(Triple(IncomeSource.Average3, "3-month average", i.average3Cents))
        add(Triple(IncomeSource.Average6, "6-month average", i.average6Cents))
        add(Triple(IncomeSource.LastMonth, "Last month", i.lastMonthCents))
    }
    TitledCard(
        "Monthly income",
        subtitle = when {
            months == 0 -> "No full month of history yet, so type your income."
            months < 6 -> "Averages cover the $months full month${if (months == 1) "" else "s"} of history so far."
            else -> "Averages cover full months, not this one."
        },
    ) {
        Column {
            options.forEach { (source, label, cents) ->
                Choice(label, income.source == source, trailing = formatCents(cents)) { vm?.setIncome(income.copy(source = source)) }
                if (source == IncomeSource.Recurring && income.source == IncomeSource.Recurring) {
                    i.recurringDeposits.forEachIndexed { k, d ->
                        val on = income.deposits.getOrElse(k) { false }
                        Row(
                            Modifier
                                .fillMaxWidth()
                                .padding(start = 32.dp)
                                .toggleable(value = on, role = Role.Checkbox) { checked -> vm?.setIncome(income.copy(deposits = income.deposits.mapIndexed { j, v -> if (j == k) checked else v })) }
                                .padding(vertical = 4.dp),
                            verticalAlignment = Alignment.CenterVertically,
                        ) {
                            Checkbox(checked = on, onCheckedChange = null)
                            Column(Modifier.weight(1f).padding(start = 8.dp)) {
                                Text(d.name, style = MaterialTheme.typography.bodyMedium)
                                Text(
                                    "${cadenceLabel(d.cadence)}, about ${formatCents(d.typicalCents)} · ${d.occurrences} deposits",
                                    style = MaterialTheme.typography.bodySmall,
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                )
                            }
                            Text("${formatCents(d.monthlyCents)}/mo", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
            }
            Choice("Type an amount", income.source == IncomeSource.Custom) { vm?.setIncome(income.copy(source = IncomeSource.Custom), commit = false) }
            if (income.source == IncomeSource.Custom) {
                val invalid = incomeCents(b, income) == null
                OutlinedTextField(
                    value = income.custom,
                    onValueChange = { v -> vm?.setIncome(income.copy(source = IncomeSource.Custom, custom = v), commit = false) },
                    label = { Text("Monthly income") },
                    placeholder = { Text("0.00") },
                    prefix = { Text("$") },
                    isError = invalid,
                    supportingText = if (invalid) ({ Text("Enter an amount like 5000 or 4999.99.") }) else null,
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal, imeAction = ImeAction.Done),
                    keyboardActions = KeyboardActions(onDone = { vm?.commitIncome() }),
                    modifier = Modifier.fillMaxWidth().padding(start = 32.dp).onFocusChanged { if (!it.isFocused) vm?.commitIncome() },
                )
            }
        }
    }
}

@Composable
private fun Choice(label: String, selected: Boolean, trailing: String? = null, onClick: () -> Unit) {
    Row(
        Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).selectable(selected = selected, role = Role.RadioButton, onClick = onClick).padding(vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        RadioButton(selected = selected, onClick = null)
        Text(label, Modifier.weight(1f).padding(start = 8.dp), style = MaterialTheme.typography.bodyMedium)
        trailing?.let { Text(it, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold) }
    }
}

@Composable
private fun TemplateCard(b: BudgetBuilder, state: BuilderUiState, vm: BuilderViewModel?) {
    val template = state.template ?: b.template
    TitledCard(
        "Template",
        subtitle = if (state.editing) "Showing your current budgets. Picking a template replaces them with its amounts." else "Changing the template or income refills the amounts below.",
    ) {
        if (state.editing && template != BudgetTemplate.none) {
            OutlinedButton(onClick = { vm?.refill() }) { Text("Use ${TEMPLATES.first { it.value == template }.label} amounts") }
        }
        TEMPLATES.chunked(2).forEach { pair ->
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                pair.forEach { t ->
                    val on = template == t.value
                    Surface(
                        shape = RoundedCornerShape(12.dp),
                        color = if (on) MaterialTheme.colorScheme.primary.copy(alpha = 0.08f) else Color.Transparent,
                        modifier = Modifier
                            .weight(1f)
                            .border(1.dp, if (on) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.outline, RoundedCornerShape(12.dp))
                            .clip(RoundedCornerShape(12.dp))
                            .selectable(selected = on, role = Role.RadioButton) { vm?.setTemplate(t.value) },
                    ) {
                        Column(Modifier.padding(10.dp)) {
                            Text(t.label, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
                            Text(t.description, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
            }
        }
        b.targets?.let { t ->
            Text(
                "Targets: needs ${formatCents(t.needsCents)} · wants ${formatCents(t.wantsCents)} · savings ${formatCents(t.savingsCents)}",
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = if (state.refreshing) 0.5f else 1f),
            )
        }
    }
}

@Composable
private fun GroupCard(group: BudgetGroup, b: BudgetBuilder, state: BuilderUiState, vm: BuilderViewModel?) {
    var showUnused by remember { mutableStateOf(false) }
    val totals = state.totals
    val rows = b.categories.filter { it.category.budgetGroup == group }
    val used = rows.filterNot { isUnused(it, state.amounts[it.category.id]) }
    val unused = rows.filter { isUnused(it, state.amounts[it.category.id]) }
    val planned = totals.groups[group] ?: 0
    val target = b.targets?.let { when (group) { BudgetGroup.needs -> it.needsCents; BudgetGroup.wants -> it.wantsCents; else -> it.savingsCents } }
    val income = state.incomeNow
    // Money moved to linked savings is a transfer, not spending: with no categories here the
    // savings are whatever the budgets leave over.
    val leftOver = if (group == BudgetGroup.savings && rows.isEmpty() && income != null) maxOf(income - totals.budgetedCents, 0) else null
    val diff = if (target == null) 0 else (leftOver ?: planned) - target
    val note = when {
        leftOver != null -> if (diff >= 0) " · left over ${formatCents(leftOver)} covers it" else " · left over ${formatCents(leftOver)}, ${formatCents(-diff)} short"
        diff > 0 -> " · ${formatCents(diff)} over"
        diff < 0 -> " · ${formatCents(-diff)} under"
        else -> ""
    }
    val bad = if (leftOver != null) diff < 0 else diff > 0
    TitledCard(
        groupLabel(group),
        subtitle = "${rows.size} categor${if (rows.size == 1) "y" else "ies"}",
        action = { Text(formatCents(planned), style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold) },
    ) {
        if (target != null) {
            Text("Target ${formatCents(target)}$note", style = MaterialTheme.typography.bodySmall, color = if (bad) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant)
        }
        if (group == BudgetGroup.savings && state.goalsNeedCents > 0) {
            Text("Your goals need ${formatCents(state.goalsNeedCents)} this month.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        if (rows.isEmpty()) {
            Text(
                if (group == BudgetGroup.savings) "Money you move to your linked savings account is a transfer, not spending, so it doesn't get a budget. What's left of your income after these budgets is what you can save."
                else "No categories here. Move one in with the group menu on any row.",
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        (if (showUnused) used + unused else used).forEachIndexed { i, c ->
            if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            CategoryRow(c, state.amounts[c.category.id].orEmpty(), c.category.id in totals.invalid, state.movingCategory == c.category.id, vm)
        }
        if (unused.isNotEmpty()) {
            TextButton(onClick = { showUnused = !showUnused }) {
                Text(if (showUnused) "Hide categories with no spending" else "${unused.size} more with no spending in ${if (b.historyMonths > 0) "your history" else "the data"}")
            }
        }
        if (state.moveError != null && rows.any { it.category.id == state.movingCategory } ) {
            Text(state.moveError, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
        }
    }
}

@Composable
private fun CategoryRow(c: BuilderCategory, amount: String, invalid: Boolean, moving: Boolean, vm: BuilderViewModel?) {
    val check = amountCheck(amount)
    val cents = (check as? AmountCheck.Cents)?.cents
    val changed = check != AmountCheck.Invalid && cents != c.currentBudgetCents
    var menu by remember { mutableStateOf(false) }
    Column(Modifier.padding(vertical = 6.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            CategoryBadge(c.category.icon, c.category.color, size = 26.dp)
            Text(c.category.name, Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
            if (changed) {
                Surface(shape = RoundedCornerShape(50), color = MaterialTheme.colorScheme.surfaceVariant) {
                    Text(c.currentBudgetCents?.let { "Was ${formatCents(it)}" } ?: "New", Modifier.padding(horizontal = 8.dp), style = MaterialTheme.typography.labelSmall)
                }
            }
        }
        Text(
            "Last month ${formatCents(c.lastMonthCents)} · 3-mo avg ${formatCents(c.average3Cents)} · 6-mo avg ${formatCents(c.average6Cents)}" +
                if (!changed && c.currentBudgetCents != null) " · budget ${formatCents(c.currentBudgetCents!!)}" else "",
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        if (check == AmountCheck.Blank && c.transactionCount > 0) {
            Text("No budget: its spending counts under Other.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Box {
                OutlinedButton(onClick = { menu = true }, enabled = !moving, modifier = Modifier.width(124.dp).semantics { contentDescription = "Group for ${c.category.name}: ${groupLabel(c.category.budgetGroup)}" }) {
                    if (moving) CircularProgressIndicator(Modifier.width(16.dp), strokeWidth = 2.dp)
                    else Text(groupLabel(c.category.budgetGroup), Modifier.weight(1f))
                    SymbolIcon("expand_more", MaterialTheme.colorScheme.onSurface, size = 18.sp)
                }
                DropdownMenu(expanded = menu, onDismissRequest = { menu = false }) {
                    GROUPS.forEach { g ->
                        DropdownMenuItem(text = { Text(groupLabel(g)) }, onClick = {
                            menu = false
                            if (g != c.category.budgetGroup) vm?.moveCategory(c.category.id, g)
                        })
                    }
                }
            }
            OutlinedTextField(
                value = amount,
                onValueChange = { vm?.setAmount(c.category.id, it) },
                placeholder = { Text("No budget", textAlign = TextAlign.End, modifier = Modifier.fillMaxWidth()) },
                prefix = { Text("$") },
                isError = invalid,
                singleLine = true,
                textStyle = MaterialTheme.typography.bodyMedium.copy(textAlign = TextAlign.End),
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal),
                modifier = Modifier.weight(1f).semantics { contentDescription = "Budget for ${c.category.name}" },
            )
        }
    }
}

@Composable
private fun SummaryCard(state: BuilderUiState, vm: BuilderViewModel?, onCancel: () -> Unit) {
    val totals = state.totals
    val income = state.incomeNow
    val left = income?.let { it - totals.budgetedCents }
    val over = left != null && left < 0
    TitledCard(title = "Plan") {
        if (over) {
            Surface(shape = RoundedCornerShape(12.dp), color = MaterialTheme.colorScheme.error.copy(alpha = 0.12f)) {
                Row(Modifier.padding(10.dp), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    UiIcon(UiIcons.Warning, null, tint = MaterialTheme.colorScheme.error, size = 18.dp)
                    Text("Your budgets are ${formatCents(-left!!)} more than your income. You can still save.", style = MaterialTheme.typography.bodySmall)
                }
            }
        }
        Row {
            SummaryItem("Income", income?.let(::formatCents) ?: "—", Modifier.weight(1f))
            SummaryItem(if (over) "Over" else "Left", left?.let { formatCents(kotlin.math.abs(it)) } ?: "—", Modifier.weight(1f),
                if (over) MaterialTheme.colorScheme.error else if (left != null && left > 0) MaterialTheme.money.positive else null)
        }
        Row {
            GROUPS.forEach { g -> SummaryItem(groupLabel(g), formatCents(totals.groups[g] ?: 0), Modifier.weight(1f)) }
        }
        Text("Apply to", style = MaterialTheme.typography.labelLarge)
        Column {
            Choice("Every month from now on", !state.allMonths) { vm?.setAllMonths(false) }
            Choice("All months, including past", state.allMonths) { vm?.setAllMonths(true) }
        }
        if (totals.invalid.isNotEmpty()) {
            Text("Fix the highlighted amounts (like 250 or 249.99, up to $10,000,000).", color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
        }
        state.saveError?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp, Alignment.End)) {
            TextButton(onClick = onCancel, enabled = !state.saving) { Text("Cancel") }
            Button(onClick = { vm?.save() }, enabled = !state.blocked && !state.saving) {
                if (state.saving) CircularProgressIndicator(Modifier.width(18.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.onPrimary) else Text("Save budget")
            }
        }
    }
}

@Composable
private fun SummaryItem(label: String, value: String, modifier: Modifier, color: Color? = null) {
    Column(modifier) {
        Text(label, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Text(value, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold, color = color ?: MaterialTheme.colorScheme.onSurface)
    }
}
