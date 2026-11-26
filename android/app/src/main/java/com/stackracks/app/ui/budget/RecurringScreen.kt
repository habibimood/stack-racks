package com.stackracks.app.ui.budget

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Checkbox
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.lifecycle.viewmodel.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.stackracks.api.models.Bill
import com.stackracks.api.models.BillEntry
import com.stackracks.api.models.Recurring
import com.stackracks.app.money.formatCents
import com.stackracks.app.money.formatDay
import com.stackracks.app.money.formatMonth
import com.stackracks.app.ui.Load
import com.stackracks.app.ui.components.CategoryBadge
import com.stackracks.app.ui.components.ChartLegend
import com.stackracks.app.ui.components.EmptyState
import com.stackracks.app.ui.components.ErrorState
import com.stackracks.app.ui.components.LoadingState
import com.stackracks.app.ui.components.MonthSwitcher
import com.stackracks.app.ui.components.TitledCard
import com.stackracks.app.ui.components.UiIcon
import com.stackracks.app.ui.components.UiIcons
import com.stackracks.app.ui.dashboard.cadenceLabel
import com.stackracks.app.ui.theme.money

@Composable
fun RecurringRoute(contentPadding: PaddingValues, viewModel: RecurringViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    RecurringScreen(state, contentPadding, viewModel)
}

@Composable
fun RecurringScreen(state: RecurringUiState, contentPadding: PaddingValues, vm: RecurringViewModel?) {
    Box(Modifier.fillMaxSize().padding(contentPadding)) {
        when (val load = state.data) {
            Load.Loading -> LoadingState()
            is Load.Failed -> ErrorState(load.message, { vm?.retry() })
            is Load.Ready -> LazyColumn(
                Modifier.fillMaxSize(),
                contentPadding = PaddingValues(16.dp, 4.dp, 16.dp, 24.dp),
                verticalArrangement = Arrangement.spacedBy(14.dp),
            ) {
                val data = load.value
                item { SummaryCard(data) }
                item { CalendarCard(data, state, vm) }
                item { BillsCard(data, state, vm) }
                if (data.dismissed.isNotEmpty()) item { DismissedCard(data, state, vm) }
            }
        }
    }
}

@Composable
private fun SummaryCard(data: Recurring) {
    TitledCard(
        "Recurring payments",
        subtitle = "Found in your spending: the same merchant at a steady pace. Paydays show on the calendar but aren't counted here.",
    ) {
        Row {
            Stat("Bills", data.bills.size.toString(), Modifier.weight(1f))
            Stat("A month", formatCents(data.monthlyCents), Modifier.weight(1f))
            Stat("A year", formatCents(data.yearlyCents), Modifier.weight(1f))
        }
    }
}

