package app.shelf.android.model

import android.net.Uri

data class BundleFile(
    val id: String,
    val name: String,
    val size: Long,
    val img: Boolean = false
)

data class ShelfItem(
    val id: String,
    val kind: String, // "file" | "note" | "bundle"
    val name: String = "",
    val text: String = "",
    val size: Long = 0L,
    val time: Long = 0L,
    val expires: Long = 0L,
    val from: String = "",
    val hits: Int = 0,
    val maxHits: Int = 0,
    val img: Boolean = false,
    val files: List<BundleFile> = emptyList(),
    val watching: Boolean = false,
    val version: Int = 0
)

data class ShelfMe(
    val host: Boolean = false,
    val guestUpload: Boolean = true,
    val guestDelete: Boolean = false,
    val url: String = ""
)

data class ShelfStorage(
    val used: Long = 0L,
    val maxStorage: Long = 0L,
    val maxFileSize: Long = 0L
)

data class WatchedFolder(
    val id: String,
    val name: String,
    val added: Long = 0L
)

data class ShelfState(
    val me: ShelfMe,
    val items: List<ShelfItem>,
    val watchFolders: List<WatchedFolder> = emptyList(),
    val now: Long,
    val storage: ShelfStorage
)

data class DiscoveredServer(
    val name: String,
    val url: String,
    val port: Int,
    val pinRequired: Boolean
)

data class PairedServer(
    val name: String,
    val url: String
)

enum class ItemFilter(val label: String) {
    ALL("All"),
    FILES("Files"),
    NOTES("Notes"),
    BUNDLES("Bundles")
}

data class UploadProgress(
    val totalFiles: Int,
    val currentIndex: Int,
    val currentName: String,
    val bytesSent: Long,
    val totalBytes: Long
) {
    val fraction: Float
        get() = if (totalBytes > 0) (bytesSent.toFloat() / totalBytes.toFloat()).coerceIn(0f, 1f) else 0f
}

data class SharePayload(
    val uris: List<Uri> = emptyList(),
    val text: String? = null
) {
    val isEmpty: Boolean get() = uris.isEmpty() && text.isNullOrBlank()
}
