package com.simon.youtubereader.ui.settings

import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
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

    @Test
    fun navRowSubtitleAllowsWrappingInsteadOfSingleLineTruncation() {
        // YOR-222 #6: Home subtitles must not be truncated to ellipsis next to trailing status text.
        assertEquals(Int.MAX_VALUE, SettingsNavRowSubtitleMaxLines)
    }

    @Test
    fun appearanceSectionsSeparateMotionFromDisplayAndLanguage() {
        // YOR-222 #7: Motion & Feedback only contains motion/haptics; 1.3x and language get their own section.
        assertEquals(
            listOf(
                AppearanceSettingItem.THEME_MODE,
                AppearanceSettingItem.AMOLED,
                AppearanceSettingItem.PALETTE,
                AppearanceSettingItem.SCHEME_STYLE,
                AppearanceSettingItem.DOCK_FOLLOW_THEME,
            ),
            appearanceItemsIn(AppearanceSection.THEME_COLOR),
        )
        val motionItems = appearanceItemsIn(AppearanceSection.MOTION_FEEDBACK)
        assertEquals(
            listOf(
                AppearanceSettingItem.REDUCE_MOTION,
                AppearanceSettingItem.MOTION_SPEED,
                AppearanceSettingItem.HAPTICS,
            ),
            motionItems,
        )
        assertTrue(AppearanceSettingItem.FONT_SCALE_13 !in motionItems)
        assertTrue(AppearanceSettingItem.LANGUAGE !in motionItems)
        assertEquals(
            listOf(
                AppearanceSettingItem.FONT_SCALE_13,
                AppearanceSettingItem.LANGUAGE,
            ),
            appearanceItemsIn(AppearanceSection.DISPLAY_LANGUAGE),
        )
    }

    @Test
    fun paletteRowDoesNotDuplicateValueInSubtitle() {
        // YOR-222 #8: Palette dropdown already shows the selected value in its trailing pill.
        assertFalse(appearancePaletteShowsSubtitle())
    }
}
