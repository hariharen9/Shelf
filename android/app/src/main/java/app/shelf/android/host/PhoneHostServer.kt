package app.shelf.android.host

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Color
import android.net.Uri
import android.os.Build
import android.provider.OpenableColumns
import com.google.zxing.BarcodeFormat
import com.google.zxing.qrcode.QRCodeWriter
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject
import java.io.BufferedInputStream
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.FileInputStream
import java.io.FileOutputStream
import java.io.InputStream
import java.io.OutputStream
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.Inet4Address
import java.net.InetAddress
import java.net.NetworkInterface
import java.net.ServerSocket
import java.net.Socket
import java.net.URLDecoder
import java.nio.charset.StandardCharsets
import java.security.SecureRandom
import java.util.Locale
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CopyOnWriteArrayList
import java.util.zip.ZipEntry
import java.util.zip.ZipOutputStream

data class HostedBundleFile(
    val id: String,
    val name: String,
    val size: Long,
    val img: Boolean,
    val uri: Uri? = null,
    val file: File? = null
)

data class HostedItem(
    val id: String,
    val kind: String, // "file" | "note" | "bundle"
    val subKind: String = "",
    val secret: Boolean = false,
    val name: String = "",
    val text: String = "",
    val size: Long = 0L,
    val time: Long = System.currentTimeMillis(),
    val expires: Long = 0L,
    val from: String = Build.MODEL ?: "Phone",
    val hits: Int = 0,
    val maxHits: Int = 0,
    val img: Boolean = false,
    val uri: Uri? = null,
    val file: File? = null,
    val files: List<HostedBundleFile> = emptyList()
)

data class PhoneHostState(
    val running: Boolean = false,
    val url: String = "",
    val port: Int = 7373,
    val pin: String = "",
    val guestUpload: Boolean = false,
    val guestDelete: Boolean = false,
    val items: List<HostedItem> = emptyList(),
    val lastPullMessage: String? = null,
    val error: String? = null
)

class PhoneHostServer(private val context: Context) {
    private data class ChunkSession(
        val id: String,
        val name: String,
        val size: Long,
        val ttl: Int,
        val maxHits: Int,
        val partFile: File
    )

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val rng = SecureRandom()
    private val items = CopyOnWriteArrayList<HostedItem>()
    private val sessions = CopyOnWriteArrayList<String>()
    private val chunkSessions = ConcurrentHashMap<String, ChunkSession>()
    private val events = MutableSharedFlow<Unit>(extraBufferCapacity = 32)

    private var serverSocket: ServerSocket? = null
    private var udpSocket: DatagramSocket? = null
    private var acceptJob: Job? = null
    private var udpJob: Job? = null

    private val _state = MutableStateFlow(PhoneHostState())
    val state: StateFlow<PhoneHostState> = _state.asStateFlow()

    @Volatile
    private var pinCode: String = ""

    @Volatile
    private var guestUploadEnabled: Boolean = false

    @Volatile
    private var guestDeleteEnabled: Boolean = false

    @Volatile
    private var hostUrl: String = ""

    @Volatile
    private var hostPort: Int = 7373

    fun start(
        pin: String = "",
        guestUpload: Boolean = false,
        guestDelete: Boolean = false
    ): Boolean {
        if (_state.value.running) return true
        pinCode = pin
        guestUploadEnabled = guestUpload
        guestDeleteEnabled = guestDelete

        val sock = try {
            ServerSocket(7373)
        } catch (_: Exception) {
            runCatching { ServerSocket(0) }.getOrNull()
        } ?: run {
            _state.value = _state.value.copy(error = "Could not open local server port")
            return false
        }

        serverSocket = sock
        hostPort = sock.localPort
        val ip = findLanIpv4() ?: "127.0.0.1"
        hostUrl = "http://$ip:$hostPort"
        publishState(running = true, error = null)

        acceptJob = scope.launch {
            while (isActive && !sock.isClosed) {
                val client = try {
                    sock.accept()
                } catch (_: Exception) {
                    break
                }
                launch { handleClient(client) }
            }
        }

        udpJob = scope.launch { runUdpDiscovery() }
        return true
    }

    fun stop() {
        runCatching { serverSocket?.close() }
        runCatching { udpSocket?.close() }
        acceptJob?.cancel()
        udpJob?.cancel()
        serverSocket = null
        udpSocket = null
        sessions.clear()
        _state.value = _state.value.copy(running = false, url = "", error = null)
        scope.cancel()
    }

    fun setPin(newPin: String) {
        pinCode = newPin.trim()
        sessions.clear()
        publishState()
        events.tryEmit(Unit)
    }

    fun generateRandomPin(): String {
        val code = (100000 + rng.nextInt(900000)).toString()
        setPin(code)
        return code
    }

    fun setGuestUpload(enabled: Boolean) {
        guestUploadEnabled = enabled
        publishState()
        events.tryEmit(Unit)
    }

    fun setGuestDelete(enabled: Boolean) {
        guestDeleteEnabled = enabled
        publishState()
        events.tryEmit(Unit)
    }

