package com.stackracks.app.ui.settings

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
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.lifecycle.viewmodel.compose.hiltViewModel
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.stackracks.api.models.Account
import com.stackracks.api.models.LinkSession
import com.stackracks.api.models.PlaidItem
import com.stackracks.app.money.formatAgo
import com.stackracks.app.money.formatCents
import com.stackracks.app.ui.Load
import com.stackracks.app.ui.components.ColorDialog
import com.stackracks.app.ui.components.ColorSwatch
import com.stackracks.app.ui.components.ConfirmDialog
import com.stackracks.app.ui.components.EmptyState
import com.stackracks.app.ui.components.ErrorState
import com.stackracks.app.ui.components.LoadingState
import com.stackracks.app.ui.components.SymbolIcon
import com.stackracks.app.ui.components.TitledCard
import com.stackracks.app.ui.components.UiIcon
import com.stackracks.app.ui.components.UiIcons
import com.stackracks.app.ui.dashboard.typeLabel
import com.stackracks.app.ui.theme.money
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

@Composable
fun AccountsRoute(contentPadding: PaddingValues, viewModel: AccountsViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    // Coming back from the browser after Plaid: check right away instead of waiting for the timer.
    LifecycleResumeEffect(Unit) {
        viewModel.checkNow()
        onPauseOrDispose {}
    }
    AccountsScreen(state, contentPadding, viewModel)
    state.link?.let { LinkDialog(it, viewModel) }
    state.unlinking?.let { u ->
        ConfirmDialog(
            title = "Unlink ${bankName(u.item)}?",
            text = "Plaid stops billing for it and it stops syncing. Its accounts and their transaction history are kept. You can link it again later.",
            confirmLabel = "Unlink",
            saving = u.saving,
            error = u.error,
            onConfirm = viewModel::confirmUnlink,
            onDismiss = viewModel::cancelUnlink,
        )
    }
    state.colorFor?.let { a -> ColorDialog("Color for ${a.name}", a.color, onPick = viewModel::setColor, onDismiss = { viewModel.pickColor(null) }) }
}

private fun bankName(i: PlaidItem) = i.institutionName ?: "Unknown bank"

