package com.stackracks.app.notify

import android.Manifest
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import androidx.datastore.preferences.core.stringSetPreferencesKey
import com.stackracks.app.MainActivity
import com.stackracks.app.R
import dagger.hilt.android.qualifiers.ApplicationContext
import java.time.LocalDate
import javax.inject.Inject
import javax.inject.Singleton
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map

/** Which notifications are on (all by default) and which alerts were already shown. Kept on this phone. */
@Singleton
class NotificationPrefs @Inject constructor(private val store: DataStore<Preferences>) {
    val enabled: Flow<Set<NotifyType>> = store.data.map { p -> NotifyType.entries.filter { p[keyOf(it)] ?: true }.toSet() }

    suspend fun setEnabled(type: NotifyType, on: Boolean) {
        store.edit { it[keyOf(type)] = on }
    }

    suspend fun shown(): Set<String> = shownKeys(store.data.first()[SHOWN] ?: emptySet())

    suspend fun markShown(keys: Collection<String>, today: LocalDate = LocalDate.now()) {
        store.edit { it[SHOWN] = updateShown(it[SHOWN] ?: emptySet(), keys, today) }
    }

    /** Whether the app has asked for Android's notification permission once already. */
    suspend fun permissionAsked(): Boolean = store.data.first()[ASKED] ?: false

    suspend fun setPermissionAsked() {
        store.edit { it[ASKED] = true }
    }

    private fun keyOf(t: NotifyType) = booleanPreferencesKey("notify_${t.channelId}")

    private companion object {
        val SHOWN = stringSetPreferencesKey("alerts_shown")
        val ASKED = booleanPreferencesKey("notify_permission_asked")
    }
}

/** A page a tapped notification asked for; SignedIn opens it (after the fingerprint gate, if any). */
data class OpenRequest(val target: OpenTarget, val month: String? = null)

@Singleton
class OpenRequests @Inject constructor() {
    private val _request = MutableStateFlow<OpenRequest?>(null)
    val request: StateFlow<OpenRequest?> = _request.asStateFlow()

    /** Reads the extras a notification put on MainActivity's intent. */
    fun from(intent: Intent?) {
        val target = intent?.getStringExtra(EXTRA_OPEN)?.let { name -> OpenTarget.entries.firstOrNull { it.name == name } } ?: return
        _request.value = OpenRequest(target, intent.getStringExtra(EXTRA_MONTH))
        intent.removeExtra(EXTRA_OPEN)
    }

    fun consumed() {
        _request.value = null
    }

    companion object {
        const val EXTRA_OPEN = "com.stackracks.app.OPEN"
        const val EXTRA_MONTH = "com.stackracks.app.MONTH"
    }
}

/** Posts notifications. Amounts stay off the lock screen: it shows only "Stack Racks: new alert". */
@Singleton
class Notifier @Inject constructor(@ApplicationContext private val context: Context) {
    fun createChannels() {
        val manager = context.getSystemService(NotificationManager::class.java)
        manager.createNotificationChannels(
            NotifyType.entries.map { t ->
                val importance = if (t == NotifyType.Banks) NotificationManager.IMPORTANCE_HIGH else NotificationManager.IMPORTANCE_DEFAULT
                NotificationChannel(t.channelId, t.label, importance).apply {
                    description = t.detail
                    lockscreenVisibility = android.app.Notification.VISIBILITY_PRIVATE
                }
            },
        )
    }

    /** Android 13+ asks; older phones allow it unless turned off in system settings. */
    fun allowed(): Boolean = permissionGranted() && NotificationManagerCompat.from(context).areNotificationsEnabled()

    fun permissionGranted(): Boolean = Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU ||
        ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED

    /** Asks the server for alerts now (after signing in, or a switch turned on). */
    fun checkNow() = NotificationScheduler.checkNow(context)

    @android.annotation.SuppressLint("MissingPermission") // checked by allowed()
    fun post(type: NotifyType, tag: String, message: Message, month: String? = null) {
        if (!allowed()) return
        val open = Intent(context, MainActivity::class.java)
            .setFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP)
            .putExtra(OpenRequests.EXTRA_OPEN, targetOf(type).name)
            .apply { if (month != null) putExtra(OpenRequests.EXTRA_MONTH, month) }
        val id = tag.hashCode()
        val pending = PendingIntent.getActivity(context, id, open, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        val public = NotificationCompat.Builder(context, type.channelId)
            .setSmallIcon(R.drawable.ic_notification)
            .setContentTitle("Stack Racks")
            .setContentText("New alert")
            .build()
        val notification = NotificationCompat.Builder(context, type.channelId)
            .setSmallIcon(R.drawable.ic_notification)
            .setColor(ContextCompat.getColor(context, R.color.notification_accent))
            .setContentTitle(message.title)
            .setContentText(message.body)
            .setStyle(NotificationCompat.BigTextStyle().bigText(message.body))
            .setVisibility(NotificationCompat.VISIBILITY_PRIVATE)
            .setPublicVersion(public)
            .setContentIntent(pending)
            .setAutoCancel(true)
            .build()
        NotificationManagerCompat.from(context).notify(tag, id, notification)
    }
}
