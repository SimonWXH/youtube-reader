package com.simon.youtubereader.ui

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.simon.youtubereader.R

/**
 * Standard empty state for the Read Later and WeRead destinations, which are
 * represented by the bottom bar in phase one but get their real layouts in
 * later phases. Keeps the common top bar with the settings gear.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun PlaceholderScreen(
    @StringRes titleRes: Int,
    @StringRes headingRes: Int,
    @StringRes bodyRes: Int,
    icon: ImageVector,
    onOpenSettings: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier.fillMaxSize()) {
        TopAppBar(
            title = { Text(stringResource(titleRes)) },
            actions = {
                IconButton(onClick = onOpenSettings) {
                    Icon(Icons.Filled.Settings, stringResource(R.string.nav_settings))
                }
            },
        )
        StatePane(
            icon = { Icon(icon, null, Modifier.size(32.dp)) },
            title = stringResource(headingRes),
            body = stringResource(bodyRes),
        )
    }
}
