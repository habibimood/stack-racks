package com.stackracks.app.server

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyPermanentlyInvalidatedException
import android.security.keystore.KeyProperties
import android.util.Base64
import androidx.biometric.BiometricManager
import androidx.biometric.BiometricManager.Authenticators.BIOMETRIC_STRONG
import androidx.biometric.BiometricManager.Authenticators.DEVICE_CREDENTIAL
import androidx.biometric.BiometricPrompt
import androidx.core.content.ContextCompat
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringPreferencesKey
import androidx.fragment.app.FragmentActivity
import dagger.hilt.android.qualifiers.ApplicationContext
import java.lang.ref.WeakReference
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import javax.inject.Inject
import javax.inject.Singleton
import kotlin.coroutines.resume
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine

/** What unlocking the saved password came to. */
sealed interface UnlockResult {
    data class Unlocked(val password: String) : UnlockResult

    /** The owner closed the prompt or chose the password instead. */
    data object Cancelled : UnlockResult

    /** A new fingerprint or face was added, so Android threw the key away; the password is gone. */
    data object Invalidated : UnlockResult

    data class Failed(val message: String) : UnlockResult
}

/**
 * The login password, saved for fingerprint sign-in (owner, 2026-11-26). It is encrypted with
 * a Keystore key that only works right after a fingerprint, face, or screen-lock check, so the
 * stored bytes are useless without the owner. Logging out deletes it.
 */
interface PasswordVault {
    /** Null until storage has been read. */
    val saved: StateFlow<Boolean?>

    /** The phone has a fingerprint, face, or screen lock that can unlock the key. */
    fun available(): Boolean

    /** Asks for a fingerprint (or screen lock), then saves [password]. False if cancelled or it failed. */
    suspend fun save(password: String): Boolean

    suspend fun unlock(): UnlockResult
    suspend fun clear()
}

/** Shows BiometricPrompt on the current activity (registered by MainActivity). */
@Singleton
class BiometricPrompter @Inject constructor() {
    private var activity: WeakReference<FragmentActivity>? = null

    fun attach(a: FragmentActivity) {
        activity = WeakReference(a)
    }

    /** The cipher, ready to use, after the owner authenticates; null if cancelled. */
    suspend fun authenticate(cipher: Cipher, title: String, subtitle: String): Result<Cipher?> {
        val host = activity?.get() ?: return Result.failure(IllegalStateException("No screen to show the prompt on"))
        return suspendCancellableCoroutine { cont ->
            val prompt = BiometricPrompt(
                host,
                ContextCompat.getMainExecutor(host),
                object : BiometricPrompt.AuthenticationCallback() {
                    override fun onAuthenticationSucceeded(result: BiometricPrompt.AuthenticationResult) {
                        if (cont.isActive) cont.resume(Result.success(result.cryptoObject?.cipher))
                    }

                    override fun onAuthenticationError(errorCode: Int, errString: CharSequence) {
                        if (!cont.isActive) return
                        val cancelled = errorCode == BiometricPrompt.ERROR_USER_CANCELED ||
                            errorCode == BiometricPrompt.ERROR_NEGATIVE_BUTTON ||
                            errorCode == BiometricPrompt.ERROR_CANCELED
                        cont.resume(if (cancelled) Result.success(null) else Result.failure(IllegalStateException(errString.toString())))
                    }
                    // onAuthenticationFailed (a finger that didn't match) keeps the prompt open.
                },
            )
            val info = BiometricPrompt.PromptInfo.Builder()
                .setTitle(title)
                .setSubtitle(subtitle)
                .setAllowedAuthenticators(AUTHENTICATORS)
                .build()
            prompt.authenticate(info, BiometricPrompt.CryptoObject(cipher))
            cont.invokeOnCancellation { prompt.cancelAuthentication() }
        }
    }
}

/** A fingerprint or face (strong biometrics), or the phone's PIN, pattern, or password. */
internal const val AUTHENTICATORS = BIOMETRIC_STRONG or DEVICE_CREDENTIAL