    fun addUris(uris: List<Uri>, ttlSec: Int = 0, maxHits: Int = 0, bundle: Boolean = false) {
        if (uris.isEmpty()) return
        val now = System.currentTimeMillis()
        val exp = if (ttlSec > 0) now + ttlSec * 1000L else 0L
        if (bundle && uris.size > 1) {
            val bFiles = uris.map { u ->
                val (name, size) = queryUriMeta(u)
                HostedBundleFile(
                    id = randomHex(5),
                    name = name,
                    size = size,
                    img = isImageName(name),
                    uri = u
                )
            }
            val total = bFiles.sumOf { it.size.coerceAtLeast(0L) }
            items.add(
                0,
                HostedItem(
                    id = randomHex(6),
                    kind = "bundle",
                    name = "Bundle (${bFiles.size} files)",
                    size = total,
                    time = now,
                    expires = exp,
                    maxHits = maxHits,
                    files = bFiles
                )
            )
        } else {
            uris.forEach { u ->
                val (name, size) = queryUriMeta(u)
                items.add(
                    0,
                    HostedItem(
                        id = randomHex(6),
                        kind = "file",
                        name = name,
                        size = size,
                        time = now,
                        expires = exp,
                        maxHits = maxHits,
                        img = isImageName(name),
                        uri = u
                    )
                )
            }
        }
        publishState()
        events.tryEmit(Unit)
    }

    fun addNote(
        text: String,
        subKind: String = "",
        secret: Boolean = false,
        ttlSec: Int = 0,
        maxHits: Int = 0
    ) {
        val trimmed = text.trim()
        if (trimmed.isEmpty()) return
        val now = System.currentTimeMillis()
        val exp = if (ttlSec > 0) now + ttlSec * 1000L else 0L
        val detectedSub = if (subKind.isNotBlank()) subKind
        else if (Regex("^https?://\\S+$", RegexOption.IGNORE_CASE).matches(trimmed)) "url"
        else if (secret) "secret"
        else ""
        items.add(
            0,
            HostedItem(
                id = randomHex(6),
                kind = "note",
                subKind = detectedSub,
                secret = secret || detectedSub == "secret",
                text = trimmed,
                time = now,
                expires = exp,
                maxHits = maxHits
            )
        )
        publishState()
        events.tryEmit(Unit)
    }

    fun removeItem(id: String) {
        val removed = items.firstOrNull { it.id == id }
        if (removed != null) {
            items.remove(removed)
            removed.file?.delete()
            removed.files.forEach { it.file?.delete() }
            publishState()
            events.tryEmit(Unit)
        }
    }

    fun clearAll() {
        items.forEach { it.file?.delete(); it.files.forEach { bf -> bf.file?.delete() } }
        items.clear()
        publishState()
        events.tryEmit(Unit)
    }

    private fun publishState(
        running: Boolean = _state.value.running,
        lastPull: String? = _state.value.lastPullMessage,
        error: String? = _state.value.error
    ) {
        sweepExpired()
        _state.value = PhoneHostState(
            running = running,
            url = if (running) hostUrl else "",
            port = hostPort,
            pin = pinCode,
            guestUpload = guestUploadEnabled,
            guestDelete = guestDeleteEnabled,
            items = items.toList(),
            lastPullMessage = lastPull,
            error = error
        )
    }

    private fun sweepExpired() {
        val now = System.currentTimeMillis()
        val expired = items.filter { it.expires > 0L && it.expires <= now }
        if (expired.isNotEmpty()) {
            expired.forEach { it.file?.delete() }
            items.removeAll(expired.toSet())
        }
    }

    private fun runUdpDiscovery() {
        val sock = runCatching { DatagramSocket(7374).apply { broadcast = true } }.getOrNull() ?: return
        udpSocket = sock
        val buf = ByteArray(1024)
        while (!sock.isClosed) {
            try {
                val pkt = DatagramPacket(buf, buf.size)
                sock.receive(pkt)
                val msg = String(pkt.data, pkt.offset, pkt.length, StandardCharsets.UTF_8).trim()
                if (msg == "SHELF_DISCOVER_V1") {
                    val reply = JSONObject()
                        .put("proto", "shelf-v1")
                        .put("name", Build.MODEL ?: "Phone")
                        .put("url", hostUrl)
                        .put("port", hostPort)
                        .put("pinRequired", pinCode.isNotEmpty())
                        .put("fingerprint", "")
                        .toString()
                        .toByteArray(StandardCharsets.UTF_8)
                    sock.send(DatagramPacket(reply, reply.size, pkt.address, pkt.port))
                }
            } catch (_: Exception) {
                if (sock.isClosed) break
            }
        }
    }

