package com.stackracks.app.ui.components

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import com.stackracks.app.money.currentMonth
import com.stackracks.app.money.formatMonth
import com.stackracks.app.money.shiftMonth

/** An optional "YYYY-MM" (blank = none), picked with arrows; no month before [earliest]. */
@Composable
fun MonthField(month: String, label: String, enabled: Boolean = true, earliest: String = currentMonth(), onChange: (String) -> Unit) {
    var open by remember { mutableStateOf(false) }
    Box {
        OutlinedTextField(
            value = if (month.isBlank()) "None" else formatMonth(month),
            onValueChange = {},
            readOnly = true,
            enabled = enabled,
            label = { Text(label) },
            singleLine = true,
            modifier = Modifier.fillMaxWidth(),
        )
        Box(Modifier.matchParentSize().clickable(enabled = enabled, role = Role.Button, onClickLabel = "Pick a month") { open = true })
    }
    if (open) {
        var picked by remember { mutableStateOf(month.ifBlank { earliest }) }
        AlertDialog(
            onDismissRequest = { open = false },
            title = { Text(label) },
            text = {
                MonthSwitcher(
                    picked,
                    isCurrent = false,
                    onPrevious = { if (picked > earliest) picked = shiftMonth(picked, -1) },
                    onNext = { picked = shiftMonth(picked, 1) },
                )
            },
            confirmButton = { TextButton(onClick = { onChange(picked); open = false }) { Text("OK") } },
            dismissButton = { TextButton(onClick = { onChange(""); open = false }) { Text("No month") } },
        )
    }
}
