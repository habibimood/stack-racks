package com.stackracks.app.ui.components

import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.stackracks.app.money.formatMonth

/** Left and right arrows around "November 2026". No months after the current one. */
@Composable
fun MonthSwitcher(month: String, isCurrent: Boolean, onPrevious: () -> Unit, onNext: () -> Unit, modifier: Modifier = Modifier, canPrevious: Boolean = true) {
    Row(modifier.fillMaxWidth().padding(horizontal = 8.dp, vertical = 2.dp), verticalAlignment = Alignment.CenterVertically) {
        IconButton(onClick = onPrevious, enabled = canPrevious, modifier = Modifier.semantics { contentDescription = "Previous month" }) {
            SymbolIcon("chevron_left", if (canPrevious) MaterialTheme.colorScheme.onSurface else MaterialTheme.colorScheme.onSurface.copy(alpha = 0.3f), size = 26.sp)
        }
        Text(
            formatMonth(month),
            style = MaterialTheme.typography.titleMedium,
            fontWeight = FontWeight.Bold,
            textAlign = TextAlign.Center,
            modifier = Modifier.weight(1f).semantics { heading() },
        )
        IconButton(onClick = onNext, enabled = !isCurrent, modifier = Modifier.semantics { contentDescription = "Next month" }) {
            SymbolIcon(
                "chevron_right",
                if (isCurrent) MaterialTheme.colorScheme.onSurface.copy(alpha = 0.3f) else MaterialTheme.colorScheme.onSurface,
                size = 26.sp,
            )
        }
    }
}
