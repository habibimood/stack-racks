package com.stackracks.app.ui.settings

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.stackracks.app.ui.components.ConfirmDialog
import com.stackracks.app.ui.components.SymbolIcon
import kotlinx.coroutines.launch

/** One row in a settings list: an icon, a name, a line under it, and ">". */
data class SettingsLink(val icon: String, val label: String, val detail: String, val onClick: () -> Unit)

/** A card of rows that each open a page (Settings, and Settings, Categories). */
@Composable
fun LinkList(links: List<SettingsLink>) {
    Card(colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.surfaceContainer)) {
        Column {
            links.forEachIndexed { i, l ->
                if (i > 0) HorizontalDivider(Modifier.padding(start = 56.dp), color = MaterialTheme.colorScheme.outlineVariant)
                Row(
                    Modifier.fillMaxWidth().clickable(role = Role.Button, onClick = l.onClick).padding(horizontal = 16.dp, vertical = 14.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(16.dp),
                ) {
                    SymbolIcon(l.icon, MaterialTheme.colorScheme.primary, size = 24.sp)
                    Column(Modifier.weight(1f)) {
                        Text(l.label, style = MaterialTheme.typography.bodyLarge, fontWeight = FontWeight.Bold)
                        Text(l.detail, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    SymbolIcon("chevron_right", MaterialTheme.colorScheme.onSurfaceVariant, size = 22.sp)
                }
            }
        }
    }
}

/** Settings: opened from the initial in the header. Holds the only log out button. */
@Composable
fun SettingsScreen(
    contentPadding: PaddingValues,
    onProfile: () -> Unit,
    onAccounts: () -> Unit,
    onCategories: () -> Unit,
    onTags: () -> Unit,
    onRules: () -> Unit,
    onLogout: () -> Unit,
    onLogoutEverywhere: suspend () -> String? = { null },
) {
    var confirmLogout by rememberSaveable { mutableStateOf(false) }
    var confirmEverywhere by rememberSaveable { mutableStateOf(false) }
    var everywhereSaving by remember { mutableStateOf(false) }
    var everywhereError by remember { mutableStateOf<String?>(null) }
    val scope = rememberCoroutineScope()
    Column(
        Modifier.fillMaxSize().padding(contentPadding).verticalScroll(rememberScrollState()).padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(20.dp),
    ) {
        LinkList(
            listOf(
                SettingsLink("face", "Profile", "Your name, report chart, budget alerts, theme", onProfile),
                SettingsLink("account_balance", "Accounts", "Linked banks, balances, account colors", onAccounts),
                SettingsLink("category", "Categories", "Expenses, income, and transfers", onCategories),
                SettingsLink("sell", "Tags", "Rename or delete tags", onTags),
                SettingsLink("gavel", "Rules", "Merchant categorization rules", onRules),
            ),
        )
        Button(
            onClick = { confirmLogout = true },
            colors = ButtonDefaults.buttonColors(containerColor = MaterialTheme.colorScheme.error, contentColor = MaterialTheme.colorScheme.onError),
            modifier = Modifier.fillMaxWidth(),
        ) {
            SymbolIcon("logout", MaterialTheme.colorScheme.onError, size = 20.sp)
            Text("Log out", Modifier.padding(start = 8.dp))
        }
        OutlinedButton(onClick = { everywhereError = null; confirmEverywhere = true }, modifier = Modifier.fillMaxWidth()) {
            Text("Log out everywhere", color = MaterialTheme.colorScheme.error)
        }
    }
    if (confirmEverywhere) {
        ConfirmDialog(
            title = "Log out on every device?",
            text = "Every browser and phone signed in to Stack Racks is signed out, this one too, and this phone forgets its saved password.",
            confirmLabel = "Log out everywhere",
            saving = everywhereSaving,
            error = everywhereError,
            onConfirm = {
                everywhereSaving = true
                scope.launch {
                    everywhereError = onLogoutEverywhere()
                    everywhereSaving = false
                    if (everywhereError == null) confirmEverywhere = false
                }
            },
            onDismiss = { confirmEverywhere = false },
        )
    }
    if (confirmLogout) {
        ConfirmDialog(
            title = "Are you sure you want to log out?",
            text = "You'll need your password to log in again.",
            confirmLabel = "Log out",
            onConfirm = {
                confirmLogout = false
                onLogout()
            },
            onDismiss = { confirmLogout = false },
        )
    }
}
