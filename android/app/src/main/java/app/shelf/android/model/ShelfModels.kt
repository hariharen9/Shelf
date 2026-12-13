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
    val subKind: String = "",
    val secret: Boolean = false,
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
    val version: Int = 0,
    val protected: Boolean = false,
    val sha256: String = ""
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
    val pinRequired: Boolean,
    val fingerprint: String = ""
)

data class PairedServer(
    val name: String,
    val url: String,
    val fingerprint: String = ""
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

data class DownloadProgress(
    val name: String,
    val bytesReceived: Long,
    val totalBytes: Long,
    val queuedCount: Int = 0
) {
    val knownTotal: Boolean
        get() = totalBytes > 0L

    val fraction: Float
        get() = if (totalBytes > 0L) (bytesReceived.toFloat() / totalBytes.toFloat()).coerceIn(0f, 1f) else 0f
}

data class SharePayload(
    val uris: List<Uri> = emptyList(),
    val text: String? = null,
    val title: String? = null  // fetched page title for a shared link (display only)
) {
    val isEmpty: Boolean get() = uris.isEmpty() && text.isNullOrBlank()
}

data class WifiInfo(val ssid: String, val pass: String, val auth: String)
data class VCardInfo(val fn: String, val tel: String, val email: String)

data class AuditEvent(
    val type: String,
    val time: String,
    val actor: String = "",
    val itemName: String = "",
    val size: Long = 0L,
    val count: Int = 0,
    val message: String = ""
)

fun effectiveSubKind(item: ShelfItem, body: String = item.text): String {
    if (item.subKind.isNotBlank()) return item.subKind
    val t = body.trim()
    if (t.startsWith("WIFI:", ignoreCase = true) && t.contains(";")) return "wifi"
    if (t.startsWith("BEGIN:VCARD", ignoreCase = true)) return "vcard"
    if (Regex("^https?://\\S+$", RegexOption.IGNORE_CASE).matches(t)) return "url"
    if (item.secret) return "secret"
    return ""
}

fun parseWifiPayload(text: String): WifiInfo? {
    val t = text.trim()
    if (!t.startsWith("WIFI:", ignoreCase = true)) return null
    var ssid = ""
    var pass = ""
    var auth = "WPA"
    for (part in t.substring(5).split(";")) {
        when {
            part.startsWith("S:") -> ssid = part.substring(2)
            part.startsWith("P:") -> pass = part.substring(2)
            part.startsWith("T:") -> auth = part.substring(2).ifBlank { "nopass" }
        }
    }
    return if (ssid.isNotBlank()) WifiInfo(ssid, pass, auth) else null
}

fun parseVCardPayload(text: String): VCardInfo? {
    val t = text.trim()
    if (!t.startsWith("BEGIN:VCARD", ignoreCase = true)) return null
    var fn = ""
    var tel = ""
    var email = ""
    for (line in t.lines()) {
        val u = line.uppercase()
        when {
            u.startsWith("FN:") -> fn = line.substring(3).trim()
            u.startsWith("TEL") && line.contains(":") && tel.isBlank() -> tel = line.substringAfter(":").trim()
            u.startsWith("EMAIL") && line.contains(":") && email.isBlank() -> email = line.substringAfter(":").trim()
        }
    }
    return VCardInfo(fn, tel, email)
}
