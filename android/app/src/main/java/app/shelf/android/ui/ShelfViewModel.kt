package app.shelf.android.ui

import android.app.Application
import android.net.Uri
import android.provider.DocumentsContract
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import app.shelf.android.data.ItemLockedException
import app.shelf.android.data.LanDiscovery
import app.shelf.android.data.OutboxStore
import app.shelf.android.data.PinRequiredException
import app.shelf.android.data.PrefsStore
import app.shelf.android.data.ShelfApiClient
import app.shelf.android.host.HostedItem
import app.shelf.android.host.PhoneHostManager
import app.shelf.android.host.PhoneHostState
import app.shelf.android.model.AuditEvent
import app.shelf.android.model.DiscoveredServer
import app.shelf.android.model.ItemFilter
import app.shelf.android.model.PairedServer
import app.shelf.android.model.SharePayload
import app.shelf.android.model.ShelfItem
import app.shelf.android.model.ShelfState
import app.shelf.android.model.DownloadProgress
import app.shelf.android.model.UploadProgress
import app.shelf.android.model.BundleFile
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.coroutines.launch
import java.io.Closeable
import java.io.File

enum class ConnStatus {
    CONNECTING,
    CONNECTED,
    PIN_REQUIRED,
    DISCONNECTED,
    UNPAIRED
}

data class ShelfUiState(
    val status: ConnStatus = ConnStatus.CONNECTING,
    val paired: PairedServer? = null,
    val state: ShelfState? = null,
    val discovered: List<DiscoveredServer> = emptyList(),
    val isScanning: Boolean = false,
    val showPairSheet: Boolean = false,
    val pinError: String? = null,
    val filter: ItemFilter = ItemFilter.ALL,
    val query: String = "",
    val uploadProgress: UploadProgress? = null,
    val downloadProgress: DownloadProgress? = null,
    val pendingShare: SharePayload? = null,
    val pendingClipboardPaste: Boolean = false,
    val toastMessage: String? = null,
    val revealedNotes: Map<String, String> = emptyMap(),
    val selectedIds: Set<String> = emptySet(),
    val accentHex: Long = 0xFFFF6A2CL,
    val compactRows: Boolean = false,
    val showLiveStrip: Boolean = true,
    val autoConnect: Boolean = true,
    val rememberPin: Boolean = true,
    val outbox: List<OutboxStore.Entry> = emptyList(),
    val outboxFlushing: Boolean = false,
    val savedHosts: List<PairedServer> = emptyList(),
    val offlineCacheAt: Long = 0L,
    val lockedDownloadItem: Pair<ShelfItem, BundleFile?>? = null,
    val auditEvents: List<AuditEvent> = emptyList()
)

class ShelfViewModel(application: Application) : AndroidViewModel(application) {
    val prefs = PrefsStore(application)
    val api = ShelfApiClient(prefs)
    val outbox = OutboxStore(application)

    private val _ui = MutableStateFlow(
        ShelfUiState(
            paired = prefs.getPairedServer(),
            accentHex = prefs.getAccentHex(),
            compactRows = prefs.getCompactRows(),
            showLiveStrip = prefs.getShowLiveStrip(),
            autoConnect = prefs.getAutoConnect(),
            rememberPin = prefs.getRememberPin(),
            outbox = outbox.list(),
            savedHosts = prefs.getSavedHosts()
        )
    )
    val ui: StateFlow<ShelfUiState> = _ui.asStateFlow()

    private var sseHandle: Closeable? = null
    private var connectJob: Job? = null

    init {
        if (prefs.getAutoConnect() || prefs.getPairedServer() == null) {
            autoConnect()
        } else {
            _ui.update { it.copy(status = ConnStatus.DISCONNECTED) }
            showOfflineCache(prefs.getPairedServer()?.url)
        }
    }

