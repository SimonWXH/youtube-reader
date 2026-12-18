package com.simon.youtubereader.data

import android.content.ContentResolver
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.provider.DocumentsContract
import java.io.File

/** One font file copied from a folder the reader granted. */
data class ImportedFont(val id: String, val name: String, val file: File)

/** What one folder import copied and what it could not use. */
data class FontImportResult(val imported: Int, val skipped: Int)

/**
 * Local reading-font preferences and imported font files. Picking a folder
 * grants read access only for this operation, so the font files are copied
 * into app-private storage before the grant can go away. Nothing here is synced
 * across devices, matching the local-only reading font on macOS.
 */
class ReadingFontStore(context: Context) {
    private val appContext = context.applicationContext
    private val prefs = appContext.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
    private val dir = File(appContext.filesDir, FONT_DIR).apply { mkdirs() }

    /** The saved selected font id, or empty for the bundled Geist default. */
    fun selectedId(): String {
        val id = prefs.getString(KEY_SELECTED, "").orEmpty()
        if (id.isEmpty()) return ""
        return if (File(dir, id).isFile) id else ""
    }

    fun setSelected(id: String) {
        val clean = if (isSafeId(id) && File(dir, id).isFile) id else ""
        prefs.edit().putString(KEY_SELECTED, clean).apply()
    }

    /** Imported font files, listed by the family name inside each font. */
    fun importedFonts(): List<ImportedFont> {
        val files = dir.listFiles() ?: return emptyList()
        return files
            .filter { it.isFile && isFontFile(it.name) }
            .sortedBy { it.name.lowercase() }
            .map { file ->
                ImportedFont(
                    id = file.name,
                    name = FontNameReader.familyName(file)?.takeIf { it.isNotBlank() } ?: file.nameWithoutExtension,
                    file = file,
                )
            }
    }

    fun selectedFont(): ImportedFont? {
        val id = selectedId()
        if (id.isEmpty()) return null
        return importedFonts().firstOrNull { it.id == id }
    }

    fun fontFile(id: String): File? {
        if (!isSafeId(id) || !isFontFile(id)) return null
        val file = File(dir, id)
        return if (file.isFile) file else null
    }

    /**
     * Copies `.ttf` and `.otf` files found in the granted folder tree into
     * app storage. Subfolders are scanned up to a small depth so a font folder
     * downloaded from a release archive works, and files over [MAX_FONT_BYTES]
     * or unreadable ones are skipped.
     */
    /**
     * Keeps read access to the folder the reader picked, so a later rescan
     * still works without opening the system picker again. Returns false when
     * the provider cannot persist the grant; the caller can still import once.
     */
    fun rememberFolder(treeUri: Uri, resolver: ContentResolver): Boolean {
        val label = folderLabel(treeUri, resolver)
        val stored = try {
            resolver.takePersistableUriPermission(treeUri, Intent.FLAG_GRANT_READ_URI_PERMISSION)
            true
        } catch (_: Exception) {
            false
        }
        if (stored) {
            prefs.edit()
                .putString(KEY_FOLDER_URI, treeUri.toString())
                .putString(KEY_FOLDER_LABEL, label)
                .apply()
        }
        return stored
    }

    fun rememberedFolderUri(): Uri? {
        val value = prefs.getString(KEY_FOLDER_URI, "").orEmpty()
        if (value.isEmpty()) return null
        return try {
            Uri.parse(value)
        } catch (_: Exception) {
            null
        }
    }

    fun rememberedFolderLabel(): String = prefs.getString(KEY_FOLDER_LABEL, "").orEmpty()

    fun hasRememberedFolderAccess(resolver: ContentResolver): Boolean {
        val uri = rememberedFolderUri() ?: return false
        return resolver.persistedUriPermissions.any { it.uri == uri && it.isReadPermission }
    }

    fun forgetRememberedFolder(resolver: ContentResolver) {
        rememberedFolderUri()?.let { uri ->
            try {
                resolver.releasePersistableUriPermission(uri, Intent.FLAG_GRANT_READ_URI_PERMISSION)
            } catch (_: Exception) {
                // A grant that is already gone needs no release.
            }
        }
        prefs.edit().remove(KEY_FOLDER_URI).remove(KEY_FOLDER_LABEL).apply()
    }

    private fun folderLabel(treeUri: Uri, resolver: ContentResolver): String {
        try {
            val rootId = DocumentsContract.getTreeDocumentId(treeUri)
            val docUri = DocumentsContract.buildDocumentUriUsingTree(treeUri, rootId)
            resolver.query(
                docUri,
                arrayOf(DocumentsContract.Document.COLUMN_DISPLAY_NAME),
                null,
                null,
                null,
            )?.use { cursor ->
                if (cursor.moveToFirst()) {
                    val name = cursor.getString(0)
                    if (!name.isNullOrBlank()) return name
                }
            }
        } catch (_: Exception) {
            // Fall back to the tree id below.
        }
        val raw = try {
            DocumentsContract.getTreeDocumentId(treeUri)
        } catch (_: Exception) {
            treeUri.lastPathSegment.orEmpty()
        }
        return folderLabelFromTreeId(raw)
    }