@Composable
fun AccountsScreen(state: AccountsUiState, contentPadding: PaddingValues, vm: AccountsViewModel?) {
    LazyColumn(
        Modifier.fillMaxSize().padding(contentPadding),
        contentPadding = PaddingValues(16.dp, 4.dp, 16.dp, 24.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        item { BanksCard(state, vm) }
        item { AccountsCard(state, vm) }
    }
}

@Composable
private fun BanksCard(state: AccountsUiState, vm: AccountsViewModel?) {
    TitledCard(
        "Linked banks",
        subtitle = "Linked banks sync through Plaid once a day, or whenever you press Sync now.",
        action = if (state.items is Load.Ready && !state.plaidOff) ({
            Button(onClick = { vm?.startLinkFlow(null) }) {
                UiIcon(UiIcons.Add, null, size = 18.dp)
                Text("Link a bank", Modifier.padding(start = 4.dp))
            }
        }) else null,
    ) {
        when (val items = state.items) {
            Load.Loading -> LoadingState()
            is Load.Failed -> ErrorState(items.message, { vm?.retry() })
            is Load.Ready -> when {
                state.plaidOff -> Text("Bank linking isn't set up on this server: it has no Plaid keys.", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                items.value.isEmpty() -> Text("No banks linked yet.", style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
                else -> items.value.forEachIndexed { i, item ->
                    if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                    BankRow(item, state.syncs[item.id], vm)
                }
            }
        }
    }
}

@Composable
private fun BankRow(item: PlaidItem, sync: SyncState?, vm: AccountsViewModel?) {
    val name = bankName(item)
    val needsLogin = item.status == PlaidItem.Status.login_required
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            Box(Modifier.size(36.dp).background(MaterialTheme.colorScheme.surfaceVariant, CircleShape), contentAlignment = Alignment.Center) {
                SymbolIcon("account_balance", MaterialTheme.colorScheme.onSurface, size = 18.sp)
            }
            Column(Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(name, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f, fill = false))
                    StatusBadge(item.status)
                }
                Text(
                    "${item.accountCount} ${if (item.accountCount == 1L) "account" else "accounts"} · " +
                        (item.lastSyncedAt?.let { "Synced ${formatAgo(it)}" } ?: "Not synced yet") +
                        if (item.status == PlaidItem.Status.error && item.lastErrorCode != null) " · ${item.lastErrorCode}" else "",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            IconButton(onClick = { vm?.askUnlink(item) }, modifier = Modifier.semantics { contentDescription = "Unlink $name" }) { SymbolIcon("close", MaterialTheme.colorScheme.onSurfaceVariant, size = 20.sp) }
        }
        Row(Modifier.padding(start = 48.dp), verticalAlignment = Alignment.CenterVertically) {
            if (needsLogin) {
                Button(onClick = { vm?.startLinkFlow(item) }) { Text("Log in again") }
            } else {
                OutlinedButton(onClick = { vm?.sync(item) }, enabled = sync?.running != true) {
                    UiIcon(UiIcons.Sync, null, size = 16.dp)
                    Text(if (sync?.running == true) "Syncing…" else "Sync now", Modifier.padding(start = 6.dp))
                }
            }
        }
        sync?.added?.let {
            Text("Up to date · $it new ${if (it == 1) "transaction" else "transactions"}", Modifier.padding(start = 48.dp).semantics { liveRegion = LiveRegionMode.Polite }, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        sync?.error?.let { Text(it, Modifier.padding(start = 48.dp), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.error) }
    }
}

@Composable
private fun StatusBadge(status: PlaidItem.Status) {
    val (text, bg, fg) = when (status) {
        PlaidItem.Status.ok -> Triple("Connected", MaterialTheme.money.positive.copy(alpha = 0.15f), MaterialTheme.money.positive)
        PlaidItem.Status.login_required -> Triple("Needs login", Color(0xFFF59E0B), Color.Black)
        else -> Triple("Sync error", MaterialTheme.colorScheme.error, MaterialTheme.colorScheme.onError)
    }
    Surface(shape = RoundedCornerShape(50), color = bg) {
        Text(text, Modifier.padding(horizontal = 8.dp, vertical = 1.dp), style = MaterialTheme.typography.labelSmall, color = fg)
    }
}

@Composable
private fun AccountsCard(state: AccountsUiState, vm: AccountsViewModel?) {
    TitledCard("Accounts", subtitle = "Tap a color to change it; charts use it.") {
        when (val load = state.accounts) {
            Load.Loading -> LoadingState()
            is Load.Failed -> ErrorState(load.message, { vm?.retry() })
            is Load.Ready -> {
                if (load.value.isEmpty()) EmptyState("No accounts yet. Link a bank above to bring in your accounts and transactions.")
                load.value.forEachIndexed { i, a ->
                    if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                    AccountRow(a) { vm?.pickColor(a) }
                }
                state.colorError?.let { Text(it, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall) }
            }
        }
    }
}

@Composable
private fun AccountRow(a: Account, onColor: () -> Unit) {
    val cents = a.balance?.currentCents
    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
        ColorSwatch(a.color, "Color for ${a.name}", onClick = onColor)
        Column(Modifier.weight(1f)) {
            Text(a.name + (a.mask?.let { "  ••$it" } ?: ""), style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(listOfNotNull(typeLabel(a.type), a.institution).joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        Text(
            cents?.let(::formatCents) ?: "—",
            style = MaterialTheme.typography.bodyMedium,
            fontWeight = FontWeight.Bold,
            color = if (cents != null && cents < 0) MaterialTheme.money.negative else MaterialTheme.colorScheme.onSurface,
        )
    }
}

private val TIME = DateTimeFormatter.ofPattern("h:mm a", Locale.US)

/** Plaid Hosted Link: explain, open Plaid in the browser, then wait for the server to see it finish. */
@Composable
private fun LinkDialog(flow: LinkFlow, vm: AccountsViewModel) {
    val uri = LocalUriHandler.current
    val bank = flow.item?.institutionName ?: "your bank"
    val title = if (flow.item != null) "Log in to $bank again" else "Link a bank"
    val session = flow.session
    val body: @Composable () -> Unit
    val confirm: @Composable () -> Unit
    var dismiss: (@Composable () -> Unit)? = { TextButton(onClick = vm::closeLink) { Text("Cancel") } }
    var heading = title
    when {
        session == null -> {
            body = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    if (flow.item != null) {
                        Text("$bank needs you to log in again (for example after a password change). This repairs the existing link; nothing new is billed.")
                    } else {
                        Text("You'll log in to your bank on Plaid's page, in your browser. Up to two years of history comes in.")
                        Text("Plaid bills each linked bank, and each bank can only be linked once.")
                    }
                    flow.error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                }
            }
            confirm = {
                Button(onClick = vm::continueLink, enabled = !flow.starting) {
                    if (flow.starting) CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.onPrimary) else Text("Continue")
                }
            }
        }
        session.status == LinkSession.Status.completed -> {
            val linked = session.item
            val name = linked?.institutionName ?: bank
            heading = if (flow.item != null) "$name is connected again" else "Linked $name"
            body = {
                Text(
                    (if (linked != null && flow.item == null) "${linked.accountCount} ${if (linked.accountCount == 1L) "account" else "accounts"} added. " else "") +
                        "Older history can take a few minutes to arrive; it fills in on the next sync.",
                )
            }
            confirm = { Button(onClick = vm::closeLink) { Text("Done") } }
            dismiss = null
        }
        session.status == LinkSession.Status.failed || session.status == LinkSession.Status.expired -> {
            heading = if (flow.item != null) "Not logged in" else "Nothing was linked"
            body = { Text(failureText(session)) }
            confirm = { Button(onClick = vm::restartLink) { Text("Start again") } }
            dismiss = { TextButton(onClick = vm::closeLink) { Text("Close") } }
        }
        else -> {
            val until = runCatching { OffsetDateTime.parse(session.expiresAt).atZoneSameInstant(ZoneId.systemDefault()).format(TIME) }.getOrNull()
            body = {
                Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                    Text("Open Plaid, log in to your bank, then come back to this app." + (until?.let { " The link works until $it." } ?: ""))
                    Button(onClick = { uri.openUri(session.url.toString()) }, modifier = Modifier.fillMaxWidth()) { Text("Open Plaid") }
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        CircularProgressIndicator(Modifier.size(16.dp), strokeWidth = 2.dp)
                        Text("Waiting for you to finish in Plaid…", style = MaterialTheme.typography.bodySmall)
                    }
                    flow.error?.let { Text(it, color = MaterialTheme.colorScheme.error) }
                }
            }
            confirm = { OutlinedButton(onClick = vm::checkNow, enabled = !flow.checking) { Text(if (flow.checking) "Checking…" else "I'm done") } }
        }
    }
    AlertDialog(
        onDismissRequest = { if (session?.status != LinkSession.Status.pending) vm.closeLink() },
        title = { Text(heading) },
        text = body,
        confirmButton = confirm,
        dismissButton = dismiss,
    )
}