    fun autoConnect() {
        connectJob?.cancel()
        connectJob = viewModelScope.launch {
            val saved = prefs.getPairedServer()
            _ui.update { it.copy(paired = saved, isScanning = true) }

            if (saved == null) {
                _ui.update { it.copy(status = ConnStatus.UNPAIRED, showPairSheet = true) }
                val found = LanDiscovery.discover()
                _ui.update { it.copy(discovered = found, isScanning = false) }
                return@launch
            }

            _ui.update { it.copy(status = ConnStatus.CONNECTING) }
            val probeDeferred = async { api.fetchState(saved.url, fastProbe = true) }
            val discDeferred = async { LanDiscovery.discover(1000) }

            val probeRes = probeDeferred.await()
            val found = discDeferred.await()
            _ui.update { it.copy(discovered = found, isScanning = false) }

            if (probeRes.isSuccess) {
                val matchedFp = found.firstOrNull { it.url == saved.url }?.fingerprint.orEmpty()
                val target = if (saved.fingerprint.isBlank() && matchedFp.isNotBlank()) {
                    saved.copy(fingerprint = matchedFp).also { prefs.savePairedServer(it) }
                } else {
                    saved
                }
                onConnected(target, probeRes.getOrThrow())
                return@launch
            }
            if (probeRes.exceptionOrNull() is PinRequiredException) {
                _ui.update { it.copy(status = ConnStatus.PIN_REQUIRED, pinError = null) }
                return@launch
            }

            // If saved IP didn't answer (e.g. DHCP change), match by PC hostname on LAN.
            val matched = found.firstOrNull { it.name.equals(saved.name, ignoreCase = true) }
                ?: if (found.size == 1 && saved.name == "Shelf PC") found.first() else null

            if (matched != null) {
                val updated = PairedServer(
                    name = matched.name,
                    url = matched.url,
                    fingerprint = matched.fingerprint.ifBlank { saved.fingerprint }
                )
                prefs.savePairedServer(updated)
                connectTo(updated)
            } else {
                _ui.update { it.copy(status = ConnStatus.DISCONNECTED) }
                showOfflineCache(saved.url)
            }
        }
    }

    fun scanLan() {
        viewModelScope.launch {
            _ui.update { it.copy(isScanning = true) }
            val found = LanDiscovery.discover(1300)
            _ui.update { it.copy(discovered = found, isScanning = false) }
        }
    }

    fun pairAndConnect(url: String, name: String? = null) {
        val parsed = runCatching { android.net.Uri.parse(url.trim()) }.getOrNull()
        val qrFp = parsed?.getQueryParameter("fp")?.trim()?.lowercase().orEmpty()
        val baseRaw = if (qrFp.isNotEmpty() && parsed != null) {
            parsed.buildUpon().clearQuery().build().toString()
        } else {
            url
        }
        val clean = normalizeUrl(baseRaw) ?: run {
            showToast("Invalid URL")
            return
        }
        val disc = _ui.value.discovered.firstOrNull { it.url == clean }
        val fp = qrFp.ifBlank { disc?.fingerprint.orEmpty() }
        val pcName = name?.takeIf { it.isNotBlank() }
            ?: disc?.name
            ?: clean.removePrefix("http://").removePrefix("https://")
        val target = PairedServer(name = pcName, url = clean, fingerprint = fp)
        prefs.savePairedServer(target)
        _ui.update { it.copy(paired = target, showPairSheet = false, savedHosts = prefs.getSavedHosts()) }
        connectTo(target)
    }

    /**
     * Switches the active PC to a previously saved host (multi-host switch).
     * Keeps the outbox intact — queued items still deliver to whichever host
     * is active when the app is online.
     */
    fun switchHost(host: PairedServer) {
        prefs.savePairedServer(host)
        val hosts = prefs.getSavedHosts()
        _ui.update { it.copy(paired = host, savedHosts = hosts, state = null, offlineCacheAt = 0L) }
        connectTo(host)
    }

    /** Forgets a saved host (does not touch the live connection unless it is that host). */
    fun forgetHost(url: String) {
        prefs.removeSavedHost(url)
        _ui.update { it.copy(savedHosts = prefs.getSavedHosts()) }
    }

    private fun refreshSavedHosts() {
        _ui.update { it.copy(savedHosts = prefs.getSavedHosts()) }
    }

    fun unpair() {
        closeSse()
        prefs.clearPairedServer()
        _ui.update {
            it.copy(
                paired = null,
                state = null,
                status = ConnStatus.UNPAIRED,
                showPairSheet = true
            )
        }
        scanLan()
    }

