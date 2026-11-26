package com.stackracks.app.server

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.map

/** Light, dark, or follow the phone. */
enum class ThemeMode(val label: String) { System("System"), Light("Light"), Dark("Dark") }

/**
 * Display preferences kept on this phone only (like the web app keeps its theme in the
 * browser). Nothing here is sensitive.
 */
@Singleton
class AppPrefs @Inject constructor(private val store: DataStore<Preferences>) {
    val theme: Flow<ThemeMode> = store.data.map { prefs ->
        ThemeMode.entries.firstOrNull { it.name == prefs[THEME] } ?: ThemeMode.System
    }

    suspend fun setTheme(mode: ThemeMode) {
        store.edit { it[THEME] = mode.name }
    }

    private companion object {
        val THEME = stringPreferencesKey("theme")
    }
}
