package com.stackracks.app

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import com.stackracks.api.models.Settings
import com.stackracks.api.models.SettingsUpdate
import com.stackracks.app.server.SessionStore
import com.stackracks.app.server.SettingsRepository
import com.stackracks.app.server.TokenCipher
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.setMain
import org.junit.rules.TestWatcher
import org.junit.runner.Description

/** Stands in for the Keystore (which a JVM test doesn't have): reversible, and marks its output. */
class FakeCipher : TokenCipher {
    var resets = 0
    override fun encrypt(plain: String) = "sealed:" + plain.reversed()
    override fun decrypt(stored: String) = stored.removePrefix("sealed:").takeIf { it != stored }?.reversed()
    override fun reset() {
        resets++
    }
}

/** A SessionStore on a real DataStore file in [dir], loaded before it's returned. */
suspend fun sessionStore(dir: File, cipher: TokenCipher = FakeCipher()): SessionStore {
    val file = File(dir, "session.preferences_pb")
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    val store = SessionStore(PreferenceDataStoreFactory.create(scope = scope) { file }, cipher, scope)
    store.state.first { it.loaded }
    return store
}

/** Runs viewModelScope on a test dispatcher. */
@OptIn(ExperimentalCoroutinesApi::class)
class MainDispatcherRule : TestWatcher() {
    override fun starting(description: Description) = Dispatchers.setMain(UnconfinedTestDispatcher())
    override fun finished(description: Description) = Dispatchers.resetMain()
}

/** Settings held in memory; [update] applies the change like the server would. */
class FakeSettings(initial: Settings = settings("Sam")) : SettingsRepository {
    private val current = MutableStateFlow<Settings?>(null)
    private var stored = initial
    val updates = mutableListOf<SettingsUpdate>()
    override val settings: StateFlow<Settings?> = current
    override suspend fun load(): Settings = stored.also { current.value = it }
    override suspend fun update(change: SettingsUpdate): Settings {
        updates += change
        stored = stored.copy(
            reportView = change.reportView ?: stored.reportView,
            budgetAlertPercent = change.budgetAlertPercent ?: stored.budgetAlertPercent,
            displayName = change.displayName ?: stored.displayName,
        )
        current.value = stored
        return stored
    }
    override fun clear() {
        current.value = null
    }
}

/** The saved-password vault without the Keystore or a prompt: [next] is what unlock returns. */
class FakeVault(saved: Boolean = false, var canUse: Boolean = true) : com.stackracks.app.server.PasswordVault {
    private val state = MutableStateFlow<Boolean?>(saved)
    override val saved: StateFlow<Boolean?> = state
    var stored: String? = if (saved) "saved-pw" else null
    var next: com.stackracks.app.server.UnlockResult? = null
    var acceptSave = true
    override fun available() = canUse
    override suspend fun save(password: String): Boolean {
        if (!acceptSave) return false
        stored = password
        state.value = true
        return true
    }
    override suspend fun unlock() = next ?: stored?.let { com.stackracks.app.server.UnlockResult.Unlocked(it) } ?: com.stackracks.app.server.UnlockResult.Invalidated
    override suspend fun clear() {
        stored = null
        state.value = false
    }
}