    private suspend fun handleClient(socket: Socket) {
        socket.use { s ->
            runCatching {
                s.soTimeout = 30_000
                val rawIn = BufferedInputStream(s.getInputStream())
                val out = s.getOutputStream()

                val reqLine = readAsciiLine(rawIn) ?: return
                val parts = reqLine.split(" ")
                if (parts.size < 2) return
                val method = parts[0].uppercase(Locale.US)
                val rawTarget = parts[1]
                val qIdx = rawTarget.indexOf('?')
                val path = if (qIdx >= 0) rawTarget.substring(0, qIdx) else rawTarget
                val query = if (qIdx >= 0) parseQuery(rawTarget.substring(qIdx + 1)) else emptyMap()

                val headers = mutableMapOf<String, String>()
                while (true) {
                    val line = readAsciiLine(rawIn) ?: break
                    if (line.isEmpty()) break
                    val colon = line.indexOf(':')
                    if (colon > 0) {
                        headers[line.substring(0, colon).trim().lowercase(Locale.US)] =
                            line.substring(colon + 1).trim()
                    }
                }

                if (path == "/login" && method == "POST") {
                    handleLogin(rawIn, headers, out)
                    return
                }

                val isPublic = path in setOf(
                    "/icon.png",
                    "/manifest.webmanifest",
                    "/sw.js",
                    "/fonts/geist-latin.woff2",
                    "/fonts/geist-mono-latin.woff2",
                    "/pwa/icon-192.png",
                    "/pwa/icon-512.png",
                    "/pwa/icon-maskable-512.png",
                    "/pwa/apple-touch-icon.png"
                )

                if (!isPublic && !isAuthed(headers)) {
                    if (path == "/") {
                        serveAsset(out, "login.html", "text/html; charset=utf-8", method == "HEAD")
                    } else {
                        sendText(out, 401, "Unauthorized", "PIN required")
                    }
                    return
                }

                when {
                    path == "/" -> serveAsset(out, "index.html", "text/html; charset=utf-8", method == "HEAD")
                    path == "/icon.png" -> serveAsset(out, "icon.png", "image/png", method == "HEAD")
                    path == "/manifest.webmanifest" -> serveAsset(out, "manifest.webmanifest", "application/manifest+json", method == "HEAD")
                    path == "/sw.js" -> serveAsset(out, "sw.js", "application/javascript; charset=utf-8", method == "HEAD")
                    path.startsWith("/pwa/") -> {
                        val name = path.removePrefix("/pwa/")
                        if (name in setOf("icon-192.png", "icon-512.png", "icon-maskable-512.png", "apple-touch-icon.png")) {
                            serveAsset(out, "pwa/$name", "image/png", method == "HEAD")
                        } else {
                            sendText(out, 404, "Not Found", "Not found")
                        }
                    }
                    path.startsWith("/fonts/") -> {
                        val name = path.removePrefix("/fonts/")
                        if (name in setOf("geist-latin.woff2", "geist-mono-latin.woff2")) {
                            serveAsset(out, "fonts/$name", "font/woff2", method == "HEAD")
                        } else {
                            sendText(out, 404, "Not Found", "Not found")
                        }
                    }
                    path == "/qr.png" -> sendPng(out, renderQrPng(hostUrl, 360))
                    path == "/api/state" && method == "GET" -> handleState(out)
                    path == "/api/events" && method == "GET" -> handleSse(s, out)
                    path == "/api/note" && method == "POST" -> handleAddNote(rawIn, headers, out)
                    path == "/api/upload" && method == "POST" -> handleUpload(rawIn, headers, query, out)
                    path == "/api/upload/init" && method == "POST" -> handleUploadInit(rawIn, headers, out)
                    path.startsWith("/api/upload/chunk/") && method == "PUT" -> {
                        val upId = path.removePrefix("/api/upload/chunk/")
                        handleUploadChunk(upId, rawIn, headers, query, out)
                    }
                    path.startsWith("/api/upload/finish/") && method == "POST" -> {
                        val upId = path.removePrefix("/api/upload/finish/")
                        handleUploadFinish(upId, out)
                    }
                    path == "/zip" && (method == "GET" || method == "HEAD") -> handleZip(query, out, method == "HEAD")
                    path.startsWith("/api/items/") && path.endsWith("/reveal") && method == "POST" -> {
                        val id = path.removePrefix("/api/items/").removeSuffix("/reveal")
                        handleReveal(id, out)
                    }
                    path.startsWith("/api/items/") && path.endsWith("/qr.png") && method == "GET" -> {
                        val id = path.removePrefix("/api/items/").removeSuffix("/qr.png")
                        val it = items.firstOrNull { it.id == id }
                        if (it == null) sendText(out, 404, "Not Found", "Not found")
                        else sendPng(out, renderQrPng(if (it.kind == "note") it.text else "$hostUrl/dl/${it.id}?dl=1", 320))
                    }
                    path.startsWith("/api/items/") && method == "DELETE" -> {
                        if (!guestDeleteEnabled) {
                            sendText(out, 403, "Forbidden", "only the host can remove items")
                        } else {
                            val id = path.removePrefix("/api/items/")
                            removeItem(id)
                            sendNoContent(out)
                        }
                    }
                    path.startsWith("/dl/") && (method == "GET" || method == "HEAD") -> {
                        val id = path.removePrefix("/dl/")
                        handleDownload(id, query, headers, out, method == "HEAD")
                    }
                    else -> sendText(out, 404, "Not Found", "Not found")
                }
            }
        }
    }

    private fun isAuthed(headers: Map<String, String>): Boolean {
        if (pinCode.isEmpty()) return true
        val cookieHeader = headers["cookie"] ?: return false
        val token = cookieHeader.split(';')
            .map { it.trim() }
            .firstOrNull { it.startsWith("shelf=") }
            ?.removePrefix("shelf=")
            ?: return false
        return token in sessions
    }

    private fun handleLogin(rawIn: InputStream, headers: Map<String, String>, out: OutputStream) {
        val len = headers["content-length"]?.toIntOrNull()?.coerceIn(0, 1024) ?: 0
        val body = readExact(rawIn, len)
        val entered = runCatching { JSONObject(String(body, StandardCharsets.UTF_8)).optString("pin", "") }.getOrDefault("")
        if (entered != pinCode) {
            sendText(out, 403, "Forbidden", "wrong PIN")
            return
        }
        val tok = randomHex(16)
        sessions.add(tok)
        val hdr = "HTTP/1.1 204 No Content\r\n" +
            "Set-Cookie: shelf=$tok; Path=/; HttpOnly; SameSite=Lax; Max-Age=604800\r\n" +
            "Connection: close\r\n\r\n"
        out.write(hdr.toByteArray(StandardCharsets.US_ASCII))
        out.flush()
    }

