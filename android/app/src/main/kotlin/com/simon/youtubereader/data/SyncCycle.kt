package com.simon.youtubereader.data

/** The document the write cycle stages every new state in, merged like any other source. */
internal const val SYNC_STAGED_FILE_NAME = "base~${SyncFile.SYNC_FILE_NAME}"

/** One document in the sync tree; [text] is null when it could not be read at all. */
internal data class SyncDocument(val name: String, val text: String?)

/**
 * What one read/merge pass over the tree's documents decided.
 *
 * [file] merges every document that parsed, [unreadableMain] reports that the
 * document a write would replace could not be read at all, [quarantine] is an
 * unparseable main document to set aside before it is replaced, and [deletable]
 * lists the copies whose content [file] carries.
 */
internal data class SyncCycle(
    val sources: List<String>,
    val file: SyncFile?,
    val unreadableMain: Boolean,
    val quarantine: String?,
    val deletable: List<String>,
)

internal fun isConflictCopy(name: String): Boolean =
    name.startsWith("${SyncFile.SYNC_FILE_NAME}.sync-conflict-")

internal fun isSyncSource(name: String): Boolean =
    name == SyncFile.SYNC_FILE_NAME || isConflictCopy(name) || (name.startsWith("base~") && name.endsWith(".json"))

/**
 * Merge the tree's sync documents the way `MergeSync` does, main first. A
 * document that could not be read is skipped rather than treated as empty, so
 * reading never loses it; only the main document blocks a write, because that
 * is the one the write replaces. An unparseable main document is set aside
 * before it is replaced, and only copies whose content was merged may be
 * deleted.
 */
internal fun planSyncCycle(documents: List<SyncDocument>): SyncCycle {
    val sources = documents.filter { isSyncSource(it.name) }
    val main = sources.firstOrNull { it.name == SyncFile.SYNC_FILE_NAME }
    var file: SyncFile? = null
    val parsed = mutableListOf<String>()
    for (document in listOfNotNull(main) + sources.filter { it !== main }) {
        val text = document.text ?: continue
        val candidate = try {
            SyncFile.parse(text)
        } catch (_: Exception) {
            continue
        }
        parsed += document.name
        val previous = file
        if (previous == null) file = candidate else previous.mergeFrom(candidate)
    }
    val unreadableMain = main != null && main.text == null
    return SyncCycle(
        sources = sources.map { it.name },
        file = file,
        unreadableMain = unreadableMain,
        quarantine = main?.takeIf { !unreadableMain && it.name !in parsed }?.name,
        deletable = parsed.filter { it != SyncFile.SYNC_FILE_NAME },
    )
}
