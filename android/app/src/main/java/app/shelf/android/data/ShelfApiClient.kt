package app.shelf.android.data

import android.content.ContentResolver
import android.content.ContentValues
import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.MediaStore
import android.provider.OpenableColumns
import android.util.LruCache
import android.webkit.MimeTypeMap
import app.shelf.android.model.AuditEvent
import app.shelf.android.model.BundleFile
import app.shelf.android.model.ShelfItem
import app.shelf.android.model.ShelfMe
import app.shelf.android.model.ShelfState
import app.shelf.android.model.ShelfStorage
import app.shelf.android.model.WatchedFolder
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext
import okhttp3.Cookie
import okhttp3.CookieJar
import okhttp3.HttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.MediaType.Companion.toMediaTypeOrNull
import okhttp3.MultipartBody
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okio.BufferedSink
import org.json.JSONArray
import org.json.JSONObject
import java.io.BufferedReader
import java.io.Closeable
import java.io.File
import java.io.FileOutputStream
import java.io.InputStream
import java.io.InputStreamReader
import java.io.OutputStream
import java.net.URLEncoder
import java.security.KeyStore
import java.security.MessageDigest
import java.security.cert.CertificateException
import java.security.cert.X509Certificate
import java.util.concurrent.TimeUnit
import javax.net.ssl.HttpsURLConnection
import javax.net.ssl.SSLContext
import javax.net.ssl.TrustManagerFactory
import javax.net.ssl.X509TrustManager

class PinRequiredException : Exception("PIN required")
class ItemLockedException(val itemId: String) : Exception("Item is password protected")

/** Outcome of one chunk PUT, keeping expected offsets away from transport errors. */
private sealed interface ChunkOutcome {
    data class Accepted(val offset: Long) : ChunkOutcome
    data class Mismatch(val offset: Long) : ChunkOutcome
    object SessionGone : ChunkOutcome
}

class ShelfApiClient(private val prefs: PrefsStore) {

    internal val httpClient: OkHttpClient get() = http

    private val cookieJar = object : CookieJar {
        override fun saveFromResponse(url: HttpUrl, cookies: List<Cookie>) {
            for (c in cookies) {
                prefs.saveCookie(url.host, c.name, c.value)
            }
        }

        override fun loadForRequest(url: HttpUrl): List<Cookie> {
            return prefs.getCookiesForHost(url.host).mapNotNull { (k, v) ->
                if (v.isEmpty()) null
                else Cookie.Builder().domain(url.host).path("/").name(k).value(v).build()
            }
        }
    }

    private fun certSha256(cert: X509Certificate): String {
        val digest = MessageDigest.getInstance("SHA-256").digest(cert.encoded)
        return digest.joinToString("") { "%02x".format(it) }
    }

    private val pinnedTrustManager: X509TrustManager by lazy {
        val tmf = TrustManagerFactory.getInstance(TrustManagerFactory.getDefaultAlgorithm())
        tmf.init(null as KeyStore?)
        val systemTm = tmf.trustManagers.filterIsInstance<X509TrustManager>().first()
        object : X509TrustManager {
            override fun getAcceptedIssuers(): Array<X509Certificate> = systemTm.acceptedIssuers
            override fun checkClientTrusted(chain: Array<X509Certificate>, authType: String) =
                systemTm.checkClientTrusted(chain, authType)

            override fun checkServerTrusted(chain: Array<X509Certificate>, authType: String) {
                try {
                    systemTm.checkServerTrusted(chain, authType)
                } catch (e: CertificateException) {
                    val leaf = chain.firstOrNull() ?: throw e
                    val fp = certSha256(leaf)
                    val pairedFp = prefs.getPairedServer()?.fingerprint?.lowercase().orEmpty()
                    val allPinned = prefs.getAllPinnedFingerprints()
                    if (fp != pairedFp && fp !in allPinned) {
                        throw e
                    }
                }
            }
        }
    }

    private val pinnedSslSocketFactory by lazy {
        SSLContext.getInstance("TLS").apply {
            init(null, arrayOf(pinnedTrustManager), null)
        }.socketFactory
    }

    val http: OkHttpClient = OkHttpClient.Builder()
        .sslSocketFactory(pinnedSslSocketFactory, pinnedTrustManager)
        .hostnameVerifier { hostname, session ->
            if (HttpsURLConnection.getDefaultHostnameVerifier().verify(hostname, session)) {
                return@hostnameVerifier true
            }
            val leaf = session.peerCertificates.firstOrNull() as? X509Certificate ?: return@hostnameVerifier false
            val fp = certSha256(leaf)
            val hostFp = prefs.getPinnedFingerprint(hostname)
            val paired = prefs.getPairedServer()
            val pairedHost = paired?.let { runCatching { java.net.URI(it.url).host }.getOrNull() }
            (hostFp != null && fp == hostFp) || (paired != null && pairedHost == hostname && fp == paired.fingerprint.lowercase())
        }
        .cookieJar(cookieJar)
        .addInterceptor { chain ->
            val model = (Build.MODEL ?: "Android").replace(Regex("[^\\w .-]"), "").trim().ifEmpty { "Android" }
            val req = chain.request().newBuilder()
                .header("User-Agent", "Shelf-Android/$model")
                .build()
            chain.proceed(req)
        }
        .connectTimeout(3, TimeUnit.SECONDS)
        .readTimeout(60, TimeUnit.SECONDS)
        .writeTimeout(60, TimeUnit.SECONDS)
        .build()