@Composable
private fun Stat(label: String, value: String, modifier: Modifier) {
    Column(modifier) {
        Text(label, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Text(value, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Bold)
    }
}

@Composable
private fun dotColor(e: BillEntry): Color = when {
    e.kind == BillEntry.Kind.paycheck -> MaterialTheme.money.positive
    e.status == BillEntry.Status.paid -> MaterialTheme.colorScheme.onSurfaceVariant
    else -> MaterialTheme.colorScheme.error
}

@Composable
private fun CalendarCard(data: Recurring, state: RecurringUiState, vm: RecurringViewModel?) {
    val entries = byDate(data.calendar)
    val isCurrent = data.month == state.thisMonth
    TitledCard(
        "Bills calendar",
        subtitle = if (isCurrent) "${formatCents(data.paidCents)} paid · ${formatCents(data.dueCents)} still due this month"
        else "${formatCents(data.dueCents)} expected in ${formatMonth(data.month)}",
    ) {
        MonthSwitcher(state.month, isCurrent = !state.canNext, onPrevious = { vm?.previousMonth() }, onNext = { vm?.nextMonth() }, canPrevious = state.canPrevious)
        ChartLegend(listOf(MaterialTheme.colorScheme.onSurfaceVariant to "Paid", MaterialTheme.colorScheme.error to "Due or late", MaterialTheme.money.positive to "Payday"))
        Column(Modifier.fillMaxWidth().border(1.dp, MaterialTheme.colorScheme.outlineVariant, RoundedCornerShape(10.dp)).clip(RoundedCornerShape(10.dp))) {
            Row(Modifier.background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.5f)).clearAndSetSemantics {}) {
                listOf("S", "M", "T", "W", "T", "F", "S").forEach {
                    Text(it, Modifier.weight(1f).padding(vertical = 4.dp), textAlign = TextAlign.Center, style = MaterialTheme.typography.labelSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
            calendarWeeks(data.month).forEach { week ->
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                Row {
                    week.forEach { day -> DayCell(day, data.today, day?.let { entries[it] }.orEmpty(), Modifier.weight(1f)) }
                }
            }
        }
        // The cells only fit dots, so the details are listed by day.
        if (entries.isEmpty()) {
            Text("Nothing this month.", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        entries.forEach { (day, list) ->
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Text(formatDay(day), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                list.forEach { e -> EntryLine(e) }
            }
        }
    }
}

@Composable
private fun DayCell(day: String?, today: String, entries: List<BillEntry>, modifier: Modifier) {
    val isToday = day == today
    Column(
        modifier
            .heightIn(min = 46.dp)
            .background(if (day == null) MaterialTheme.colorScheme.surfaceVariant.copy(alpha = 0.3f) else Color.Transparent)
            .padding(3.dp)
            .semantics { if (day != null) contentDescription = formatDay(day) + (if (isToday) ", today" else "") + entries.joinToString("") { ". " + describe(it) } },
        verticalArrangement = Arrangement.spacedBy(3.dp),
    ) {
        if (day != null) {
            Box(
                Modifier.size(20.dp).background(if (isToday) MaterialTheme.colorScheme.primary else Color.Transparent, CircleShape),
                contentAlignment = Alignment.Center,
            ) {
                Text(
                    day.takeLast(2).trimStart('0'),
                    style = MaterialTheme.typography.labelSmall,
                    color = if (isToday) MaterialTheme.colorScheme.onPrimary else MaterialTheme.colorScheme.onSurfaceVariant,
                    fontWeight = if (isToday) FontWeight.Bold else FontWeight.Normal,
                )
            }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(2.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                entries.forEach { e -> Box(Modifier.size(6.dp).background(dotColor(e), CircleShape)) }
            }
        }
    }
}

@Composable
private fun EntryLine(e: BillEntry) {
    val paycheck = e.kind == BillEntry.Kind.paycheck
    val (bg, fg) = when {
        paycheck -> MaterialTheme.money.positive.copy(alpha = 0.15f) to MaterialTheme.money.positive
        e.status == BillEntry.Status.paid -> MaterialTheme.colorScheme.surfaceVariant to MaterialTheme.colorScheme.onSurfaceVariant
        else -> MaterialTheme.colorScheme.error.copy(alpha = 0.1f) to MaterialTheme.colorScheme.error
    }
    Surface(
        shape = RoundedCornerShape(6.dp),
        color = bg,
        modifier = Modifier.fillMaxWidth().then(if (!paycheck && e.status == BillEntry.Status.late) Modifier.border(1.dp, MaterialTheme.colorScheme.error, RoundedCornerShape(6.dp)) else Modifier),
    ) {
        Row(Modifier.padding(horizontal = 8.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
            if (e.status == BillEntry.Status.paid) UiIcon(UiIcons.Check, null, tint = fg, size = 14.dp)
            Text(e.name, Modifier.weight(1f), style = MaterialTheme.typography.bodySmall, color = fg, maxLines = 1, overflow = TextOverflow.Ellipsis)
            if (e.status == BillEntry.Status.late) Text("late", style = MaterialTheme.typography.bodySmall, color = fg, fontWeight = FontWeight.Bold)
            Text(formatCents(e.amountCents), style = MaterialTheme.typography.bodySmall, color = fg)
        }
    }
}

@Composable
private fun BillsCard(data: Recurring, state: RecurringUiState, vm: RecurringViewModel?) {
    TitledCard(
        "Bills & subscriptions",
        subtitle = "Largest first. Tick bills to see what you'd keep in a year without them. Something here that isn't a bill? Mark it “Not a bill”.",
    ) {
        if (data.bills.isEmpty()) {
            EmptyState("No recurring payments yet. A bill shows up here after three payments to the same merchant at a steady pace (two for yearly ones).")
        }
        data.bills.forEachIndexed { i, b ->
            if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            BillRow(b, data.today, b.id in state.ticked, state.busy, onToggle = { vm?.toggle(b.id) }, onDismiss = { vm?.setDismissed(b.id, true) })
        }
        state.error?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
        val sum = whatIf(data.bills, state.ticked)
        if (sum.count > 0) {
            Surface(shape = RoundedCornerShape(10.dp), color = MaterialTheme.money.positive.copy(alpha = 0.1f)) {
                Row(Modifier.padding(start = 12.dp), verticalAlignment = Alignment.CenterVertically) {
                    Text(
                        "Without ${if (sum.count == 1) "this bill" else "these ${sum.count} bills"}, you'd keep ${formatCents(sum.yearlyCents)} a year (${formatCents(sum.monthlyCents)} a month).",
                        Modifier.weight(1f),
                        style = MaterialTheme.typography.bodyMedium,
                    )
                    TextButton(onClick = { vm?.clearTicked() }) { Text("Clear") }
                }
            }
        }
    }
}

@Composable
private fun BillRow(b: Bill, today: String, ticked: Boolean, busy: Boolean, onToggle: () -> Unit, onDismiss: () -> Unit) {
    val overdue = b.nextDate < today
    Row(verticalAlignment = Alignment.Top) {
        Checkbox(checked = ticked, onCheckedChange = { onToggle() }, modifier = Modifier.semantics { contentDescription = "Without ${b.name}" })
        Column(Modifier.weight(1f).padding(top = 10.dp), verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                b.category?.let { CategoryBadge(it.icon, it.color, size = 22.dp) }
                Text(b.name, Modifier.weight(1f, fill = false), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
                if (b.varies) {
                    Surface(shape = RoundedCornerShape(50), color = MaterialTheme.colorScheme.surfaceVariant) {
                        Text("Varies", Modifier.padding(horizontal = 6.dp), style = MaterialTheme.typography.labelSmall)
                    }
                }
            }
            Text(
                "${cadenceLabel(b.cadence)} · usually ${formatCents(b.typicalCents)}" + (b.category?.let { " · ${it.name}" } ?: ""),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(
                if (overdue) "Expected ${formatDay(b.nextDate)}, not paid yet" else "Next ${formatDay(b.nextDate)}",
                style = MaterialTheme.typography.bodySmall,
                color = if (overdue) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        Column(Modifier.padding(top = 10.dp), horizontalAlignment = Alignment.End) {
            Text("${formatCents(b.monthlyCents)}/mo", style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
            Text("${formatCents(b.yearlyCents)}/yr", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            TextButton(onClick = onDismiss, enabled = !busy, modifier = Modifier.semantics { contentDescription = "${b.name} is not a bill" }) {
                UiIcon(UiIcons.HiddenEye, null, size = 14.dp)
                Text("Not a bill", Modifier.padding(start = 4.dp), fontSize = 12.sp)
            }
        }
    }
}

@Composable
private fun DismissedCard(data: Recurring, state: RecurringUiState, vm: RecurringViewModel?) {
    TitledCard("Not bills", subtitle = "Hidden from your bills and the calendar. Restore one if it is a bill after all.") {
        data.dismissed.forEachIndexed { i, d ->
            if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(d.name, Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium)
                TextButton(onClick = { vm?.setDismissed(d.id, false) }, enabled = !state.busy, modifier = Modifier.semantics { contentDescription = "Restore ${d.name}" }) {
                    UiIcon(UiIcons.Sync, null, size = 14.dp)
                    Text("Restore", Modifier.padding(start = 4.dp))
                }
            }
        }
    }
}
