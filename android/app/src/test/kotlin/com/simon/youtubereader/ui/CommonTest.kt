package com.simon.youtubereader.ui

import org.junit.Assert.assertEquals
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

}