    fun importFolder(treeUri: Uri, resolver: ContentResolver): FontImportResult {
        val rootId = try {
            DocumentsContract.getTreeDocumentId(treeUri)
        } catch (_: Exception) {
            return FontImportResult(imported = 0, skipped = 1)
        }
        var imported = 0
        var skipped = 0
        val queue = ArrayDeque<Pair<String, Int>>()
        queue.add(rootId to 0)
        val seenDirs = mutableSetOf<String>()
        val usedNames = mutableSetOf<String>()
        val projection = arrayOf(
            DocumentsContract.Document.COLUMN_DOCUMENT_ID,
            DocumentsContract.Document.COLUMN_DISPLAY_NAME,
            DocumentsContract.Document.COLUMN_MIME_TYPE,
        )
        while (queue.isNotEmpty()) {
            val (dirId, depth) = queue.removeFirst()
            if (!seenDirs.add(dirId)) continue
            val childrenUri = DocumentsContract.buildChildDocumentsUriUsingTree(treeUri, dirId)
            try {
                resolver.query(childrenUri, projection, null, null, null)?.use { cursor ->
                    val idIndex = cursor.getColumnIndexOrThrow(DocumentsContract.Document.COLUMN_DOCUMENT_ID)
                    val nameIndex = cursor.getColumnIndexOrThrow(DocumentsContract.Document.COLUMN_DISPLAY_NAME)
                    val mimeIndex = cursor.getColumnIndexOrThrow(DocumentsContract.Document.COLUMN_MIME_TYPE)
                    while (cursor.moveToNext()) {
                        val docId = cursor.getString(idIndex) ?: continue
                        val displayName = cursor.getString(nameIndex) ?: continue
                        val mime = cursor.getString(mimeIndex).orEmpty()
                        if (mime == DocumentsContract.Document.MIME_TYPE_DIR) {
                            if (depth < MAX_DEPTH) queue.add(docId to depth + 1)
                            continue
                        }
                        if (!isFontFile(displayName)) continue
                        val target = uniqueTarget(displayName, usedNames)
                        val temp = File(dir, ".${target.name}.part")
                        var copied = 0L
                        try {
                            val docUri = DocumentsContract.buildDocumentUriUsingTree(treeUri, docId)
                            val input = resolver.openInputStream(docUri) ?: run { skipped++; continue }
                            input.use { source ->
                                temp.outputStream().use { sink ->
                                    val buffer = ByteArray(64 * 1024)
                                    while (true) {
                                        val read = source.read(buffer)
                                        if (read <= 0) break
                                        copied += read
                                        if (copied > MAX_FONT_BYTES) break
                                        sink.write(buffer, 0, read)
                                    }
                                }
                            }
                            if (copied <= 0 || copied > MAX_FONT_BYTES) {
                                temp.delete()
                                skipped++
                                continue
                            }
                            // Reject a renamed file that is not a real font before
                            // it can be selected and handed to Android's font engine.
                            if (FontNameReader.familyName(temp) == null) {
                                temp.delete()
                                skipped++
                                continue
                            }
                            if (!temp.renameTo(target)) {
                                temp.copyTo(target, overwrite = true)
                                temp.delete()
                            }
                            imported++
                        } catch (_: Exception) {
                            temp.delete()
                            skipped++
                        }
                    }
                } ?: run { skipped++ }
            } catch (_: Exception) {
                skipped++
            }
        }
        return FontImportResult(imported, skipped)
    }

    private fun uniqueTarget(displayName: String, usedNames: MutableSet<String>): File {
        val clean = sanitize(displayName)
        // The first file of a name replaces an older import of the same name;
        // a second one in the same folder takes a suffix instead of clobbering it.
        if (usedNames.add(clean)) return File(dir, clean)
        val dot = clean.lastIndexOf('.')
        val stem = if (dot > 0) clean.substring(0, dot) else clean
        val ext = if (dot > 0) clean.substring(dot) else ""
        var n = 2
        var candidate: String
        do {
            candidate = "$stem-$n$ext"
            n++
        } while (!usedNames.add(candidate))
        return File(dir, candidate)
    }

    private fun sanitize(name: String): String {
        val allowed = name.map { ch ->
            if (ch.isLetterOrDigit() || ch == '.' || ch == '-' || ch == '_') ch else '_'
        }.joinToString("").trim('.')
        val safe = allowed.ifEmpty { "font.ttf" }
        return safe.take(120)
    }

    companion object {
        const val FONT_DIR = "fonts"
        const val MAX_FONT_BYTES = 64L * 1024 * 1024
        private const val MAX_DEPTH = 3
        private const val PREFS = "reading_font"
        private const val KEY_SELECTED = "selected_font"
        private const val KEY_FOLDER_URI = "font_folder_uri"
        private const val KEY_FOLDER_LABEL = "font_folder_label"

        /** True for a file name the reading view can hand to Android's font engine. */
        fun isFontFile(name: String): Boolean {
            val lower = name.lowercase()
            return lower.endsWith(".ttf") || lower.endsWith(".otf")
        }

        private fun isSafeId(id: String): Boolean =
            id.isNotEmpty() && id == File(id).name && !id.startsWith(".") && isFontFile(id)

        /** The short folder name shown after a tree grant, from `primary:Download/Fonts`. */
        internal fun folderLabelFromTreeId(raw: String): String =
            raw.substringAfterLast(':').substringAfterLast('/').ifEmpty { raw }
    }
}