@Singleton
class KeystorePasswordVault @Inject constructor(
    @ApplicationContext private val context: Context,
    private val store: DataStore<Preferences>,
    private val prompter: BiometricPrompter,
    @AppScope scope: CoroutineScope,
) : PasswordVault {
    private val keyStore: KeyStore = KeyStore.getInstance(KEYSTORE).apply { load(null) }
    private val _saved = MutableStateFlow<Boolean?>(null)
    override val saved: StateFlow<Boolean?> = _saved.asStateFlow()

    init {
        scope.launch { _saved.value = store.data.first()[SEALED] != null && keyStore.containsAlias(ALIAS) }
    }

    override fun available(): Boolean =
        BiometricManager.from(context).canAuthenticate(AUTHENTICATORS) == BiometricManager.BIOMETRIC_SUCCESS

    override suspend fun save(password: String): Boolean {
        val cipher = try {
            Cipher.getInstance(TRANSFORMATION).apply { init(Cipher.ENCRYPT_MODE, newKey()) }
        } catch (_: Exception) {
            return false
        }
        val ready = prompter.authenticate(cipher, "Turn on fingerprint sign-in", "Confirm it's you to save your password on this phone").getOrNull() ?: return false
        val sealed = try {
            ready.iv + ready.doFinal(password.toByteArray(Charsets.UTF_8))
        } catch (_: Exception) {
            return false
        }
        store.edit { it[SEALED] = Base64.encodeToString(sealed, Base64.NO_WRAP) }
        _saved.value = true
        return true
    }

    override suspend fun unlock(): UnlockResult {
        val stored = store.data.first()[SEALED] ?: return UnlockResult.Invalidated
        val bytes = Base64.decode(stored, Base64.NO_WRAP)
        val cipher = try {
            val key = keyStore.getKey(ALIAS, null) as? SecretKey ?: return invalidated()
            Cipher.getInstance(TRANSFORMATION).apply { init(Cipher.DECRYPT_MODE, key, GCMParameterSpec(TAG_BITS, bytes, 0, IV_BYTES)) }
        } catch (_: KeyPermanentlyInvalidatedException) {
            return invalidated()
        } catch (e: Exception) {
            return UnlockResult.Failed("Couldn't use the saved password on this phone.")
        }
        val result = prompter.authenticate(cipher, "Sign in to Stack Racks", "Use your fingerprint, face, or screen lock")
        val ready = result.getOrElse { return UnlockResult.Failed(it.message ?: "Couldn't confirm it's you.") } ?: return UnlockResult.Cancelled
        return try {
            UnlockResult.Unlocked(String(ready.doFinal(bytes, IV_BYTES, bytes.size - IV_BYTES), Charsets.UTF_8))
        } catch (_: Exception) {
            invalidated()
        }
    }

    override suspend fun clear() {
        store.edit { it.remove(SEALED) }
        if (keyStore.containsAlias(ALIAS)) keyStore.deleteEntry(ALIAS)
        _saved.value = false
    }

    private suspend fun invalidated(): UnlockResult {
        clear()
        return UnlockResult.Invalidated
    }

    /** A fresh key each time the password is saved; it needs a check for every use. */
    private fun newKey(): SecretKey {
        if (keyStore.containsAlias(ALIAS)) keyStore.deleteEntry(ALIAS)
        val generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, KEYSTORE)
        generator.init(
            KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                .setKeySize(256)
                .setUserAuthenticationRequired(true)
                .setUserAuthenticationParameters(0, KeyProperties.AUTH_BIOMETRIC_STRONG or KeyProperties.AUTH_DEVICE_CREDENTIAL)
                .setInvalidatedByBiometricEnrollment(true)
                .build(),
        )
        return generator.generateKey()
    }

    private companion object {
        const val KEYSTORE = "AndroidKeyStore"
        const val ALIAS = "stackracks_saved_password"
        const val TRANSFORMATION = "AES/GCM/NoPadding"
        const val IV_BYTES = 12
        const val TAG_BITS = 128
        val SEALED = stringPreferencesKey("password_encrypted")
    }
}

/**
 * The password just typed at login, held in memory only until the owner decides whether to
 * save it for fingerprint sign-in. Never written anywhere.
 */
@Singleton
class PendingEnrollment @Inject constructor() {
    private val _password = MutableStateFlow<String?>(null)
    val password: StateFlow<String?> = _password.asStateFlow()

    fun offer(password: String) {
        _password.value = password
    }

    fun take(): String? = _password.value.also { _password.value = null }
}
