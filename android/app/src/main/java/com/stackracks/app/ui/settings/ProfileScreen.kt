package com.stackracks.app.ui.settings

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SegmentedButton
import androidx.compose.material3.SegmentedButtonDefaults
import androidx.compose.material3.SingleChoiceSegmentedButtonRow
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import com.stackracks.app.notify.NotificationsCard
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.hilt.lifecycle.viewmodel.compose.hiltViewModel
import androidx.lifecycle.ViewModel
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewModelScope
import com.stackracks.api.models.ReportView
import com.stackracks.api.models.Settings
import com.stackracks.api.models.SettingsUpdate
import com.stackracks.app.server.AppPrefs
import com.stackracks.app.server.PasswordVault
import com.stackracks.app.server.SettingsRepository
import com.stackracks.app.server.ThemeMode
import com.stackracks.app.server.userMessage
import com.stackracks.app.ui.components.ErrorState
import com.stackracks.app.ui.components.LoadingState
import com.stackracks.app.ui.components.SymbolIcon
import com.stackracks.app.ui.components.TitledCard
import dagger.hilt.android.lifecycle.HiltViewModel
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.onStart
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

const val MAX_DISPLAY_NAME = 40

/** Which setting is saving or failed, so each card shows its own state. */
enum class ProfileField { Name, ReportView, Alert }

data class ProfileUiState(
    val settings: Settings? = null,
    val loadError: String? = null,
    val name: String? = null,
    val alert: String? = null,
    val saving: ProfileField? = null,
    val error: Pair<ProfileField, String>? = null,
    val theme: ThemeMode = ThemeMode.System,
    /** The password is saved for fingerprint sign-in on this phone. */
    val fingerprint: Boolean = false,
) {
    /** The name as typed (starts as the saved one). */
    val nameText: String get() = name ?: settings?.displayName.orEmpty()
    val nameValid: Boolean get() = nameText.trim().codePointCount(0, nameText.trim().length) <= MAX_DISPLAY_NAME
    val nameChanged: Boolean get() = settings != null && nameText.trim() != settings.displayName

    val alertText: String get() = alert ?: settings?.budgetAlertPercent?.toString().orEmpty()
    val alertValue: Int? get() = alertText.takeIf { Regex("""^\d{1,2}$""").matches(it) }?.toInt()?.takeIf { it in 1..99 }
    val alertChanged: Boolean get() = settings != null && alertValue != null && alertValue != settings.budgetAlertPercent
}

