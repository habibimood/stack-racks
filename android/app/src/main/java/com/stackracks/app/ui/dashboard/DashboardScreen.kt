package com.stackracks.app.ui.dashboard

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.lifecycle.viewmodel.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.stackracks.api.models.Account
import com.stackracks.api.models.Goals
import com.stackracks.api.models.MonthBudget
import com.stackracks.api.models.MonthlyReport
import com.stackracks.api.models.Recurring
import com.stackracks.app.money.formatCents
import com.stackracks.app.money.formatDay
import com.stackracks.app.money.formatMonth
import com.stackracks.app.money.formatShare
import com.stackracks.app.money.formatToday
import com.stackracks.app.ui.Load
import com.stackracks.app.ui.components.CategoryBadge
import com.stackracks.app.ui.components.Donut
import com.stackracks.app.ui.components.DonutSlice
import com.stackracks.app.ui.components.EmptyState
import com.stackracks.app.ui.components.ErrorState
import com.stackracks.app.ui.components.LoadingState
import com.stackracks.app.ui.components.Meter
import com.stackracks.app.ui.components.SymbolIcon
import com.stackracks.app.ui.components.parseHexColor
import com.stackracks.app.ui.theme.money

@Composable
fun DashboardRoute(contentPadding: PaddingValues, viewModel: DashboardViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    DashboardScreen(state, contentPadding, onRefresh = { viewModel.refresh() })
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DashboardScreen(state: DashboardUiState, contentPadding: PaddingValues, onRefresh: () -> Unit) {
    PullToRefreshBox(
        isRefreshing = state.refreshing && state.settings !is Load.Loading,
        onRefresh = onRefresh,
        modifier = Modifier.fillMaxSize().padding(contentPadding),
    ) {
        LazyColumn(
            contentPadding = PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(16.dp),
            modifier = Modifier.fillMaxSize(),
        ) {
            item {
                Column {
                    Text(
                        text = (state.settings as? Load.Ready)?.let { greeting(it.value.displayName) } ?: if (state.settings is Load.Failed) "Hello!" else " ",
                        style = MaterialTheme.typography.headlineSmall,
                        fontWeight = FontWeight.Bold,
                        modifier = Modifier.semantics { heading() },
                    )
                    Text(formatToday(), style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
            item { AccountStrip(state.accounts, onRetry = onRefresh) }
            item { BudgetCard(state.month, state.budget) }
            item { GoalsCard(state.goals) }
            item { SpendingCard(state.month, state.report) }
            item { BillsCard(state.month, state.recurring) }
        }
    }
}

@Composable
private fun AccountStrip(load: Load<List<Account>>, onRetry: () -> Unit) {
    when (load) {
        Load.Loading -> LoadingState()
        is Load.Failed -> ErrorState(load.message, onRetry)
        is Load.Ready -> {
            val accounts = stripAccounts(load.value)
            if (accounts.isEmpty()) {
                EmptyState("No accounts yet. Link a bank on the web app's Profile page to see balances here.")
                return
            }
            LazyRow(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                items(accounts, key = { it.id }) { a -> AccountCard(a) }
            }
        }
    }
}

@Composable
private fun AccountCard(a: Account) {
    val cents = a.balance?.currentCents
    Card(
        modifier = Modifier.width(220.dp),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer),
    ) {
        Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Box(Modifier.size(10.dp).background(parseHexColor(a.color), CircleShape))
                Text(a.name, style = MaterialTheme.typography.titleSmall, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            Text(
                accountSubtitle(a),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            Text(
                if (cents == null) "—" else formatCents(cents),
                style = MaterialTheme.typography.titleLarge,
                fontWeight = FontWeight.Bold,
                color = if (cents != null && cents < 0) MaterialTheme.money.negative else MaterialTheme.colorScheme.onSurface,
            )
        }
    }
}

/** A titled dashboard card. */
@Composable
private fun Section(icon: String, title: String, subtitle: String, content: @Composable () -> Unit) {
    Card(colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer)) {
        Column(Modifier.padding(16.dp).fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(14.dp)) {
            Column {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    SymbolIcon(icon, MaterialTheme.colorScheme.onSurfaceVariant, size = 18.sp)
                    Text(title, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold, modifier = Modifier.semantics { heading() })
                }
                Text(subtitle, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            content()
        }
    }
}

@Composable
private fun <T> Loaded(load: Load<T>, content: @Composable (T) -> Unit) {
    when (load) {
        Load.Loading -> LoadingState()
        // Pull down to retry: the whole page reloads.
        is Load.Failed -> ErrorState("Couldn't load this. ${load.message}", onRetry = null)
        is Load.Ready -> content(load.value)
    }
}

@Composable
private fun SmallLabel(text: String) = Text(
    text.uppercase(),
    style = MaterialTheme.typography.labelSmall,
    color = MaterialTheme.colorScheme.onSurfaceVariant,
    letterSpacing = 0.8.sp,
)

@Composable
private fun BudgetCard(month: String, load: Load<MonthBudget>) {
    Section("account_balance_wallet", "Budget", "${formatMonth(month)} so far") {
        Loaded(load) { b ->
            val t = b.totals
            val budgeted = b.categories.any { it.budgetedCents != null }
            val over = t.remainingCents < 0
            val tone = if (over) MaterialTheme.money.negative else MaterialTheme.money.positive
            Column(verticalArrangement = Arrangement.spacedBy(16.dp)) {
                if (budgeted) {
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Row(verticalAlignment = Alignment.Bottom) {
                            Text(formatCents(t.spentInBudgetedCents), style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold, modifier = Modifier.weight(1f))
                            Text("of ${formatCents(t.budgetedCents)}", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        val pct = if (t.budgetedCents > 0) (t.spentInBudgetedCents.toDouble() / t.budgetedCents * 100).toFloat() else 0f
                        Meter(pct, tone)
                        Text(
                            if (over) "${formatCents(-t.remainingCents)} over budget" else "${formatCents(t.remainingCents)} left",
                            color = tone,
                            style = MaterialTheme.typography.bodyMedium,
                            fontWeight = FontWeight.Bold,
                        )
                    }
                } else {
                    Text("No budgets yet. ${formatCents(t.spentCents)} spent this month.", color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    SmallLabel("Top spending")
                    val top = topSpends(b)
                    if (top.isEmpty()) {
                        Text("Nothing spent yet this month.", color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodyMedium)
                    }
                    top.forEach { c ->
                        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                                CategoryBadge(c.category.icon, c.category.color, size = 28.dp)
                                Text(c.category.name, Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium)
                                Text(formatCents(c.spentCents), fontWeight = FontWeight.Bold, style = MaterialTheme.typography.bodyMedium)
                                c.budgetedCents?.let {
                                    Text(" of ${formatCents(it)}", color = MaterialTheme.colorScheme.onSurfaceVariant, style = MaterialTheme.typography.bodyMedium)
                                }
                            }
                            if (c.budgetedCents != null) {
                                val overCat = (c.remainingCents ?: 0) < 0
                                Meter(barPercent(c), if (overCat) MaterialTheme.money.negative else MaterialTheme.money.positive, height = 5.dp)
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun GoalsCard(load: Load<Goals>) {
    Section("savings", "Goals", "Funded from your savings balance") {
        Loaded(load) { g ->
            Column(verticalArrangement = Arrangement.spacedBy(14.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    SymbolIcon("savings", MaterialTheme.money.positive, size = 30.sp)
                    Column {
                        Text(formatCents(g.balanceCents), style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
                        Text(
                            if (g.accounts.isEmpty()) "No savings account linked" else "In savings",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                        )
                    }
                }
                if (g.goals.isEmpty()) {
                    EmptyState(
                        if (g.completed.isNotEmpty()) "All ${g.completed.size} of your goals are funded. Set a new one."
                        else "No goals yet. Set one to start saving toward it.",
                    )
                } else {
                    g.goals.take(3).forEach { goal ->
                        val pct = goalPercent(goal)
                        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                            Row {
                                Text(goal.name, Modifier.weight(1f), fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium)
                                Text(
                                    "${formatCents(goal.savedCents)} of ${formatCents(goal.targetCents)}",
                                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                                    style = MaterialTheme.typography.bodyMedium,
                                )
                            }
                            Meter(pct.toFloat(), MaterialTheme.money.positive)
                            Text(
                                "$pct%" + (goal.targetMonth?.let { " · by ${formatMonth(it)}" } ?: ""),
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                            )
                        }
                    }
                    if (g.goals.size > 3) {
                        Text("and ${g.goals.size - 3} more", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
        }
    }
}

@Composable
private fun SpendingCard(month: String, load: Load<MonthlyReport>) {
    Section("pie_chart", "Spending by category", formatMonth(month)) {
        Loaded(load) { r ->
            val slices = toSlices(r.spendingByCategory)
            val drawn = slices.filter { it.share > 0 }
            if (drawn.isEmpty()) {
                EmptyState("No spending yet this month.")
                return@Loaded
            }
            Column(verticalArrangement = Arrangement.spacedBy(16.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                Donut(
                    slices = drawn.map { DonutSlice(parseHexColor(it.colorHex), it.share) },
                    modifier = Modifier.size(200.dp),
                ) {
                    Column(horizontalAlignment = Alignment.CenterHorizontally) {
                        Text("Spent", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Text(formatCents(r.totals.spendingCents), style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.Bold, textAlign = TextAlign.Center)
                    }
                }
                Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    drawn.take(5).forEach { s ->
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            CategoryBadge(s.icon, s.colorHex, size = 26.dp)
                            Text(s.name, Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium)
                            Text(formatCents(s.amountCents), style = MaterialTheme.typography.bodyMedium)
                            Text(
                                formatShare(s.share),
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                style = MaterialTheme.typography.bodyMedium,
                                textAlign = TextAlign.End,
                                modifier = Modifier.width(44.dp),
                            )
                        }
                    }
                    if (drawn.size > 5) {
                        Text("and ${drawn.size - 5} more", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
        }
    }
}

@Composable
private fun BillsCard(month: String, load: Load<Recurring>) {
    Section("receipt_long", "Upcoming bills", "Next expected payments") {
        Loaded(load) { r ->
            val bills = upcomingBills(r.bills, r.today)
            if (bills.isEmpty()) {
                EmptyState("No recurring bills found yet.")
                return@Loaded
            }
            Column {
                bills.forEachIndexed { i, (b, late) ->
                    if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                    Row(
                        Modifier.padding(vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.spacedBy(12.dp),
                    ) {
                        CategoryBadge(b.category?.icon, b.category?.color, size = 32.dp)
                        Column(Modifier.weight(1f)) {
                            Text(b.name, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium)
                            Text(
                                (if (late) "Late · expected ${formatDay(b.nextDate)}" else formatDay(b.nextDate)) + " · " + cadenceLabel(b.cadence),
                                style = MaterialTheme.typography.bodySmall,
                                color = if (late) MaterialTheme.money.negative else MaterialTheme.colorScheme.onSurfaceVariant,
                                fontWeight = if (late) FontWeight.Bold else FontWeight.Normal,
                            )
                        }
                        Text((if (b.varies) "~" else "") + formatCents(b.typicalCents), fontWeight = FontWeight.Bold, style = MaterialTheme.typography.bodyMedium)
                    }
                }
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                Row(Modifier.padding(top = 10.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text("Still due in ${formatMonth(month)}", Modifier.weight(1f), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text(formatCents(r.dueCents), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
                }
            }
        }
    }
}