    private fun handleState(out: OutputStream) {
        sweepExpired()
        val me = JSONObject()
            .put("host", false)
            .put("guestUpload", guestUploadEnabled)
            .put("guestDelete", guestDeleteEnabled)
            .put("url", hostUrl)

        val arr = JSONArray()
        var used = 0L
        items.forEach { it ->
            used += it.size.coerceAtLeast(0L)
            val o = JSONObject()
                .put("id", it.id)
                .put("kind", it.kind)
                .put("subKind", it.subKind)
                .put("secret", it.secret)
                .put("name", it.name)
                .put("text", if (it.kind == "note" && it.maxHits > 0) "" else it.text)
                .put("size", it.size)
                .put("time", it.time)
                .put("expires", it.expires)
                .put("from", it.from)
                .put("hits", it.hits)
                .put("maxHits", it.maxHits)
                .put("img", it.img)
            if (it.files.isNotEmpty()) {
                val fa = JSONArray()
                it.files.forEach { bf ->
                    fa.put(
                        JSONObject()
                            .put("id", bf.id)
                            .put("name", bf.name)
                            .put("size", bf.size)
                            .put("img", bf.img)
                    )
                }
                o.put("files", fa)
            }
            arr.put(o)
        }

        val root = JSONObject()
            .put("me", me)
            .put("items", arr)
            .put("watchFolders", JSONArray())
            .put("peers", JSONArray())
            .put("devices", JSONArray())
            .put("now", System.currentTimeMillis())
            .put(
                "storage",
                JSONObject()
                    .put("used", used)
                    .put("tmp", 0L)
                    .put("maxStorage", 0L)
                    .put("maxFileSize", 0L)
                    .put("evictOldest", false)
            )
        sendJson(out, root.toString())
    }

    private suspend fun handleSse(socket: Socket, out: OutputStream) {
        socket.soTimeout = 0
        val hdr = "HTTP/1.1 200 OK\r\n" +
            "Content-Type: text/event-stream\r\n" +
            "Cache-Control: no-cache\r\n" +
            "Connection: keep-alive\r\n\r\n"
        out.write(hdr.toByteArray(StandardCharsets.US_ASCII))
        out.flush()
        events.collect {
            out.write("data: u\n\n".toByteArray(StandardCharsets.US_ASCII))
            out.flush()
        }
    }

    private fun handleAddNote(rawIn: InputStream, headers: Map<String, String>, out: OutputStream) {
        if (!guestUploadEnabled) {
            sendText(out, 403, "Forbidden", "adding is turned off by the host")
            return
        }
        val len = headers["content-length"]?.toIntOrNull()?.coerceIn(0, 512 * 1024) ?: 0
        val body = String(readExact(rawIn, len), StandardCharsets.UTF_8)
        val obj = runCatching { JSONObject(body) }.getOrNull()
        val text = obj?.optString("text", "")?.trim().orEmpty()
        if (text.isEmpty()) {
            sendText(out, 400, "Bad Request", "empty note")
            return
        }
        addNote(
            text = text,
            subKind = obj?.optString("subKind", "").orEmpty(),
            secret = obj?.optBoolean("secret", false) ?: false,
            ttlSec = obj?.optInt("ttl", 0) ?: 0,
            maxHits = obj?.optInt("maxHits", 0) ?: 0
        )
        sendNoContent(out)
    }

    private fun handleUpload(
        rawIn: InputStream,
        headers: Map<String, String>,
        query: Map<String, String>,
        out: OutputStream
    ) {
        if (!guestUploadEnabled) {
            sendText(out, 403, "Forbidden", "adding is turned off by the host")
            return
        }
        val ct = headers["content-type"].orEmpty()
        val boundary = ct.split(';').map { it.trim() }
            .firstOrNull { it.startsWith("boundary=") }
            ?.removePrefix("boundary=")
            ?.trim('"')
            ?: run {
                sendText(out, 400, "Bad Request", "missing multipart boundary")
                return
            }
        val contentLen = headers["content-length"]?.toLongOrNull() ?: -1L
        if (contentLen <= 0L) {
            sendText(out, 411, "Length Required", "Content-Length required")
            return
        }

        val uploadDir = File(context.cacheDir, "host_uploads").apply { mkdirs() }
        val savedFiles = saveMultipartFiles(rawIn, contentLen, boundary, uploadDir)
        if (savedFiles.isEmpty()) {
            sendText(out, 400, "Bad Request", "no file uploaded")
            return
        }

        val ttlSec = query["ttl"]?.toIntOrNull() ?: 0
        val maxHits = query["maxHits"]?.toIntOrNull() ?: 0
        val now = System.currentTimeMillis()
        val exp = if (ttlSec > 0) now + ttlSec * 1000L else 0L

        if (savedFiles.size > 1 || query["bundle"] == "1") {
            val bFiles = savedFiles.map { (name, f) ->
                HostedBundleFile(randomHex(5), name, f.length(), isImageName(name), file = f)
            }
            items.add(
                0,
                HostedItem(
                    id = randomHex(6),
                    kind = "bundle",
                    name = query["name"]?.takeIf { it.isNotBlank() } ?: "Upload (${bFiles.size} files)",
                    size = bFiles.sumOf { it.size },
                    time = now,
                    expires = exp,
                    from = "Guest",
                    maxHits = maxHits,
                    files = bFiles
                )
            )
        } else {
            val (name, f) = savedFiles.first()
            items.add(
                0,
                HostedItem(
                    id = randomHex(6),
                    kind = "file",
                    name = name,
                    size = f.length(),
                    time = now,
                    expires = exp,
                    from = "Guest",
                    maxHits = maxHits,
                    img = isImageName(name),
                    file = f
                )
            )
        }
        publishState(lastPull = "Guest uploaded ${savedFiles.first().first}")
        events.tryEmit(Unit)
        sendNoContent(out)
    }

