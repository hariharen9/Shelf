package app.shelf.android.data

import android.content.ContentResolver
import android.content.Context
import android.net.Uri
import android.webkit.MimeTypeMap
import app.shelf.android.model.SharePayload
import org.json.JSONArray
import org.json.JSONObject
import java.io.File
import java.util.UUID

/**
 * OutboxStore is the phone's "pocket shelf": a durable, foreground-only staging
 * queue. Content shared while the host is unreachable is copied into app-private
 * storage immediately (content:// grants die with the activity) and flushed to
 * the real Shelf host whenever the app is open and connected.
 *
 * The phone is NOT a host: it owns no board, no PIN, no authority. It only holds
 * bytes until it can hand them to the one real host.
 */
class OutboxStore(private val context: Context) {

    enum class Status { QUEUED, UPLOADING, FAILED }

    data class Entry(
        val id: String,
        val kind: String,          // "file" | "note" | "bundle"
        val name: String,
        val size: Long,
        val mime: String,
        val fileNames: List<String>, // relative paths under filesDir/outbox/<id>/
        val fileSizes: List<Long>,
        val text: String?,         // set for note-kind entries
        val ttl: Int,
        val maxHits: Int,
        val bundle: Boolean,
        val status: Status,
        val attempts: Int,
        val lastError: String,
        val createdAt: Long
    ) {
        val totalBytes: Long get() = if (kind == "note") 0L else size
    }

    companion object {
        /** Hard cap on what the outbox will hold while offline. */
        const val MAX_BYTES = 1L * 1024 * 1024 * 1024 // 1 GiB
        const val MAX_ITEMS = 50
    }

    private val prefs = context.getSharedPreferences("shelf_outbox", Context.MODE_PRIVATE)
    private val rootDir = File(context.filesDir, "outbox")

    fun list(): List<Entry> {
        val raw = prefs.getString("entries", null) ?: return emptyList()
        return runCatching {
            val arr = JSONArray(raw)
            (0 until arr.length()).map { decode(arr.getJSONObject(it)) }
        }.getOrDefault(emptyList()).sortedBy { it.createdAt }
    }

    fun count(): Int = list().size

    fun totalBytes(): Long = list().sumOf { it.totalBytes }

    /**
     * Captures a share into the outbox. Files are copied now so delivery later
     * does not depend on the source content:// grant still being alive.
     * Returns the number of entries queued.
     */
    fun enqueue(payload: SharePayload, ttl: Int, maxHits: Int, bundle: Boolean): Int {
        val before = list()
        if (before.size >= MAX_ITEMS) throw IllegalStateException("Outbox is full ($MAX_ITEMS items). Sync or clear it first.")
        val added = captureAll(payload, ttl, maxHits, bundle)
        if (added.isEmpty()) return 0
        val newBytes = added.sumOf { it.totalBytes }
        if (before.sumOf { it.totalBytes } + newBytes > MAX_BYTES) {
            // Roll back the just-copied bytes so a too-big share doesn't fill the disk.
            added.forEach { entryDir(it.id).deleteRecursively() }
            throw IllegalStateException("Not enough outbox space (1 GB cap).")
        }
        write(before + added)
        return added.size
    }

    private fun captureAll(payload: SharePayload, ttl: Int, maxHits: Int, bundle: Boolean): List<Entry> {
        val resolver = context.contentResolver
        val now = System.currentTimeMillis()
        val added = mutableListOf<Entry>()
        try {
            if (payload.uris.isEmpty() && !payload.text.isNullOrBlank()) {
                // Links and text are notes: tiny, always capturable.
                added += Entry(
                    id = UUID.randomUUID().toString(),
                    kind = "note",
                    name = firstLine(payload.text),
                    size = 0,
                    mime = "",
                    fileNames = emptyList(),
                    fileSizes = emptyList(),
                    text = payload.text.trim(),
                    ttl = ttl, maxHits = maxHits, bundle = false,
                    status = Status.QUEUED, attempts = 0, lastError = "",
                    createdAt = now
                )
            } else if (payload.uris.size == 1 && !bundle) {
                added += captureFileEntry(resolver, payload.uris[0], payload.text, ttl, maxHits, now)
            } else if (payload.uris.isNotEmpty()) {
                added += captureBundleEntry(resolver, payload.uris, payload.text, ttl, maxHits, now, bundle)
            }
        } catch (e: Exception) {
            // Any staged bytes from a failed capture must not linger.
            added.forEach { entryDir(it.id).deleteRecursively() }
            throw e
        }
        return added
    }

    private fun captureFileEntry(
        resolver: ContentResolver,
        uri: Uri,
        text: String?,
        ttl: Int,
        maxHits: Int,
        now: Long
    ): Entry {
        val id = UUID.randomUUID().toString()
        val (name, declared) = queryMeta(resolver, uri)
        val safeName = safeName(name)
        val dir = File(rootDir, id).apply { mkdirs() }
        val dst = File(dir, safeName)
        val copied = resolver.openInputStream(uri)?.use { input ->
            dst.outputStream().use { out -> input.copyTo(out) }
        } ?: throw IllegalStateException("Couldn't read \"$name\" (the app didn't grant access)")
        return Entry(
            id = id, kind = "file", name = safeName, size = copied,
            mime = mimeOf(resolver, uri, safeName),
            fileNames = listOf(safeName), fileSizes = listOf(copied), text = text,
            ttl = ttl, maxHits = maxHits, bundle = false,
            status = Status.QUEUED, attempts = 0, lastError = "", createdAt = now
        )
    }

