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

/** One document in the granted tree, keyed without a platform-specific type. */
internal data class SyncTreeDocument(val name: String, val key: String)

/** The SAF operations one write cycle needs, separated so failure retry is testable. */
internal interface SyncFileAccess {
    /** Null when the tree is missing, permission was revoked, or the provider failed. */
    fun documents(): List<SyncTreeDocument>?

    /** Null when the document exists but its contents could not be read. */
    fun read(document: SyncTreeDocument): String?

    /** Stage the merged text and replace the main document; false on any provider failure. */
    fun writeMain(main: SyncTreeDocument?, text: String): Boolean

    /** Set an unparseable main document aside before it is replaced. */
    fun quarantine(document: SyncTreeDocument, name: String): Boolean

    fun delete(document: SyncTreeDocument): Boolean
}

/** Local storage for reads that have not reached the sync file yet. */
internal interface PendingStore {
    fun load(): PendingReads
    fun save(pending: PendingReads)
    fun clear()
}

/**
 * One serialized read-modify-write cycle. Every failed step leaves the journal
 * intact; only a confirmed write clears it. That makes the next write - and the
 * next load, including startup - re-read the directory, merge the journal with
 * whatever another device wrote, and retry without dropping a local read,
 * star or subscription change.
 */
internal class PendingWriteCoordinator(
    private val access: SyncFileAccess,
    private val store: PendingStore,
    private val deviceId: String,
    private val now: () -> Long,
) {
    /** Record a local read first, then try to make it durable. */
    fun mark(videoId: String?, articleId: String?): Result<Unit> {
        val at = now()
        val previous = store.load()
        val journal = when {
            videoId != null -> previous.recordVideo(videoId, at)
            articleId != null -> previous.recordArticle(articleId, at)
            else -> return Result.failure(IllegalArgumentException("No read to record"))
        }
        store.save(journal)
        return write()
    }

    /** Record a batch of video reads in the journal, then write once. */
    fun markVideos(videoIds: List<String>): Result<Unit> {
        if (videoIds.isEmpty()) return Result.success(Unit)
        val at = now()
        var journal = store.load()
        for (id in videoIds) journal = journal.recordVideo(id, at)
        store.save(journal)
        return write()
    }

    /** Record a batch of article reads in the journal, then write once. */
    fun markArticles(articleIds: List<String>): Result<Unit> {
        if (articleIds.isEmpty()) return Result.success(Unit)
        val at = now()
        var journal = store.load()
        for (id in articleIds) journal = journal.recordArticle(id, at)
        store.save(journal)
        return write()
    }

    /** Record one article star and publish it through the same serialized cycle. */
    fun star(articleId: String, starred: Boolean): Result<Unit> {
        if (articleId.isEmpty()) return Result.failure(IllegalArgumentException("No article to star"))
        store.save(store.load().recordStar(articleId, starred, now()))
        return write()
    }

    /** Record one published subscription record, live or tombstoned. */
    fun publishFeed(record: SyncedFeedRecord): Result<Unit> {
        store.save(store.load().recordFeed(record))
        return write()
    }

    /** Record a favorite change first, then run the same serialized write cycle. */
    fun setFavorite(video: VideoItem, favorite: Boolean): Result<Unit> {
        val journal = store.load().recordFavorite(video, favorite, now())
        store.save(journal)
        return write()
    }

    /** Record one published RSS group record, live or tombstoned. */
    fun publishGroup(record: SyncedRssGroup): Result<Unit> {
        store.save(store.load().recordGroup(record))
        return write()
    }

    /** Record several published RSS group records, then write once. */
    fun publishGroups(records: List<SyncedRssGroup>): Result<Unit> {
        if (records.isEmpty()) return Result.success(Unit)
        var journal = store.load()
        for (record in records) journal = journal.recordGroup(record)
        store.save(journal)
        return write()
    }

    /** Record one Read Later item, live or tombstoned, then publish. */
    fun publishReadLaterItem(item: ReadLaterItem): Result<Unit> {
        store.save(store.load().recordReadLaterItem(item))
        return write()
    }

    /** Record multiple Read Later items (e.g. import batch), then publish once. */
    fun publishReadLaterItems(items: List<ReadLaterItem>): Result<Unit> {
        if (items.isEmpty()) return Result.success(Unit)
        var journal = store.load()
        for (item in items) journal = journal.recordReadLaterItem(item)
        store.save(journal)
        return write()
    }

    /** Record one Read Later highlight, live or tombstoned, then publish. */
    fun publishReadLaterHighlight(highlight: ReadLaterHighlight): Result<Unit> {
        store.save(store.load().recordReadLaterHighlight(highlight))
        return write()
    }

    /** Record an item deletion alongside all its highlight tombstones in one write. */
    fun deleteReadLaterItemAndHighlights(
        item: ReadLaterItem,
        highlights: List<ReadLaterHighlight>,
    ): Result<Unit> {
        var journal = store.load().recordReadLaterItem(item)
        for (hl in highlights) journal = journal.recordReadLaterHighlight(hl)
        store.save(journal)
        return write()
    }

    /**
     * Re-read every sync document, merge the journal and write the result. The
     * journal is read again here so a retry always uses the newest local reads.
     */
    fun write(): Result<Unit> = try {
        writeAttempt()
    } catch (e: Exception) {
        Result.failure(e)
    }

    private fun writeAttempt(): Result<Unit> {
        val journal = store.load()
        if (journal.isEmpty()) return Result.success(Unit)

        val documents = access.documents()
            ?: return Result.failure(IllegalStateException("Could not read the sync file"))
        val texts = documents.associateWith(access::read)
        val cycle = planSyncCycle(documents.map { SyncDocument(it.name, texts.getValue(it)) })
        if (cycle.unreadableMain) return Result.failure(SyncFileUnreadableException())

        val quarantine = cycle.quarantine
        if (quarantine != null) {
            val document = documents.first { it.name == quarantine }
            if (!access.quarantine(document, "$quarantine.sync-conflict-${now()}")) {
                return Result.failure(IllegalStateException("Could not preserve the unreadable sync file"))
            }
        }

        val file = cycle.file ?: SyncFile.empty(deviceId)
        journal.applyTo(file, deviceId)
        file.prepareForWrite(deviceId, now())

        val main = documents.firstOrNull { it.name == SyncFile.SYNC_FILE_NAME }
        if (!access.writeMain(main, file.toJson())) {
            return Result.failure(IllegalStateException("Could not write the sync file"))
        }
        // Cleanup only after the merged file is safely on disk, and only for
        // copies whose content that file now carries.
        documents.filter { it.name in cycle.deletable }.forEach { access.delete(it) }
        store.clear()
        return Result.success(Unit)
    }

    /** Show local changes that are still pending while the file cannot be written. */
    fun overlay(file: SyncFile): SyncFile {
        val journal = store.load()
        if (journal.isEmpty()) return file
        journal.applyTo(file, deviceId)
        return file
    }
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

    private val pendingStore: PendingStore = object : PendingStore {
        override fun load(): PendingReads = PendingReads.fromJson(prefs.getString(KEY_PENDING_READS, null))

        override fun save(pending: PendingReads) {
            // commit(), not apply(): a killed process must not lose a recorded read.
            prefs.edit().putString(KEY_PENDING_READS, pending.toJson()).commit()
        }

        override fun clear() {
            prefs.edit().remove(KEY_PENDING_READS).commit()
        }
    }

    val treeUri: Uri?
        get() = prefs.getString(KEY_TREE_URI, null)?.let(Uri::parse)

    val hasPermission: Boolean
        get() = treeUri?.let { uri -> persisted(uri) || (sessionOnly && holdsTransientGrant(uri)) } ?: false

    /** Display path of the sync file inside the granted tree, e.g. "folio/youtube-reader-sync.json". */
    val syncPath: String
        get() {
            val segment = treeUri?.lastPathSegment ?: return ""
            val folder = segment.substringAfter(':', segment).trim('/')
            return if (folder.isEmpty()) SyncFile.SYNC_FILE_NAME else "$folder/${SyncFile.SYNC_FILE_NAME}"
        }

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
        // Startup and resume both call load(), so a pending read is retried
        // there too, not only when the user marks another video or article.
        mutex.withLock { coordinator().write() }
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
                    file != null -> SyncLoadResult.Success(coordinator().overlay(file))
                    cycle.sources.isEmpty() -> SyncLoadResult.MissingFile
                    // Nothing parses: the documents count as absent, as macOS
                    // treats them; the next write sets them aside and replaces them.
                    else -> SyncLoadResult.Success(coordinator().overlay(SyncFile.empty(deviceId)))
                }
            } catch (e: Exception) {
                SyncLoadResult.Error(e.message ?: "Could not read the sync file")
            }
        }
    }

    suspend fun markVideoRead(videoId: String): Result<Unit> = withContext(Dispatchers.IO) {
        mutex.withLock { coordinator().mark(videoId = videoId, articleId = null) }
    }

    /** Mark a batch of videos as read in one write cycle. */
    suspend fun markVideosRead(videoIds: List<String>): Result<Unit> =
        withContext(Dispatchers.IO) {
            mutex.withLock { coordinator().markVideos(videoIds) }
        }

    suspend fun markArticleRead(articleId: String): Result<Unit> = withContext(Dispatchers.IO) {
        mutex.withLock { coordinator().mark(videoId = null, articleId = articleId) }
    }

    /** Mark a batch of articles as read in one write cycle. */
    suspend fun markArticlesRead(articleIds: List<String>): Result<Unit> =
        withContext(Dispatchers.IO) {
            mutex.withLock { coordinator().markArticles(articleIds) }
        }

    /** Star or unstar one article in the shared `rss.favorites` map. */
    suspend fun setArticleStarred(articleId: String, starred: Boolean): Result<Unit> =
        withContext(Dispatchers.IO) {
            mutex.withLock { coordinator().star(articleId, starred) }
        }

    /**
     * Add one subscription from its feed URL. The id is the same stable hash
     * the macOS client uses, so the record reaches it under the same key.
     */
    suspend fun subscribeFeed(feedUrl: String, title: String): Result<SyncedFeedRecord> =
        withContext(Dispatchers.IO) {
            val canonical = RssIdentity.canonicalUrl(feedUrl)
            if (canonical.isEmpty()) return@withContext Result.failure(IllegalArgumentException("No feed URL"))
            val at = System.currentTimeMillis()
            val record = SyncedFeedRecord(
                id = RssIdentity.feedId(canonical),
                title = title.ifBlank { canonical },
                feedUrl = canonical,
                updatedAt = at,
            )
            mutex.withLock { coordinator().publishFeed(record) }.map { record }
        }

    /**
     * Cancel one subscription. The record keeps its id, title and URL so a
     * peer can recognise the feed; the newer stamp and tombstone make sure a
     * stale live copy cannot bring it back.
     */
    suspend fun unsubscribeFeed(feed: SyncedFeed): Result<SyncedFeedRecord> =
        withContext(Dispatchers.IO) {
            if (feed.id.isEmpty() || feed.feedUrl.isEmpty()) {
                return@withContext Result.failure(IllegalArgumentException("No feed to unsubscribe"))
            }
            val at = System.currentTimeMillis()
            val record = SyncedFeedRecord(
                id = feed.id,
                title = feed.title,
                feedUrl = feed.feedUrl,
                updatedAt = maxOf(at, feed.updatedAt + 1L),
                deleted = true,
                deletedAt = maxOf(at, feed.updatedAt + 1L),
            )
            mutex.withLock { coordinator().publishFeed(record) }.map { record }
        }

    suspend fun setVideoFavorite(video: VideoItem, favorite: Boolean): Result<Unit> = withContext(Dispatchers.IO) {
        mutex.withLock { coordinator().setFavorite(video, favorite) }
    }

    /**
     * Create one RSS group. The id follows the macOS `rss-group-` prefix so
     * both clients recognise the record; the group is written through the
     * same serialized sync cycle as feeds.
     */
    suspend fun createGroup(name: String, feedIds: List<String> = emptyList()): Result<SyncedRssGroup> =
        withContext(Dispatchers.IO) {
            val trimmed = name.trim()
            if (trimmed.isEmpty()) return@withContext Result.failure(IllegalArgumentException("No group name"))
            val at = System.currentTimeMillis()
            val record = SyncedRssGroup(
                id = "rss-group-" + UUID.randomUUID().toString().take(8),
                name = trimmed,
                feedIds = feedIds,
                updatedAt = at,
            )
            mutex.withLock { coordinator().publishGroup(record) }.map { record }
        }

    /** Rename a group, change its member feeds, or both. */
    suspend fun updateGroup(
        group: SyncedRssGroup,
        name: String? = null,
        feedIds: List<String>? = null,
    ): Result<SyncedRssGroup> = withContext(Dispatchers.IO) {
        val at = System.currentTimeMillis()
        val record = group.copy(
            name = name?.trim()?.ifEmpty { group.name } ?: group.name,
            feedIds = feedIds ?: group.feedIds,
            updatedAt = maxOf(at, group.updatedAt + 1L),
        )
        mutex.withLock { coordinator().publishGroup(record) }.map { record }
    }

    /** Delete a group; its feeds stay subscribed. */
    suspend fun deleteGroup(group: SyncedRssGroup): Result<SyncedRssGroup> =
        withContext(Dispatchers.IO) {
            val at = System.currentTimeMillis()
            val stamp = maxOf(at, group.updatedAt + 1L)
            val record = group.copy(
                feedIds = emptyList(),
                updatedAt = stamp,
                deleted = true,
                deletedAt = stamp,
            )
            mutex.withLock { coordinator().publishGroup(record) }.map { record }
        }

    /** Move one feed between groups with a single write cycle. */
    suspend fun moveFeedToGroup(
        feedId: String,
        from: SyncedRssGroup?,
        to: SyncedRssGroup?,
    ): Result<Unit> = withContext(Dispatchers.IO) {
        if (from != null && from.id == to?.id) return@withContext Result.success(Unit)
        val at = System.currentTimeMillis()
        val records = buildList {
            if (from != null && from.feedIds.contains(feedId)) {
                add(from.copy(feedIds = from.feedIds - feedId, updatedAt = maxOf(at, from.updatedAt + 1L)))
            }
            if (to != null && !to.feedIds.contains(feedId)) {
                add(to.copy(feedIds = to.feedIds + feedId, updatedAt = maxOf(at, to.updatedAt + 1L)))
            }
        }
        mutex.withLock { coordinator().publishGroups(records) }
    }

    suspend fun addReadLaterLink(
        rawUrl: String,
        title: String = "",
        existingRecord: ReadLaterItem? = null,
    ): Result<ReadLaterItem> = withContext(Dispatchers.IO) {
        val now = maxOf(System.currentTimeMillis(), (existingRecord?.updatedAt ?: 0L) + 1L)
        val built = ReadLaterIdentity.newItem(
            rawUrl = rawUrl,
            title = title,
            source = ReadLaterSource.MANUAL,
            now = now,
        ) ?: return@withContext Result.failure(IllegalArgumentException("Enter a valid http or https web address"))
        val item = if (existingRecord != null) {
            built.copy(
                starred = existingRecord.starred,
                starredAt = existingRecord.starredAt,
                createdAt = if (existingRecord.createdAt > 0L) existingRecord.createdAt else now,
                deleted = existingRecord.deleted,
                deletedAt = existingRecord.deletedAt,
            )
        } else {
            built
        }
        mutex.withLock { coordinator().publishReadLaterItem(item) }.map { item }
    }

    suspend fun sendArticleToReadLater(
        article: ArticleItem,
        existingRecord: ReadLaterItem? = null,
    ): Result<ReadLaterItem> = withContext(Dispatchers.IO) {
        val now = maxOf(System.currentTimeMillis(), (existingRecord?.updatedAt ?: 0L) + 1L)
        val built = ReadLaterIdentity.fromRssArticle(article, now = now)
            ?: return@withContext Result.failure(IllegalArgumentException("Article has no usable link"))
        val item = if (existingRecord != null) {
            built.copy(
                starred = existingRecord.starred,
                starredAt = existingRecord.starredAt,
                createdAt = if (existingRecord.createdAt > 0L) existingRecord.createdAt else now,
                deleted = existingRecord.deleted,
                deletedAt = existingRecord.deletedAt,
            )
        } else {
            built
        }
        mutex.withLock { coordinator().publishReadLaterItem(item) }.map { item }
    }

    suspend fun importReadLaterItems(
        imported: List<ReadLaterItem>,
        knownRecords: Map<String, ReadLaterItem>,
    ): Result<Int> = withContext(Dispatchers.IO) {
        val fresh = imported.filter { it.id !in knownRecords }
        if (fresh.isEmpty()) return@withContext Result.success(0)
        mutex.withLock { coordinator().publishReadLaterItems(fresh) }.map { fresh.size }
    }

    suspend fun setReadLaterStarred(item: ReadLaterItem, starred: Boolean): Result<ReadLaterItem> =
        withContext(Dispatchers.IO) {
            val now = maxOf(System.currentTimeMillis(), item.updatedAt + 1L)
            val next = item.applyStar(starred, now)
            mutex.withLock { coordinator().publishReadLaterItem(next) }.map { next }
        }

    suspend fun updateReadLaterItemTitle(item: ReadLaterItem, title: String): Result<ReadLaterItem> =
        withContext(Dispatchers.IO) {
            val clean = title.trim()
            if (clean.isEmpty()) return@withContext Result.success(item)
            val now = maxOf(System.currentTimeMillis(), item.updatedAt + 1L)
            val next = item.copy(title = clean, updatedAt = now)
            mutex.withLock { coordinator().publishReadLaterItem(next) }.map { next }
        }

    suspend fun deleteReadLaterItem(
        item: ReadLaterItem,
        liveHighlights: List<ReadLaterHighlight>,
    ): Result<Unit> = withContext(Dispatchers.IO) {
        val now = maxOf(System.currentTimeMillis(), item.updatedAt + 1L)
        val deletedItem = item.applyDelete(now)
        val tombstones = liveHighlights.map { it.applyDelete(maxOf(now, it.updatedAt + 1L)) }
        mutex.withLock { coordinator().deleteReadLaterItemAndHighlights(deletedItem, tombstones) }
    }

    suspend fun saveReadLaterHighlight(
        itemId: String,
        ranges: List<ReadLaterHighlightRange>,
        quote: String,
        color: String = ReadLaterHighlight.DEFAULT_COLOR,
        note: String = "",
        existingRecord: ReadLaterHighlight? = null,
    ): Result<ReadLaterHighlight> = withContext(Dispatchers.IO) {
        val now = maxOf(System.currentTimeMillis(), (existingRecord?.updatedAt ?: 0L) + 1L)
        val built = ReadLaterIdentity.newHighlight(
            itemId = itemId,
            ranges = ranges,
            quote = quote,
            color = color,
            note = note,
            now = now,
        ) ?: return@withContext Result.failure(IllegalArgumentException("Select some text to highlight"))
        val hl = if (existingRecord != null && !existingRecord.deleted && existingRecord.createdAt > 0L) {
            built.copy(createdAt = existingRecord.createdAt)
        } else {
            built
        }
        mutex.withLock { coordinator().publishReadLaterHighlight(hl) }.map { hl }
    }

    suspend fun updateReadLaterHighlightColor(
        highlight: ReadLaterHighlight,
        color: String,
    ): Result<ReadLaterHighlight> = withContext(Dispatchers.IO) {
        val next = highlight.withColor(color, System.currentTimeMillis())
        mutex.withLock { coordinator().publishReadLaterHighlight(next) }.map { next }
    }

    suspend fun deleteReadLaterHighlight(highlight: ReadLaterHighlight): Result<Unit> =
        withContext(Dispatchers.IO) {
            val now = maxOf(System.currentTimeMillis(), highlight.updatedAt + 1L)
            val deleted = highlight.applyDelete(now)
            mutex.withLock { coordinator().publishReadLaterHighlight(deleted) }
        }

    private fun coordinator(): PendingWriteCoordinator {
        val tree = treeUri
        return PendingWriteCoordinator(
            access = fileAccess(tree, hasPermission),
            store = pendingStore,
            deviceId = deviceId,
            now = { System.currentTimeMillis() },
        )
    }

    private fun fileAccess(tree: Uri?, permitted: Boolean): SyncFileAccess = object : SyncFileAccess {
        override fun documents(): List<SyncTreeDocument>? {
            if (tree == null || !permitted) return null
            return listDocuments(tree)?.map { SyncTreeDocument(it.name, it.uri.toString()) }
        }

        override fun read(document: SyncTreeDocument): String? = readText(Uri.parse(document.key))

        override fun writeMain(main: SyncTreeDocument?, text: String): Boolean {
            if (tree == null) return false
            return replaceSyncFile(tree, main?.key?.let(Uri::parse), text)
        }

        override fun quarantine(document: SyncTreeDocument, name: String): Boolean =
            rename(Uri.parse(document.key), name)

        override fun delete(document: SyncTreeDocument): Boolean = delete(Uri.parse(document.key))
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
        private const val KEY_PENDING_READS = "pending_reads"
    }
}
