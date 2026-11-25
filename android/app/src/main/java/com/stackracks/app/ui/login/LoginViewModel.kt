package com.stackracks.app.ui.login

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import com.stackracks.app.BuildConfig
import com.stackracks.app.server.ApiException
import com.stackracks.app.server.AuthRepository
import com.stackracks.app.server.ServerUrlCheck
import com.stackracks.app.server.SessionStore
import com.stackracks.app.server.checkServerUrl
import com.stackracks.app.server.userMessage
import dagger.hilt.android.lifecycle.HiltViewModel
import java.io.IOException
import javax.inject.Inject
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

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
) : ViewModel() {
    /** Debug builds may use http://127.0.0.1 (adb reverse); release builds need HTTPS. */
    internal var allowLocalHttp: Boolean = BuildConfig.DEBUG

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
            try {
                auth.login(url, current.password)
                // Signed in: the app switches screens. The password is not kept.
                _state.update { it.copy(password = "", submitting = false) }
            } catch (e: Exception) {
                _state.update { it.copy(submitting = false, error = loginError(e, url)) }
            }
        }
    }

    private fun loginError(e: Exception, url: String): String = when {
        e is ApiException && e.status == 401 -> "Wrong password."
        e is IOException && allowLocalHttp && url.startsWith("http://") ->
            "Can't reach $url. Is the backend running on your PC, and did you run android\\adb-reverse.ps1 with the phone plugged in?"
        e is IOException -> "Can't reach $url. Check the address and that you're connected to Tailscale."
        else -> e.userMessage()
    }
}
