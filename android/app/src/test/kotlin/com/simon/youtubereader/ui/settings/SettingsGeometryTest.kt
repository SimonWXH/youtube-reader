package com.simon.youtubereader.ui.settings

import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.junit.Assert.assertEquals
import org.junit.Test

class SettingsGeometryTest {

    @Test
    fun settingsRouteContainsHomeAndSevenSubpages() {
        val expected = listOf(
            SettingsRoute.Home,
            SettingsRoute.Sync,
            SettingsRoute.Dock,
            SettingsRoute.Reading,
            SettingsRoute.Api,
            SettingsRoute.Ai,
            SettingsRoute.Appearance,
            SettingsRoute.About,
        )
        assertEquals(8, SettingsRoute.entries.size)
        assertEquals(expected, SettingsRoute.entries)
    }

    @Test
    fun geometryConstantsMatchDesignSpec() {
        assertEquals(22.dp, SettingsGroupOuterRadius)
        assertEquals(6.dp, SettingsGroupInnerRadius)
        assertEquals(2.dp, SettingsGroupItemSpacing)
        assertEquals(62.dp, SettingsRowMinHeight)
        assertEquals(13.dp, SettingsRowVerticalPadding)
        assertEquals(16.dp, SettingsRowHorizontalPadding)
        assertEquals(21.sp, SettingsTitleFontSize)
    }

    @Test
    fun groupItemShapeAppliesOuterAndInnerRadiiCorrectly() {
        val single = groupItemShape(0, 1) as RoundedCornerShape
        val first = groupItemShape(0, 3) as RoundedCornerShape
        val middle = groupItemShape(1, 3) as RoundedCornerShape
        val last = groupItemShape(2, 3) as RoundedCornerShape

        assertEquals(RoundedCornerShape(SettingsGroupOuterRadius), single)
        assertEquals(
            RoundedCornerShape(
                topStart = SettingsGroupOuterRadius,
                topEnd = SettingsGroupOuterRadius,
                bottomStart = SettingsGroupInnerRadius,
                bottomEnd = SettingsGroupInnerRadius,
            ),
            first,
        )
        assertEquals(RoundedCornerShape(SettingsGroupInnerRadius), middle)
        assertEquals(
            RoundedCornerShape(
                topStart = SettingsGroupInnerRadius,
                topEnd = SettingsGroupInnerRadius,
                bottomStart = SettingsGroupOuterRadius,
                bottomEnd = SettingsGroupOuterRadius,
            ),
            last,
        )
    }
}