    private fun captureBundleEntry(
        resolver: ContentResolver,
        uris: List<Uri>,
        text: String?,
        ttl: Int,
        maxHits: Int,
        now: Long,
        bundle: Boolean
    ): Entry {
        val id = UUID.randomUUID().toString()
        val dir = File(rootDir, id).apply { mkdirs() }
        val names = mutableListOf<String>()
        val sizes = mutableListOf<Long>()
        var total = 0L
        for ((idx, uri) in uris.withIndex()) {
            val (rawName, _) = queryMeta(resolver, uri)
            var rel = safeName(rawName)
            if (names.contains(rel)) rel = "${idx}_$rel"
            val dst = File(dir, rel)
            val n = resolver.openInputStream(uri)?.use { input ->
                dst.outputStream().use { out -> input.copyTo(out) }
            } ?: throw IllegalStateException("Couldn't read \"$rawName\"")
            names += rel
            sizes += n
            total += n
        }
        val label = if (names.size == 1) names[0] else "${names.size} files"
        return Entry(
            id = id, kind = if (bundle && names.size > 1) "bundle" else "file",
            name = label, size = total,
            mime = "",
            fileNames = names, fileSizes = sizes, text = text,
            ttl = ttl, maxHits = maxHits, bundle = bundle,
            status = Status.QUEUED, attempts = 0, lastError = "", createdAt = now
        )
    }

    fun entryDir(entryId: String): File = File(rootDir, entryId)

    fun markUploading(id: String) = mutate(id) { it.copy(status = Status.UPLOADING, lastError = "") }

    fun markFailed(id: String, error: String) = mutate(id) {
        it.copy(status = Status.FAILED, attempts = it.attempts + 1, lastError = error)
    }

    fun markQueued(id: String) = mutate(id) { it.copy(status = Status.QUEUED) }

    /** Removes an entry and deletes its staged bytes. */
    fun remove(id: String) {
        val keep = list().filterNot { it.id == id }
        write(keep)
        entryDir(id).deleteRecursively()
    }

    /** Drops entries delivered since [ids] were flushed. */
    fun removeMany(ids: Collection<String>) {
        if (ids.isEmpty()) return
        val set = ids.toSet()
        write(list().filterNot { it.id in set })
        for (id in set) entryDir(id).deleteRecursively()
    }

    fun clearAll() {
        write(emptyList())
        rootDir.deleteRecursively()
    }

    private fun mutate(id: String, fn: (Entry) -> Entry) {
        val next = list().map { if (it.id == id) fn(it) else it }
        write(next)
    }

    private fun write(entries: List<Entry>) {
        val arr = JSONArray()
        entries.forEach { arr.put(encode(it)) }
        prefs.edit().putString("entries", arr.toString()).apply()
    }

    private fun encode(e: Entry): JSONObject = JSONObject()
        .put("id", e.id).put("kind", e.kind).put("name", e.name)
        .put("size", e.size).put("mime", e.mime)
        .put("fileNames", JSONArray(e.fileNames))
        .put("fileSizes", JSONArray(e.fileSizes))
        .put("text", e.text ?: JSONObject.NULL)
        .put("ttl", e.ttl).put("maxHits", e.maxHits).put("bundle", e.bundle)
        .put("status", e.status.name).put("attempts", e.attempts)
        .put("lastError", e.lastError).put("createdAt", e.createdAt)

    private fun decode(o: JSONObject): Entry {
        val names = o.optJSONArray("fileNames") ?: JSONArray()
        val sizes = o.optJSONArray("fileSizes") ?: JSONArray()
        return Entry(
            id = o.getString("id"), kind = o.optString("kind", "file"),
            name = o.optString("name", "file"), size = o.optLong("size", 0L),
            mime = o.optString("mime", ""),
            fileNames = (0 until names.length()).map { names.getString(it) },
            fileSizes = (0 until sizes.length()).map { sizes.getLong(it) },
            text = if (o.isNull("text")) null else o.optString("text"),
            ttl = o.optInt("ttl", 0), maxHits = o.optInt("maxHits", 0),
            bundle = o.optBoolean("bundle", false),
            status = runCatching { Status.valueOf(o.optString("status", "QUEUED")) }.getOrDefault(Status.QUEUED),
            attempts = o.optInt("attempts", 0),
            lastError = o.optString("lastError", ""),
            createdAt = o.optLong("createdAt", 0L)
        )
    }

    private fun queryMeta(resolver: ContentResolver, uri: Uri): Pair<String, Long> {
        var name = "file_${System.currentTimeMillis()}"
        var size = -1L
        resolver.query(uri, null, null, null, null)?.use { c ->
            if (c.moveToFirst()) {
                val nameIdx = c.getColumnIndex(android.provider.OpenableColumns.DISPLAY_NAME)
                if (nameIdx >= 0) c.getString(nameIdx)?.let { if (it.isNotBlank()) name = it }
                val sizeIdx = c.getColumnIndex(android.provider.OpenableColumns.SIZE)
                if (sizeIdx >= 0 && !c.isNull(sizeIdx)) size = c.getLong(sizeIdx)
            }
        }
        return name to size
    }

    private fun mimeOf(resolver: ContentResolver, uri: Uri, name: String): String {
        resolver.getType(uri)?.let { return it }
        val ext = name.substringAfterLast('.', "").lowercase()
        return MimeTypeMap.getSingleton().getMimeTypeFromExtension(ext) ?: "application/octet-stream"
    }

    private fun safeName(name: String): String {
        val base = name.replace('\\', '/').substringAfterLast('/').trim()
        val cleaned = base.map { if (it < ' ' || it in "/\\:*?\"<>|") '_' else it }.joinToString("")
        return cleaned.ifBlank { "file_${System.currentTimeMillis()}" }
    }

    private fun firstLine(text: String): String {
        val line = text.trim().lineSequence().firstOrNull { it.isNotBlank() } ?: "Note"
        return if (line.length > 60) line.take(57) + "..." else line
    }

}
