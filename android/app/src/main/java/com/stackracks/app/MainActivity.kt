package com.stackracks.app

import android.content.Intent
import android.os.Bundle
import android.view.WindowManager
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.runtime.getValue
import androidx.fragment.app.FragmentActivity
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.stackracks.app.server.AppPrefs
import com.stackracks.app.server.BiometricPrompter
import com.stackracks.app.server.ThemeMode
import com.stackracks.app.notify.OpenRequests
import com.stackracks.app.ui.StackRacksApp
import com.stackracks.app.ui.theme.StackRacksTheme
import dagger.hilt.android.AndroidEntryPoint
import javax.inject.Inject

@AndroidEntryPoint
// A FragmentActivity because BiometricPrompt shows its dialog as a fragment.
class MainActivity : FragmentActivity() {
    @Inject lateinit var prefs: AppPrefs
    @Inject lateinit var prompter: BiometricPrompter
    @Inject lateinit var openRequests: OpenRequests

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        prompter.attach(this)
        if (savedInstanceState == null) openRequests.from(intent)
        // Balances and transactions stay out of screenshots and the recent-apps preview.
        window.setFlags(WindowManager.LayoutParams.FLAG_SECURE, WindowManager.LayoutParams.FLAG_SECURE)
        enableEdgeToEdge()
        setContent {
            val theme by prefs.theme.collectAsStateWithLifecycle(initialValue = ThemeMode.System)
            val dark = when (theme) {
                ThemeMode.System -> isSystemInDarkTheme()
                ThemeMode.Light -> false
                ThemeMode.Dark -> true
            }
            StackRacksTheme(dark = dark) {
                StackRacksApp()
            }
        }
    }

    /** A tapped notification while the app is open (singleTop). */
    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        openRequests.from(intent)
    }
}
