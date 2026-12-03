package com.stackracks.app.ui.budget

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.RadioButton
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.lifecycle.viewmodel.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.stackracks.api.models.BudgetHistoryMonthsInner
import com.stackracks.api.models.Goals
import com.stackracks.api.models.MonthBudget
import com.stackracks.api.models.MonthBudgetCategoriesInner
import com.stackracks.api.models.MonthBudgetPeriod
import com.stackracks.api.models.MonthlyReport
import com.stackracks.app.money.formatCents
import com.stackracks.app.money.formatMonth
import com.stackracks.app.money.formatShare
import com.stackracks.app.money.shortMonth
import com.stackracks.app.ui.Load
import com.stackracks.app.ui.components.Bar
import com.stackracks.app.ui.components.BarChart
import com.stackracks.app.ui.components.BarGroup
import com.stackracks.app.ui.components.CategoryBadge
import com.stackracks.app.ui.components.ChartLegend
import com.stackracks.app.ui.components.Donut
import com.stackracks.app.ui.components.DonutSlice
import com.stackracks.app.ui.components.EmptyState
import com.stackracks.app.ui.components.ErrorState
import com.stackracks.app.ui.components.FormDialog
import com.stackracks.app.ui.components.LoadingState
import com.stackracks.app.ui.components.Meter
import com.stackracks.app.ui.components.MonthSwitcher
import com.stackracks.app.ui.components.SymbolIcon
import com.stackracks.app.ui.components.TitledCard
import com.stackracks.app.ui.components.UiIcon
import com.stackracks.app.ui.components.UiIcons
import com.stackracks.app.ui.components.parseHexColor
import com.stackracks.app.ui.dashboard.barPercent
import com.stackracks.app.ui.reports.CategoryTransactionsSheet
import com.stackracks.app.ui.reports.Heat
import com.stackracks.app.ui.theme.money

/** Amber for "near the alert percent", like the web's badge. */
private val Amber = Color(0xFFF59E0B)

@Composable
fun BudgetRoute(
    contentPadding: PaddingValues,
    onBuilder: () -> Unit,
    onRecurring: () -> Unit,
    onGoals: () -> Unit,
    changed: Boolean = false,
    onChangedSeen: () -> Unit = {},
    viewModel: BudgetViewModel = hiltViewModel(),
) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    LaunchedEffect(changed) {
        if (changed) {
            viewModel.reload()
            onChangedSeen()
        }
    }
    BudgetScreen(state, contentPadding, BudgetActions(viewModel, onBuilder, onRecurring, onGoals))
    state.sheet?.let { sheet -> CategoryTransactionsSheet(sheet, state.accountNames, onOpen = {}, onDismiss = viewModel::closeCategory) }
    if (state.otherOpen) {
        (state.budget as? Load.Ready)?.value?.let { OtherSheet(state, it, viewModel) }
    }
    state.form?.let { BudgetFormDialog(it, state.month, viewModel) }
}

/** What the Budget page can ask for; [vm] null in previews. */
class BudgetActions(val vm: BudgetViewModel?, val onBuilder: () -> Unit = {}, val onRecurring: () -> Unit = {}, val onGoals: () -> Unit = {})

