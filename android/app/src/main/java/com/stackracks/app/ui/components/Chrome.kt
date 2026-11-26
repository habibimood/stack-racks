package com.stackracks.app.ui.components

import androidx.compose.animation.core.animateDpAsState
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp

/** One destination in the floating nav bar. */
data class NavItem(val route: String, val label: String, val icon: String)

/**
 * The floating bottom bar: rounded, raised, with an accent circle behind the selected page's
 * icon that slides to whichever page is picked. The other pages show icon and label.
 */
@Composable
fun FloatingNavBar(items: List<NavItem>, selected: String, onSelect: (NavItem) -> Unit, modifier: Modifier = Modifier) {
    Surface(
        shape = RoundedCornerShape(26.dp),
        color = MaterialTheme.colorScheme.surfaceContainerLowest,
        shadowElevation = 10.dp,
        modifier = modifier
            .navigationBarsPadding()
            .padding(horizontal = 14.dp, vertical = 10.dp)
            .fillMaxWidth()
            .height(70.dp),
    ) {
        BoxWithConstraints(Modifier.fillMaxSize().padding(horizontal = 6.dp)) {
            val slot = maxWidth / items.size
            val index = items.indexOfFirst { it.route == selected }.coerceAtLeast(0)
            val circle = 52.dp
            val x by animateDpAsState(slot * index + (slot - circle) / 2, label = "nav-circle")
            Box(
                Modifier
                    .align(Alignment.CenterStart)
                    .offset { IntOffset(x.roundToPx(), 0) }
                    .size(circle)
                    .background(MaterialTheme.colorScheme.primary, CircleShape),
            )
            Row(Modifier.fillMaxSize().selectableGroup()) {
                items.forEach { item ->
                    val isSelected = item.route == selected
                    Column(
                        Modifier
                            .weight(1f)
                            .fillMaxHeight()
                            .clip(RoundedCornerShape(16.dp))
                            .selectable(selected = isSelected, role = Role.Tab, onClick = { onSelect(item) })
                            .semantics { contentDescription = item.label },
                        horizontalAlignment = Alignment.CenterHorizontally,
                        verticalArrangement = Arrangement.Center,
                    ) {
                        if (isSelected) {
                            SymbolIcon(item.icon, MaterialTheme.colorScheme.onPrimary, size = 26.sp)
                        } else {
                            SymbolIcon(item.icon, MaterialTheme.colorScheme.onSurfaceVariant, size = 24.sp)
                            Text(
                                item.label,
                                style = MaterialTheme.typography.labelSmall,
                                color = MaterialTheme.colorScheme.onSurfaceVariant,
                                maxLines = 1,
                                softWrap = false,
                                overflow = TextOverflow.Clip,
                                modifier = Modifier.padding(top = 2.dp),
                            )
                        }
                    }
                }
            }
        }
    }
}

/** The circle with the owner's first initial (a person icon when no name is set) that opens Settings. */
@Composable
fun InitialAvatar(name: String?, onClick: () -> Unit) {
    val initial = name?.trim()?.firstOrNull()?.uppercaseChar()
    Box(
        Modifier
            .padding(start = 12.dp)
            .size(38.dp)
            .clip(CircleShape)
            .background(MaterialTheme.colorScheme.primary)
            .clickable(onClickLabel = "Open settings", role = Role.Button, onClick = onClick)
            .semantics { contentDescription = "Settings" },
        contentAlignment = Alignment.Center,
    ) {
        if (initial != null) {
            Text(initial.toString(), color = MaterialTheme.colorScheme.onPrimary, fontWeight = FontWeight.Bold, fontSize = 17.sp)
        } else {
            UiIcon(UiIcons.Person, null, tint = MaterialTheme.colorScheme.onPrimary, size = 22.dp)
        }
    }
}

/**
 * A page's header: the avatar (top-level pages) or a back arrow (pages inside Settings or
 * Budget) on the left, the page's name in the middle.
 */
@Composable
fun PageHeader(title: String, leading: @Composable () -> Unit, trailing: @Composable () -> Unit = {}) {
    Box(
        Modifier
            .fillMaxWidth()
            .background(MaterialTheme.colorScheme.background)
            .statusBarsPadding()
            .padding(top = 6.dp, bottom = 6.dp)
            .height(52.dp),
    ) {
        Box(Modifier.align(Alignment.CenterStart)) { leading() }
        Text(
            title,
            style = MaterialTheme.typography.titleLarge,
            fontWeight = FontWeight.Bold,
            maxLines = 1,
            overflow = TextOverflow.Ellipsis,
            modifier = Modifier.align(Alignment.Center).padding(horizontal = 64.dp).semantics { heading() },
        )
        Box(Modifier.align(Alignment.CenterEnd).padding(end = 4.dp)) { trailing() }
    }
}

@Composable
fun BackButton(onBack: () -> Unit) {
    IconButton(onClick = onBack, modifier = Modifier.padding(start = 4.dp)) {
        UiIcon(UiIcons.Back, "Back")
    }
}