    private fun handleUploadInit(rawIn: InputStream, headers: Map<String, String>, out: OutputStream) {
        if (!guestUploadEnabled) {
            sendText(out, 403, "Forbidden", "adding is turned off by the host")
            return
        }
        val len = headers["content-length"]?.toIntOrNull()?.coerceIn(0, 64 * 1024) ?: 0
        val obj = runCatching { JSONObject(String(readExact(rawIn, len), StandardCharsets.UTF_8)) }.getOrNull()
        val name = File(obj?.optString("name", "upload")?.ifBlank { "upload" } ?: "upload").name
        val size = obj?.optLong("size", 0L) ?: 0L
        val ttl = obj?.optInt("ttl", 0) ?: 0
        val maxHits = obj?.optInt("maxHits", 0) ?: 0
        val reqId = obj?.optString("uploadId", "")?.trim().orEmpty()

        val existing = if (reqId.isNotEmpty()) chunkSessions[reqId] else null
        val sess = if (existing != null && existing.name == name && existing.size == size) {
            existing
        } else {
            val id = randomHex(8)
            val dir = File(context.cacheDir, "host_uploads").apply { mkdirs() }
            val part = File(dir, "$id.part")
            ChunkSession(id, name, size, ttl, maxHits, part).also { chunkSessions[id] = it }
        }
        val offset = if (sess.partFile.exists()) sess.partFile.length() else 0L
        sendJson(
            out,
            JSONObject()
                .put("uploadId", sess.id)
                .put("offset", offset)
                .put("chunkSize", 4 * 1024 * 1024)
                .toString()
        )
    }

    private fun handleUploadChunk(
        upId: String,
        rawIn: InputStream,
        headers: Map<String, String>,
        query: Map<String, String>,
        out: OutputStream
    ) {
        if (!guestUploadEnabled) {
            sendText(out, 403, "Forbidden", "adding is turned off by the host")
            return
        }
        val sess = chunkSessions[upId] ?: run {
            sendText(out, 404, "Not Found", "upload session not found")
            return
        }
        val reqOffset = query["offset"]?.toLongOrNull() ?: 0L
        val curLen = if (sess.partFile.exists()) sess.partFile.length() else 0L
        if (reqOffset != curLen) {
            val bytes = JSONObject().put("offset", curLen).toString().toByteArray(StandardCharsets.UTF_8)
            val hdr = "HTTP/1.1 409 Conflict\r\nContent-Type: application/json\r\nContent-Length: ${bytes.size}\r\nConnection: close\r\n\r\n"
            out.write(hdr.toByteArray(StandardCharsets.US_ASCII))
            out.write(bytes)
            out.flush()
            return
        }
        val cl = headers["content-length"]?.toLongOrNull() ?: 0L
        if (cl > 0L) {
            FileOutputStream(sess.partFile, true).use { fos ->
                val buf = ByteArray(64 * 1024)
                var rem = cl
                while (rem > 0L) {
                    val n = rawIn.read(buf, 0, minOf(buf.size.toLong(), rem).toInt())
                    if (n < 0) break
                    fos.write(buf, 0, n)
                    rem -= n
                }
            }
        }
        sendJson(out, JSONObject().put("offset", sess.partFile.length()).toString())
    }

    private fun handleUploadFinish(upId: String, out: OutputStream) {
        val sess = chunkSessions.remove(upId) ?: run {
            sendText(out, 404, "Not Found", "upload session not found")
            return
        }
        val finalFile = File(sess.partFile.parentFile, "${randomHex(4)}-${sess.name}")
        if (!sess.partFile.renameTo(finalFile)) {
            sess.partFile.copyTo(finalFile, overwrite = true)
            sess.partFile.delete()
        }
        val now = System.currentTimeMillis()
        val exp = if (sess.ttl > 0) now + sess.ttl * 1000L else 0L
        items.add(
            0,
            HostedItem(
                id = randomHex(6),
                kind = "file",
                name = sess.name,
                size = finalFile.length(),
                time = now,
                expires = exp,
                from = "Guest",
                maxHits = sess.maxHits,
                img = isImageName(sess.name),
                file = finalFile
            )
        )
        publishState(lastPull = "Guest uploaded ${sess.name}")
        events.tryEmit(Unit)
        sendNoContent(out)
    }

    private fun handleReveal(id: String, out: OutputStream) {
        val idx = items.indexOfFirst { it.id == id }
        if (idx < 0) {
            sendText(out, 404, "Not Found", "Not found")
            return
        }
        val it = items[idx]
        val nextHits = it.hits + 1
        val burned = it.maxHits > 0 && nextHits >= it.maxHits
        if (burned) {
            items.remove(it)
        } else {
            items[idx] = it.copy(hits = nextHits)
        }
        publishState(lastPull = "Revealed ${it.name.ifBlank { "note" }}")
        events.tryEmit(Unit)
        sendJson(out, JSONObject().put("text", it.text).put("burned", burned).toString())
    }

    private fun handleDownload(
        id: String,
        query: Map<String, String>,
        headers: Map<String, String>,
        out: OutputStream,
        headOnly: Boolean
    ) {
        val it = items.firstOrNull { it.id == id } ?: run {
            sendText(out, 404, "Not Found", "Not found")
            return
        }
        if (it.kind == "bundle") {
            val fid = query["file"]
            if (!fid.isNullOrBlank()) {
                val bf = it.files.firstOrNull { f -> f.id == fid } ?: run {
                    sendText(out, 404, "Not Found", "Not found")
                    return
                }
                val counted = streamContent(bf.uri, bf.file, bf.name, bf.size, query, headers, out, headOnly)
                if (counted) recordPullHit(it, bf.name)
                return
            }
            streamBundleZip(it, out, headOnly)
            return
        }
        val counted = streamContent(it.uri, it.file, it.name, it.size, query, headers, out, headOnly)
        if (counted) recordPullHit(it, it.name)
    }

