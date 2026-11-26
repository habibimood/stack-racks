package com.stackracks.app.ui.reports

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.lifecycle.viewmodel.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.stackracks.api.models.CashEntry
import com.stackracks.api.models.MonthlyReport
import com.stackracks.api.models.ReportTotals
import com.stackracks.api.models.ReportView
import com.stackracks.api.models.TagReport
import com.stackracks.app.money.formatCents
import com.stackracks.app.money.formatDay
import com.stackracks.app.money.formatMonth
import com.stackracks.app.money.formatShare
import com.stackracks.app.ui.Load
import com.stackracks.app.ui.components.CategoryBadge
import com.stackracks.app.ui.components.ConfirmDialog
import com.stackracks.app.ui.components.DateField
import com.stackracks.app.ui.components.Donut
import com.stackracks.app.ui.components.DonutSlice
import com.stackracks.app.ui.components.EmptyState
import com.stackracks.app.ui.components.ErrorState
import com.stackracks.app.ui.components.FormDialog
import com.stackracks.app.ui.components.LoadingState
import com.stackracks.app.ui.components.MonthSwitcher
import com.stackracks.app.ui.components.StatCard
import com.stackracks.app.ui.components.StatGrid
import com.stackracks.app.ui.components.SymbolIcon
import com.stackracks.app.ui.components.TitledCard
import com.stackracks.app.ui.components.Treemap
import com.stackracks.app.ui.components.UiIcon
import com.stackracks.app.ui.components.UiIcons
import com.stackracks.app.ui.components.parseHexColor
import com.stackracks.app.ui.dashboard.Slice
import com.stackracks.app.ui.dashboard.toSlices
import com.stackracks.app.ui.theme.money
import com.stackracks.app.ui.transactions.TransactionEditSheet
import com.stackracks.app.ui.transactions.TransactionRow
import com.stackracks.app.ui.transactions.countLabel

