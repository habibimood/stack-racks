package com.stackracks.app.server

import com.stackracks.api.apis.SettingsApi
import com.stackracks.api.models.Settings
import com.stackracks.api.models.SettingsUpdate
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * The app-wide settings (GET/PATCH /settings), kept so the header's initial, the Home
 * greeting, and the report's default chart all see a change made on Profile.
 */
interface SettingsRepository {
    /** The last settings loaded or saved; null before the first load. */
    val settings: StateFlow<Settings?>
    suspend fun load(): Settings
    suspend fun update(change: SettingsUpdate): Settings
    fun clear()
}

@Singleton
class ApiSettingsRepository @Inject constructor(private val api: SettingsApi) : SettingsRepository {
    private val _settings = MutableStateFlow<Settings?>(null)
    override val settings: StateFlow<Settings?> = _settings.asStateFlow()

    override suspend fun load(): Settings = apiCall { api.getSettings() }.also { _settings.value = it }

    override suspend fun update(change: SettingsUpdate): Settings =
        apiCall { api.updateSettings(change) }.also { _settings.value = it }

    override fun clear() {
        _settings.value = null
    }
}