    private fun streamContent(
        uri: Uri?,
        file: File?,
        name: String,
        knownSize: Long,
        query: Map<String, String>,
        headers: Map<String, String>,
        out: OutputStream,
        headOnly: Boolean
    ): Boolean {
        val total = when {
            file != null && file.exists() -> file.length()
            uri != null -> queryUriSize(uri).takeIf { it > 0L } ?: knownSize
            else -> knownSize
        }
        val inline = query["inline"] == "1"
        val explicit = query["dl"] == "1"
        val rangeHdr = headers["range"]
        val counts = !headOnly && (explicit || (rangeHdr == null && !inline))

        val mime = if (inline) guessInlineMime(name) else "application/octet-stream"
        val disp = if (inline) "inline" else "attachment"
        val safeName = name.replace("\"", "_")

        var start = 0L
        var end = if (total > 0L) total - 1 else -1L
        var isPartial = false
        if (rangeHdr != null && rangeHdr.startsWith("bytes=") && total > 0L) {
            val spec = rangeHdr.removePrefix("bytes=").substringBefore(',').trim()
            val dash = spec.indexOf('-')
            if (dash >= 0) {
                val sPart = spec.substring(0, dash).trim()
                val ePart = spec.substring(dash + 1).trim()
                start = sPart.toLongOrNull() ?: 0L
                end = (ePart.toLongOrNull() ?: (total - 1)).coerceAtMost(total - 1)
                if (start > end || start >= total) {
                    val hdr = "HTTP/1.1 416 Range Not Satisfiable\r\nContent-Range: bytes */$total\r\nConnection: close\r\n\r\n"
                    out.write(hdr.toByteArray(StandardCharsets.US_ASCII))
                    out.flush()
                    return false
                }
                isPartial = true
            }
        }

        val contentLen = if (total > 0L) (end - start + 1) else -1L
        val sb = StringBuilder()
        sb.append(if (isPartial) "HTTP/1.1 206 Partial Content\r\n" else "HTTP/1.1 200 OK\r\n")
        sb.append("Content-Type: ").append(mime).append("\r\n")
        sb.append("Content-Disposition: ").append(disp).append("; filename=\"").append(safeName).append("\"\r\n")
        sb.append("Accept-Ranges: bytes\r\n")
        if (contentLen >= 0L) sb.append("Content-Length: ").append(contentLen).append("\r\n")
        if (isPartial) sb.append("Content-Range: bytes ").append(start).append('-').append(end).append('/').append(total).append("\r\n")
        sb.append("Connection: close\r\n\r\n")
        out.write(sb.toString().toByteArray(StandardCharsets.US_ASCII))
        out.flush()

        if (headOnly) return false

        val ins: InputStream = when {
            file != null -> FileInputStream(file)
            uri != null -> context.contentResolver.openInputStream(uri) ?: return false
            else -> return false
        }
        ins.use { stream ->
            if (start > 0L) skipFully(stream, start)
            val buf = ByteArray(64 * 1024)
            var remaining = contentLen
            while (remaining != 0L) {
                val toRead = if (remaining > 0L) minOf(buf.size.toLong(), remaining).toInt() else buf.size
                val n = stream.read(buf, 0, toRead)
                if (n < 0) break
                out.write(buf, 0, n)
                if (remaining > 0L) remaining -= n
            }
            out.flush()
        }
        return counts
    }

    private fun streamBundleZip(it: HostedItem, out: OutputStream, headOnly: Boolean) {
        val zipName = (it.name.ifBlank { "bundle" }).replace("\"", "_") + ".zip"
        val hdr = "HTTP/1.1 200 OK\r\n" +
            "Content-Type: application/zip\r\n" +
            "Content-Disposition: attachment; filename=\"$zipName\"\r\n" +
            "Connection: close\r\n\r\n"
        out.write(hdr.toByteArray(StandardCharsets.US_ASCII))
        out.flush()
        if (headOnly) return

        ZipOutputStream(out).use { zos ->
            val seen = mutableMapOf<String, Int>()
            it.files.forEach { bf ->
                val entryName = uniqueZipName(bf.name, seen)
                val ins = when {
                    bf.file != null -> FileInputStream(bf.file)
                    bf.uri != null -> context.contentResolver.openInputStream(bf.uri)
                    else -> null
                } ?: return@forEach
                ins.use { s ->
                    zos.putNextEntry(ZipEntry(entryName))
                    s.copyTo(zos, 64 * 1024)
                    zos.closeEntry()
                }
            }
        }
        recordPullHit(it, zipName)
    }

