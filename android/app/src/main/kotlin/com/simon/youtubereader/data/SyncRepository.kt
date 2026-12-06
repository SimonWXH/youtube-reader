package com.simon.youtubereader.data

import android.content.ContentResolver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.provider.DocumentsContract
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import java.util.UUID

/** A sync document exists but could not be read, so no write was made. */
class SyncFileUnreadableException : IllegalStateException("The sync file cannot be read")

/** The outcome of reading the sync directory. `Error` also covers a revoked permission. */
sealed interface SyncLoadResult {
    data class Success(val file: SyncFile) : SyncLoadResult
    data object NoDirectory : SyncLoadResult
    data class PermissionRevoked(val sessionOnly: Boolean = false) : SyncLoadResult
    data object MissingFile : SyncLoadResult
    data class Error(val message: String) : SyncLoadResult
}

/**
 * Owns the single user-granted SAF tree and every read-modify-write cycle on
 * `youtube-reader-sync.json`.
 *
 * Under SAF there is no cross-process flock and no atomic rename of an open
 * handle, so all cycles are serialized in-process behind [mutex], every write
 * re-reads and merges the file plus conflict/base copies first, and the new
 * state is written to a fresh staged document that replaces the main one.
 */
class SyncRepository(private val context: Context) {

    private val prefs = context.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
    private val resolver: ContentResolver = context.contentResolver
    private val mutex = Mutex()

    val treeUri: Uri?
        get() = prefs.getString(KEY_TREE_URI, null)?.let(Uri::parse)

    val hasPermission: Boolean
        get() = treeUri?.let { uri -> persisted(uri) || (sessionOnly && holdsTransientGrant(uri)) } ?: false

    /** True when the folder was granted without a persistable grant, so it dies with this process. */
    val sessionOnly: Boolean
        get() = prefs.getBoolean(KEY_TREE_SESSION_ONLY, false)

    private fun persisted(uri: Uri): Boolean =
        resolver.persistedUriPermissions.any { it.uri == uri && it.isReadPermission && it.isWritePermission }

    private fun holdsTransientGrant(uri: Uri): Boolean =
        context.checkCallingOrSelfUriPermission(
            uri,
            Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION,
        ) == PackageManager.PERMISSION_GRANTED

    val deviceId: String
        get() {
            val stored = prefs.getString(KEY_DEVICE_ID, null)
            if (!stored.isNullOrEmpty()) return stored
            val generated = "android-" + UUID.randomUUID().toString().replace("-", "").take(12)
            prefs.edit().putString(KEY_DEVICE_ID, generated).apply()
            return generated
        }

    var language: String
        get() = prefs.getString(KEY_LANGUAGE, "en") ?: "en"
        set(value) { prefs.edit().putString(KEY_LANGUAGE, value).apply() }

    var darkMode: String
        get() = prefs.getString(KEY_THEME, "system") ?: "system"
        set(value) { prefs.edit().putString(KEY_THEME, value).apply() }

    /** Persist read/write access to a directory chosen through ACTION_OPEN_DOCUMENT_TREE. */
    fun persistTree(uri: Uri) {
        val persisted = try {
            resolver.takePersistableUriPermission(
                uri,
                Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION,
            )
            true
        } catch (_: SecurityException) {
            false
        }
        prefs.edit()
            .putString(KEY_TREE_URI, uri.toString())
            .putBoolean(KEY_TREE_SESSION_ONLY, !persisted)
            .apply()
    }

    suspend fun load(): SyncLoadResult = withContext(Dispatchers.IO) {
        mutex.withLock {
            try {
                val tree = treeUri ?: return@withContext SyncLoadResult.NoDirectory
                if (!hasPermission) return@withContext SyncLoadResult.PermissionRevoked(sessionOnly)
                val documents = listDocuments(tree)
                    ?: return@withContext SyncLoadResult.Error("Could not read the sync file")
                val cycle = planSyncCycle(readSources(documents))
                val file = cycle.file
                when {
                    cycle.unreadableMain -> SyncLoadResult.Error("Could not read the sync file")
                    file != null -> SyncLoadResult.Success(file)
                    cycle.sources.isEmpty() -> SyncLoadResult.MissingFile
                    // Nothing parses: the documents count as absent, as macOS
                    // treats them; the next write sets them aside and replaces them.
                    else -> SyncLoadResult.Success(SyncFile.empty(deviceId))
                }
            } catch (e: Exception) {
                SyncLoadResult.Error(e.message ?: "Could not read the sync file")
            }
        }
    }

    suspend fun markVideoRead(videoId: String): Result<Unit> = mutate { file ->
        file.markVideoRead(videoId, deviceId, System.currentTimeMillis())
    }

    suspend fun markArticleRead(articleId: String): Result<Unit> = mutate { file ->
        file.markArticleRead(articleId, deviceId, System.currentTimeMillis())
    }