    private fun connectTo(target: PairedServer) {
        closeSse()
        viewModelScope.launch {
            _ui.update { it.copy(status = ConnStatus.CONNECTING, paired = target) }
            val res = api.fetchState(target.url, fastProbe = false)
            res.onSuccess { st ->
                onConnected(target, st)
            }.onFailure { err ->
                if (err is PinRequiredException) {
                    _ui.update { it.copy(status = ConnStatus.PIN_REQUIRED, pinError = null) }
                } else {
                    _ui.update { it.copy(status = ConnStatus.DISCONNECTED) }
                    showOfflineCache(target.url)
                }
            }
        }
    }

    private fun onConnected(target: PairedServer, st: ShelfState) {
        val wasConnected = _ui.value.status == ConnStatus.CONNECTED
        _ui.update {
            it.copy(
                status = ConnStatus.CONNECTED,
                paired = target,
                state = st,
                pinError = null,
                showPairSheet = false,
                savedHosts = prefs.getSavedHosts(),
                offlineCacheAt = 0L
            )
        }
        if (!wasConnected) {
            showToast("Connected to ${target.name}")
        }
        startSse(target.url)
        processPendingShareIfReady()
        flushOutbox()
    }

    private fun startSse(url: String) {
        closeSse()
        sseHandle = api.subscribeEvents(
            baseUrl = url,
            onUpdate = { refreshState() },
            onError = {
                viewModelScope.launch {
                    delay(1500)
                    if (_ui.value.paired?.url == url && _ui.value.status == ConnStatus.CONNECTED) {
                        refreshState()
                    }
                }
            }
        )
    }

    private fun closeSse() {
        runCatching { sseHandle?.close() }
        sseHandle = null
    }

    /**
     * Shows the last cached shelf board for a host when it can't be reached, so
     * the already-synced items stay browsable offline. Keeps the live state if
     * one is already loaded.
     */
    private fun showOfflineCache(url: String?) {
        val target = url ?: _ui.value.paired?.url ?: return
        val cached = api.loadCachedState(target) ?: return
        val at = api.cachedStateAt(target)
        _ui.update { st ->
            // Only replace the board if we don't already have a fresher live one.
            if (st.state != null && st.status == ConnStatus.CONNECTED) st
            else st.copy(state = cached, offlineCacheAt = at)
        }
    }

    fun refreshState() {
        val target = _ui.value.paired ?: return
        viewModelScope.launch {
            api.fetchState(target.url, fastProbe = false).onSuccess { st ->
                _ui.update { it.copy(status = ConnStatus.CONNECTED, state = st) }
                // A successful refresh proves reachability: drain the outbox.
                if (outbox.count() > 0) flushOutbox()
            }.onFailure { err ->
                if (err is PinRequiredException) {
                    closeSse()
                    _ui.update { it.copy(status = ConnStatus.PIN_REQUIRED) }
                } else {
                    _ui.update { it.copy(status = ConnStatus.DISCONNECTED) }
                    showOfflineCache(target.url)
                }
            }
        }
    }

    fun submitPin(pin: String) {
        val target = _ui.value.paired ?: return
        viewModelScope.launch {
            api.login(target.url, pin.trim()).onSuccess {
                connectTo(target)
            }.onFailure { err ->
                _ui.update { it.copy(pinError = err.message ?: "Wrong PIN") }
            }
        }
    }

    fun setFilter(f: ItemFilter) {
        _ui.update { it.copy(filter = f) }
    }

    fun setQuery(q: String) {
        _ui.update { it.copy(query = q) }
    }

    fun setShowPairSheet(show: Boolean) {
        _ui.update { it.copy(showPairSheet = show) }
        if (show) scanLan()
    }

    fun handleIncomingShare(payload: SharePayload) {
        if (payload.isEmpty) return
        _ui.update { it.copy(pendingShare = payload) }
    }

    fun clearPendingShare() {
        _ui.update { it.copy(pendingShare = null) }
    }

    /**
     * Upgrades the pending share with the fetched page title. The stored note
     * text stays a bare URL (so the shelf keeps its one-tap "Open" action card);
     * the title is kept as [SharePayload.title] purely for display in the sheet.
     * Only applies if the pending share still holds the original URL.
     */
    fun updatePendingShareText(originalUrl: String, title: String) {
        _ui.update { st ->
            val cur = st.pendingShare
            if (cur != null && cur.uris.isEmpty() && cur.text == originalUrl) {
                st.copy(pendingShare = cur.copy(title = title))
            } else st
        }
    }