/** Profile: the shared settings (name, report chart, alert percent) and this phone's theme. */
@HiltViewModel
class ProfileViewModel @Inject constructor(
    private val repo: SettingsRepository,
    private val prefs: AppPrefs,
    private val vault: PasswordVault,
) : ViewModel() {
    private val local = MutableStateFlow(ProfileUiState())
    val state: StateFlow<ProfileUiState> = combine(local, repo.settings, prefs.theme.onStart { emit(ThemeMode.System) }, vault.saved) { s, settings, theme, saved ->
        s.copy(settings = settings ?: s.settings, theme = theme, fingerprint = saved == true)
    }.stateIn(viewModelScope, SharingStarted.Eagerly, ProfileUiState())

    /** Deletes the saved password; the next start asks for it typed. */
    fun turnOffFingerprint() {
        viewModelScope.launch { vault.clear() }
    }

    init {
        load()
    }

    fun load() {
        local.update { it.copy(loadError = null) }
        viewModelScope.launch {
            try {
                repo.load()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                local.update { it.copy(loadError = e.userMessage()) }
            }
        }
    }

    fun setName(v: String) = local.update { it.copy(name = v, error = null) }
    fun setAlert(v: String) = local.update { it.copy(alert = v.trim(), error = null) }

    fun saveName() {
        val s = state.value
        if (!s.nameValid || !s.nameChanged) return
        save(ProfileField.Name, SettingsUpdate(displayName = s.nameText.trim())) { it.copy(name = null) }
    }

    fun saveAlert() {
        val s = state.value
        val n = s.alertValue ?: return
        if (!s.alertChanged) return
        save(ProfileField.Alert, SettingsUpdate(budgetAlertPercent = n)) { it.copy(alert = null) }
    }

    fun setReportView(v: ReportView) {
        if (v == state.value.settings?.reportView) return
        save(ProfileField.ReportView, SettingsUpdate(reportView = v)) { it }
    }

    fun setTheme(mode: ThemeMode) {
        viewModelScope.launch { prefs.setTheme(mode) }
    }

    private fun save(field: ProfileField, change: SettingsUpdate, done: (ProfileUiState) -> ProfileUiState) {
        if (local.value.saving != null) return
        local.update { it.copy(saving = field, error = null) }
        viewModelScope.launch {
            try {
                repo.update(change)
                local.update { done(it).copy(saving = null) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                local.update { it.copy(saving = null, error = field to e.userMessage()) }
            }
        }
    }
}

@Composable
fun ProfileRoute(contentPadding: PaddingValues, viewModel: ProfileViewModel = hiltViewModel()) {
    val state by viewModel.state.collectAsStateWithLifecycle()
    ProfileScreen(state, contentPadding, viewModel, notifications = { NotificationsCard() })
}

@Composable
fun ProfileScreen(state: ProfileUiState, contentPadding: PaddingValues, vm: ProfileViewModel?, notifications: @Composable () -> Unit = {}) {
    Column(
        Modifier.fillMaxSize().padding(contentPadding).verticalScroll(rememberScrollState()).padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp),
    ) {
        val settings = state.settings
        when {
            settings == null && state.loadError != null -> ErrorState(state.loadError, { vm?.load() })
            settings == null -> LoadingState()
            else -> {
                TitledCard("Your name", subtitle = "Home greets you with it, and its first letter is your initial. Leave it blank for a plain hello.") {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(
                            value = state.nameText,
                            onValueChange = { vm?.setName(it) },
                            label = { Text("Name") },
                            singleLine = true,
                            isError = !state.nameValid,
                            keyboardOptions = KeyboardOptions(capitalization = KeyboardCapitalization.Words),
                            modifier = Modifier.weight(1f),
                        )
                        OutlinedButton(onClick = { vm?.saveName() }, enabled = state.nameValid && state.nameChanged && state.saving == null) { Text("Save") }
                    }
                    if (!state.nameValid) ErrorLine("Use $MAX_DISPLAY_NAME characters or fewer.")
                    FieldError(state, ProfileField.Name)
                }
                TitledCard("Preferred report chart", subtitle = "The chart monthly reports open with, on the web and in this app. You can still switch on the Reports page.") {
                    SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
                        listOf(Triple(ReportView.pie, "pie_chart", "Pie"), Triple(ReportView.treemap, "category", "Squares")).forEachIndexed { i, (v, icon, label) ->
                            SegmentedButton(
                                selected = settings.reportView == v,
                                onClick = { vm?.setReportView(v) },
                                enabled = state.saving == null,
                                shape = SegmentedButtonDefaults.itemShape(i, 2),
                                icon = { SymbolIcon(icon, MaterialTheme.colorScheme.onSurface, size = 18.sp) },
                            ) { Text(label) }
                        }
                    }
                    FieldError(state, ProfileField.ReportView)
                }
                TitledCard("Budget alerts", subtitle = "A budget gets an amber flag once you've spent this share of it, in every category. It turns red at 100%.") {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(
                            value = state.alertText,
                            onValueChange = { vm?.setAlert(it) },
                            label = { Text("Flag a budget at") },
                            suffix = { Text("%") },
                            singleLine = true,
                            isError = state.alertValue == null,
                            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                            modifier = Modifier.width(160.dp),
                        )
                        OutlinedButton(onClick = { vm?.saveAlert() }, enabled = state.alertChanged && state.saving == null) { Text("Save") }
                    }
                    if (state.alertValue == null) ErrorLine("Enter a whole number from 1 to 99.")
                    FieldError(state, ProfileField.Alert)
                }
            }
        }
        notifications()
        TitledCard(
            "Fingerprint sign-in",
            subtitle = if (state.fingerprint) "On. Your password is saved on this phone, locked by your fingerprint, face, or screen lock. Logging out deletes it."
            else "Off. Log out, then log in with your password to turn it on.",
        ) {
            if (state.fingerprint) OutlinedButton(onClick = { vm?.turnOffFingerprint() }) { Text("Turn off") }
        }
        TitledCard("Theme", subtitle = "Kept on this phone only.") {
            SingleChoiceSegmentedButtonRow(Modifier.fillMaxWidth()) {
                ThemeMode.entries.forEachIndexed { i, m ->
                    SegmentedButton(selected = state.theme == m, onClick = { vm?.setTheme(m) }, shape = SegmentedButtonDefaults.itemShape(i, ThemeMode.entries.size), icon = {}) {
                        Text(m.label)
                    }
                }
            }
        }
    }
}

@Composable
private fun FieldError(state: ProfileUiState, field: ProfileField) {
    state.error?.takeIf { it.first == field }?.let { ErrorLine(it.second) }
}

@Composable
private fun ErrorLine(text: String) = Text(text, color = MaterialTheme.colorScheme.error, style = MaterialTheme.typography.bodySmall)
