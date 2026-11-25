package com.stackracks.app.ui.transactions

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
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilterChip
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.lifecycle.viewmodel.compose.hiltViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import coil3.compose.SubcomposeAsyncImage
import com.stackracks.api.models.Category
import com.stackracks.api.models.Transaction
import com.stackracks.app.money.formatCents
import com.stackracks.app.money.formatDay
import com.stackracks.app.money.formatMonth
import com.stackracks.app.ui.Load
import com.stackracks.app.ui.components.CategoryBadge
import com.stackracks.app.ui.components.EmptyState
import com.stackracks.app.ui.components.ErrorState
import com.stackracks.app.ui.components.LoadingState
import com.stackracks.app.ui.components.SymbolIcon
import com.stackracks.app.ui.components.parseHexColor
import com.stackracks.app.ui.theme.money

@Composable
fun TransactionsRoute(contentPadding: PaddingValues, viewModel: TransactionsViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    TransactionsScreen(
        state = state,
        contentPadding = contentPadding,
        onPrevious = viewModel::previousMonth,
        onNext = viewModel::nextMonth,
        onQueryChange = viewModel::onQueryChange,
        onFilterChange = viewModel::onFilterChange,
        onRefresh = viewModel::refresh,
        onRetry = viewModel::retry,
        onOpen = viewModel::startEdit,
    )
    state.editing?.let { edit ->
        TransactionEditSheet(
            edit = edit,
            categories = state.pickable,
            tags = state.tags,
            account = state.accountNames[edit.transaction.accountId],
            onChange = viewModel::updateDraft,
            onSave = viewModel::saveEdit,
            onDismiss = viewModel::cancelEdit,
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TransactionsScreen(
    state: TransactionsUiState,
    contentPadding: PaddingValues,
    onPrevious: () -> Unit,
    onNext: () -> Unit,
    onQueryChange: (String) -> Unit,
    onFilterChange: (CategoryFilter) -> Unit,
    onRefresh: () -> Unit,
    onRetry: () -> Unit,
    onOpen: (Transaction) -> Unit,
) {
    Column(Modifier.fillMaxSize().padding(contentPadding)) {
        MonthBar(state.month, state.isCurrentMonth, onPrevious, onNext)
        Column(Modifier.padding(horizontal = 16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(
                value = state.query,
                onValueChange = onQueryChange,
                placeholder = { Text("Search name, bank text, notes, or tag") },
                leadingIcon = { SymbolIcon("search", MaterialTheme.colorScheme.onSurfaceVariant) },
                trailingIcon = if (state.query.isNotEmpty()) {
                    { IconButton(onClick = { onQueryChange("") }, modifier = Modifier.semantics { contentDescription = "Clear search" }) { SymbolIcon("close", MaterialTheme.colorScheme.onSurfaceVariant) } }
                } else null,
                singleLine = true,
                shape = RoundedCornerShape(12.dp),
                modifier = Modifier.fillMaxWidth(),
            )
            CategoryFilterMenu(state.filter, state.pickable, onFilterChange)
        }
        PullToRefreshBox(isRefreshing = state.refreshing, onRefresh = onRefresh, modifier = Modifier.fillMaxSize()) {
            when (val load = state.transactions) {
                Load.Loading -> LoadingState()
                is Load.Failed -> ErrorState(load.message, onRetry)
                is Load.Ready -> {
                    val shown = state.shown
                    LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp, 8.dp, 16.dp, 24.dp)) {
                        item {
                            Text(
                                countLabel(shown.size, load.value.size),
                                style = MaterialTheme.typography.bodySmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                modifier = Modifier.padding(bottom = 4.dp),
                            )
                        }
                        if (shown.isEmpty()) {
                            item {
                                EmptyState(
                                    if (load.value.isEmpty()) "No transactions in ${formatMonth(state.month)}."
                                    else "Nothing matches. Try another search or category.",
                                )
                            }
                        }
                        items(shown, key = { it.id }) { t ->
                            TransactionRow(t, state.accountNames[t.accountId], onClick = { onOpen(t) })
                            HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                        }
                    }
                }
            }
        }
    }
}

private fun countLabel(shown: Int, total: Int): String {
    val noun = if (total == 1) "transaction" else "transactions"
    return if (shown == total) "$total $noun" else "$shown of $total $noun"
}

@Composable
private fun MonthBar(month: String, isCurrent: Boolean, onPrevious: () -> Unit, onNext: () -> Unit) {
    Row(Modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
        IconButton(onClick = onPrevious, modifier = Modifier.semantics { contentDescription = "Previous month" }) {
            SymbolIcon("chevron_left", MaterialTheme.colorScheme.onSurface, size = 24.sp)
        }
        Text(
            formatMonth(month),
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.Bold,
            modifier = Modifier.weight(1f).semantics { heading() },
            textAlign = androidx.compose.ui.text.style.TextAlign.Center,
        )
        IconButton(onClick = onNext, enabled = !isCurrent, modifier = Modifier.semantics { contentDescription = "Next month" }) {
            SymbolIcon(
                "chevron_right",
                if (isCurrent) MaterialTheme.colorScheme.onSurface.copy(alpha = 0.3f) else MaterialTheme.colorScheme.onSurface,
                size = 24.sp,
            )
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun CategoryFilterMenu(filter: CategoryFilter, categories: List<Category>, onChange: (CategoryFilter) -> Unit) {
    var open by remember { mutableStateOf(false) }
    val label = when (filter) {
        CategoryFilter.All -> "All categories"
        CategoryFilter.None -> "Uncategorized"
        is CategoryFilter.Only -> categories.firstOrNull { it.id == filter.id }?.name ?: "Category"
    }
    Box {
        FilterChip(
            selected = filter != CategoryFilter.All,
            onClick = { open = true },
            label = { Text(label) },
            trailingIcon = { SymbolIcon("expand_more", MaterialTheme.colorScheme.onSurfaceVariant, size = 18.sp) },
        )
        DropdownMenu(expanded = open, onDismissRequest = { open = false }) {
            DropdownMenuItem(text = { Text("All categories") }, onClick = { onChange(CategoryFilter.All); open = false })
            DropdownMenuItem(text = { Text("Uncategorized") }, onClick = { onChange(CategoryFilter.None); open = false })
            HorizontalDivider()
            categories.forEach { c ->
                DropdownMenuItem(
                    text = { Text(c.name) },
                    leadingIcon = { CategoryBadge(c.icon, c.color, size = 26.dp) },
                    onClick = { onChange(CategoryFilter.Only(c.id)); open = false },
                )
            }
        }
    }
}

@Composable
fun TransactionRow(t: Transaction, account: String?, onClick: () -> Unit) {
    val title = titleOf(t)
    val credit = t.amountCents > 0
    Row(
        Modifier
            .fillMaxWidth()
            .clickable(onClickLabel = "Edit", onClick = onClick)
            .padding(vertical = 12.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        MerchantMark(t)
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
            Row(verticalAlignment = Alignment.Top) {
                Text(title, Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold, maxLines = 2, overflow = TextOverflow.Ellipsis)
                Text(
                    formatCents(t.amountCents, plusSign = true),
                    style = MaterialTheme.typography.bodyMedium,
                    fontWeight = FontWeight.Bold,
                    color = if (credit) MaterialTheme.money.positive else MaterialTheme.colorScheme.onSurface,
                    modifier = Modifier.padding(start = 8.dp),
                )
            }
            Text(
                listOfNotNull(formatDay(t.date), account).joinToString(" · "),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    SymbolIcon(t.category?.icon, parseHexColor(t.category?.color), size = 14.sp)
                    Text(t.category?.name ?: "Uncategorized", style = MaterialTheme.typography.bodySmall)
                }
                t.tag?.let { Pill("Tag: ${it.name}", MaterialTheme.colorScheme.onSurface, icon = "sell") }
                if (t.pending) Pill("Pending", MaterialTheme.colorScheme.onSurfaceVariant)
                if (t.flow == Transaction.Flow.spending && credit) Pill("Refund", MaterialTheme.money.positive)
                if (t.flow == Transaction.Flow.transfer_internal) Pill("Transfer · not counted", MaterialTheme.colorScheme.onSurfaceVariant)
            }
            t.notes?.let {
                Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2, overflow = TextOverflow.Ellipsis)
            }
        }
    }
}

@Composable
private fun Pill(text: String, color: Color, icon: String? = null) {
    Surface(shape = RoundedCornerShape(50), color = MaterialTheme.colorScheme.surfaceVariant) {
        Row(Modifier.padding(horizontal = 7.dp, vertical = 1.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(3.dp)) {
            if (icon != null) SymbolIcon(icon, color, size = 11.sp)
            Text(text, style = MaterialTheme.typography.labelSmall, color = color)
        }
    }
}

/** The merchant's logo when Plaid has one, else the category icon. */
@Composable
private fun MerchantMark(t: Transaction) {
    val fallback = @Composable { CategoryBadge(t.category?.icon, t.category?.color, size = 38.dp) }
    val logo = t.merchantLogoUrl?.toString()
    if (logo == null || !logo.startsWith("https://")) {
        fallback()
        return
    }
    SubcomposeAsyncImage(
        model = logo,
        contentDescription = null,
        modifier = Modifier.size(38.dp).clip(CircleShape),
        loading = { fallback() },
        error = { fallback() },
    )
}
