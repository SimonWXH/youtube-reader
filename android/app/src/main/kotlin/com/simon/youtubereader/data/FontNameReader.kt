package com.simon.youtubereader.data

import java.io.File
import java.io.RandomAccessFile

/**
 * Reads the font family name from an OpenType/TrueType `name` table so imported
 * fonts are listed under the name their designer gave them rather than the
 * downloaded file name. Unsupported or malformed files return null.
 */
object FontNameReader {
    private const val TAG_NAME = 0x6e616d65 // "name"
    private const val NAME_ID_FAMILY = 1
    private const val NAME_ID_TYPOGRAPHIC_FAMILY = 16
    private const val PLATFORM_UNICODE = 0
    private const val PLATFORM_WINDOWS = 3
    private const val MAX_NAME_TABLE_BYTES = 1_048_576L

    fun familyName(file: File): String? {
        if (!file.isFile) return null
        return try {
            RandomAccessFile(file, "r").use { raf ->
                val header = ByteArray(12)
                if (raf.read(header) != header.size) return null
                val version = i32(header, 0)
                if (version != 0x00010000 && version != 0x4f54544f && version != 0x74727565) return null
                val numTables = u16(header, 4)
                if (numTables <= 0) return null
                val fileLength = raf.length()
                var nameOffset = -1L
                var nameLength = 0
                val record = ByteArray(16)
                for (i in 0 until numTables) {
                    if (raf.read(record) != record.size) return null
                    if (i32(record, 0) == TAG_NAME) {
                        nameOffset = u32(record, 8)
                        val length = u32(record, 12)
                        if (length < 6 || length > MAX_NAME_TABLE_BYTES) return null
                        nameLength = length.toInt()
                        break
                    }
                }
                if (nameOffset < 12 || nameLength < 6 || nameOffset + nameLength > fileLength) return null
                val table = ByteArray(nameLength)
                raf.seek(nameOffset)
                if (raf.read(table) < 6) return null
                val count = u16(table, 2)
                val stringOffset = u16(table, 4)
                var best: String? = null
                var bestScore = -1
                for (i in 0 until count) {
                    val at = 6 + i * 12
                    if (at + 12 > table.size) break
                    val platform = u16(table, at)
                    val encoding = u16(table, at + 2)
                    val language = u16(table, at + 4)
                    val nameId = u16(table, at + 6)
                    if (nameId != NAME_ID_FAMILY && nameId != NAME_ID_TYPOGRAPHIC_FAMILY) continue
                    val length = u16(table, at + 8)
                    val offset = u16(table, at + 10)
                    val start = stringOffset + offset
                    if (start + length > table.size || length == 0) continue
                    val text = when (platform) {
                        PLATFORM_WINDOWS -> decodeUtf16Be(table, start, length) // Windows and Unicode BMP share UTF-16BE
                        PLATFORM_UNICODE -> decodeUtf16Be(table, start, length)
                        else -> continue
                    }.trim()
                    if (text.isEmpty()) continue
                    var score = 0
                    if (nameId == NAME_ID_TYPOGRAPHIC_FAMILY) score += 8
                    if (platform == PLATFORM_WINDOWS) score += 4
                    if (platform == PLATFORM_WINDOWS && (encoding == 1 || encoding == 10)) score += 2
                    if (platform == PLATFORM_WINDOWS && language == 0x0409) score += 1
                    if (score > bestScore) {
                        best = text
                        bestScore = score
                    }
                }
                best
            }
        } catch (_: Exception) {
            null
        }
    }

    private fun u16(bytes: ByteArray, at: Int): Int =
        ((bytes[at].toInt() and 0xff) shl 8) or (bytes[at + 1].toInt() and 0xff)

    private fun u32(bytes: ByteArray, at: Int): Long =
        (u16(bytes, at).toLong() shl 16) or u16(bytes, at + 2).toLong()

    private fun i32(bytes: ByteArray, at: Int): Int =
        (u16(bytes, at) shl 16) or u16(bytes, at + 2)

    private fun decodeUtf16Be(bytes: ByteArray, start: Int, length: Int): String {
        val chars = CharArray(length / 2)
        for (i in chars.indices) {
            chars[i] = ((bytes[start + i * 2].toInt() and 0xff) shl 8 or
                (bytes[start + i * 2 + 1].toInt() and 0xff)).toChar()
        }
        return String(chars)
    }
}
