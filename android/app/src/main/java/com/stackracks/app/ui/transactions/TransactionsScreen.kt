package com.stackracks.app.ui.transactions

import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.selection.selectable
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Badge
import androidx.compose.material3.BadgedBox
import androidx.compose.material3.Button
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.RadioButton
import androidx.compose.material3.TextButton
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.liveRegion
import com.stackracks.api.models.Tag
import com.stackracks.app.ui.components.MonthSwitcher
import com.stackracks.app.ui.components.SidePanel
import com.stackracks.app.ui.components.UiIcon
import com.stackracks.app.ui.components.UiIcons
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
        actions = TransactionsActions(
            onPrevious = viewModel::previousMonth,
            onNext = viewModel::nextMonth,
            onQueryChange = viewModel::onQueryChange,
            onShowFilters = { viewModel.showFilters(true) },
            onRefresh = viewModel::refresh,
            onRetry = viewModel::retry,
            onOpen = viewModel::startEdit,
            onTogglePick = viewModel::togglePick,
            onClearPicked = viewModel::clearPicked,
            onBulk = viewModel::startBulk,
        ),
    )
    if (state.filtersOpen) {
        FilterPanel(
            state = state,
            onCategory = viewModel::onFilterChange,
            onTag = viewModel::onTagFilterChange,
            onSort = viewModel::onSortChange,
            onClear = viewModel::clearFilters,
            onDismiss = { viewModel.showFilters(false) },
        )
    }
    state.bulk?.let { bulk ->
        BulkDialog(
            bulk = bulk,
            selected = state.selected,
            categories = state.pickable,
            tags = state.tags,
            onChange = viewModel::setBulkChange,
            onConfirm = viewModel::confirmBulk,
            onDismiss = viewModel::cancelBulk,
        )
    }
    state.editing?.let { edit ->
        TransactionEditSheet(
            edit = edit,
            categories = state.pickable,
            tags = state.tags,
            account = state.accountNames[edit.transaction.accountId],
            onChange = viewModel::updateDraft,
            onSave = viewModel::saveEdit,
            onDismiss = viewModel::cancelEdit,
            cash = viewModel.cash,
        )
    }
}

/** What the Transactions page can ask for. */
data class TransactionsActions(
    val onPrevious: () -> Unit = {},
    val onNext: () -> Unit = {},
    val onQueryChange: (String) -> Unit = {},
    val onShowFilters: () -> Unit = {},
    val onRefresh: () -> Unit = {},
    val onRetry: () -> Unit = {},
    val onOpen: (Transaction) -> Unit = {},
    val onTogglePick: (Transaction) -> Unit = {},
    val onClearPicked: () -> Unit = {},
    val onBulk: (BulkAction) -> Unit = {},
)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun TransactionsScreen(state: TransactionsUiState, contentPadding: PaddingValues, actions: TransactionsActions) {
    Box(Modifier.fillMaxSize().padding(contentPadding)) {
        Column(Modifier.fillMaxSize()) {
            Row(
                Modifier.fillMaxWidth().padding(start = 16.dp, end = 8.dp, top = 4.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(4.dp),
            ) {
                OutlinedTextField(
                    value = state.query,
                    onValueChange = actions.onQueryChange,
                    placeholder = { Text("Search") },
                    leadingIcon = { SymbolIcon("search", MaterialTheme.colorScheme.onSurfaceVariant) },
                    trailingIcon = if (state.query.isNotEmpty()) {
                        { IconButton(onClick = { actions.onQueryChange("") }, modifier = Modifier.semantics { contentDescription = "Clear search" }) { SymbolIcon("close", MaterialTheme.colorScheme.onSurfaceVariant) } }
                    } else null,
                    singleLine = true,
                    shape = RoundedCornerShape(50),
                    modifier = Modifier.weight(1f),
                )
                BadgedBox(
                    badge = { if (state.activeFilters > 0) Badge(containerColor = MaterialTheme.colorScheme.primary) { Text(state.activeFilters.toString()) } },
                ) {
                    IconButton(onClick = actions.onShowFilters) { UiIcon(UiIcons.Filter, "Filters") }
                }
            }
            MonthSwitcher(state.month, state.isCurrentMonth, actions.onPrevious, actions.onNext)
            PullToRefreshBox(isRefreshing = state.refreshing, onRefresh = actions.onRefresh, modifier = Modifier.fillMaxSize()) {
                when (val load = state.transactions) {
                    Load.Loading -> LoadingState()
                    is Load.Failed -> ErrorState(load.message, actions.onRetry)
                    is Load.Ready -> {
                        val shown = state.shown
                        val picking = state.picked.isNotEmpty()
                        LazyColumn(Modifier.fillMaxSize(), contentPadding = PaddingValues(16.dp, 0.dp, 16.dp, if (picking) 96.dp else 24.dp)) {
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
                                        else "Nothing matches. Try another search or filter.",
                                    )
                                }
                            }
                            items(shown, key = { it.id }) { t ->
                                TransactionRow(
                                    t,
                                    state.accountNames[t.accountId],
                                    picked = if (picking) t.id in state.picked else null,
                                    onClick = { if (picking) actions.onTogglePick(t) else actions.onOpen(t) },
                                    onLongClick = { actions.onTogglePick(t) },
                                )
                                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                            }
                        }
                    }
                }
            }
        }
        val selected = state.selected
        if (selected.isNotEmpty()) {
            BulkBar(selected.size, actions.onBulk, actions.onClearPicked, Modifier.align(Alignment.BottomCenter))
        }
    }
}