    private fun handleZip(query: Map<String, String>, out: OutputStream, headOnly: Boolean) {
        val filter = query["ids"]?.split(',')?.map { it.trim() }?.filter { it.isNotEmpty() }?.toSet()
        val zipName = if (filter != null) "shelf-selected.zip" else "shelf.zip"
        val hdr = "HTTP/1.1 200 OK\r\n" +
            "Content-Type: application/zip\r\n" +
            "Content-Disposition: attachment; filename=\"$zipName\"\r\n" +
            "Connection: close\r\n\r\n"
        out.write(hdr.toByteArray(StandardCharsets.US_ASCII))
        out.flush()
        if (headOnly) return

        ZipOutputStream(out).use { zos ->
            val seen = mutableMapOf<String, Int>()
            items.forEach { it ->
                if (filter != null && it.id !in filter) return@forEach
                when (it.kind) {
                    "file" -> {
                        val ins = when {
                            it.file != null -> FileInputStream(it.file)
                            it.uri != null -> context.contentResolver.openInputStream(it.uri)
                            else -> null
                        } ?: return@forEach
                        ins.use { s ->
                            zos.putNextEntry(ZipEntry(uniqueZipName(it.name, seen)))
                            s.copyTo(zos, 64 * 1024)
                            zos.closeEntry()
                        }
                    }
                    "note" -> {
                        val name = uniqueZipName("note-${it.id}.txt", seen)
                        zos.putNextEntry(ZipEntry(name))
                        zos.write(it.text.toByteArray(StandardCharsets.UTF_8))
                        zos.closeEntry()
                    }
                }
            }
        }
    }

    private fun recordPullHit(item: HostedItem, label: String) {
        val idx = items.indexOfFirst { it.id == item.id }
        if (idx < 0) return
        val cur = items[idx]
        val nextHits = cur.hits + 1
        val burned = cur.maxHits > 0 && nextHits >= cur.maxHits
        if (burned) {
            items.remove(cur)
            cur.file?.delete()
            cur.files.forEach { it.file?.delete() }
            publishState(lastPull = "Burned after pull: $label")
        } else {
            items[idx] = cur.copy(hits = nextHits)
            publishState(lastPull = "Pulled: $label")
        }
        events.tryEmit(Unit)
    }

    private fun queryUriMeta(uri: Uri): Pair<String, Long> {
        var name = "file"
        var size = -1L
        runCatching {
            context.contentResolver.query(uri, arrayOf(OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE), null, null, null)?.use { c ->
                if (c.moveToFirst()) {
                    val ni = c.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                    val si = c.getColumnIndex(OpenableColumns.SIZE)
                    if (ni >= 0 && !c.isNull(ni)) name = c.getString(ni)
                    if (si >= 0 && !c.isNull(si)) size = c.getLong(si)
                }
            }
        }
        if (size <= 0L) size = queryUriSize(uri)
        return name to size.coerceAtLeast(0L)
    }

    private fun queryUriSize(uri: Uri): Long {
        return runCatching {
            context.contentResolver.openAssetFileDescriptor(uri, "r")?.use { it.length } ?: -1L
        }.getOrDefault(-1L)
    }

    private fun serveAsset(out: OutputStream, assetPath: String, contentType: String, headOnly: Boolean) {
        val bytes = runCatching { context.assets.open(assetPath).use { it.readBytes() } }.getOrNull()
        if (bytes == null) {
            sendText(out, 404, "Not Found", "Asset not found")
            return
        }
        val hdr = "HTTP/1.1 200 OK\r\n" +
            "Content-Type: $contentType\r\n" +
            "Content-Length: ${bytes.size}\r\n" +
            "Connection: close\r\n\r\n"
        out.write(hdr.toByteArray(StandardCharsets.US_ASCII))
        if (!headOnly) out.write(bytes)
        out.flush()
    }

    private fun sendJson(out: OutputStream, json: String) {
        val bytes = json.toByteArray(StandardCharsets.UTF_8)
        val hdr = "HTTP/1.1 200 OK\r\n" +
            "Content-Type: application/json\r\n" +
            "Cache-Control: no-store\r\n" +
            "Content-Length: ${bytes.size}\r\n" +
            "Connection: close\r\n\r\n"
        out.write(hdr.toByteArray(StandardCharsets.US_ASCII))
        out.write(bytes)
        out.flush()
    }

    private fun sendPng(out: OutputStream, bytes: ByteArray) {
        val hdr = "HTTP/1.1 200 OK\r\n" +
            "Content-Type: image/png\r\n" +
            "Content-Length: ${bytes.size}\r\n" +
            "Connection: close\r\n\r\n"
        out.write(hdr.toByteArray(StandardCharsets.US_ASCII))
        out.write(bytes)
        out.flush()
    }

    private fun sendText(out: OutputStream, code: Int, reason: String, body: String) {
        val bytes = body.toByteArray(StandardCharsets.UTF_8)
        val hdr = "HTTP/1.1 $code $reason\r\n" +
            "Content-Type: text/plain; charset=utf-8\r\n" +
            "Content-Length: ${bytes.size}\r\n" +
            "Connection: close\r\n\r\n"
        out.write(hdr.toByteArray(StandardCharsets.US_ASCII))
        out.write(bytes)
        out.flush()
    }

    private fun sendNoContent(out: OutputStream) {
        out.write("HTTP/1.1 204 No Content\r\nConnection: close\r\n\r\n".toByteArray(StandardCharsets.US_ASCII))
        out.flush()
    }

