package com.stackracks.app.notify

import android.Manifest
import android.content.Intent
import android.os.Build
import android.provider.Settings
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.hilt.lifecycle.viewmodel.compose.hiltViewModel
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.LifecycleEventEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import com.stackracks.app.ui.components.TitledCard
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch

@HiltViewModel
class NotificationsViewModel @Inject constructor(
    private val prefs: NotificationPrefs,
    private val notifier: Notifier,
    val openRequests: OpenRequests,
) : ViewModel() {
    val enabled: StateFlow<Set<NotifyType>?> = prefs.enabled.stateIn(viewModelScope, SharingStarted.Eagerly, null)

    private val _allowed = MutableStateFlow(notifier.allowed())
    /** Android lets the app post notifications (re-checked when a screen resumes). */
    val allowed: StateFlow<Boolean> = _allowed.asStateFlow()

    fun refreshAllowed() {
        _allowed.value = notifier.allowed()
    }

    fun setEnabled(type: NotifyType, on: Boolean) {
        viewModelScope.launch {
            prefs.setEnabled(type, on)
            if (on && type != NotifyType.MonthlyReport) notifier.checkNow()
        }
    }

    /** Once, after signing in: Android 13+ needs the owner to allow notifications. */
    suspend fun shouldAskPermission(): Boolean {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU || notifier.allowed() || prefs.permissionAsked()) return false
        prefs.setPermissionAsked()
        return true
    }

    fun permissionAnswered() {
        refreshAllowed()
        if (_allowed.value) notifier.checkNow()
    }

    fun signedIn() = notifier.checkNow()

    /** The Android 13+ permission alone (notifications can also be blocked in system settings). */
    fun permissionGranted(): Boolean = notifier.permissionGranted()
}

/**
 * In the signed-in app: asks for the notification permission once (not while another dialog,
 * like the fingerprint offer, is up), checks for alerts, and opens the page a tapped
 * notification asked for.
 */
@Composable
fun NotificationEffects(canAsk: Boolean, onOpen: (OpenRequest) -> Unit, viewModel: NotificationsViewModel = hiltViewModel()) {
    val request by viewModel.openRequests.request.collectAsStateWithLifecycle()
    val launcher = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { viewModel.permissionAnswered() }
    LaunchedEffect(Unit) { viewModel.signedIn() }
    LaunchedEffect(canAsk) {
        if (canAsk && Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU && viewModel.shouldAskPermission()) {
            launcher.launch(Manifest.permission.POST_NOTIFICATIONS)
        }
    }
    LaunchedEffect(request) {
        request?.let {
            viewModel.openRequests.consumed()
            onOpen(it)
        }
    }
}

/** Profile's Notifications card: a switch per kind, and a way back in if Android blocks them. */
@Composable
fun NotificationsCard(viewModel: NotificationsViewModel = hiltViewModel()) {
    val enabled by viewModel.enabled.collectAsStateWithLifecycle()
    val allowed by viewModel.allowed.collectAsStateWithLifecycle()
    LifecycleEventEffect(Lifecycle.Event.ON_RESUME) { viewModel.refreshAllowed() }
    val context = LocalContext.current
    val openSettings = {
        context.startActivity(
            Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
        )
    }
    // Android answers "no" at once after the owner has refused twice; then only settings can turn them on.
    val launcher = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { granted ->
        viewModel.permissionAnswered()
        if (!granted || !viewModel.allowed.value) openSettings()
    }
    NotificationsCardContent(
        enabled = enabled ?: NotifyType.entries.toSet(),
        allowed = allowed,
        onToggle = viewModel::setEnabled,
        onAllow = {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU && !viewModel.permissionGranted()) launcher.launch(Manifest.permission.POST_NOTIFICATIONS)
            else openSettings()
        },
    )
}

@Composable
fun NotificationsCardContent(enabled: Set<NotifyType>, allowed: Boolean, onToggle: (NotifyType, Boolean) -> Unit, onAllow: () -> Unit) {
    TitledCard("Notifications", subtitle = if (allowed) null else "Notifications are off for Stack Racks on this phone.") {
        if (!allowed) {
            OutlinedButton(onClick = onAllow, modifier = Modifier.fillMaxWidth()) { Text("Turn on notifications") }
        }
        Column {
            NotifyType.entries.forEachIndexed { i, t ->
                if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
                Row(Modifier.fillMaxWidth().padding(vertical = 8.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    Column(Modifier.weight(1f)) {
                        Text(t.label, style = MaterialTheme.typography.bodyMedium, fontWeight = FontWeight.Bold)
                        Text(t.detail, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    Switch(
                        checked = t in enabled,
                        onCheckedChange = { onToggle(t, it) },
                        enabled = allowed,
                        modifier = Modifier.semantics { contentDescription = t.label },
                    )
                }
            }
        }
    }
}
