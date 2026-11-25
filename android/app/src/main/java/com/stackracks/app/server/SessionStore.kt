package com.stackracks.app.server

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import com.stackracks.app.BuildConfig
import java.io.IOException
import java.time.OffsetDateTime
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** Where the app stands: still reading storage, signed out, or signed in to a server. */
data class SessionState(
    val loaded: Boolean = false,
    val serverUrl: String = BuildConfig.DEFAULT_SERVER_URL,
    val token: String? = null,
) {
    val signedIn: Boolean get() = token != null
}

/**
 * The server address and session token. The token is encrypted with a Keystore key
 * ([TokenCipher]) before it is written; the address is not secret. Never logged.
 */
@Singleton
class SessionStore @Inject constructor(
    private val store: DataStore<Preferences>,
    private val cipher: TokenCipher,
    @AppScope private val scope: CoroutineScope,
) {
    private val _state = MutableStateFlow(SessionState())
    val state: StateFlow<SessionState> = _state.asStateFlow()

    /** The current value, for OkHttp interceptors that can't suspend. */
    val current: SessionState get() = _state.value

    init {
        scope.launch { load() }
    }

    internal suspend fun load() {
        val prefs = store.data.first()
        val server = prefs[SERVER_URL] ?: BuildConfig.DEFAULT_SERVER_URL
        val expired = prefs[EXPIRES_AT]?.let(::isPast) ?: true
        val token = prefs[TOKEN]?.takeUnless { expired }?.let(cipher::decrypt)
        _state.value = SessionState(loaded = true, serverUrl = server, token = token)
        // An expired or unreadable token is useless; remove it. A failed write changes nothing
        // above (the app is already signed out) and is retried on the next start.
        if (token == null && prefs[TOKEN] != null) {
            try {
                clearToken()
            } catch (_: IOException) {
            }
        }
    }

    /** Sets the address to talk to before signing in. */
    fun useServer(url: String) {
        _state.update { it.copy(serverUrl = url) }
    }

    suspend fun signIn(serverUrl: String, token: String, expiresAt: String) {
        val sealed = cipher.encrypt(token)
        store.edit {
            it[SERVER_URL] = serverUrl
            it[TOKEN] = sealed
            it[EXPIRES_AT] = expiresAt
        }
        _state.value = SessionState(loaded = true, serverUrl = serverUrl, token = token)
    }

    /** Forgets the token at once (e.g. the server answered 401) and clears storage in the background. */
    fun signOut(): Job {
        _state.update { it.copy(token = null) }
        return scope.launch { clearToken() }
    }

    private suspend fun clearToken() {
        store.edit {
            it.remove(TOKEN)
            it.remove(EXPIRES_AT)
        }
    }

    private fun isPast(timestamp: String): Boolean = try {
        OffsetDateTime.parse(timestamp).isBefore(OffsetDateTime.now())
    } catch (_: Exception) {
        true
    }

    private companion object {
        val SERVER_URL = stringPreferencesKey("server_url")
        val TOKEN = stringPreferencesKey("session_token_encrypted")
        val EXPIRES_AT = stringPreferencesKey("session_expires_at")
    }
}
