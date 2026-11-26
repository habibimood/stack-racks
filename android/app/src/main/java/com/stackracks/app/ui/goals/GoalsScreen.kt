package com.stackracks.app.ui.goals

import androidx.compose.foundation.layout.Arrangement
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
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.hilt.lifecycle.viewmodel.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.stackracks.api.models.Goal
import com.stackracks.api.models.Goals
import com.stackracks.app.money.formatAgo
import com.stackracks.app.money.formatCents
import com.stackracks.app.money.formatLongDay
import com.stackracks.app.money.formatMonth
import com.stackracks.app.money.shortMonth
import com.stackracks.app.ui.Load
import com.stackracks.app.ui.components.Bar
import com.stackracks.app.ui.components.BarChart
import com.stackracks.app.ui.components.BarGroup
import com.stackracks.app.ui.components.ConfirmDialog
import com.stackracks.app.ui.components.EmptyState
import com.stackracks.app.ui.components.ErrorState
import com.stackracks.app.ui.components.FormDialog
import com.stackracks.app.ui.components.LoadingState
import com.stackracks.app.ui.components.Meter
import com.stackracks.app.ui.components.MonthField
import com.stackracks.app.ui.components.TitledCard
import com.stackracks.app.ui.components.UiIcon
import com.stackracks.app.ui.components.UiIcons
import com.stackracks.app.ui.components.parseHexColor
import com.stackracks.app.ui.dashboard.goalPercent
import com.stackracks.app.ui.reports.Heat
import com.stackracks.app.ui.theme.money