    private val probeHttp: OkHttpClient = http.newBuilder()
        .connectTimeout(2500, TimeUnit.MILLISECONDS)
        .readTimeout(3000, TimeUnit.MILLISECONDS)
        .build()

    private val sseHttp: OkHttpClient = http.newBuilder()
        .readTimeout(0, TimeUnit.MILLISECONDS)
        .build()

    private val thumbCache = LruCache<String, Bitmap>(48)

    suspend fun fetchUrlBitmap(url: String): Bitmap? =
        withContext(Dispatchers.IO) {
            runCatching {
                val req = Request.Builder().url(url).build()
                http.newCall(req).execute().use { resp ->
                    if (!resp.isSuccessful) return@runCatching null
                    val bytes = resp.body?.bytes() ?: return@runCatching null
                    BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
                }
            }.getOrNull()
        }

    suspend fun fetchBitmap(baseUrl: String, itemId: String, version: Int = 0, maxDim: Int = 240): Bitmap? =
        withContext(Dispatchers.IO) {
            val cacheKey = "$itemId:$version:$maxDim"
            thumbCache.get(cacheKey)?.let { return@withContext it }
            runCatching {
                val req = Request.Builder()
                    .url("${baseUrl.trimEnd('/')}/dl/$itemId?inline=1")
                    .build()
                http.newCall(req).execute().use { resp ->
                    if (!resp.isSuccessful) return@runCatching null
                    val bytes = resp.body?.bytes() ?: return@runCatching null
                    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
                    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
                    var sample = 1
                    while (bounds.outWidth / sample > maxDim * 2 || bounds.outHeight / sample > maxDim * 2) {
                        sample *= 2
                    }
                    val opts = BitmapFactory.Options().apply { inSampleSize = sample }
                    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, opts)?.also { bmp ->
                        thumbCache.put(cacheKey, bmp)
                    }
                }
            }.getOrNull()
        }

    suspend fun fetchTextPreview(baseUrl: String, itemId: String): Result<String> =
        withContext(Dispatchers.IO) {
            runCatching {
                val req = Request.Builder()
                    .url("${baseUrl.trimEnd('/')}/dl/$itemId?inline=1")
                    .build()
                http.newCall(req).execute().use { resp ->
                    if (!resp.isSuccessful) error("Preview failed (${resp.code})")
                    val bytes = resp.body?.bytes() ?: ByteArray(0)
                    val maxLen = 128 * 1024
                    if (bytes.size > maxLen) {
                        String(bytes, 0, maxLen, Charsets.UTF_8) + "\n\n… (truncated)"
                    } else {
                        String(bytes, Charsets.UTF_8)
                    }
                }
            }
        }

    suspend fun fetchState(baseUrl: String, fastProbe: Boolean = false): Result<ShelfState> =
        withContext(Dispatchers.IO) {
            runCatching {
                val client = if (fastProbe) probeHttp else http
                val req = Request.Builder()
                    .url("${baseUrl.trimEnd('/')}/api/state")
                    .header("Accept", "application/json")
                    .build()
                client.newCall(req).execute().use { resp ->
                    if (resp.code == 401) throw PinRequiredException()
                    if (!resp.isSuccessful) error("HTTP ${resp.code}")
                    val body = resp.body?.string() ?: error("Empty response")
                    val st = parseState(body)
                    cacheState(baseUrl, body)
                    st
                }
            }
        }

    suspend fun login(baseUrl: String, pin: String): Result<Unit> = withContext(Dispatchers.IO) {
        runCatching {
            val payload = JSONObject().put("pin", pin).toString()
            val req = Request.Builder()
                .url("${baseUrl.trimEnd('/')}/login")
                .post(payload.toRequestBody("application/json".toMediaType()))
                .build()
            http.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) {
                    error(if (resp.code == 403) "Wrong PIN" else "Login failed (${resp.code})")
                }
            }
        }
    }

    suspend fun addNote(
        baseUrl: String,
        text: String,
        ttl: Int = 0,
        maxHits: Int = 0,
        subKind: String = "",
        secret: Boolean = false
    ): Result<Unit> =
        withContext(Dispatchers.IO) {
            runCatching {
                val payload = JSONObject()
                    .put("text", text)
                    .put("ttl", ttl)
                    .put("maxHits", maxHits)
                    .put("subKind", subKind)
                    .put("secret", secret)
                    .toString()
                val req = Request.Builder()
                    .url("${baseUrl.trimEnd('/')}/api/note")
                    .post(payload.toRequestBody("application/json".toMediaType()))
                    .build()
                http.newCall(req).execute().use { resp ->
                    if (resp.code == 401) throw PinRequiredException()
                    if (!resp.isSuccessful) error("Failed (${resp.code})")
                }
            }
        }

    suspend fun revealNote(baseUrl: String, id: String): Result<Pair<String, Boolean>> =
        withContext(Dispatchers.IO) {
            runCatching {
                val req = Request.Builder()
                    .url("${baseUrl.trimEnd('/')}/api/items/$id/reveal")
                    .post("".toRequestBody(null))
                    .build()
                http.newCall(req).execute().use { resp ->
                    if (resp.code == 401) throw PinRequiredException()
                    if (!resp.isSuccessful) error("Failed (${resp.code})")
                    val json = JSONObject(resp.body?.string() ?: "{}")
                    json.optString("text") to json.optBoolean("burned", false)
                }
            }
        }

    suspend fun deleteItem(baseUrl: String, id: String): Result<Unit> =
        withContext(Dispatchers.IO) {
            runCatching {
                val req = Request.Builder()
                    .url("${baseUrl.trimEnd('/')}/api/items/$id")
                    .delete()
                    .build()
                http.newCall(req).execute().use { resp ->
                    if (resp.code == 401) throw PinRequiredException()
                    if (!resp.isSuccessful) error("Delete failed (${resp.code})")
                }
            }
        }

    suspend fun uploadUri(
        baseUrl: String,
        resolver: ContentResolver,
        uri: Uri,
        ttl: Int = 0,
        maxHits: Int = 0,
        onProgress: (bytesSent: Long, totalBytes: Long, fileName: String) -> Unit
    ): Result<Unit> = withContext(Dispatchers.IO) {
        runCatching {
            val (name, size) = queryFileMeta(resolver, uri)
            val chunkThreshold = 8L * 1024L * 1024L
            if (size > chunkThreshold) {
                uploadChunked(baseUrl, resolver, uri, name, size, ttl, maxHits, onProgress)
            } else {
                uploadMultipart(baseUrl, resolver, uri, name, size, ttl, maxHits, onProgress)
            }
        }
    }

    suspend fun uploadBundleUris(
        baseUrl: String,
        resolver: ContentResolver,
        uris: List<Uri>,
        ttl: Int = 0,
        maxHits: Int = 0,
        onProgress: (bytesSent: Long, totalBytes: Long, fileName: String) -> Unit
    ): Result<Unit> = withContext(Dispatchers.IO) {
        runCatching {
            val metas = uris.map { it to queryFileMeta(resolver, it) }
            val totalAll = metas.sumOf { it.second.second.coerceAtLeast(0L) }
            var totalSent = 0L
            val mb = MultipartBody.Builder().setType(MultipartBody.FORM)
            for ((uri, meta) in metas) {
                val (name, size) = meta
                val mime = (resolver.getType(uri) ?: "application/octet-stream").toMediaTypeOrNull()
                mb.addFormDataPart("path", name)
                val fileBody = object : RequestBody() {
                    override fun contentType() = mime
                    override fun contentLength() = if (size > 0) size else -1L
                    override fun writeTo(sink: BufferedSink) {
                        resolver.openInputStream(uri)?.use { input ->
                            val buf = ByteArray(64 * 1024)
                            while (true) {
                                val read = input.read(buf)
                                if (read <= 0) break
                                sink.write(buf, 0, read)
                                totalSent += read
                                onProgress(totalSent, totalAll.coerceAtLeast(totalSent), name)
                            }
                        } ?: error("Cannot open file $name")
                    }
                }
                mb.addFormDataPart("files", name, fileBody)
            }
            val req = Request.Builder()
                .url("${baseUrl.trimEnd('/')}/api/upload?bundle=1&ttl=$ttl&maxHits=$maxHits")
                .post(mb.build())
                .build()
            http.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) throwHttpError(resp, "Bundle upload failed")
            }
        }
    }

    private fun uploadMultipart(
        baseUrl: String,
        resolver: ContentResolver,
        uri: Uri,
        name: String,
        size: Long,
        ttl: Int,
        maxHits: Int,
        onProgress: (Long, Long, String) -> Unit
    ) {
        val mime = (resolver.getType(uri) ?: "application/octet-stream").toMediaTypeOrNull()
        val fileBody = object : RequestBody() {
            override fun contentType() = mime
            override fun contentLength() = if (size > 0) size else -1L
            override fun writeTo(sink: BufferedSink) {
                resolver.openInputStream(uri)?.use { input ->
                    val buf = ByteArray(64 * 1024)
                    var sent = 0L
                    while (true) {
                        val read = input.read(buf)
                        if (read <= 0) break
                        sink.write(buf, 0, read)
                        sent += read
                        onProgress(sent, size.coerceAtLeast(sent), name)
                    }
                } ?: error("Cannot open file $name")
            }
        }
        val body = MultipartBody.Builder()
            .setType(MultipartBody.FORM)
            .addFormDataPart("files", name, fileBody)
            .build()

        val req = Request.Builder()
            .url("${baseUrl.trimEnd('/')}/api/upload?ttl=$ttl&maxHits=$maxHits")
            .post(body)
            .build()
        http.newCall(req).execute().use { resp ->
            if (!resp.isSuccessful) throwHttpError(resp, "Upload failed")
        }
    }

    /**
     * Uploads [uri] in chunks, resuming across flaky Wi-Fi.
     *
     * The server's offset is authoritative: a 409 rewinds or fast-forwards the
     * stream to it, and a 404 re-initialises a session the sweeper reclaimed. The
     * input stream is kept open and repositioned rather than reopened per chunk,
     * because seeking from zero for every chunk is O(n^2) on large files.
     */
    private fun uploadChunked(
        baseUrl: String,
        resolver: ContentResolver,
        uri: Uri,
        name: String,
        size: Long,
        ttl: Int,
        maxHits: Int,
        onProgress: (Long, Long, String) -> Unit
    ) {
        fun init(existingUploadId: String): Pair<String, Long> {
            val initJson = JSONObject()
                .put("uploadId", existingUploadId)
                .put("name", name)
                .put("size", size)
                .put("ttl", ttl)
                .put("maxHits", maxHits)
                .toString()
            val req = Request.Builder()
                .url("${baseUrl.trimEnd('/')}/api/upload/init")
                .post(initJson.toRequestBody("application/json".toMediaType()))
                .build()
            return http.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) throwHttpError(resp, "Upload init failed")
                val j = JSONObject(resp.body?.string() ?: "{}")
                j.getString("uploadId") to j.optLong("offset", 0L)
            }
        }

        fun sendChunk(uploadId: String, offset: Long, buf: ByteArray, filled: Int): ChunkOutcome {
            val body = buf.toRequestBody("application/octet-stream".toMediaType(), 0, filled)
            val req = Request.Builder()
                .url("${baseUrl.trimEnd('/')}/api/upload/chunk/$uploadId?offset=$offset")
                .put(body)
                .build()
            return http.newCall(req).execute().use { resp ->
                when {
                    resp.code == 401 -> throw PinRequiredException()
                    resp.code == 409 -> {
                        val j = JSONObject(resp.body?.string() ?: "{}")
                        ChunkOutcome.Mismatch(j.optLong("offset", offset))
                    }
                    resp.code == 404 -> ChunkOutcome.SessionGone
                    resp.isSuccessful -> {
                        val j = JSONObject(resp.body?.string() ?: "{}")
                        ChunkOutcome.Accepted(j.optLong("offset", offset + filled))
                    }
                    else -> error("Chunk failed (${resp.code})")
                }
            }
        }

        val started = init("")
        var uploadId = started.first
        var offset = started.second
        val chunkSize = 4 * 1024 * 1024
        val buf = ByteArray(chunkSize)
        var input = resolver.openInputStream(uri) ?: error("Cannot open file $name")
        var streamPos = 0L

        // Advances the stream by exactly what was consumed; skip() may under-deliver
        // and may return 0 even with data remaining, so a read is the fallback.
        fun skipFully(target: Long) {
            var remaining = target - streamPos
            while (remaining > 0) {
                val skipped = input.skip(remaining)
                val consumed = if (skipped > 0) skipped else {
                    if (input.read() < 0) break
                    1L
                }
                remaining -= consumed
                streamPos += consumed
            }
        }

        // Repositions to an absolute offset, reopening the stream only when the
        // server asks for bytes we have already passed (a lost-chunk 409).
        fun seekTo(target: Long) {
            if (target < streamPos) {
                runCatching { input.close() }
                input = resolver.openInputStream(uri) ?: error("Cannot reopen file $name")
                streamPos = 0L
            }
            skipFully(target)
        }

        try {
            var retries = 0
            while (offset < size) {
                seekTo(offset)
                var filled = 0
                while (filled < chunkSize) {
                    val n = input.read(buf, filled, chunkSize - filled)
                    if (n <= 0) break
                    filled += n
                }
                if (filled == 0) error("File ended early at $offset of $size bytes")
                streamPos += filled

                val outcome = try {
                    sendChunk(uploadId, offset, buf, filled)
                } catch (e: Exception) {
                    if (e is PinRequiredException) throw e
                    if (++retries > 5) throw e
                    Thread.sleep(1000L * retries)
                    // The loop top seeks back to `offset`; streamPos is still past
                    // it, so seekTo rewinds and re-sends this chunk.
                    continue
                }
                retries = 0

                when (outcome) {
                    is ChunkOutcome.Accepted -> {
                        offset = outcome.offset
                        onProgress(offset, size, name)
                    }
                    // Adopt the server's offset; the loop top repositions the stream.
                    is ChunkOutcome.Mismatch -> offset = outcome.offset
                    ChunkOutcome.SessionGone -> {
                        val fresh = init("")
                        uploadId = fresh.first
                        offset = fresh.second
                    }
                }
            }
        } finally {
            runCatching { input.close() }
        }

        val finReq = Request.Builder()
            .url("${baseUrl.trimEnd('/')}/api/upload/finish/$uploadId")
            .post("".toRequestBody(null))
            .build()
        http.newCall(finReq).execute().use { resp ->
            if (resp.code == 401) throw PinRequiredException()
            if (!resp.isSuccessful) error("Upload finish failed (${resp.code})")
        }
    }

    suspend fun downloadToDownloads(
        context: Context,
        baseUrl: String,
        item: ShelfItem,
        bundleFile: BundleFile? = null,
        onProgress: (Long, Long) -> Unit = { _, _ -> }
    ): Result<String> = withContext(Dispatchers.IO) {
        runCatching {
            val cleanBase = baseUrl.trimEnd('/')
            val url = if (bundleFile != null) {
                "$cleanBase/dl/${item.id}?file=${URLEncoder.encode(bundleFile.id, "UTF-8")}&dl=1"
            } else {
                "$cleanBase/dl/${item.id}?dl=1"
            }
            val fileName = when {
                bundleFile != null -> File(bundleFile.name).name
                item.kind == "bundle" -> "${item.name.ifBlank { "bundle" }}.zip"
                else -> item.name.ifBlank { "shelf-${item.id}" }
            }

            // Streamed bundle ZIPs don't support Range resume; single files do.
            val supportsResume = bundleFile != null || item.kind != "bundle"
            if (!supportsResume) {
                val req = Request.Builder().url(url).build()
                http.newCall(req).execute().use { resp ->
                    if (resp.code == 401) throw ItemLockedException(item.id)
                    if (!resp.isSuccessful) error("Download failed (${resp.code})")
                    val body = resp.body ?: error("Empty download")
                    val mime = resolveDownloadMime(fileName, resp.header("Content-Type"))
                    return@runCatching saveBodyToDownloads(context, fileName, mime, body.byteStream(), -1L, onProgress)
                }
            }

            val partDir = File(context.cacheDir, "dl_part").apply { mkdirs() }
            val partKey = "${item.id}_${bundleFile?.id ?: "main"}".replace(Regex("[^a-zA-Z0-9_-]"), "_")
            val partFile = File(partDir, "$partKey.part")
            val knownSize = (bundleFile?.size ?: item.size).takeIf { it > 0L } ?: -1L

            var mime = resolveDownloadMime(fileName, null)
            var attempt = 0
            var done = false
            while (attempt < 2 && !done) {
                attempt++
                val existing = if (partFile.exists()) partFile.length() else 0L
                val reqBuilder = Request.Builder().url(url)
                if (existing > 0L && (knownSize <= 0L || existing < knownSize)) {
                    reqBuilder.header("Range", "bytes=$existing-")
                } else if (existing > 0L && knownSize > 0L && existing > knownSize) {
                    partFile.delete()
                }

                http.newCall(reqBuilder.build()).execute().use { resp ->
                    if (resp.code == 401) throw ItemLockedException(item.id)
                    if (resp.code == 416) {
                        partFile.delete()
                    } else {
                        if (!resp.isSuccessful) error("Download failed (${resp.code})")
                        val body = resp.body ?: error("Empty download")
                        mime = resolveDownloadMime(fileName, resp.header("Content-Type"))

                        val isPartial = resp.code == 206 && existing > 0L
                        val startOffset = if (isPartial) existing else 0L
                        val totalBytes = if (isPartial) {
                            val cl = body.contentLength()
                            if (cl > 0L) startOffset + cl else knownSize
                        } else {
                            body.contentLength().takeIf { it > 0L } ?: knownSize
                        }

                        try {
                            FileOutputStream(partFile, isPartial).use { out ->
                                copyWithProgress(body.byteStream(), out, totalBytes, onProgress, startOffset)
                            }
                        } catch (ce: kotlinx.coroutines.CancellationException) {
                            partFile.delete()
                            throw ce
                        }
                        done = true
                    }
                }
            }

            try {
                partFile.inputStream().use { ins ->
                    saveBodyToDownloads(context, fileName, mime, ins, partFile.length()) { _, _ -> }
                }
            } finally {
                partFile.delete()
            }
        }
    }

    suspend fun downloadSelectedZip(
        context: Context,
        baseUrl: String,
        ids: List<String>,
        onProgress: (Long, Long) -> Unit = { _, _ -> }
    ): Result<String> = withContext(Dispatchers.IO) {
        runCatching {
            val cleanBase = baseUrl.trimEnd('/')
            val joined = URLEncoder.encode(ids.joinToString(","), "UTF-8")
            val url = if (ids.isEmpty()) "$cleanBase/zip" else "$cleanBase/zip?ids=$joined"
            val fileName = if (ids.isEmpty()) "shelf.zip" else "shelf-selected.zip"
            val req = Request.Builder().url(url).build()
            http.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) error("Download failed (${resp.code})")
                val body = resp.body ?: error("Empty download")
                val totalBytes = body.contentLength().takeIf { it > 0L } ?: -1L
                saveBodyToDownloads(context, fileName, "application/zip", body.byteStream(), totalBytes, onProgress)
            }
        }
    }

    private suspend fun saveBodyToDownloads(
        context: Context,
        fileName: String,
        mime: String,
        input: InputStream,
        totalBytes: Long,
        onProgress: (Long, Long) -> Unit
    ): String {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            val relPath = "${Environment.DIRECTORY_DOWNLOADS}/Shelf"
            val uniqueName = uniqueMediaStoreName(context.contentResolver, relPath, fileName)
            val values = ContentValues().apply {
                put(MediaStore.Downloads.DISPLAY_NAME, uniqueName)
                put(MediaStore.Downloads.MIME_TYPE, mime)
                put(MediaStore.Downloads.RELATIVE_PATH, relPath)
            }
            val destUri = context.contentResolver.insert(
                MediaStore.Downloads.EXTERNAL_CONTENT_URI,
                values
            ) ?: error("Could not create download entry")
            try {
                context.contentResolver.openOutputStream(destUri)?.use { out ->
                    copyWithProgress(input, out, totalBytes, onProgress)
                } ?: error("Could not write download")
            } catch (t: Throwable) {
                runCatching { context.contentResolver.delete(destUri, null, null) }
                throw t
            }
            return uniqueName
        }

        @Suppress("DEPRECATION")
        val dir = File(
            Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS),
            "Shelf"
        )
        dir.mkdirs()
        val destFile = uniqueLocalFile(dir, fileName)
        try {
            FileOutputStream(destFile).use { out ->
                copyWithProgress(input, out, totalBytes, onProgress)
            }
        } catch (t: Throwable) {
            runCatching { destFile.delete() }
            throw t
        }
        return destFile.name
    }

    private suspend fun copyWithProgress(
        input: InputStream,
        output: OutputStream,
        totalBytes: Long,
        onProgress: (Long, Long) -> Unit,
        startOffset: Long = 0L
    ) {
        val buf = ByteArray(64 * 1024)
        var received = startOffset
        var lastEmitAt = 0L
        onProgress(received, totalBytes)
        val ctx = currentCoroutineContext()
        while (true) {
            ctx.ensureActive()
            val n = input.read(buf)
            if (n < 0) break
            if (n > 0) {
                output.write(buf, 0, n)
                received += n
                val now = System.currentTimeMillis()
                if (now - lastEmitAt >= 80L) {
                    lastEmitAt = now
                    onProgress(received, totalBytes)
                }
            }
        }
        output.flush()
        onProgress(received, totalBytes)
    }

    suspend fun unlockItem(baseUrl: String, itemId: String, password: String): Result<Unit> =
        withContext(Dispatchers.IO) {
            runCatching {
                val body = JSONObject().put("password", password).toString()
                    .toRequestBody("application/json".toMediaType())
                val req = Request.Builder()
                    .url("${baseUrl.trimEnd('/')}/api/items/$itemId/unlock")
                    .post(body)
                    .build()
                http.newCall(req).execute().use { resp ->
                    if (resp.code == 403) error("Wrong password")
                    if (!resp.isSuccessful) error("Unlock failed (${resp.code})")
                }
            }
        }

    suspend fun setItemPassword(baseUrl: String, itemId: String, password: String): Result<Unit> =
        withContext(Dispatchers.IO) {
            runCatching {
                val body = JSONObject().put("password", password).toString()
                    .toRequestBody("application/json".toMediaType())
                val req = Request.Builder()
                    .url("${baseUrl.trimEnd('/')}/api/items/$itemId/password")
                    .post(body)
                    .build()
                http.newCall(req).execute().use { resp ->
                    if (!resp.isSuccessful) error("Failed (${resp.code})")
                }
            }
        }

    suspend fun fetchAudit(baseUrl: String): Result<List<AuditEvent>> =
        withContext(Dispatchers.IO) {
            runCatching {
                val req = Request.Builder()
                    .url("${baseUrl.trimEnd('/')}/api/audit")
                    .build()
                http.newCall(req).execute().use { resp ->
                    if (!resp.isSuccessful) error("Audit unavailable (${resp.code})")
                    val arr = JSONArray(resp.body?.string().orEmpty())
                    buildList {
                        for (i in 0 until arr.length()) {
                            val o = arr.getJSONObject(i)
                            add(
                                AuditEvent(
                                    type = o.optString("type", ""),
                                    time = o.optString("time", ""),
                                    actor = o.optString("actor", ""),
                                    itemName = o.optString("itemName", ""),
                                    size = o.optLong("size", 0L),
                                    count = o.optInt("count", 0),
                                    message = o.optString("message", "")
                                )
                            )
                        }
                    }
                }
            }
        }

    fun subscribeEvents(
        baseUrl: String,
        onUpdate: () -> Unit,
        onError: () -> Unit
    ): Closeable {
        val req = Request.Builder()
            .url("${baseUrl.trimEnd('/')}/api/events")
            .header("Accept", "text/event-stream")
            .build()
        val call = sseHttp.newCall(req)
        val thread = Thread {
            try {
                call.execute().use { resp ->
                    if (!resp.isSuccessful) {
                        onError()
                        return@use
                    }
                    val reader = BufferedReader(InputStreamReader(resp.body!!.byteStream()))
                    while (!Thread.currentThread().isInterrupted) {
                        val line = reader.readLine() ?: break
                        if (line.startsWith("data:")) {
                            onUpdate()
                        }
                    }
                }
            } catch (_: Exception) {
                if (!call.isCanceled()) onError()
            }
        }.apply {
            isDaemon = true
            start()
        }
        return Closeable {
            call.cancel()
            thread.interrupt()
        }
    }

    fun queryFileMeta(resolver: ContentResolver, uri: Uri): Pair<String, Long> {
        var name = "file_${System.currentTimeMillis()}"
        var size = -1L
        resolver.query(uri, null, null, null, null)?.use { c ->
            if (c.moveToFirst()) {
                val nameIdx = c.getColumnIndex(OpenableColumns.DISPLAY_NAME)
                if (nameIdx >= 0) c.getString(nameIdx)?.let { if (it.isNotBlank()) name = it }
                val sizeIdx = c.getColumnIndex(OpenableColumns.SIZE)
                if (sizeIdx >= 0 && !c.isNull(sizeIdx)) size = c.getLong(sizeIdx)
            }
        }
        return name to size
    }

    private fun resolveDownloadMime(fileName: String, serverHeader: String?): String {
        val ext = fileName.substringAfterLast('.', "").lowercase()
        if (ext == "apk") return "application/vnd.android.package-archive"
        if (ext.isNotEmpty()) {
            MimeTypeMap.getSingleton().getMimeTypeFromExtension(ext)?.let { return it }
        }
        val cleanHeader = serverHeader?.substringBefore(';')?.trim()
        return if (!cleanHeader.isNullOrBlank()) cleanHeader else "application/octet-stream"
    }

    private fun splitNameExt(fileName: String): Pair<String, String> {
        val dot = fileName.lastIndexOf('.')
        return if (dot > 0 && dot < fileName.length - 1) {
            fileName.substring(0, dot) to fileName.substring(dot)
        } else {
            fileName to ""
        }
    }

    private fun uniqueMediaStoreName(resolver: ContentResolver, relPath: String, fileName: String): String {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return fileName
        val (base, ext) = splitNameExt(fileName)
        val existing = hashSetOf<String>()
        val projection = arrayOf(MediaStore.Downloads.DISPLAY_NAME)
        val selection = "${MediaStore.Downloads.RELATIVE_PATH} LIKE ?"
        val args = arrayOf("$relPath%")
        resolver.query(MediaStore.Downloads.EXTERNAL_CONTENT_URI, projection, selection, args, null)?.use { c ->
            val idx = c.getColumnIndex(MediaStore.Downloads.DISPLAY_NAME)
            while (idx >= 0 && c.moveToNext()) {
                c.getString(idx)?.let { existing.add(it) }
            }
        }
        if (fileName !in existing) return fileName
        var n = 1
        while (true) {
            val candidate = "$base ($n)$ext"
            if (candidate !in existing) return candidate
            n++
        }
    }

    private fun uniqueLocalFile(dir: File, fileName: String): File {
        val first = File(dir, fileName)
        if (!first.exists()) return first
        val (base, ext) = splitNameExt(fileName)
        var n = 1
        while (true) {
            val candidate = File(dir, "$base ($n)$ext")
            if (!candidate.exists()) return candidate
            n++
        }
    }

    /** Writes the raw /api/state body to the per-host offline cache after a good fetch. */
    private fun cacheState(url: String, body: String) {
        runCatching { prefs.saveStateCache(url, body) }
    }

    /**
     * Returns the last cached shelf state for a host, or null. Used to show the
     * already-synced board when the host is unreachable (offline read).
     */
    fun loadCachedState(url: String): ShelfState? {
        val body = prefs.loadStateCache(url) ?: return null
        return runCatching { parseState(body) }.getOrNull()
    }

    /** Timestamp (unix ms) of the cached state for a host, or 0 if none. */
    fun cachedStateAt(url: String): Long = prefs.stateCacheAt(url)

    private fun parseState(raw: String): ShelfState {
        val root = JSONObject(raw)
        val meObj = root.optJSONObject("me") ?: JSONObject()
        val me = ShelfMe(
            host = meObj.optBoolean("host", false),
            guestUpload = meObj.optBoolean("guestUpload", true),
            guestDelete = meObj.optBoolean("guestDelete", false),
            url = meObj.optString("url", "")
        )
        val storObj = root.optJSONObject("storage") ?: JSONObject()
        val storage = ShelfStorage(
            used = storObj.optLong("used", 0L),
            maxStorage = storObj.optLong("maxStorage", 0L),
            maxFileSize = storObj.optLong("maxFileSize", 0L)
        )
        val arr = root.optJSONArray("items") ?: JSONArray()
        val items = buildList {
            for (i in 0 until arr.length()) {
                val o = arr.getJSONObject(i)
                val filesArr = o.optJSONArray("files")
                val files = if (filesArr != null) {
                    buildList {
                        for (j in 0 until filesArr.length()) {
                            val f = filesArr.getJSONObject(j)
                            add(
                                BundleFile(
                                    id = f.optString("id"),
                                    name = f.optString("name"),
                                    size = f.optLong("size", 0L),
                                    img = f.optBoolean("img", false)
                                )
                            )
                        }
                    }
                } else emptyList()

                add(
                    ShelfItem(
                        id = o.optString("id"),
                        kind = o.optString("kind", "file"),
                        subKind = o.optString("subKind", ""),
                        secret = o.optBoolean("secret", false),
                        name = o.optString("name", ""),
                        text = o.optString("text", ""),
                        size = o.optLong("size", 0L),
                        time = o.optLong("time", 0L),
                        expires = o.optLong("expires", 0L),
                        from = o.optString("from", ""),
                        hits = o.optInt("hits", 0),
                        maxHits = o.optInt("maxHits", 0),
                        img = o.optBoolean("img", false),
                        files = files,
                        watching = o.optBoolean("watching", false),
                        version = o.optInt("version", 0),
                        protected = o.optBoolean("protected", false),
                        sha256 = o.optString("sha256", "")
                    )
                )
            }
        }
        val wfArr = root.optJSONArray("watchFolders") ?: JSONArray()
        val folders = buildList {
            for (i in 0 until wfArr.length()) {
                val o = wfArr.getJSONObject(i)
                add(
                    WatchedFolder(
                        id = o.optString("id"),
                        name = o.optString("name", "Folder"),
                        added = o.optLong("added", 0L)
                    )
                )
            }
        }
        return ShelfState(
            me = me,
            items = items,
            watchFolders = folders,
            now = root.optLong("now", System.currentTimeMillis()),
            storage = storage
        )
    }

    /**
     * Uploads a file already staged in app storage (the outbox). Mirrors the
     * content:// upload paths but never depends on a transient share grant.
     * Returns the delivered item's display name, as reported by /api/state.
     */
    suspend fun uploadStagedFile(
        baseUrl: String,
        file: File,
        displayName: String,
        mime: String,
        ttl: Int,
        maxHits: Int,
        onProgress: (bytesSent: Long, totalBytes: Long) -> Unit
    ): Result<Unit> = withContext(Dispatchers.IO) {
        runCatching {
            val size = file.length()
            val threshold = 8L * 1024L * 1024L
            if (size > threshold) {
                uploadStagedChunked(baseUrl, file, displayName, size, ttl, maxHits, onProgress)
            } else {
                val mediaType = (mime.ifBlank { "application/octet-stream" }).toMediaTypeOrNull()
                val body = object : RequestBody() {
                    override fun contentType() = mediaType
                    override fun contentLength() = size
                    override fun writeTo(sink: BufferedSink) {
                        var sent = 0L
                        file.inputStream().use { input ->
                            val buf = ByteArray(64 * 1024)
                            while (true) {
                                val read = input.read(buf)
                                if (read <= 0) break
                                sink.write(buf, 0, read)
                                sent += read
                                onProgress(sent, size)
                            }
                        }
                    }
                }
                val multipart = MultipartBody.Builder()
                    .setType(MultipartBody.FORM)
                    .addFormDataPart("files", displayName, body)
                    .build()
                val req = Request.Builder()
                    .url("${baseUrl.trimEnd('/')}/api/upload?ttl=$ttl&maxHits=$maxHits")
                    .post(multipart)
                    .build()
                http.newCall(req).execute().use { resp ->
                    if (!resp.isSuccessful) throwHttpError(resp, "Upload failed")
                }
            }
        }
    }

    private fun throwHttpError(resp: okhttp3.Response, fallback: String): Nothing {
        if (resp.code == 401) throw PinRequiredException()
        val msg = runCatching { resp.body?.string()?.trim() }.getOrNull().orEmpty()
        throw IllegalStateException(if (msg.isNotBlank()) msg else "$fallback (${resp.code})")
    }

    /** Uploads staged files as one bundle (folder drop, multi-select). */
    suspend fun uploadStagedBundle(
        baseUrl: String,
        files: List<File>,
        displayNames: List<String>,
        bundleName: String,
        ttl: Int,
        maxHits: Int,
        onProgress: (bytesSent: Long, totalBytes: Long) -> Unit
    ): Result<Unit> = withContext(Dispatchers.IO) {
        runCatching {
            val total = files.sumOf { it.length() }
            var sent = 0L
            val mb = MultipartBody.Builder().setType(MultipartBody.FORM)
            files.forEachIndexed { idx, file ->
                val name = displayNames.getOrElse(idx) { file.name }
                mb.addFormDataPart("path", "$bundleName/$name")
                val body = object : RequestBody() {
                    override fun contentType() = "application/octet-stream".toMediaTypeOrNull()
                    override fun contentLength() = file.length()
                    override fun writeTo(sink: BufferedSink) {
                        file.inputStream().use { input ->
                            val buf = ByteArray(64 * 1024)
                            while (true) {
                                val read = input.read(buf)
                                if (read <= 0) break
                                sink.write(buf, 0, read)
                                sent += read
                                onProgress(sent, total)
                            }
                        }
                    }
                }
                mb.addFormDataPart("files", name, body)
            }
            val req = Request.Builder()
                .url("${baseUrl.trimEnd('/')}/api/upload?bundle=1&ttl=$ttl&maxHits=$maxHits&name=${URLEncoder.encode(bundleName, "UTF-8")}")
                .post(mb.build())
                .build()
            http.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) throwHttpError(resp, "Bundle upload failed")
            }
        }
    }

    private fun uploadStagedChunked(
        baseUrl: String,
        file: File,
        name: String,
        size: Long,
        ttl: Int,
        maxHits: Int,
        onProgress: (Long, Long) -> Unit
    ) {
        val chunkSize = 4 * 1024 * 1024
        val init = Request.Builder()
            .url("${baseUrl.trimEnd('/')}/api/upload/init")
            .post(JSONObject()
                .put("uploadId", "")
                .put("name", name)
                .put("size", size)
                .put("ttl", ttl)
                .put("maxHits", maxHits)
                .toString().toRequestBody("application/json".toMediaType()))
            .build()
        var uploadId = ""
        http.newCall(init).execute().use { resp ->
            if (!resp.isSuccessful) throwHttpError(resp, "Upload init failed")
            val j = JSONObject(resp.body?.string() ?: "{}")
            uploadId = j.optString("uploadId")
        }
        if (uploadId.isBlank()) error("Upload init returned no id")
        val buf = ByteArray(chunkSize)
        var offset = 0L
        file.inputStream().use { input ->
            while (offset < size) {
                var filled = 0
                while (filled < chunkSize) {
                    val n = input.read(buf, filled, chunkSize - filled)
                    if (n <= 0) break
                    filled += n
                }
                if (filled == 0) error("File ended early at $offset of $size bytes")
                putStagedChunk(baseUrl, uploadId, offset, buf, filled)
                offset += filled
                onProgress(offset, size)
            }
        }
        val fin = Request.Builder()
            .url("${baseUrl.trimEnd('/')}/api/upload/finish/$uploadId")
            .post(ByteArray(0).toRequestBody(null))
            .build()
        http.newCall(fin).execute().use { resp ->
            if (resp.code == 401) throw PinRequiredException()
            if (!resp.isSuccessful) error("Upload finish failed (${resp.code})")
        }
    }

    /** PUTs one chunk, retrying on a 409 offset mismatch by resending the slice. */
    private fun putStagedChunk(baseUrl: String, uploadId: String, offset: Long, buf: ByteArray, filled: Int) {
        val off = offset
        var attempts = 0
        while (true) {
            val body = buf.toRequestBody(null, 0, filled)
            val req = Request.Builder()
                .url("${baseUrl.trimEnd('/')}/api/upload/chunk/$uploadId?offset=$off")
                .put(body)
                .build()
            var retry = false
            http.newCall(req).execute().use { resp ->
                when (resp.code) {
                    401 -> throw PinRequiredException()
                    409 -> {
                        val want = JSONObject(resp.body?.string() ?: "{}").optLong("offset", off)
                        // Only rewind if the server wants bytes before our slice.
                        if (want >= off + filled) error("Server offset jumped past chunk")
                        retry = want < off
                    }
                    else -> if (!resp.isSuccessful) error("Chunk failed (${resp.code})")
                }
            }
            if (retry) {
                if (++attempts > 5) error("Chunk offset conflict")
                continue
            }
            return
        }
    }
}
