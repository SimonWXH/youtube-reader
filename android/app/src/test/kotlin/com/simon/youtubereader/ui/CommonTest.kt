package com.simon.youtubereader.ui

import java.io.ByteArrayInputStream
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * The expected strings are the short clock form the macOS client shows for the
 * same `contentDetails.duration` values (`detailDuration`, detail.go:802-818,
 * over `core.DurationSeconds`, core/core.go:653-692).
 */
class CommonTest {

    @Test
    fun formatsMinutesAndSeconds() {
        assertEquals("12:00", formatDuration("PT12M"))
        assertEquals("9:05", formatDuration("PT9M5S"))
    }

    @Test
    fun formatsHoursWithPaddedMinutesAndSeconds() {
        assertEquals("1:02:03", formatDuration("PT1H2M3S"))
        assertEquals("2:00:00", formatDuration("PT2H"))
    }

    @Test
    fun floorsFractionalSeconds() {
        assertEquals("0:01", formatDuration("PT1.5S"))
    }

    @Test
    fun keepsUnparseableDurationsAsWritten() {
        assertEquals("12:34", formatDuration("12:34"))
        assertEquals("", formatDuration(""))
    }

    @Test
    fun hidesZeroDayLivestreamDuration() {
        assertEquals("", formatDuration("P0D"))
        assertEquals("", formatDuration("p0d"))
    }

    @Test
    fun resolvesImageReferersForGuardedHosts() {
        assertEquals("https://sspai.com/", refererForImageUrl("https://cdnfile.sspai.com/a.jpg"))
        assertEquals("https://www.landian.news/", refererForImageUrl("https://img.lancdn.com/landian/2026/12/156157.avif"))
        assertEquals("https://weekly.tw93.fun/", refererForImageUrl("https://cdn.tw93.fun/notes/1.jpg"))
        assertEquals("https://weekly.tw93.fun/", refererForImageUrl("https://cdn.fliggy.com/cb98c3f6.jpg"))
        assertEquals("https://mp.weixin.qq.com/", refererForImageUrl("https://mmbiz.qpic.cn/mmbiz_png/abc/0"))
        assertEquals(null, refererForImageUrl("https://images.unsplash.com/photo.jpg"))
    }
    @Test
    fun thumbnailCandidatesKeepPreferredUrlFirstAndDropBlanksAndDuplicates() {
        assertEquals(
            listOf(
                "https://i.ytimg.com/vi/abc/hqdefault.jpg",
                "https://i.ytimg.com/vi/abc/mqdefault.jpg",
            ),
            thumbnailCandidateUrls(
                " https://i.ytimg.com/vi/abc/hqdefault.jpg ",
                listOf("", "https://i.ytimg.com/vi/abc/hqdefault.jpg", "https://i.ytimg.com/vi/abc/mqdefault.jpg"),
            ),
        )
        assertEquals(
            listOf("https://i.ytimg.com/vi/abc/hqdefault.jpg"),
            thumbnailCandidateUrls("", listOf("https://i.ytimg.com/vi/abc/hqdefault.jpg")),
        )
    }

    @Test
    fun computeBitmapSampleSizeKeepsNormalImagesUnscaled() {
        assertEquals(1, computeBitmapSampleSize(1280, 720, maxDimensionPx = DEFAULT_MAX_IMAGE_DIMENSION_PX))
        assertEquals(1, computeBitmapSampleSize(256, 256, maxDimensionPx = AVATAR_MAX_IMAGE_DIMENSION_PX))
        assertEquals(1, computeBitmapSampleSize(0, 100, maxDimensionPx = DEFAULT_MAX_IMAGE_DIMENSION_PX))
        assertEquals(1, computeBitmapSampleSize(-10, -10, maxDimensionPx = DEFAULT_MAX_IMAGE_DIMENSION_PX))
    }

    @Test
    fun computeBitmapSampleSizeDownsamplesOversizedImagesBelowCanvasLimit() {
        // 6309x6309 ARGB_8888 ≈ 159 MB, matching the Redmi K30 Pro RecordingCanvas crash.
        val sample = computeBitmapSampleSize(6309, 6309, maxDimensionPx = DEFAULT_MAX_IMAGE_DIMENSION_PX)
        assertEquals(8, sample)
        val sampledW = (6309 + sample - 1) / sample
        val sampledH = (6309 + sample - 1) / sample
        assertTrue(sampledW <= DEFAULT_MAX_IMAGE_DIMENSION_PX)
        assertTrue(sampledH <= DEFAULT_MAX_IMAGE_DIMENSION_PX)
        assertTrue(isBitmapSafeForCanvas(sampledW.toLong() * sampledH.toLong() * 4L))

        val wideSample = computeBitmapSampleSize(8000, 4976, maxDimensionPx = DEFAULT_MAX_IMAGE_DIMENSION_PX)
        assertEquals(8, wideSample)

        val avatarSample = computeBitmapSampleSize(2048, 2048, maxDimensionPx = AVATAR_MAX_IMAGE_DIMENSION_PX)
        assertEquals(8, avatarSample)
    }

    @Test
    fun computeBitmapSampleSizeEnforcesByteCapIndependentlyOfDimension() {
        // 4000x4000 ARGB_8888 is 64 MB > 16 MB even when maxDimensionPx allows 4096.
        assertEquals(
            2,
            computeBitmapSampleSize(4000, 4000, maxDimensionPx = 4096, maxBytes = MAX_DECODED_BITMAP_BYTES),
        )
    }

    @Test
    fun isBitmapSafeForCanvasRejectsCrashSizedAndInvalidBitmaps() {
        assertFalse(isBitmapSafeForCanvas(159_258_624L))
        assertFalse(isBitmapSafeForCanvas(ANDROID_CANVAS_MAX_BITMAP_BYTES + 1L))
        assertFalse(isBitmapSafeForCanvas(1024L, ANDROID_CANVAS_MAX_BITMAP_BYTES + 1L))
        assertFalse(isBitmapSafeForCanvas(0L))
        assertFalse(isBitmapSafeForCanvas(-4L))
        assertTrue(isBitmapSafeForCanvas(ANDROID_CANVAS_MAX_BITMAP_BYTES))
        assertTrue(isBitmapSafeForCanvas(1280L * 720L * 4L))
    }

    @Test
    fun readBoundedBytesRejectsStreamsExceedingLimit() {
        val data = ByteArray(100) { it.toByte() }
        assertArrayEquals(data, readBoundedBytes(ByteArrayInputStream(data), maxBytes = 100))
        assertNull(readBoundedBytes(ByteArrayInputStream(data), maxBytes = 99))
        assertNull(readBoundedBytes(ByteArrayInputStream(data), maxBytes = 0))
    }

    @Test
    fun offlineBannerPaletteSeparatesLightAndDarkModesWithHairlineBorder() {
        val light = offlineBannerPalette(isDark = false)
        val dark = offlineBannerPalette(isDark = true)

        assertTrue(light.container != dark.container)
        assertTrue(light.content != light.container)
        assertTrue(dark.content != dark.container)
        assertTrue(light.border != light.container)
        assertTrue(dark.border != dark.container)
    }

}
