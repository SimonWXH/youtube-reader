package com.simon.youtubereader.data

/** The document the write cycle stages every new state in, merged like any other source. */
internal const val SYNC_STAGED_FILE_NAME = "base~${SyncFile.SYNC_FILE_NAME}"

/** One document in the sync tree; [text] is null when it could not be read at all. */
internal data class SyncDocument(val name: String, val text: String?)

/** What one read/merge pass over the tree's documents decided. */
internal data class SyncCycle(
    val sources: List<String>,
    val file: SyncFile?,
    val unreadable: Boolean,
    val quarantine: String?,
    val deletable: List<String>,
)

internal fun isConflictCopy(name: String): Boolean =
    name.startsWith("${SyncFile.SYNC_FILE_NAME}.sync-conflict-")

internal fun isSyncSource(name: String): Boolean =
    name == SyncFile.SYNC_FILE_NAME || isConflictCopy(name) || (name.startsWith("base~") && name.endsWith(".json"))

/**
 * Merge the tree's sync documents the way `MergeSync` does, main first, and
 * record what the cycle may touch: a document that could not be read at all
 * blocks every write, an unparseable main document is set aside before it is
 * replaced, and only copies whose content was merged may be deleted.
 */
internal fun planSyncCycle(documents: List<SyncDocument>): SyncCycle {
    val sources = documents.filter { isSyncSource(it.name) }
    val main = sources.firstOrNull { it.name == SyncFile.SYNC_FILE_NAME }
    var file: SyncFile? = null
    var unreadable = false
    val parsed = mutableListOf<String>()
    for (document in listOfNotNull(main) + sources.filter { it !== main }) {
        val text = document.text
        if (text == null) {
            unreadable = true
            continue
        }
        val candidate = try {
            SyncFile.parse(text)
        } catch (_: Exception) {
            continue
        }
        parsed += document.name
        val previous = file
        if (previous == null) file = candidate else previous.mergeFrom(candidate)
    }
    return SyncCycle(
        sources = sources.map { it.name },
        file = file,
        unreadable = unreadable,
        quarantine = main?.takeIf { it.name !in parsed }?.name,
        deletable = parsed.filter { it != SyncFile.SYNC_FILE_NAME },
    )
}