    private suspend fun mutate(change: (SyncFile) -> Unit): Result<Unit> = withContext(Dispatchers.IO) {
        mutex.withLock {
            try {
                val tree = treeUri
                if (tree == null || !hasPermission) return@withContext Result.failure(IllegalStateException("No sync directory"))
                val documents = listDocuments(tree)
                    ?: return@withContext Result.failure(IllegalStateException("Could not read the sync file"))
                val cycle = planSyncCycle(readSources(documents))
                if (cycle.unreadableMain) return@withContext Result.failure(SyncFileUnreadableException())

                val quarantine = cycle.quarantine
                if (quarantine != null) {
                    val uri = documents.firstOrNull { it.name == quarantine }?.uri
                    val stamp = System.currentTimeMillis()
                    if (uri == null || !rename(uri, "$quarantine.sync-conflict-$stamp")) {
                        return@withContext Result.failure(IllegalStateException("Could not preserve the unreadable sync file"))
                    }
                }

                val snapshot = cycle.file ?: SyncFile.empty(deviceId)
                change(snapshot)
                snapshot.prepareForWrite(deviceId, System.currentTimeMillis())

                val target = if (quarantine == null) {
                    documents.firstOrNull { it.name == SyncFile.SYNC_FILE_NAME }?.uri
                } else {
                    null
                }
                if (!replaceSyncFile(tree, target, snapshot.toJson())) {
                    return@withContext Result.failure(IllegalStateException("Could not write the sync file"))
                }
                // Cleanup only after the merged file is safely on disk, and only
                // for copies whose content that file now carries.
                documents.filter { it.name in cycle.deletable }.forEach { delete(it.uri) }
                Result.success(Unit)
            } catch (e: Exception) {
                Result.failure(e)
            }
        }
    }

    private fun readSources(documents: List<Document>): List<SyncDocument> =
        documents.filter { isSyncSource(it.name) }.map { SyncDocument(it.name, readText(it.uri)) }

    /**
     * Stage the new state in a fresh document, then swap it in for the main one.
     * The staged name is a sync source, so a cycle that dies between the delete
     * and the rename still leaves the newest state readable and mergeable.
     */
    private fun replaceSyncFile(tree: Uri, target: Uri?, text: String): Boolean {
        val staged = createFile(tree, SYNC_STAGED_FILE_NAME) ?: return false
        if (!writeText(staged, text)) {
            delete(staged)
            return false
        }
        if (target != null && !delete(target)) {
            delete(staged)
            return false
        }
        return rename(staged, SyncFile.SYNC_FILE_NAME)
    }

    /** Null when the tree could not be enumerated, which an empty folder is not. */
    private fun listDocuments(tree: Uri): List<Document>? {
        val rootId = try {
            DocumentsContract.getTreeDocumentId(tree)
        } catch (_: Exception) {
            return null
        }
        val children = DocumentsContract.buildChildDocumentsUriUsingTree(tree, rootId)
        val projection = arrayOf(
            DocumentsContract.Document.COLUMN_DOCUMENT_ID,
            DocumentsContract.Document.COLUMN_DISPLAY_NAME,
        )
        val cursor = try {
            resolver.query(children, projection, null, null, null)
        } catch (_: Exception) {
            null
        } ?: return null
        val result = mutableListOf<Document>()
        cursor.use {
            val idIndex = cursor.getColumnIndex(DocumentsContract.Document.COLUMN_DOCUMENT_ID)
            val nameIndex = cursor.getColumnIndex(DocumentsContract.Document.COLUMN_DISPLAY_NAME)
            while (cursor.moveToNext()) {
                val id = if (idIndex >= 0) cursor.getString(idIndex) else continue
                val name = if (nameIndex >= 0) cursor.getString(nameIndex).orEmpty() else ""
                result += Document(name, DocumentsContract.buildDocumentUriUsingTree(tree, id))
            }
        }
        return result
    }

    private fun readText(uri: Uri): String? = try {
        resolver.openInputStream(uri)?.bufferedReader(Charsets.UTF_8)?.use { it.readText() }
    } catch (_: Exception) {
        null
    }

    private fun writeText(uri: Uri, text: String): Boolean = try {
        resolver.openOutputStream(uri, "wt")?.bufferedWriter(Charsets.UTF_8)?.use { it.write(text); it.flush() } != null
    } catch (_: Exception) {
        false
    }

    private fun rename(uri: Uri, name: String): Boolean = try {
        DocumentsContract.renameDocument(resolver, uri, name) != null
    } catch (_: Exception) {
        false
    }

    private fun createFile(tree: Uri, name: String): Uri? = try {
        val rootId = DocumentsContract.getTreeDocumentId(tree)
        val children = DocumentsContract.buildChildDocumentsUriUsingTree(tree, rootId)
        DocumentsContract.createDocument(resolver, children, "application/json", name)
    } catch (_: Exception) {
        null
    }

    private fun delete(uri: Uri): Boolean = try {
        DocumentsContract.deleteDocument(resolver, uri)
    } catch (_: Exception) {
        false
    }

    private data class Document(val name: String, val uri: Uri)

    companion object {
        private const val PREFS_NAME = "youtube_reader"
        private const val KEY_TREE_URI = "sync_tree_uri"
        private const val KEY_TREE_SESSION_ONLY = "sync_tree_session_only"
        private const val KEY_DEVICE_ID = "device_id"
        private const val KEY_LANGUAGE = "language"
        private const val KEY_THEME = "theme"
    }
}