@Composable
fun GoalsRoute(contentPadding: PaddingValues, viewModel: GoalsViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    GoalsScreen(state, contentPadding, viewModel)
    state.form?.let { form ->
        GoalFormDialog(form, onChange = viewModel::updateForm, onSave = viewModel::saveForm, onDismiss = viewModel::cancelForm)
    }
    state.deleting?.let { del ->
        ConfirmDialog(
            title = "Delete ${del.goal.name}?",
            text = if (del.goal.completedAt != null) "Its ${formatCents(del.goal.savedCents)} stops being set aside and goes to your other goals."
            else "This can't be undone. Its share of your savings goes to the goals after it.",
            confirmLabel = "Delete goal",
            saving = del.saving,
            error = del.error,
            onConfirm = viewModel::confirmDelete,
            onDismiss = viewModel::cancelDelete,
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun GoalsScreen(state: GoalsUiState, contentPadding: PaddingValues, vm: GoalsViewModel?) {
    PullToRefreshBox(
        isRefreshing = state.refreshing,
        onRefresh = { vm?.refresh() },
        modifier = Modifier.fillMaxSize().padding(contentPadding),
    ) {
        when (val load = state.goals) {
            Load.Loading -> LoadingState()
            is Load.Failed -> ErrorState(load.message, { vm?.retry() })
            is Load.Ready -> LazyColumn(
                Modifier.fillMaxSize(),
                contentPadding = PaddingValues(16.dp, 4.dp, 16.dp, 24.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                val data = load.value
                item { SavingsCard(data) }
                item { GoalsCard(data, state, vm) }
                item { ContributionsCard(data) }
                if (data.completed.isNotEmpty()) item { CompletedCard(data.completed, vm) }
            }
        }
    }
}

@Composable
private fun SavingsCard(data: Goals) {
    val m = data.thisMonth
    val updated = data.accounts.mapNotNull { it.balanceUpdatedAt }.minOrNull()
    TitledCard(
        "Savings",
        subtitle = if (data.accounts.isEmpty()) "No savings account is linked. Link one in Settings, Accounts to fund your goals."
        else data.accounts.joinToString { it.name } + (updated?.let { " · balance updated ${formatAgo(it)}" } ?: ""),
        action = { Text(formatCents(data.balanceCents), style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold) },
    ) {
        if (m.withdrawalsCents > 0) {
            Surface(shape = RoundedCornerShape(12.dp), color = MaterialTheme.colorScheme.error.copy(alpha = 0.12f)) {
                Row(Modifier.padding(12.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    UiIcon(UiIcons.Warning, null, tint = MaterialTheme.colorScheme.error, size = 20.dp)
                    Text(
                        "You took ${formatCents(m.withdrawalsCents)} out of savings this month. Your goals lost that progress, starting with the lowest priority.",
                        color = MaterialTheme.colorScheme.error,
                        style = MaterialTheme.typography.bodySmall,
                    )
                }
            }
        }
        val needed = data.neededThisMonthCents
        val neededColor = when {
            needed <= 0 -> MaterialTheme.colorScheme.onSurface
            m.contributedCents >= needed -> MaterialTheme.money.positive
            else -> MaterialTheme.colorScheme.error
        }
        Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Row {
                Stat("Put in this month", formatCents(m.depositsCents), Modifier.weight(1f))
                Stat("Taken out", formatCents(m.withdrawalsCents), Modifier.weight(1f), if (m.withdrawalsCents > 0) MaterialTheme.colorScheme.error else null)
            }
            Row {
                Stat("Interest", formatCents(m.interestCents), Modifier.weight(1f))
                Stat("Goals need this month", formatCents(needed), Modifier.weight(1f), neededColor)
            }
        }
    }
}

@Composable
private fun Stat(label: String, value: String, modifier: Modifier, color: Color? = null) {
    Column(modifier) {
        Text(label, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Text(value, style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.Bold, color = color ?: MaterialTheme.colorScheme.onSurface)
    }
}

@Composable
private fun GoalsCard(data: Goals, state: GoalsUiState, vm: GoalsViewModel?) {
    TitledCard(
        "Goals",
        subtitle = "Your savings balance fills them from the top. Use the arrows to change the order.",
        action = {
            Button(onClick = { vm?.startForm(null) }) {
                UiIcon(UiIcons.Add, null, size = 18.dp)
                Text("New goal", Modifier.padding(start = 4.dp))
            }
        },
    ) {
        if (data.goals.isEmpty()) {
            EmptyState("No open goals. Add a goal, like an emergency fund or a trip, to see how your savings get you there.")
        }
        data.goals.forEachIndexed { i, g ->
            if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            GoalRow(
                g,
                first = i == 0,
                last = i == data.goals.lastIndex,
                busy = state.reordering,
                onMove = { delta -> vm?.move(i, delta) },
                onEdit = { vm?.startForm(g) },
                onDelete = { vm?.askDelete(g) },
            )
        }
        if (state.reorderError) Text("Couldn't change the order.", color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
    }
}

@Composable
private fun GoalRow(g: Goal, first: Boolean, last: Boolean, busy: Boolean, onMove: (Int) -> Unit, onEdit: () -> Unit, onDelete: () -> Unit) {
    val pace = paceOf(g)
    val pct = goalPercent(g)
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.weight(1f)) {
                Text(g.name, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
                Text(
                    "${formatCents(g.savedCents)} of ${formatCents(g.targetCents)} · ${formatCents(g.remainingCents)} to go",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            val tint = MaterialTheme.colorScheme.onSurfaceVariant
            IconButton(onClick = { onMove(-1) }, enabled = !first && !busy) { UiIcon(UiIcons.Up, "Move ${g.name} up", size = 18.dp, tint = if (first) tint.copy(alpha = 0.3f) else tint) }
            IconButton(onClick = { onMove(1) }, enabled = !last && !busy) { UiIcon(UiIcons.Down, "Move ${g.name} down", size = 18.dp, tint = if (last) tint.copy(alpha = 0.3f) else tint) }
            IconButton(onClick = onEdit) { UiIcon(UiIcons.Edit, "Edit ${g.name}", size = 18.dp, tint = tint) }
            IconButton(onClick = onDelete) { UiIcon(UiIcons.Delete, "Delete ${g.name}", size = 18.dp, tint = tint) }
        }
        Meter(pct.toFloat(), MaterialTheme.money.positive)
        Text(
            pace.text,
            style = MaterialTheme.typography.bodySmall,
            color = when (pace.tone) {
                PaceTone.Good -> MaterialTheme.money.positive
                PaceTone.Bad -> MaterialTheme.colorScheme.error
                PaceTone.Neutral -> MaterialTheme.colorScheme.onSurfaceVariant
            },
        )
    }
}

@Composable
private fun ContributionsCard(data: Goals) {
    TitledCard(
        "Contributions",
        subtitle = "Money into savings minus money out, by month. Interest isn't counted. Averaging ${formatCents(data.averageContributionCents)} a month over the last 3 full months.",
    ) {
        BarChart(
            data.history.map { f ->
                BarGroup(
                    shortMonth(f.month),
                    listOf(Bar(f.contributedCents, parseHexColor(if (f.contributedCents < 0) Heat.OVER else Heat.UNDER))),
                    "${formatMonth(f.month)}: put in ${formatCents(f.depositsCents)}, taken out ${formatCents(f.withdrawalsCents)}",
                )
            },
        )
    }
}

@Composable
private fun CompletedCard(goals: List<Goal>, vm: GoalsViewModel?) {
    TitledCard(
        "Completed",
        subtitle = "Their money stays set aside. Once you've spent it, delete the goal so your savings count toward the others.",
    ) {
        goals.forEachIndexed { i, g ->
            if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            Row(verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text(g.name, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
                        if (g.remainingCents > 0) {
                            Surface(shape = RoundedCornerShape(50), color = MaterialTheme.colorScheme.error) {
                                Text("Short ${formatCents(g.remainingCents)}", Modifier.padding(horizontal = 6.dp), style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onError)
                            }
                        }
                    }
                    Text(
                        formatCents(g.targetCents) + (g.completedAt?.let { " · completed ${formatLongDay(it)}" } ?: ""),
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                IconButton(onClick = { vm?.askDelete(g) }) { UiIcon(UiIcons.Delete, "Delete ${g.name}", size = 18.dp, tint = MaterialTheme.colorScheme.onSurfaceVariant) }
            }
        }
    }
}

@Composable
private fun GoalFormDialog(form: GoalForm, onChange: ((GoalDraft) -> GoalDraft) -> Unit, onSave: () -> Unit, onDismiss: () -> Unit) {
    val d = form.draft
    FormDialog(
        title = form.goal?.let { "Edit ${it.name}" } ?: "New goal",
        saveLabel = if (form.goal == null) "Add goal" else "Save",
        canSave = true,
        saving = form.saving,
        error = form.error,
        onSave = onSave,
        onDismiss = onDismiss,
    ) {
        Text("Progress comes from your savings balance, filling goals in order. New goals go last.", style = MaterialTheme.typography.bodyMedium)
        OutlinedTextField(
            value = d.name,
            onValueChange = { v -> onChange { it.copy(name = v.take(100)) } },
            label = { Text("Name") },
            placeholder = { Text("Emergency fund") },
            singleLine = true,
            enabled = !form.saving,
            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Sentences),
            modifier = Modifier.fillMaxWidth(),
        )
        OutlinedTextField(
            value = d.amount,
            onValueChange = { v -> onChange { it.copy(amount = v) } },
            label = { Text("Target") },
            placeholder = { Text("10000") },
            prefix = { Text("$") },
            singleLine = true,
            enabled = !form.saving,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal),
            modifier = Modifier.fillMaxWidth(),
        )
        MonthField(d.month, "Reach it by (optional)", enabled = !form.saving) { v -> onChange { it.copy(month = v) } }
        Text("With a month, the goal shows what it needs each month.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
    }
}