@Composable
fun BudgetScreen(state: BudgetUiState, contentPadding: PaddingValues, actions: BudgetActions) {
    val vm = actions.vm
    LazyColumn(
        Modifier.fillMaxSize().padding(contentPadding),
        contentPadding = PaddingValues(16.dp, 0.dp, 16.dp, 24.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        item { MonthSwitcher(state.month, state.isCurrentMonth, { vm?.previousMonth() }, { vm?.nextMonth() }) }
        item {
            val hasBudgets = (state.budget as? Load.Ready)?.value?.categories?.any { it.budgetedCents != null } == true
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                OutlinedButton(onClick = actions.onBuilder, modifier = Modifier.weight(1f)) {
                    SymbolIcon("account_balance_wallet", MaterialTheme.colorScheme.onSurface, size = 18.sp)
                    Text(if (hasBudgets) "Edit budgets" else "Build budget", Modifier.padding(start = 6.dp))
                }
                OutlinedButton(onClick = actions.onRecurring, modifier = Modifier.weight(1f)) {
                    SymbolIcon("receipt_long", MaterialTheme.colorScheme.onSurface, size = 18.sp)
                    Text("Recurring", Modifier.padding(start = 6.dp))
                }
            }
        }
        when (val load = state.budget) {
            Load.Loading -> item { LoadingState() }
            is Load.Failed -> item { ErrorState(load.message, { vm?.retry() }) }
            is Load.Ready -> {
                item { SummaryBanner(load.value) }
                item { BudgetsCard(load.value, vm) }
                when (val r = state.report) {
                    Load.Loading -> item { LoadingState() }
                    is Load.Failed -> item { ErrorState(r.message, { vm?.retry() }) }
                    is Load.Ready -> {
                        item { AccountSpendCard(r.value) }
                        item { SavingsCard(r.value, state.goals, actions.onGoals) }
                    }
                }
            }
        }
        item { HistoryCard(state, vm) }
    }
}

