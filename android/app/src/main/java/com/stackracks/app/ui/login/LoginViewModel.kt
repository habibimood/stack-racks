package com.stackracks.app.ui.login

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.stackracks.app.BuildConfig
import com.stackracks.app.server.ApiException
import com.stackracks.app.server.AuthRepository
import com.stackracks.app.server.PasswordVault
import com.stackracks.app.server.PendingEnrollment
import com.stackracks.app.server.ServerUrlCheck
import com.stackracks.app.server.SessionStore
import com.stackracks.app.server.checkServerUrl
import com.stackracks.app.server.userMessage
import dagger.hilt.android.lifecycle.HiltViewModel
import java.io.IOException
import javax.inject.Inject
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.TimeoutCancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeout

data class LoginUiState(
    val serverUrl: String = "",
    val password: String = "",
    val submitting: Boolean = false,
    val serverError: String? = null,
    val error: String? = null,
) {
    val canSubmit: Boolean get() = !submitting && password.isNotEmpty() && serverUrl.isNotBlank()
}

@HiltViewModel
class LoginViewModel @Inject constructor(
    private val auth: AuthRepository,
    session: SessionStore,
    private val vault: PasswordVault,
    private val pending: PendingEnrollment,
) : ViewModel() {
    /** Debug builds may use http://127.0.0.1 (adb reverse); release builds need HTTPS. */
    internal var allowLocalHttp: Boolean = BuildConfig.DEBUG

    /** The spinner shows at least this long, so a fast answer doesn't just flicker. */
    internal var minSpinnerMillis: Long = 500

    /** An address that doesn't answer (off, or not on Tailscale) gives up after this. */
    internal var connectTimeoutMillis: Long = 6_000

    private val _state = MutableStateFlow(LoginUiState(serverUrl = session.current.serverUrl))
    val state: StateFlow<LoginUiState> = _state.asStateFlow()

    fun onServerUrlChange(value: String) = _state.update { it.copy(serverUrl = value, serverError = null, error = null) }

    fun onPasswordChange(value: String) = _state.update { it.copy(password = value, error = null) }

    fun submit() {
        val current = _state.value
        if (!current.canSubmit) return
        val url = when (val check = checkServerUrl(current.serverUrl, allowLocalHttp)) {
            is ServerUrlCheck.Invalid -> return _state.update { it.copy(serverError = check.message) }
            is ServerUrlCheck.Ok -> check.url
        }
        _state.update { it.copy(serverUrl = url, submitting = true, serverError = null, error = null) }
        viewModelScope.launch {
            val started = System.currentTimeMillis()
            val failure: Exception? = try {
                withTimeout(connectTimeoutMillis) { auth.login(url, current.password) }
                null
            } catch (e: TimeoutCancellationException) {
                IOException("timed out")
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                e
            }
            val waited = System.currentTimeMillis() - started
            if (waited < minSpinnerMillis) delay(minSpinnerMillis - waited)
            if (failure == null) {
                // A typed password replaces any saved one; offer fingerprint sign-in with it.
                vault.clear()
                if (vault.available()) pending.offer(current.password)
            }
            // Signed in: the app switches screens. The password is not kept.
            _state.update {
                if (failure == null) it.copy(password = "", submitting = false)
                else it.copy(submitting = false, error = loginError(failure))
            }
        }
    }

    private fun loginError(e: Exception): String = when {
        e is ApiException && e.status == 401 -> INCORRECT_PASSWORD
        e is IOException -> UNREACHABLE
        else -> "Error: " + e.userMessage()
    }

    companion object {
        const val INCORRECT_PASSWORD = "Error: Incorrect password"
        const val UNREACHABLE = "Error: Server is either turned off or unreachable"
    }
}
