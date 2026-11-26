package com.stackracks.app.ui.login

import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import com.stackracks.app.R
import com.stackracks.app.ui.GateState
import com.stackracks.app.ui.theme.Brand

/**
 * Shown when the app starts with a saved password: the fingerprint prompt opens by itself;
 * the button opens it again, or the owner can type the password instead.
 */
@Composable
fun UnlockScreen(gate: GateState, onUnlock: () -> Unit, onUsePassword: () -> Unit) {
    LaunchedEffect(Unit) { onUnlock() }
    Column(
        Modifier.fillMaxSize().padding(20.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(16.dp, Alignment.CenterVertically),
    ) {
        Image(
            painter = painterResource(R.drawable.logo_wordmark),
            contentDescription = "Stack Racks",
            modifier = Modifier.widthIn(max = 260.dp).fillMaxWidth(),
        )
        if (gate.error != null) {
            Text(
                gate.error,
                color = MaterialTheme.colorScheme.error,
                style = MaterialTheme.typography.bodyMedium,
                textAlign = TextAlign.Center,
                modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
            )
        }
        Button(
            onClick = onUnlock,
            enabled = !gate.unlocking,
            colors = ButtonDefaults.buttonColors(containerColor = Brand, contentColor = Color.White, disabledContainerColor = Brand, disabledContentColor = Color.White),
            modifier = Modifier.widthIn(max = 420.dp).fillMaxWidth(),
        ) {
            if (gate.unlocking) CircularProgressIndicator(Modifier.size(18.dp), color = Color.White, strokeWidth = 2.dp) else Text("Sign in with fingerprint")
        }
        TextButton(onClick = onUsePassword, enabled = !gate.unlocking) { Text("Use password instead") }
    }
}