    private fun saveMultipartFiles(
        rawIn: InputStream,
        totalLen: Long,
        boundary: String,
        uploadDir: File
    ): List<Pair<String, File>> {
        val bytes = readExact(rawIn, totalLen.coerceAtMost(64L * 1024 * 1024).toInt())
        val delim = "--$boundary".toByteArray(StandardCharsets.US_ASCII)
        val out = mutableListOf<Pair<String, File>>()
        var pos = indexOfBytes(bytes, delim, 0)
        while (pos >= 0) {
            val headerStart = pos + delim.size
            if (headerStart + 2 <= bytes.size && bytes[headerStart] == '-'.code.toByte() && bytes[headerStart + 1] == '-'.code.toByte()) break
            val hEnd = indexOfBytes(bytes, "\r\n\r\n".toByteArray(StandardCharsets.US_ASCII), headerStart)
            if (hEnd < 0) break
            val hdrText = String(bytes, headerStart, hEnd - headerStart, StandardCharsets.UTF_8)
            val dataStart = hEnd + 4
            val nextBoundary = indexOfBytes(bytes, delim, dataStart)
            if (nextBoundary < 0) break
            val dataEnd = (nextBoundary - 2).coerceAtLeast(dataStart)
            val fnMatch = Regex("""filename="([^"]+)"""").find(hdrText)
            if (fnMatch != null) {
                val fn = File(fnMatch.groupValues[1]).name.ifBlank { "upload" }
                val dest = File(uploadDir, "${randomHex(4)}-$fn")
                FileOutputStream(dest).use { it.write(bytes, dataStart, dataEnd - dataStart) }
                out.add(fn to dest)
            }
            pos = nextBoundary
        }
        return out
    }

    private fun indexOfBytes(haystack: ByteArray, needle: ByteArray, from: Int): Int {
        outer@ for (i in from..(haystack.size - needle.size)) {
            for (j in needle.indices) {
                if (haystack[i + j] != needle[j]) continue@outer
            }
            return i
        }
        return -1
    }

    private fun renderQrPng(text: String, size: Int): ByteArray {
        val matrix = QRCodeWriter().encode(text, BarcodeFormat.QR_CODE, size, size)
        val bmp = Bitmap.createBitmap(size, size, Bitmap.Config.RGB_565)
        for (x in 0 until size) {
            for (y in 0 until size) {
                bmp.setPixel(x, y, if (matrix.get(x, y)) Color.BLACK else Color.WHITE)
            }
        }
        return ByteArrayOutputStream().use {
            bmp.compress(Bitmap.CompressFormat.PNG, 100, it)
            it.toByteArray()
        }
    }

    private fun findLanIpv4(): String? {
        return runCatching {
            val ifaces = NetworkInterface.getNetworkInterfaces()?.toList().orEmpty()
            for (ni in ifaces) {
                if (!ni.isUp || ni.isLoopback) continue
                for (addr in ni.inetAddresses) {
                    if (addr is Inet4Address && !addr.isLoopbackAddress && addr.isSiteLocalAddress) {
                        return addr.hostAddress
                    }
                }
            }
            null
        }.getOrNull()
    }

    private fun randomHex(bytes: Int): String {
        val b = ByteArray(bytes)
        rng.nextBytes(b)
        return b.joinToString("") { "%02x".format(it) }
    }

    private fun uniqueZipName(name: String, seen: MutableMap<String, Int>): String {
        val clean = name.ifBlank { "file" }
        val k = seen[clean] ?: 0
        seen[clean] = k + 1
        if (k == 0) return clean
        val dot = clean.lastIndexOf('.')
        return if (dot > 0) "${clean.substring(0, dot)} ($k)${clean.substring(dot)}" else "$clean ($k)"
    }

    private fun isImageName(name: String): Boolean {
        val ext = name.substringAfterLast('.', "").lowercase(Locale.US)
        return ext in setOf("png", "jpg", "jpeg", "gif", "webp", "bmp")
    }

    private fun guessInlineMime(name: String): String {
        return when (name.substringAfterLast('.', "").lowercase(Locale.US)) {
            "png" -> "image/png"
            "jpg", "jpeg" -> "image/jpeg"
            "gif" -> "image/gif"
            "webp" -> "image/webp"
            "mp4", "m4v" -> "video/mp4"
            "webm" -> "video/webm"
            "mkv" -> "video/x-matroska"
            "mov" -> "video/quicktime"
            "mp3" -> "audio/mpeg"
            "m4a" -> "audio/mp4"
            "wav" -> "audio/wav"
            "ogg" -> "audio/ogg"
            "pdf" -> "application/pdf"
            "txt", "md", "log", "json", "kt", "go", "js", "html", "css" -> "text/plain; charset=utf-8"
            else -> "application/octet-stream"
        }
    }

    private fun readAsciiLine(ins: InputStream): String? {
        val baos = ByteArrayOutputStream()
        var prev = -1
        while (true) {
            val b = ins.read()
            if (b < 0) return if (baos.size() == 0) null else String(baos.toByteArray(), StandardCharsets.US_ASCII)
            if (b == '\n'.code) {
                val arr = baos.toByteArray()
                val len = if (prev == '\r'.code && arr.isNotEmpty()) arr.size - 1 else arr.size
                return String(arr, 0, len, StandardCharsets.US_ASCII)
            }
            baos.write(b)
            prev = b
        }
    }

    private fun readExact(ins: InputStream, len: Int): ByteArray {
        val buf = ByteArray(len)
        var off = 0
        while (off < len) {
            val n = ins.read(buf, off, len - off)
            if (n <= 0) break
            off += n
        }
        return if (off == len) buf else buf.copyOf(off)
    }

    private fun skipFully(ins: InputStream, target: Long) {
        var rem = target
        while (rem > 0L) {
            val skipped = ins.skip(rem)
            if (skipped > 0L) rem -= skipped
            else if (ins.read() < 0) break
            else rem--
        }
    }

    private fun parseQuery(q: String): Map<String, String> {
        if (q.isEmpty()) return emptyMap()
        return q.split('&').mapNotNull { part ->
            val eq = part.indexOf('=')
            if (eq < 0) null
            else URLDecoder.decode(part.substring(0, eq), "UTF-8") to
                URLDecoder.decode(part.substring(eq + 1), "UTF-8")
        }.toMap()
    }
}