private fun countLabel(shown: Int, total: Int): String {
    val noun = if (total == 1) "transaction" else "transactions"
    return if (shown == total) "$total $noun" else "$shown of $total $noun"
}

/** Shown while rows are picked: set their category or tag, or hide them (each confirmed). */
@Composable
private fun BulkBar(count: Int, onBulk: (BulkAction) -> Unit, onClear: () -> Unit, modifier: Modifier = Modifier) {
    Surface(
        shape = RoundedCornerShape(20.dp),
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        shadowElevation = 8.dp,
        modifier = modifier.padding(12.dp).fillMaxWidth(),
    ) {
        Row(Modifier.padding(start = 16.dp, end = 4.dp, top = 6.dp, bottom = 6.dp), verticalAlignment = Alignment.CenterVertically) {
            Text(
                "$count selected",
                fontWeight = FontWeight.Bold,
                style = MaterialTheme.typography.bodyMedium,
                modifier = Modifier.weight(1f).semantics { liveRegion = LiveRegionMode.Polite },
            )
            TextButton(onClick = { onBulk(BulkAction.Category) }) { Text("Category") }
            TextButton(onClick = { onBulk(BulkAction.Tag) }) { Text("Tag") }
            TextButton(onClick = { onBulk(BulkAction.Hide) }) { Text("Hide") }
            IconButton(onClick = onClear) { UiIcon(UiIcons.Close, "Clear selection", size = 20.dp) }
        }
    }
}

@Composable
private fun BulkDialog(
    bulk: BulkState,
    selected: List<Transaction>,
    categories: List<Category>,
    tags: List<Tag>,
    onChange: (BulkChange) -> Unit,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(bulk.action.title) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(
                    countLabel(selected.size) + " selected." + if (bulk.action == BulkAction.Category) " This doesn't create merchant rules." else "",
                    style = MaterialTheme.typography.bodyMedium,
                )
                when (bulk.action) {
                    BulkAction.Category -> CategoryPicker(
                        selectedId = (bulk.change as? BulkChange.Category)?.id,
                        categories = categories,
                        enabled = !bulk.saving,
                        emptyLabel = "Pick a category",
                    ) { id -> onChange(BulkChange.Category(id, categories.first { it.id == id }.name)) }
                    BulkAction.Tag -> TagField(
                        value = (bulk.change as? BulkChange.Tag)?.name.orEmpty(),
                        tags = tags,
                        enabled = !bulk.saving,
                    ) { onChange(BulkChange.Tag(it)) }
                    BulkAction.Hide -> Unit
                }
                bulk.change?.let {
                    Text(bulkSummary(selected, it), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
                }
                bulk.error?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodyMedium) }
            }
        },
        confirmButton = {
            Button(onClick = onConfirm, enabled = bulk.change != null && !bulk.saving) {
                if (bulk.saving) CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp) else Text(if (bulk.action == BulkAction.Hide) "Hide" else "Apply")
            }
        },
        dismissButton = { TextButton(onClick = onDismiss, enabled = !bulk.saving) { Text("Cancel") } },
    )
}

