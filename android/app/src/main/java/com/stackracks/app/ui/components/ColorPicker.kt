package com.stackracks.app.ui.components

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp

/** The web picker's presets: the built-in category colors and the custom palette. */
val PRESET_COLORS = listOf(
    "#ef4444", "#f97316", "#f59e0b", "#eab308", "#84cc16", "#22c55e", "#10b981", "#14b8a6",
    "#06b6d4", "#0ea5e9", "#3b82f6", "#6366f1", "#8b5cf6", "#a855f7", "#d946ef", "#ec4899",
    "#f43f5e", "#be185d", "#c2410c", "#b45309", "#a16207", "#15803d", "#0f766e", "#0369a1",
    "#4338ca", "#7e22ce", "#78716c", "#64748b", "#71717a", "#9ca3af",
)

private val HEX = Regex("^#[0-9a-fA-F]{6}$")

/** The swatch that opens [ColorDialog]. */
@Composable
fun ColorSwatch(color: String, label: String, enabled: Boolean = true, onClick: () -> Unit) {
    Box(
        Modifier
            .size(28.dp)
            .clip(RoundedCornerShape(8.dp))
            .background(parseHexColor(color))
            .border(1.dp, MaterialTheme.colorScheme.outline, RoundedCornerShape(8.dp))
            .clickable(enabled = enabled, role = Role.Button, onClickLabel = label, onClick = onClick)
            .semantics { contentDescription = label },
    )
}

/** Pick a preset or type any "#rrggbb". */
@Composable
fun ColorDialog(title: String, current: String, onPick: (String) -> Unit, onDismiss: () -> Unit) {
    var hex by remember { mutableStateOf(current) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(title) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(14.dp)) {
                FlowRow(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    PRESET_COLORS.forEach { c ->
                        val on = c.equals(current, ignoreCase = true)
                        Box(
                            Modifier
                                .size(32.dp)
                                .clip(RoundedCornerShape(8.dp))
                                .background(parseHexColor(c))
                                .then(if (on) Modifier.border(2.dp, MaterialTheme.colorScheme.onSurface, RoundedCornerShape(8.dp)) else Modifier)
                                .clickable(role = Role.RadioButton) { onPick(c) }
                                .semantics { contentDescription = c; selected = on },
                            contentAlignment = Alignment.Center,
                        ) {
                            if (on) UiIcon(UiIcons.Check, null, tint = Color.White, size = 18.dp)
                        }
                    }
                }
                OutlinedTextField(
                    value = hex,
                    onValueChange = { hex = it.trim().take(7) },
                    label = { Text("Any color") },
                    placeholder = { Text("#22c55e") },
                    singleLine = true,
                    isError = !HEX.matches(hex),
                    leadingIcon = { Box(Modifier.size(20.dp).clip(RoundedCornerShape(4.dp)).background(if (HEX.matches(hex)) parseHexColor(hex) else Color.Transparent)) },
                    modifier = Modifier.fillMaxWidth(),
                )
            }
        },
        confirmButton = { TextButton(onClick = { onPick(hex.lowercase()) }, enabled = HEX.matches(hex)) { Text("Use this color") } },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Cancel") } },
    )
}