@Composable
fun ReportsRoute(contentPadding: PaddingValues, viewModel: ReportsViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    ReportsScreen(state, contentPadding, viewModel)
    state.sheet?.let { sheet ->
        CategoryTransactionsSheet(sheet, state.accountNames, onOpen = viewModel::startEdit, onDismiss = viewModel::closeCategory)
    }
    state.editing?.let { edit ->
        TransactionEditSheet(
            edit = edit,
            categories = state.pickable,
            tags = (state.tags as? Load.Ready)?.value.orEmpty(),
            account = state.accountNames[edit.transaction.accountId],
            onChange = viewModel::updateDraft,
            onSave = viewModel::saveEdit,
            onDismiss = viewModel::cancelEdit,
        )
    }
    state.cashEdit?.let { edit ->
        CashEntryDialog(edit, onChange = viewModel::updateCash, onSave = viewModel::saveCash, onDismiss = viewModel::cancelCash)
    }
    state.cashDelete?.let { del ->
        ConfirmDialog(
            title = "Delete “${del.entry.description}”?",
            text = "${formatCents(del.entry.amountCents)} on ${formatDay(del.entry.date)}. This can't be undone.",
            confirmLabel = "Delete cash entry",
            saving = del.saving,
            error = del.error,
            onConfirm = viewModel::confirmDeleteCash,
            onDismiss = viewModel::cancelDeleteCash,
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ReportsScreen(state: ReportsUiState, contentPadding: PaddingValues, vm: ReportsViewModel?) {
    LazyColumn(
        Modifier.fillMaxSize().padding(contentPadding),
        contentPadding = PaddingValues(16.dp, 4.dp, 16.dp, 24.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        item {
            SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
                ReportMode.entries.forEachIndexed { i, m ->
                    SegmentedButton(
                        selected = state.mode == m,
                        onClick = { vm?.setMode(m) },
                        shape = SegmentedButtonDefaults.itemShape(i, ReportMode.entries.size),
                        icon = {},
                    ) { Text(m.label) }
                }
            }
        }
        if (state.mode == ReportMode.Monthly) monthly(state, vm) else byTag(state, vm)
    }
}

private fun androidx.compose.foundation.lazy.LazyListScope.monthly(state: ReportsUiState, vm: ReportsViewModel?) {
    item { MonthSwitcher(state.month, state.isCurrentMonth, { vm?.previousMonth() }, { vm?.nextMonth() }) }
    when (val load = state.report) {
        Load.Loading -> item { LoadingState() }
        is Load.Failed -> item { ErrorState(load.message, { vm?.retry() }) }
        is Load.Ready -> {
            item { Totals(load.value.totals) }
            item { ChartControls(state, vm) }
            item { ChartCard(state, load.value, vm) }
        }
    }
}

@Composable
private fun Totals(t: ReportTotals) {
    val money = MaterialTheme.money
    StatGrid(
        listOf(
            { m -> StatCard("Income", t.incomeCents, money.positive, m) },
            { m -> StatCard("Spending", t.spendingCents, money.negative, m) },
            { m -> StatCard("Net savings", t.netSavingsCents, if (t.netSavingsCents < 0) money.negative else money.positive, m) },
            { m -> StatCard("Net cash flow", t.netCashFlowCents, if (t.netCashFlowCents < 0) money.negative else money.positive, m) },
        ),
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ChartControls(state: ReportsUiState, vm: ReportsViewModel?) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            SingleChoiceSegmentedButtonRow(Modifier.weight(1f)) {
                ReportFlow.entries.forEachIndexed { i, f ->
                    val tone = if (f == ReportFlow.Spending) MaterialTheme.money.negative else MaterialTheme.money.positive
                    SegmentedButton(
                        selected = state.flow == f,
                        onClick = { vm?.setFlow(f) },
                        shape = SegmentedButtonDefaults.itemShape(i, ReportFlow.entries.size),
                        colors = SegmentedButtonDefaults.colors(activeContainerColor = tone.copy(alpha = 0.15f), activeContentColor = tone),
                        icon = {},
                    ) { Text(f.label) }
                }
            }
            SingleChoiceSegmentedButtonRow {
                listOf(Triple(ReportView.pie, "pie_chart", "Pie chart"), Triple(ReportView.treemap, "category", "Squares")).forEachIndexed { i, (v, icon, name) ->
                    SegmentedButton(
                        selected = state.view == v,
                        onClick = { vm?.setView(v) },
                        shape = SegmentedButtonDefaults.itemShape(i, 2),
                        icon = {},
                        modifier = Modifier.width(56.dp).semantics { contentDescription = name },
                        label = { SymbolIcon(icon, MaterialTheme.colorScheme.onSurface, size = 18.sp) },
                    )
                }
            }
        }
        if (state.savedView != null && state.view != state.savedView) {
            TextButton(onClick = { vm?.saveViewAsDefault() }, enabled = !state.savingView) {
                Text("Set ${if (state.view == ReportView.pie) "pie" else "squares"} as default")
            }
        }
    }
}

@Composable
private fun ChartCard(state: ReportsUiState, report: MonthlyReport, vm: ReportsViewModel?) {
    val flow = state.flow
    val totals = if (flow == ReportFlow.Spending) report.spendingByCategory else report.incomeByCategory
    val totalCents = if (flow == ReportFlow.Spending) report.totals.spendingCents else report.totals.incomeCents
    val slices = toSlices(totals)
    if (slices.none { it.share > 0 }) {
        EmptyState(
            if (flow == ReportFlow.Spending) "No expenses in ${formatMonth(state.month)}. Spending shows up here once transactions for this month are synced."
            else "No income in ${formatMonth(state.month)}. Income shows up here once deposits for this month are synced.",
        )
        return
    }
    val details: Map<String, String> = if (flow == ReportFlow.Spending && state.budget != null) {
        slices.associate { s -> s.key to heatLabel(budgetHeat(s.amountCents, s.key.toLongOrNull()?.let { state.budgets[it] })) }
    } else emptyMap()
    TitledCard(title = null) {
        if (state.view == ReportView.pie) {
            Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                Donut(slices.filter { it.share > 0 }.map { DonutSlice(parseHexColor(it.colorHex), it.share) }, Modifier.size(210.dp)) {
                    Column(horizontalAlignment = Alignment.CenterHorizontally) {
                        Text(if (flow == ReportFlow.Spending) "Total expenses" else "Total income", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Text(formatCents(totalCents), style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold, textAlign = TextAlign.Center)
                    }
                }
            }
        } else {
            Treemap(toTiles(slices, flow, state.budgets), onSelect = { key -> slices.firstOrNull { it.key == key }?.let { vm?.openCategory(it) } })
            if (flow == ReportFlow.Spending) HeatLegend()
        }
        CategoryList(slices, details, onSelect = { vm?.openCategory(it) })
    }
}

@Composable
private fun HeatLegend() {
    FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(12.dp, Alignment.CenterHorizontally)) {
        listOf(Heat.UNDER to "Under budget", Heat.NEUTRAL to "Near budget", Heat.OVER to "Over budget", Heat.NO_BUDGET to "No budget").forEach { (c, label) ->
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                Box(Modifier.size(10.dp).background(parseHexColor(c), androidx.compose.foundation.shape.RoundedCornerShape(2.dp)))
                Text(label, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
    }
}

/** Each category with its amount and share; tap one for its transactions. */
@Composable
private fun CategoryList(slices: List<Slice>, details: Map<String, String>, onSelect: (Slice) -> Unit) {
    Column {
        slices.forEachIndexed { i, s ->
            if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            Row(
                Modifier.fillMaxWidth().clickable(onClickLabel = "Show transactions") { onSelect(s) }.padding(vertical = 10.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                CategoryBadge(s.icon, s.colorHex, size = 30.dp)
                Column(Modifier.weight(1f)) {
                    Text(s.name, style = MaterialTheme.typography.bodyMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    details[s.key]?.let { Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
                }
                Column(horizontalAlignment = Alignment.End) {
                    Text(formatCents(s.amountCents), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
                    Text(formatShare(s.share), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                SymbolIcon("chevron_right", MaterialTheme.colorScheme.onSurfaceVariant, size = 18.sp)
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun CategoryTransactionsSheet(sheet: CategorySheet, accountNames: Map<Long, String>, onOpen: (com.stackracks.api.models.Transaction) -> Unit, onDismiss: () -> Unit) {
    ModalBottomSheet(onDismissRequest = onDismiss, sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)) {
        val detail = (sheet.detail as? Load.Ready)?.value
        val total = detail?.totalCents ?: sheet.slice.amountCents
        Column(Modifier.fillMaxWidth().padding(horizontal = 20.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            Text(
                formatCents(total),
                style = MaterialTheme.typography.headlineMedium,
                fontWeight = FontWeight.Bold,
                color = if (sheet.flow == ReportFlow.Spending) MaterialTheme.money.negative else MaterialTheme.money.positive,
            )
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                SymbolIcon(sheet.slice.icon, parseHexColor(sheet.slice.colorHex), size = 18.sp)
                Text(sheet.slice.name, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
            }
            Text(
                formatMonth(sheet.month) + (detail?.let { " · " + countLabel(it.transactions.size) } ?: ""),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        HorizontalDivider(Modifier.padding(top = 12.dp), color = MaterialTheme.colorScheme.outlineVariant)
        when (val d = sheet.detail) {
            Load.Loading -> LoadingState()
            is Load.Failed -> ErrorState(d.message, null)
            is Load.Ready -> if (d.value.transactions.isEmpty()) {
                EmptyState("Nothing in this category counts toward ${formatMonth(sheet.month)}.")
            } else {
                LazyColumn(contentPadding = PaddingValues(20.dp, 0.dp, 20.dp, 32.dp)) {
                    items(d.value.transactions, key = { it.id }) { t ->
                        TransactionRow(t, accountNames[t.accountId], onClick = { onOpen(t) })
                        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                    }
                }
            }
        }
    }
}

// By tag

private fun androidx.compose.foundation.lazy.LazyListScope.byTag(state: ReportsUiState, vm: ReportsViewModel?) {
    when (val tags = state.tags) {
        Load.Loading -> item { LoadingState() }
        is Load.Failed -> item { ErrorState(tags.message, { vm?.retryTags() }) }
        is Load.Ready -> {
            val tag = state.tag
            if (tag == null) {
                item { EmptyState("No tags yet. Tag transactions on the Transactions page, like “New York Trip”, then see everything with that tag here.") }
                return
            }
            item { TagPicker(state, vm) }
            when (val r = state.tagReport) {
                null, Load.Loading -> item { LoadingState() }
                is Load.Failed -> item { ErrorState(r.message, { vm?.retryTagReport() }) }
                is Load.Ready -> tagBody(state, r.value, vm)
            }
        }
    }
}

@Composable
private fun TagPicker(state: ReportsUiState, vm: ReportsViewModel?) {
    val tags = (state.tags as? Load.Ready)?.value.orEmpty()
    var open by remember { mutableStateOf(false) }
    TitledCard(title = null) {
        Box {
            OutlinedButton(onClick = { open = true }, modifier = Modifier.fillMaxWidth()) {
                SymbolIcon("sell", MaterialTheme.colorScheme.onSurface, size = 18.sp)
                Text(state.tag?.name.orEmpty(), Modifier.weight(1f).padding(start = 8.dp), maxLines = 1, overflow = TextOverflow.Ellipsis)
                SymbolIcon("expand_more", MaterialTheme.colorScheme.onSurface, size = 20.sp)
            }
            DropdownMenu(expanded = open, onDismissRequest = { open = false }) {
                tags.forEach { t -> DropdownMenuItem(text = { Text(t.name) }, onClick = { vm?.pickTag(t.id); open = false }) }
            }
        }
        Text("Include", style = MaterialTheme.typography.labelLarge)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            state.accounts.forEach { a ->
                val on = a.id !in state.excluded
                FilterChip(
                    selected = on,
                    onClick = { vm?.toggleAccount(a.id) },
                    enabled = !(on && state.included.size == 1),
                    leadingIcon = { Box(Modifier.size(10.dp).background(parseHexColor(a.color), CircleShape)) },
                    label = { Text(state.accountNames[a.id] ?: a.name) },
                )
            }
            FilterChip(
                selected = state.includeCash,
                onClick = { vm?.toggleCash() },
                leadingIcon = { SymbolIcon("payments", MaterialTheme.colorScheme.onSurface, size = 16.sp) },
                label = { Text("Cash") },
            )
        }
    }
}

private fun androidx.compose.foundation.lazy.LazyListScope.tagBody(state: ReportsUiState, report: TagReport, vm: ReportsViewModel?) {
    item {
        val money = MaterialTheme.money
        StatGrid(
            listOfNotNull<@Composable (Modifier) -> Unit>(
                { m -> StatCard("Total", report.totalCents, money.negative, m) },
                { m -> StatCard("From accounts", report.spendingCents, MaterialTheme.colorScheme.onSurface, m) },
                if (report.includeCash) ({ m -> StatCard("Cash", report.cashCents, MaterialTheme.colorScheme.onSurface, m) }) else null,
            ),
        )
    }
    val slices = tagReportSlices(report, state.accounts)
    if (slices.any { it.share > 0 }) {
        item {
            TitledCard("Where the money came from", subtitle = "Each account's share of “${report.tag.name}”, counted like your monthly report.") {
                Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                    Donut(slices.filter { it.share > 0 }.map { DonutSlice(parseHexColor(it.colorHex), it.share) }, Modifier.size(190.dp)) {
                        Column(horizontalAlignment = Alignment.CenterHorizontally) {
                            Text("Total spent", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            Text(formatCents(report.totalCents), style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold)
                        }
                    }
                }
                slices.forEach { s ->
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        Box(Modifier.size(12.dp).background(parseHexColor(s.colorHex), CircleShape))
                        Text(s.name, Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        Column(horizontalAlignment = Alignment.End) {
                            Text(formatCents(s.amountCents), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
                            Text(formatShare(s.share), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
            }
        }
    }
    item {
        TitledCard(
            "Transactions",
            subtitle = "${countLabel(report.transactions.size)} tagged “${report.tag.name}”, oldest first. Income and transfers between your accounts are listed but don't count.",
        ) {
            if (report.transactions.isEmpty()) {
                Text("No transactions with this tag in the accounts you picked.", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            Column {
                report.transactions.forEachIndexed { i, t ->
                    if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                    TransactionRow(t, state.accountNames[t.accountId], onClick = { vm?.startEdit(t) })
                }
            }
        }
    }
    if (report.includeCash) {
        item { CashCard(report, vm) }
    }
}

@Composable
private fun CashCard(report: TagReport, vm: ReportsViewModel?) {
    TitledCard(
        "Cash",
        subtitle = "Cash you spent for “${report.tag.name}”. It only counts in this report, never in budgets or monthly reports.",
        action = {
            OutlinedButton(onClick = { vm?.startCash(null) }) {
                UiIcon(UiIcons.Add, null, size = 18.dp)
                Text("Add cash", Modifier.padding(start = 4.dp))
            }
        },
    ) {
        if (report.cashEntries.isEmpty()) {
            Text("No cash added yet.", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        report.cashEntries.forEachIndexed { i, e ->
            if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            CashRow(e, onEdit = { vm?.startCash(e) }, onDelete = { vm?.askDeleteCash(e) })
        }
    }
}

@Composable
private fun CashRow(e: CashEntry, onEdit: () -> Unit, onDelete: () -> Unit) {
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
        CategoryBadge("payments", CASH_COLOR, size = 34.dp)
        Column(Modifier.weight(1f)) {
            Text(e.description, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
            Text("${formatDay(e.date)} · Cash", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            e.notes?.let { Text(it, style = MaterialTheme.typography.bodySmall) }
        }
        Text(formatCents(-e.amountCents, plusSign = true), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
        IconButton(onClick = onEdit) { UiIcon(UiIcons.Edit, "Edit ${e.description}", size = 18.dp, tint = MaterialTheme.colorScheme.onSurfaceVariant) }
        IconButton(onClick = onDelete) { UiIcon(UiIcons.Delete, "Delete ${e.description}", size = 18.dp, tint = MaterialTheme.colorScheme.onSurfaceVariant) }
    }
}

@Composable
private fun CashEntryDialog(edit: CashEdit, onChange: ((CashDraft) -> CashDraft) -> Unit, onSave: () -> Unit, onDismiss: () -> Unit) {
    val d = edit.draft
    FormDialog(
        title = if (edit.entry == null) "Add cash" else "Edit cash",
        saveLabel = if (edit.entry == null) "Add" else "Save",
        canSave = d.valid,
        saving = edit.saving,
        error = edit.error,
        onSave = onSave,
        onDismiss = onDismiss,
    ) {
        Text("Cash spending counts only in this tag's report.", style = MaterialTheme.typography.bodyMedium)
        OutlinedTextField(
            value = d.amount,
            onValueChange = { v -> onChange { it.copy(amount = v) } },
            label = { Text("Amount spent") },
            placeholder = { Text("0.00") },
            prefix = { Text("$") },
            isError = d.amountError,
            supportingText = if (d.amountError) ({ Text("Enter an amount like 12.50.") }) else null,
            singleLine = true,
            enabled = !edit.saving,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal),
            modifier = Modifier.fillMaxWidth(),
        )
        DateField(d.date, enabled = !edit.saving) { v -> onChange { it.copy(date = v) } }
        OutlinedTextField(
            value = d.description,
            onValueChange = { v -> onChange { it.copy(description = v.take(100)) } },
            label = { Text("What for") },
            placeholder = { Text("e.g. Taxi") },
            singleLine = true,
            enabled = !edit.saving,
            modifier = Modifier.fillMaxWidth(),
        )
        OutlinedTextField(
            value = d.notes,
            onValueChange = { v -> onChange { it.copy(notes = v.take(2000)) } },
            label = { Text("Notes") },
            minLines = 2,
            enabled = !edit.saving,
            modifier = Modifier.fillMaxWidth(),
        )
    }
}