    val hostState: StateFlow<PhoneHostState> = PhoneHostManager.state

    fun startPhoneHost() {
        PhoneHostManager.start(getApplication())
    }

    fun stopPhoneHost() {
        PhoneHostManager.stop(getApplication())
    }

    fun saveHostedItem(item: HostedItem) {
        viewModelScope.launch {
            val ctx = getApplication<Application>()
            val res = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                runCatching {
                    val fileName = item.name.ifBlank { "shelf-${item.id}" }
                    val ins = when {
                        item.file != null && item.file.exists() -> item.file.inputStream()
                        item.uri != null -> ctx.contentResolver.openInputStream(item.uri)
                        else -> null
                    } ?: error("File unavailable")
                    ins.use { input ->
                        if (android.os.Build.VERSION.SDK_INT >= android.os.Build.VERSION_CODES.Q) {
                            val rel = "${android.os.Environment.DIRECTORY_DOWNLOADS}/Shelf"
                            val values = android.content.ContentValues().apply {
                                put(android.provider.MediaStore.Downloads.DISPLAY_NAME, fileName)
                                put(android.provider.MediaStore.Downloads.MIME_TYPE, "application/octet-stream")
                                put(android.provider.MediaStore.Downloads.RELATIVE_PATH, rel)
                            }
                            val dest = ctx.contentResolver.insert(android.provider.MediaStore.Downloads.EXTERNAL_CONTENT_URI, values)
                                ?: error("Could not create download")
                            ctx.contentResolver.openOutputStream(dest)?.use { out ->
                                input.copyTo(out)
                            } ?: error("Could not write file")
                        } else {
                            @Suppress("DEPRECATION")
                            val dir = File(
                                android.os.Environment.getExternalStoragePublicDirectory(android.os.Environment.DIRECTORY_DOWNLOADS),
                                "Shelf"
                            ).apply { mkdirs() }
                            File(dir, fileName).outputStream().use { out -> input.copyTo(out) }
                        }
                        fileName
                    }
                }
            }
            res.onSuccess { showToast("Saved to Downloads/Shelf/$it") }
                .onFailure { showToast(it.message ?: "Save failed") }
        }
    }

    fun hostPendingShare(ttlSeconds: Int, burn: Boolean, bundle: Boolean) {
        val payload = _ui.value.pendingShare ?: return
        _ui.update { it.copy(pendingShare = null) }
        viewModelScope.launch {
            if (!PhoneHostManager.state.value.running) {
                PhoneHostManager.start(getApplication())
                withTimeoutOrNull(2500L) {
                    PhoneHostManager.state.first { it.running }
                }
            }
            val maxHits = if (burn) 1 else 0
            if (payload.uris.isNotEmpty()) {
                PhoneHostManager.addUris(payload.uris, ttlSeconds, maxHits, bundle)
            }
            if (!payload.text.isNullOrBlank()) {
                PhoneHostManager.addNote(payload.text, ttlSec = ttlSeconds, maxHits = maxHits)
            }
            showToast("Hosting on Wi-Fi")
        }
    }

    fun submitPendingShare(ttl: Int = 0, burn: Boolean = false, bundle: Boolean = false) {
        val payload = _ui.value.pendingShare ?: return
        _ui.update { it.copy(pendingShare = null) }
        val maxHits = if (burn) 1 else 0
        if (payload.uris.isEmpty() && !payload.text.isNullOrBlank()) {
            val target = _ui.value.paired
            if (target == null || _ui.value.status != ConnStatus.CONNECTED) {
                val added = enqueueToOutbox(payload, ttl, maxHits, false)
                if (added > 0) showToast("Saved to Outbox — sends when your PC is reachable")
                return
            }
            viewModelScope.launch {
                api.addNote(target.url, payload.text.trim(), ttl = ttl, maxHits = maxHits).onSuccess {
                    showToast("Added to Shelf")
                    refreshState()
                }.onFailure {
                    val added = enqueueToOutbox(payload, ttl, maxHits, false)
                    showToast(if (added > 0) "Saved to Outbox — will retry" else (it.message ?: "Failed to add note"))
                }
            }
            return
        }
        uploadOrStageUris(payload.uris, ttl, maxHits, bundle)
    }

    /**
     * Stages content in the outbox immediately, regardless of connection. Files
     * are copied now so a later flush never depends on the original share grant.
     * Returns the number of entries queued.
     */
    private fun enqueueToOutbox(payload: SharePayload, ttl: Int, maxHits: Int, bundle: Boolean): Int {
        return try {
            val n = outbox.enqueue(payload, ttl, maxHits, bundle)
            refreshOutbox()
            n
        } catch (e: Exception) {
            showToast(e.message ?: "Couldn't stage this item")
            0
        }
    }

    private fun refreshOutbox() {
        _ui.update { it.copy(outbox = outbox.list()) }
    }

    private fun processPendingShareIfReady() {
        // Pending share stays open in the Share -> Shelf bottom sheet so user can set TTL / burn / bundle.
    }

    fun uploadFolderTree(treeUri: Uri) {
        viewModelScope.launch {
            val uris = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                collectTreeDocumentUris(treeUri)
            }
            if (uris.isEmpty()) {
                showToast("Folder is empty")
                return@launch
            }
            uploadOrStageUris(uris, ttl = 0, maxHits = 0, bundle = true)
        }
    }

    private fun collectTreeDocumentUris(treeUri: Uri): List<Uri> {
        val resolver = getApplication<Application>().contentResolver
        val out = mutableListOf<Uri>()
        fun walk(parentDocId: String) {
            val childrenUri = DocumentsContract.buildChildDocumentsUriUsingTree(treeUri, parentDocId)
            val cols = arrayOf(
                DocumentsContract.Document.COLUMN_DOCUMENT_ID,
                DocumentsContract.Document.COLUMN_MIME_TYPE
            )
            resolver.query(childrenUri, cols, null, null, null)?.use { c ->
                val idIdx = c.getColumnIndexOrThrow(DocumentsContract.Document.COLUMN_DOCUMENT_ID)
                val mimeIdx = c.getColumnIndexOrThrow(DocumentsContract.Document.COLUMN_MIME_TYPE)
                while (c.moveToNext()) {
                    val docId = c.getString(idIdx)
                    val mime = c.getString(mimeIdx)
                    if (mime == DocumentsContract.Document.MIME_TYPE_DIR) {
                        walk(docId)
                    } else {
                        out.add(DocumentsContract.buildDocumentUriUsingTree(treeUri, docId))
                    }
                }
            }
        }
        val rootDocId = DocumentsContract.getTreeDocumentId(treeUri)
        walk(rootDocId)
        return out
    }

    fun uploadPickedUris(uris: List<Uri>, ttl: Int = 0, maxHits: Int = 0, bundle: Boolean = false) {
        if (uris.isEmpty()) return
        uploadOrStageUris(uris, ttl, maxHits, bundle)
    }

    /**
     * Streams URIs directly to the connected host (avoiding unnecessary phone-disk
     * copies and Outbox caps), or stages them in the Outbox when offline.
     */
    private fun uploadOrStageUris(uris: List<Uri>, ttl: Int, maxHits: Int, bundle: Boolean) {
        if (uris.isEmpty()) return
        val target = _ui.value.paired
        if (target == null || _ui.value.status != ConnStatus.CONNECTED) {
            val added = enqueueToOutbox(SharePayload(uris = uris), ttl, maxHits, bundle)
            if (added > 0) showToast("Saved to Outbox — sends when your PC is reachable")
            return
        }
        val resolver = getApplication<Application>().contentResolver
        viewModelScope.launch {
            try {
                if (bundle && uris.size > 1) {
                    val res = api.uploadBundleUris(target.url, resolver, uris, ttl, maxHits) { sent, total, name ->
                        _ui.update {
                            it.copy(uploadProgress = UploadProgress(uris.size, uris.size, name, sent, total))
                        }
                    }
                    res.getOrThrow()
                } else {
                    uris.forEachIndexed { idx, uri ->
                        val res = api.uploadUri(target.url, resolver, uri, ttl, maxHits) { sent, total, name ->
                            _ui.update {
                                it.copy(uploadProgress = UploadProgress(idx + 1, uris.size, name, sent, total))
                            }
                        }
                        res.getOrThrow()
                    }
                }
                showToast(if (uris.size == 1) "Added to Shelf" else "Added ${uris.size} items to Shelf")
                refreshState()
            } catch (e: PinRequiredException) {
                _ui.update { it.copy(status = ConnStatus.PIN_REQUIRED, pinError = "Enter the host PIN to upload") }
            } catch (e: Exception) {
                showToast(e.message ?: "Upload failed")
            } finally {
                _ui.update { it.copy(uploadProgress = null) }
            }
        }
    }

    /**
     * Sends everything queued in the outbox to the paired host. Runs only while
     * the app is open and connected (no background service, by design). Safe to
     * call repeatedly; it no-ops when offline or already flushing.
     */
    fun flushOutbox() {
        val target = _ui.value.paired ?: return
        if (_ui.value.status != ConnStatus.CONNECTED) return
        if (_ui.value.outboxFlushing) return
        val pending = outbox.list().filter { it.status != OutboxStore.Status.FAILED || it.attempts < 3 }
        if (pending.isEmpty()) {
            refreshOutbox()
            return
        }
        viewModelScope.launch {
            _ui.update { it.copy(outboxFlushing = true) }
            val delivered = mutableListOf<String>()
            var failed = 0
            for (entry in pending) {
                if (_ui.value.status != ConnStatus.CONNECTED) break
                outbox.markUploading(entry.id)
                refreshOutbox()
                val ok = deliverEntry(target.url, entry)
                if (ok) {
                    delivered += entry.id
                } else {
                    failed++
                }
            }
            if (delivered.isNotEmpty()) {
                outbox.removeMany(delivered)
            }
            _ui.update { it.copy(outboxFlushing = false) }
            refreshOutbox()
            if (delivered.isNotEmpty()) refreshState()
            if (delivered.isNotEmpty()) {
                showToast(if (delivered.size == 1) "Delivered to Shelf" else "Delivered ${delivered.size} items")
            } else if (failed > 0) {
                showToast("Sync failed — will retry when connected")
            }
        }
    }

    private suspend fun deliverEntry(baseUrl: String, entry: OutboxStore.Entry): Boolean {
        return try {
            when (entry.kind) {
                "note" -> api.addNote(baseUrl, entry.text ?: "", ttl = entry.ttl, maxHits = entry.maxHits)
                    .isSuccess
                else -> {
                    val dir = outbox.entryDir(entry.id)
                    val files = entry.fileNames.map { File(dir, it) }
                    if (files.any { !it.exists() }) {
                        outbox.remove(entry.id)
                        return true // nothing to send; drop the stale entry
                    }
                    if (entry.kind == "bundle" && files.size > 1) {
                        api.uploadStagedBundle(
                            baseUrl, files, entry.fileNames, entry.name,
                            entry.ttl, entry.maxHits
                        ) { sent, total ->
                            _ui.update {
                                it.copy(uploadProgress = UploadProgress(files.size, files.size, entry.name, sent, total))
                            }
                        }.also { _ui.update { it.copy(uploadProgress = null) } }.isSuccess
                    } else {
                        val file = files.first()
                        api.uploadStagedFile(
                            baseUrl, file, file.name, entry.mime, entry.ttl, entry.maxHits
                        ) { sent, total ->
                            _ui.update {
                                it.copy(uploadProgress = UploadProgress(1, 1, entry.name, sent, total))
                            }
                        }.also { _ui.update { it.copy(uploadProgress = null) } }.isSuccess
                    }
                }
            }.also { ok ->
                if (!ok) outbox.markFailed(entry.id, "Upload failed")
            }
        } catch (e: Exception) {
            outbox.markFailed(entry.id, e.message ?: "Upload failed")
            false
        }
    }

    /** Drops one outbox entry, deleting its staged bytes. */
    fun removeOutboxEntry(id: String) {
        outbox.remove(id)
        refreshOutbox()
        showToast("Removed from Outbox")
    }

    /** Resets failed entries so the next flush retries them. */
    fun retryOutbox() {
        outbox.list().filter { it.status == OutboxStore.Status.FAILED }.forEach { outbox.markQueued(it.id) }
        refreshOutbox()
        flushOutbox()
    }

    fun requestClipboardPaste() {
        _ui.update { it.copy(pendingClipboardPaste = true) }
    }

    fun consumeClipboardPaste() {
        _ui.update { it.copy(pendingClipboardPaste = false) }
    }

    fun addNote(text: String, maxHits: Int = 0, subKind: String = "", secret: Boolean = false) {
        if (text.isBlank()) return
        val target = _ui.value.paired
        if (target == null || _ui.value.status != ConnStatus.CONNECTED) {
            val added = enqueueToOutbox(SharePayload(text = text), 0, maxHits, false)
            if (added > 0) showToast("Saved to Outbox — sends when your PC is reachable")
            return
        }
        viewModelScope.launch {
            api.addNote(target.url, text.trim(), maxHits = maxHits, subKind = subKind, secret = secret).onSuccess {
                showToast("Added to shelf")
                refreshState()
            }.onFailure {
                // Connectivity may have dropped mid-action; keep the note safe.
                val added = enqueueToOutbox(SharePayload(text = text), 0, maxHits, false)
                showToast(if (added > 0) "Saved to Outbox — will retry" else (it.message ?: "Failed to add note"))
            }
        }
    }

    fun revealNote(item: ShelfItem) {
        val target = _ui.value.paired ?: return
        viewModelScope.launch {
            api.revealNote(target.url, item.id).onSuccess { (text, burned) ->
                _ui.update { it.copy(revealedNotes = it.revealedNotes + (item.id to text)) }
                if (burned) refreshState()
            }.onFailure {
                showToast(it.message ?: "Could not reveal note")
            }
        }
    }

    private sealed class DownloadTask(val displayName: String) {
        class Single(
            displayName: String,
            val item: ShelfItem,
            val bundleFile: BundleFile?
        ) : DownloadTask(displayName)

        class Zip(
            displayName: String,
            val ids: List<String>
        ) : DownloadTask(displayName)
    }

    private val downloadQueue = ArrayDeque<DownloadTask>()
    private var downloadJob: Job? = null

    fun cancelDownload() {
        downloadQueue.clear()
        downloadJob?.cancel()
        downloadJob = null
        _ui.update { it.copy(downloadProgress = null) }
        showToast("Download cancelled")
    }

    fun dismissLockedDownload() {
        _ui.update { it.copy(lockedDownloadItem = null) }
    }

    fun unlockAndRetryDownload(password: String) {
        val target = _ui.value.paired ?: return
        val pending = _ui.value.lockedDownloadItem ?: return
        _ui.update { it.copy(lockedDownloadItem = null) }
        viewModelScope.launch {
            api.unlockItem(target.url, pending.first.id, password)
                .onSuccess {
                    downloadItem(pending.first, pending.second)
                }
                .onFailure {
                    showToast(it.message ?: "Wrong password")
                }
        }
    }

    private fun enqueueDownload(task: DownloadTask) {
        downloadQueue.addLast(task)
        if (downloadJob?.isActive == true) {
            _ui.update { st ->
                st.downloadProgress?.let { dp ->
                    st.copy(downloadProgress = dp.copy(queuedCount = downloadQueue.size))
                } ?: st
            }
            showToast("Queued: ${task.displayName}")
            return
        }
        processNextDownload()
    }

    private fun processNextDownload() {
        val target = _ui.value.paired ?: run {
            downloadQueue.clear()
            return
        }
        val task = downloadQueue.removeFirstOrNull() ?: run {
            _ui.update { it.copy(downloadProgress = null) }
            return
        }
        downloadJob = viewModelScope.launch {
            _ui.update {
                it.copy(downloadProgress = DownloadProgress(task.displayName, 0L, -1L, downloadQueue.size))
            }
            try {
                val onProg: (Long, Long) -> Unit = { received, total ->
                    _ui.update { st ->
                        st.copy(downloadProgress = DownloadProgress(task.displayName, received, total, downloadQueue.size))
                    }
                }
                val res = when (task) {
                    is DownloadTask.Single -> api.downloadToDownloads(getApplication(), target.url, task.item, task.bundleFile, onProg)
                    is DownloadTask.Zip -> api.downloadSelectedZip(getApplication(), target.url, task.ids, onProg)
                }
                res.onSuccess { savedName ->
                    showToast("Saved to Downloads/Shelf/$savedName")
                }.onFailure { err ->
                    when (err) {
                        is ItemLockedException -> {
                            if (task is DownloadTask.Single) {
                                _ui.update { it.copy(lockedDownloadItem = task.item to task.bundleFile) }
                            } else {
                                showToast("Item is password protected")
                            }
                        }
                        is kotlinx.coroutines.CancellationException -> Unit
                        else -> showToast(err.message ?: "Download failed")
                    }
                }
            } finally {
                if (downloadQueue.isNotEmpty()) {
                    processNextDownload()
                } else {
                    _ui.update { it.copy(downloadProgress = null) }
                }
            }
        }
    }

    fun downloadItem(item: ShelfItem, bundleFile: BundleFile? = null) {
        val displayName = bundleFile?.name?.let { java.io.File(it).name }
            ?: if (item.kind == "bundle") "${item.name.ifBlank { "bundle" }}.zip"
            else item.name.ifBlank { "shelf-${item.id}" }
        enqueueDownload(DownloadTask.Single(displayName, item, bundleFile))
    }

    fun loadAudit() {
        val target = _ui.value.paired ?: return
        viewModelScope.launch {
            api.fetchAudit(target.url).onSuccess { list ->
                _ui.update { it.copy(auditEvents = list) }
            }
        }
    }

    fun deleteItem(item: ShelfItem) {
        val target = _ui.value.paired ?: return
        viewModelScope.launch {
            api.deleteItem(target.url, item.id).onSuccess {
                refreshState()
            }.onFailure {
                showToast(it.message ?: "Delete failed")
            }
        }
    }

    fun toggleSelect(id: String) {
        _ui.update { st ->
            val next = if (id in st.selectedIds) st.selectedIds - id else st.selectedIds + id
            st.copy(selectedIds = next)
        }
    }

    fun clearSelection() {
        _ui.update { it.copy(selectedIds = emptySet()) }
    }

    fun downloadSelected() {
        val ids = _ui.value.selectedIds.toList()
        if (ids.isEmpty()) return
        clearSelection()
        enqueueDownload(DownloadTask.Zip("shelf-selected.zip (${ids.size} items)", ids))
    }

    fun downloadAllZip() {
        enqueueDownload(DownloadTask.Zip("shelf.zip", emptyList()))
    }

    fun setAccentHex(hex: Long) {
        prefs.setAccentHex(hex)
        _ui.update { it.copy(accentHex = hex) }
    }

    fun setCompactRows(v: Boolean) {
        prefs.setCompactRows(v)
        _ui.update { it.copy(compactRows = v) }
    }

    fun setShowLiveStrip(v: Boolean) {
        prefs.setShowLiveStrip(v)
        _ui.update { it.copy(showLiveStrip = v) }
    }

    fun setAutoConnect(v: Boolean) {
        prefs.setAutoConnect(v)
        _ui.update { it.copy(autoConnect = v) }
    }

    fun setRememberPin(v: Boolean) {
        prefs.setRememberPin(v)
        _ui.update { it.copy(rememberPin = v) }
    }

    fun deleteSelected() {
        val target = _ui.value.paired ?: return
        val ids = _ui.value.selectedIds.toList()
        if (ids.isEmpty()) return
        clearSelection()
        viewModelScope.launch {
            ids.forEach { id -> api.deleteItem(target.url, id) }
            showToast("Removed ${ids.size} item(s)")
            refreshState()
        }
    }

    fun showToast(msg: String) {
        _ui.update { it.copy(toastMessage = msg) }
    }

    fun clearToast() {
        _ui.update { it.copy(toastMessage = null) }
    }

    private fun normalizeUrl(raw: String): String? {
        var s = raw.trim()
        if (s.isEmpty()) return null
        if (!s.startsWith("http://") && !s.startsWith("https://")) {
            s = "http://$s"
        }
        return s.trimEnd('/')
    }

    override fun onCleared() {
        closeSse()
        super.onCleared()
    }
}