/** Category, tag, and sort, in a panel from the right. */
@Composable
private fun FilterPanel(
    state: TransactionsUiState,
    onCategory: (CategoryFilter) -> Unit,
    onTag: (TagFilter) -> Unit,
    onSort: (TransactionSort) -> Unit,
    onClear: () -> Unit,
    onDismiss: () -> Unit,
) {
    SidePanel(
        title = "Filters",
        onDismiss = onDismiss,
        footer = {
            Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton(onClick = onClear, enabled = state.activeFilters > 0, modifier = Modifier.weight(1f)) { Text("Reset") }
                Button(onClick = onDismiss, modifier = Modifier.weight(1f)) { Text("Done") }
            }
        },
    ) {
        PanelHeading("Sort")
        TransactionSort.entries.forEach { s -> Choice(s.label, state.sort == s) { onSort(s) } }
        PanelHeading("Category")
        Choice("All categories", state.filter == CategoryFilter.All) { onCategory(CategoryFilter.All) }
        Choice("Uncategorized", state.filter == CategoryFilter.None) { onCategory(CategoryFilter.None) }
        state.pickable.forEach { c ->
            Choice(c.name, state.filter == CategoryFilter.Only(c.id), leading = { CategoryBadge(c.icon, c.color, size = 26.dp) }) {
                onCategory(CategoryFilter.Only(c.id))
            }
        }
        PanelHeading("Tag")
        Choice("All tags", state.tagFilter == TagFilter.All) { onTag(TagFilter.All) }
        Choice("No tag", state.tagFilter == TagFilter.None) { onTag(TagFilter.None) }
        state.tags.sortedBy { it.name.lowercase() }.forEach { t ->
            Choice(t.name, state.tagFilter == TagFilter.Only(t.id)) { onTag(TagFilter.Only(t.id)) }
        }
    }
}

@Composable
private fun PanelHeading(text: String) {
    Text(
        text,
        style = MaterialTheme.typography.titleSmall,
        fontWeight = FontWeight.Bold,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        modifier = Modifier.padding(top = 16.dp, bottom = 4.dp).semantics { heading() },
    )
}

@Composable
private fun Choice(label: String, selected: Boolean, leading: (@Composable () -> Unit)? = null, onClick: () -> Unit) {
    Row(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(10.dp))
            .selectable(selected = selected, role = Role.RadioButton, onClick = onClick)
            .padding(vertical = 6.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(10.dp),
    ) {
        RadioButton(selected = selected, onClick = null)
        leading?.invoke()
        Text(label, style = MaterialTheme.typography.bodyMedium, maxLines = 1, overflow = TextOverflow.Ellipsis)
    }
}

@Composable
fun TransactionRow(
    t: Transaction,
    account: String?,
    onClick: () -> Unit,
    picked: Boolean? = null,
    onLongClick: (() -> Unit)? = null,
) {
    // A report's copy for one cash line shows the line; it is edited on its withdrawal.
    val line = t.cashLine
    val title = line?.description ?: titleOf(t)
    val shownCents = if (line != null) t.countedCents else t.amountCents
    val credit = shownCents > 0
    Row(
        Modifier
            .fillMaxWidth()
            .combinedClickable(
                onClickLabel = if (picked != null) "Select" else "Edit",
                onLongClickLabel = if (onLongClick != null) "Select" else null,
                onLongClick = onLongClick,
                onClick = onClick,
            )
            .padding(vertical = 12.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (picked != null) Checkbox(checked = picked, onCheckedChange = null)
        MerchantMark(t)
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
            Row(verticalAlignment = Alignment.Top) {
                Text(title, Modifier.weight(1f), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold, maxLines = 2, overflow = TextOverflow.Ellipsis)
                Text(
                    formatCents(shownCents, plusSign = true),
                    style = MaterialTheme.typography.bodyMedium,
                    fontWeight = FontWeight.Bold,
                    color = if (credit) MaterialTheme.money.positive else MaterialTheme.colorScheme.onSurface,
                    modifier = Modifier.padding(start = 8.dp),
                )
            }
            Text(
                listOfNotNull(formatDay(line?.date ?: t.date), account).joinToString(" · "),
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
                val part = isPaybackPart(t)
                if (t.flow == Transaction.Flow.spending && credit && !part && line == null) Pill("Refund", MaterialTheme.money.positive)
                if (line != null) Pill("Cash", MaterialTheme.colorScheme.onSurfaceVariant)
                if (t.flow == Transaction.Flow.payback || part) Pill("Payback", MaterialTheme.money.positive)
                if (t.flow == Transaction.Flow.transfer_internal) Pill("Transfer · not counted", MaterialTheme.colorScheme.onSurfaceVariant)
            }
            // What a payback covers, what a purchase had paid back, and (in a report) a tag
            // payback's share of this category.
            listOfNotNull(
                line?.let { "Cash from: ${titleOf(t)} · ${formatCents(-t.amountCents)} on ${formatDay(t.date)}" },
                cashSummary(t)?.takeIf { line == null }?.let { "Cash spending: $it" },
                paidBackSummary(t)?.let { "Paid back: $it" },
                paybackSummary(t)?.let { "Pays back: $it" },
                if (isPaybackPart(t)) "Counts here: ${formatCents(t.countedCents, plusSign = true)}" else null,
            ).forEach {
                Text(it, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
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
