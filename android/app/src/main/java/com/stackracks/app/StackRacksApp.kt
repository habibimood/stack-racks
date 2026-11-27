package com.stackracks.app

import android.app.Application
import androidx.work.Configuration
import com.stackracks.app.notify.NotificationScheduler
import com.stackracks.app.notify.Notifier
import dagger.hilt.android.HiltAndroidApp
import javax.inject.Inject

@HiltAndroidApp
class StackRacksApp : Application(), Configuration.Provider {
    @Inject lateinit var notifier: Notifier

    // Providing the configuration lets WorkManager start on first use (also under Robolectric).
    override val workManagerConfiguration: Configuration get() = Configuration.Builder().build()

    override fun onCreate() {
        super.onCreate()
        notifier.createChannels()
        NotificationScheduler.ensureScheduled(this)
    }
}
