package com.stackracks.app.notify

import android.content.Context
import androidx.work.Constraints
import androidx.work.CoroutineWorker
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.WorkerParameters
import com.stackracks.api.apis.AlertsApi
import com.stackracks.app.server.SessionStore
import com.stackracks.app.server.apiCall
import dagger.hilt.EntryPoint
import dagger.hilt.InstallIn
import dagger.hilt.android.EntryPointAccessors
import dagger.hilt.components.SingletonComponent
import java.time.Duration
import java.time.LocalDate
import java.time.LocalDateTime
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.first

/** What the workers need from Hilt (workers are built by WorkManager, not injected). */
@EntryPoint
@InstallIn(SingletonComponent::class)
interface NotifyEntryPoint {
    fun session(): SessionStore
    fun alertsApi(): AlertsApi
    fun prefs(): NotificationPrefs
    fun notifier(): Notifier
}

private fun Context.deps() = EntryPointAccessors.fromApplication(applicationContext, NotifyEntryPoint::class.java)

/** Signed in on this phone (the session is read from storage first). */
private suspend fun NotifyEntryPoint.signedIn(): Boolean = session().state.first { it.loaded }.signedIn

/**
 * Every few hours: asks the server what deserves an alert and notifies each new one once.
 * A failure (offline, server off) just waits for the next run.
 */
class AlertWorker(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        val d = applicationContext.deps()
        if (!d.signedIn() || !d.notifier().allowed()) return Result.success()
        val enabled = d.prefs().enabled.first()
        if (enabled.none { it != NotifyType.MonthlyReport }) return Result.success()
        val alerts = try {
            apiCall { d.alertsApi().listAlerts() }.alerts
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            return Result.success()
        }
        val today = LocalDate.now()
        val fresh = newAlerts(alerts, d.prefs().shown(), enabled)
        for (a in fresh) {
            val type = typeOf(a.kind) ?: continue
            val message = alertMessage(a, today) ?: continue
            d.notifier().post(type, a.key, message)
        }
        d.prefs().markShown(fresh.map { it.key }, today)
        return Result.success()
    }
}

/** At 9:00 on the 1st: "Your October report is ready". Schedules the next one either way. */
class MonthlyReportWorker(context: Context, params: WorkerParameters) : CoroutineWorker(context, params) {
    override suspend fun doWork(): Result {
        val d = applicationContext.deps()
        try {
            if (d.signedIn() && NotifyType.MonthlyReport in d.prefs().enabled.first()) {
                val month = reportMonth(LocalDate.now())
                d.notifier().post(NotifyType.MonthlyReport, "report:$month", monthlyReportMessage(month), month)
            }
        } finally {
            NotificationScheduler.scheduleMonthlyReport(applicationContext, ExistingWorkPolicy.APPEND_OR_REPLACE)
        }
        return Result.success()
    }
}

object NotificationScheduler {
    private const val ALERTS = "alerts"
    private const val MONTHLY_REPORT = "monthly_report"

    /** How often the phone asks the server for alerts. */
    val ALERT_INTERVAL: Duration = Duration.ofHours(6)

    /** Called at app start; keeps work that's already scheduled. WorkManager survives reboots. */
    fun ensureScheduled(context: Context) {
        val work = WorkManager.getInstance(context)
        work.enqueueUniquePeriodicWork(
            ALERTS,
            ExistingPeriodicWorkPolicy.KEEP,
            PeriodicWorkRequestBuilder<AlertWorker>(ALERT_INTERVAL.toHours(), TimeUnit.HOURS)
                .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build())
                .build(),
        )
        scheduleMonthlyReport(context, ExistingWorkPolicy.KEEP)
    }

    fun scheduleMonthlyReport(context: Context, policy: ExistingWorkPolicy) {
        val now = LocalDateTime.now()
        val delay = Duration.between(now, nextReportTime(now))
        WorkManager.getInstance(context).enqueueUniqueWork(
            MONTHLY_REPORT,
            policy,
            OneTimeWorkRequestBuilder<MonthlyReportWorker>().setInitialDelay(delay.toMillis(), TimeUnit.MILLISECONDS).build(),
        )
    }

    /** Runs the alert check now (after logging in or turning a switch on). */
    fun checkNow(context: Context) {
        WorkManager.getInstance(context).enqueueUniqueWork(
            "alerts_now",
            ExistingWorkPolicy.REPLACE,
            OneTimeWorkRequestBuilder<AlertWorker>()
                .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build())
                .build(),
        )
    }
}