@Composable
private fun SummaryBanner(b: MonthBudget) {
    val s = summarize(b)
    if (s == null) {
        EmptyState("No budgets for ${formatMonth(b.month)}. Set a budget on any category to see how your spending compares.")
        return
    }
    val tone = if (s.over) MaterialTheme.colorScheme.error else MaterialTheme.money.positive
    Surface(shape = RoundedCornerShape(14.dp), color = tone.copy(alpha = 0.12f)) {
        Row(Modifier.fillMaxWidth().padding(14.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
            if (s.over) UiIcon(UiIcons.Warning, null, tint = tone, size = 20.dp)
            else SymbolIcon(if (b.period.status == MonthBudgetPeriod.Status.past) "celebration" else "trending_up", tone, size = 20.sp)
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(s.headline, fontWeight = FontWeight.Bold, style = MaterialTheme.typography.bodyLarge)
                s.detail?.let { Text(it, style = MaterialTheme.typography.bodyMedium) }
                Text(
                    "${formatCents(b.totals.spentInBudgetedCents)} spent of ${formatCents(b.totals.budgetedCents)} budgeted",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
    }
}

@Composable
private fun BudgetsCard(b: MonthBudget, vm: BudgetViewModel?) {
    val rows = shownBudgets(b.categories)
    val blank = blankBudgets(b.categories)
    var blankOpen by rememberSaveable { mutableStateOf(false) }
    val showPace = b.period.status == MonthBudgetPeriod.Status.current
    val pace = if (b.period.daysInMonth > 0) b.period.daysElapsed * 100f / b.period.daysInMonth else 0f
    TitledCard(
        "Budgets",
        subtitle = if (showPace) "Day ${b.period.daysElapsed} of ${b.period.daysInMonth}" else null,
    ) {
        if (rows.isEmpty()) Text("No category has a budget this month yet.", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        rows.forEachIndexed { i, c ->
            if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            BudgetRow(c, if (showPace) pace else null, onShow = { vm?.openCategory(sliceOf(c)) }, onEdit = { vm?.startEdit(c) })
        }
        if (blank.isNotEmpty()) {
            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            Row(
                Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp))
                    .clickable(onClickLabel = if (blankOpen) "Hide blank budgets" else "Show blank budgets") { blankOpen = !blankOpen }
                    .padding(vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(10.dp),
            ) {
                Column(Modifier.weight(1f)) {
                    Text("Blank/Not Set Budgets", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
                    Text(
                        "${blank.size} ${if (blank.size == 1) "category" else "categories"} with a $0 budget or none",
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                SymbolIcon("expand_more", MaterialTheme.colorScheme.onSurfaceVariant, Modifier.rotate(if (blankOpen) 180f else 0f), size = 18.sp)
            }
            if (blankOpen) {
                blank.forEach { c ->
                    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                    if (c.budgetedCents == null) {
                        UnsetRow(c, onShow = { vm?.openCategory(sliceOf(c)) }, onEdit = { vm?.startEdit(c) })
                    } else {
                        BudgetRow(c, if (showPace) pace else null, onShow = { vm?.openCategory(sliceOf(c)) }, onEdit = { vm?.startEdit(c) })
                    }
                }
            }
        }
        HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
        Row(
            Modifier.fillMaxWidth().clip(RoundedCornerShape(8.dp)).clickable(onClickLabel = "Show other spending") { vm?.showOther(true) }.padding(vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp),
        ) {
            Box(Modifier.size(10.dp).background(MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.5f), CircleShape))
            Column(Modifier.weight(1f)) {
                Text("Other", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
                Text("Categories without a budget", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            Text(formatCents(b.totals.unbudgetedSpendingCents), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
            SymbolIcon("chevron_right", MaterialTheme.colorScheme.onSurfaceVariant, size = 18.sp)
        }
    }
}

@Composable
private fun BudgetRow(c: CategoryBudget, pace: Float?, onShow: () -> Unit, onEdit: () -> Unit) {
    val budget = c.budgetedCents ?: 0
    val remaining = c.remainingCents ?: 0
    val over = remaining < 0
    val fill = when (c.alert) {
        MonthBudgetCategoriesInner.Alert.reached -> MaterialTheme.colorScheme.error
        MonthBudgetCategoriesInner.Alert.near -> Amber
        else -> MaterialTheme.money.positive
    }
    Row(verticalAlignment = Alignment.Top) {
        Column(
            Modifier.weight(1f).clip(RoundedCornerShape(8.dp)).clickable(onClickLabel = "Show transactions", onClick = onShow).padding(vertical = 6.dp),
            verticalArrangement = Arrangement.spacedBy(6.dp),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                CategoryBadge(c.category.icon, c.category.color, size = 26.dp)
                Text(c.category.name, Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text(formatCents(c.spentCents), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
                Text(" of ${formatCents(budget)}", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            val badge = usageBadge(c)
            if (badge != null || c.overrideCents != null) {
                Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    badge?.let {
                        Surface(shape = RoundedCornerShape(50), color = if (c.alert == MonthBudgetCategoriesInner.Alert.near) Amber else MaterialTheme.colorScheme.error) {
                            Text(it, Modifier.padding(horizontal = 8.dp, vertical = 1.dp), style = MaterialTheme.typography.labelSmall, color = Color.White, fontWeight = FontWeight.Bold)
                        }
                    }
                    if (c.overrideCents != null) {
                        Surface(shape = RoundedCornerShape(50), color = MaterialTheme.colorScheme.surfaceVariant) {
                            Text("This month only", Modifier.padding(horizontal = 8.dp, vertical = 1.dp), style = MaterialTheme.typography.labelSmall)
                        }
                    }
                }
            }
            PaceBar(barPercent(c), fill, pace)
            Row {
                Text(if (pace != null) "Projected ${formatCents(c.projectedCents)}" else "", Modifier.weight(1f), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Text(
                    if (over) "${formatCents(-remaining)} over" else "${formatCents(remaining)} left",
                    style = MaterialTheme.typography.bodySmall,
                    color = if (over) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant,
                    fontWeight = if (over) FontWeight.Bold else FontWeight.Normal,
                )
            }
        }
        IconButton(onClick = onEdit) { UiIcon(UiIcons.Edit, "Edit budget for ${c.category.name}", size = 18.dp, tint = MaterialTheme.colorScheme.onSurfaceVariant) }
    }
}

/** A category without a budget, under "Blank/Not Set Budgets". */
@Composable
private fun UnsetRow(c: CategoryBudget, onShow: () -> Unit, onEdit: () -> Unit) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        Row(
            Modifier.weight(1f).clip(RoundedCornerShape(8.dp)).clickable(onClickLabel = "Show transactions", onClick = onShow).padding(vertical = 6.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            CategoryBadge(c.category.icon, c.category.color, size = 26.dp)
            Text(c.category.name, Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(formatCents(c.spentCents), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
            Text(" · not set", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        IconButton(onClick = onEdit) { UiIcon(UiIcons.Edit, "Set budget for ${c.category.name}", size = 18.dp, tint = MaterialTheme.colorScheme.onSurfaceVariant) }
    }
}

/** A budget bar with a tick for how far through the month it is. */
@Composable
private fun PaceBar(percent: Float, color: Color, pace: Float?) {
    var width by remember { mutableIntStateOf(0) }
    val density = LocalDensity.current
    Box(Modifier.fillMaxWidth().height(14.dp).onSizeChanged { width = it.width }, contentAlignment = Alignment.CenterStart) {
        Meter(percent, color)
        if (pace != null && width > 0) {
            Box(
                Modifier
                    .offset { IntOffset((width * pace / 100f).toInt() - with(density) { 1.dp.roundToPx() }, 0) }
                    .width(2.dp)
                    .fillMaxHeight()
                    .background(MaterialTheme.colorScheme.onSurface.copy(alpha = 0.7f), RoundedCornerShape(1.dp)),
            )
        }
    }
}

@Composable
private fun AccountSpendCard(report: MonthlyReport) {
    val slices = accountSlices(report.accounts)
    TitledCard("Spend by account") {
        if (slices.isEmpty()) {
            Text("No spending in ${formatMonth(report.month)}.", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
            return@TitledCard
        }
        Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
            Donut(slices.filter { it.share > 0 }.map { DonutSlice(parseHexColor(it.colorHex), it.share) }, Modifier.size(180.dp)) {
                Column(horizontalAlignment = Alignment.CenterHorizontally) {
                    Text("Total spent", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text(formatCents(report.totals.spendingCents), style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
                }
            }
        }
        slices.forEach { s ->
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Box(Modifier.size(12.dp).background(parseHexColor(s.colorHex), CircleShape))
                Text(s.name, Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text(formatCents(s.amountCents), style = MaterialTheme.typography.bodyMedium)
                Text(formatShare(s.share), Modifier.width(40.dp), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
    }
}

@Composable
private fun SavingsCard(report: MonthlyReport, goals: Goals?, onGoals: () -> Unit) {
    val s = incomeSplit(report.totals)
    val overspent = s.savedCents < 0
    val tone = if (overspent) MaterialTheme.money.negative else MaterialTheme.money.positive
    TitledCard("Savings") {
        val rate = s.rate
        if (rate == null) {
            Text("No income in ${formatMonth(report.month)} yet.", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        } else {
            Box(Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
                Donut(s.slices.filter { it.share > 0 }.map { DonutSlice(parseHexColor(it.colorHex), it.share) }, Modifier.size(180.dp)) {
                    Column(horizontalAlignment = Alignment.CenterHorizontally) {
                        Text(if (overspent) "Overspent" else "Saved", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Text("${Math.round(rate * 100)}%", style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold, color = tone)
                    }
                }
            }
            Line("Income", formatCents(s.incomeCents))
            Line("Spent", formatCents(s.spentCents))
            Line(if (overspent) "Spent more than earned" else "Saved", formatCents(kotlin.math.abs(s.savedCents)), tone, bold = true)
        }
        GoalsLine(report.month, goals, onGoals)
    }
}

@Composable
private fun Line(label: String, value: String, color: Color? = null, bold: Boolean = false) {
    val weight = if (bold) FontWeight.Bold else FontWeight.Normal
    Row {
        Text(label, Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium, color = if (bold) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurfaceVariant, fontWeight = weight)
        Text(value, style = MaterialTheme.typography.bodyMedium, color = color ?: MaterialTheme.colorScheme.onSurface, fontWeight = weight)
    }
}

/** A savings withdrawal that month, and a link to Goals. */
@Composable
private fun GoalsLine(month: String, goals: Goals?, onGoals: () -> Unit) {
    if (goals == null || goals.accounts.isEmpty()) return
    val f = goals.history.firstOrNull { it.month == month } ?: return
    val current = month == goals.month
    HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
    if (f.withdrawalsCents > 0) {
        Text("You took ${formatCents(f.withdrawalsCents)} out of savings${if (current) " this month" else ""}.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error)
    }
    TextButton(onClick = onGoals) { Text("See goals") }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun HistoryCard(state: BudgetUiState, vm: BudgetViewModel?) {
    TitledCard(
        "Last 12 months",
        subtitle = if (state.historyView == HistoryView.Income) "Income against spending each month." else "Spent in budgeted categories against the budget.",
    ) {
        SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
            HistoryView.entries.forEachIndexed { i, v ->
                SegmentedButton(selected = state.historyView == v, onClick = { vm?.setHistoryView(v) }, shape = SegmentedButtonDefaults.itemShape(i, 2), icon = {}) {
                    Text(v.label, maxLines = 1)
                }
            }
        }
        val under = parseHexColor(Heat.UNDER)
        val over = parseHexColor(Heat.OVER)
        val dim = { c: Color, m: String -> if (m == state.month) c else c.copy(alpha = 0.55f) }
        if (state.historyView == HistoryView.Income) {
            when (val t = state.trend) {
                Load.Loading -> LoadingState()
                is Load.Failed -> ErrorState(t.message, { vm?.retryHistory() })
                is Load.Ready -> {
                    BarChart(
                        t.value.trend.map { m ->
                            BarGroup(
                                shortMonth(m.month).take(1),
                                listOf(Bar(m.incomeCents, dim(under, m.month)), Bar(m.spendingCents, dim(over, m.month))),
                                "${formatMonth(m.month)}: income ${formatCents(m.incomeCents)}, spending ${formatCents(m.spendingCents)}",
                            )
                        },
                    )
                    ChartLegend(listOf(under to "Income", over to "Spending"))
                }
            }
        } else {
            when (val h = state.history) {
                Load.Loading -> LoadingState()
                is Load.Failed -> ErrorState(h.message, { vm?.retryHistory() })
                is Load.Ready -> if (h.value.none { it.budgetedCents > 0 }) {
                    Text("Once you set budgets, each month's result shows up here.", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                } else {
                    BudgetHistory(h.value, dim)
                }
            }
        }
    }
}

@Composable
private fun BudgetHistory(months: List<BudgetHistoryMonthsInner>, dim: (Color, String) -> Color) {
    val grey = MaterialTheme.colorScheme.onSurfaceVariant.copy(alpha = 0.35f)
    BarChart(
        months.map { m ->
            val spent = parseHexColor(if (m.remainingCents < 0) Heat.OVER else Heat.UNDER)
            BarGroup(
                shortMonth(m.month).take(1),
                listOf(Bar(m.spentInBudgetedCents, dim(spent, m.month)), Bar(m.budgetedCents, grey)),
                "${formatMonth(m.month)}: " + if (m.budgetedCents == 0L) "no budget" else "spent ${formatCents(m.spentInBudgetedCents)} of ${formatCents(m.budgetedCents)}",
            )
        },
    )
    ChartLegend(listOf(parseHexColor(Heat.UNDER) to "Under", parseHexColor(Heat.OVER) to "Over", grey to "Budget"))
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun OtherSheet(state: BudgetUiState, b: MonthBudget, vm: BudgetViewModel) {
    val spending = (state.report as? Load.Ready)?.value?.spendingByCategory
    val lines = spending?.let { otherSpending(it, b.categories) }
    val listed = lines?.mapNotNull { it.slice.key.toLongOrNull() }?.toSet().orEmpty()
    val idle = unbudgeted(b.categories).filter { it.category.id !in listed }
    var showIdle by remember { mutableStateOf(false) }
    ModalBottomSheet(onDismissRequest = { vm.showOther(false) }, sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true)) {
        Column(Modifier.fillMaxWidth().padding(horizontal = 20.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            Text(formatCents(b.totals.unbudgetedSpendingCents), style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.Bold, color = MaterialTheme.money.negative)
            Text("Other", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
            Text("${formatMonth(state.month)} · spending outside your budgets", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        HorizontalDivider(Modifier.padding(top = 12.dp), color = MaterialTheme.colorScheme.outlineVariant)
        LazyColumn(contentPadding = PaddingValues(20.dp, 4.dp, 20.dp, 32.dp)) {
            when {
                lines == null -> item { LoadingState() }
                lines.isEmpty() -> item { EmptyState("Nothing spent outside your budgets this month.") }
                else -> items(lines, key = { it.slice.key }) { line ->
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Row(
                            Modifier.weight(1f).clip(RoundedCornerShape(8.dp)).clickable(onClickLabel = "Show transactions") { vm.openCategory(line.slice) }.padding(vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp),
                        ) {
                            CategoryBadge(line.slice.icon, line.slice.colorHex, size = 28.dp)
                            Text(line.slice.name, Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            Text(formatCents(line.slice.amountCents), style = MaterialTheme.typography.bodyMedium)
                        }
                        val row = line.budgetRow
                        if (row != null) SetBudgetButton { vm.startEdit(row) } else Box(Modifier.width(96.dp))
                    }
                }
            }
            if (idle.isNotEmpty()) {
                item {
                    TextButton(onClick = { showIdle = !showIdle }) {
                        Text("${idle.size} more ${if (idle.size == 1) "category" else "categories"} with no spending")
                    }
                }
                if (showIdle) {
                    items(idle, key = { "idle-" + it.category.id }) { c ->
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            CategoryBadge(c.category.icon, c.category.color, size = 26.dp)
                            Text(c.category.name, Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium)
                            SetBudgetButton { vm.startEdit(c) }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun SetBudgetButton(onClick: () -> Unit) {
    TextButton(onClick = onClick, modifier = Modifier.width(96.dp)) {
        UiIcon(UiIcons.Add, null, size = 16.dp)
        Text("Budget", Modifier.padding(start = 2.dp))
    }
}

@Composable
private fun BudgetFormDialog(form: BudgetForm, month: String, vm: BudgetViewModel) {
    val row = form.row
    FormDialog(
        title = "Budget for ${row.category.name}",
        saveLabel = "Save",
        canSave = true,
        saving = form.saving,
        error = form.error,
        onSave = vm::saveForm,
        onDismiss = vm::cancelForm,
    ) {
        Text("${formatMonth(month)} · spent ${formatCents(row.spentCents)}", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        OutlinedTextField(
            value = form.amount,
            onValueChange = { v -> vm.updateForm { it.copy(amount = v) } },
            label = { Text("Monthly budget") },
            placeholder = { Text("0.00") },
            prefix = { Text("$") },
            isError = form.touched && form.invalid,
            supportingText = if (form.touched && form.invalid) ({ Text("Enter an amount like 250 or 249.99 (up to $10,000,000).") }) else null,
            singleLine = true,
            enabled = !form.saving,
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal),
            modifier = Modifier.fillMaxWidth(),
        )
        Text("Apply to", style = MaterialTheme.typography.labelLarge)
        Column {
            scopesFor(form.status).forEach { s ->
                Row(
                    Modifier
                        .fillMaxWidth()
                        .selectable(selected = form.scope == s, enabled = !form.saving, role = Role.RadioButton) { vm.updateForm { it.copy(scope = s) } }
                        .padding(vertical = 4.dp),
                    verticalAlignment = Alignment.CenterVertically,
                ) {
                    RadioButton(selected = form.scope == s, onClick = null)
                    Text(s.label, Modifier.padding(start = 8.dp), style = MaterialTheme.typography.bodyMedium)
                }
            }
        }
        if (row.overrideCents != null) {
            TextButton(onClick = vm::removeOverride, enabled = !form.saving) { Text("Remove this month's budget", color = MaterialTheme.colorScheme.error) }
        }
        // Removing the recurring budget takes effect from the current month, so it changes nothing on a past month.
        if (row.defaultCents != null && form.status != MonthBudgetPeriod.Status.past) {
            TextButton(onClick = vm::removeDefault, enabled = !form.saving) { Text("Remove recurring budget", color = MaterialTheme.colorScheme.error) }
        }
    }
}
