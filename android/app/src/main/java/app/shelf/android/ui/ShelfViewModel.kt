package app.shelf.android.ui

import android.app.Application
import android.net.Uri
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import app.shelf.android.data.LanDiscovery
import app.shelf.android.data.PinRequiredException
import app.shelf.android.data.PrefsStore
import app.shelf.android.data.ShelfApiClient
import app.shelf.android.model.DiscoveredServer
import app.shelf.android.model.ItemFilter
import app.shelf.android.model.PairedServer
import app.shelf.android.model.SharePayload
import app.shelf.android.model.ShelfItem
import app.shelf.android.model.ShelfState
import app.shelf.android.model.UploadProgress
import app.shelf.android.model.BundleFile
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import java.io.Closeable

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
    val pendingShare: SharePayload? = null,
    val pendingClipboardPaste: Boolean = false,
    val toastMessage: String? = null,
    val revealedNotes: Map<String, String> = emptyMap(),
    val selectedIds: Set<String> = emptySet(),
    val accentHex: Long = 0xFFFF6A2CL,
    val compactRows: Boolean = false,
    val showLiveStrip: Boolean = true,
    val autoConnect: Boolean = true,
    val rememberPin: Boolean = true
)

class ShelfViewModel(application: Application) : AndroidViewModel(application) {
    val prefs = PrefsStore(application)
    val api = ShelfApiClient(prefs)

    private val _ui = MutableStateFlow(
        ShelfUiState(
            paired = prefs.getPairedServer(),
            accentHex = prefs.getAccentHex(),
            compactRows = prefs.getCompactRows(),
            showLiveStrip = prefs.getShowLiveStrip(),
            autoConnect = prefs.getAutoConnect(),
            rememberPin = prefs.getRememberPin()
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
                onConnected(saved, probeRes.getOrThrow())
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
                val updated = PairedServer(name = matched.name, url = matched.url)
                prefs.savePairedServer(updated)
                connectTo(updated)
            } else {
                _ui.update { it.copy(status = ConnStatus.DISCONNECTED) }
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
        _ui.update { it.copy(paired = target, showPairSheet = false) }
        connectTo(target)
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
                }
            }
        }
    }

    private fun onConnected(target: PairedServer, st: ShelfState) {
        _ui.update {
            it.copy(
                status = ConnStatus.CONNECTED,
                paired = target,
                state = st,
                pinError = null,
                showPairSheet = false
            )
        }
        startSse(target.url)
        processPendingShareIfReady()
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

    fun refreshState() {
        val target = _ui.value.paired ?: return
        viewModelScope.launch {
            api.fetchState(target.url, fastProbe = false).onSuccess { st ->
                _ui.update { it.copy(status = ConnStatus.CONNECTED, state = st) }
            }.onFailure { err ->
                if (err is PinRequiredException) {
                    closeSse()
                    _ui.update { it.copy(status = ConnStatus.PIN_REQUIRED) }
                } else {
                    _ui.update { it.copy(status = ConnStatus.DISCONNECTED) }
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

    fun submitPendingShare(ttl: Int = 0, burn: Boolean = false, bundle: Boolean = false) {
        val payload = _ui.value.pendingShare ?: return
        val target = _ui.value.paired ?: return
        if (_ui.value.status != ConnStatus.CONNECTED) {
            showToast("Connect to a PC first")
            return
        }
        _ui.update { it.copy(pendingShare = null) }
        val maxHits = if (burn) 1 else 0
        viewModelScope.launch {
            if (payload.uris.isNotEmpty()) {
                uploadUris(target.url, payload.uris, ttl = ttl, maxHits = maxHits, bundle = bundle)
            } else if (!payload.text.isNullOrBlank()) {
                api.addNote(target.url, payload.text.trim(), ttl = ttl, maxHits = maxHits).onSuccess {
                    showToast("On the shelf")
                    refreshState()
                }.onFailure {
                    showToast(it.message ?: "Failed to share note")
                }
            }
        }
    }

    private fun processPendingShareIfReady() {
        // Pending share stays open in the Share -> Shelf bottom sheet so user can set TTL / burn / bundle.
    }

    fun uploadPickedUris(uris: List<Uri>, ttl: Int = 0, maxHits: Int = 0, bundle: Boolean = false) {
        if (uris.isEmpty()) return
        val target = _ui.value.paired ?: return
        viewModelScope.launch {
            uploadUris(target.url, uris, ttl = ttl, maxHits = maxHits, bundle = bundle)
        }
    }

    private suspend fun uploadUris(
        baseUrl: String,
        uris: List<Uri>,
        ttl: Int = 0,
        maxHits: Int = 0,
        bundle: Boolean = false
    ) {
        val resolver = getApplication<Application>().contentResolver
        if (bundle && uris.size > 1) {
            val res = api.uploadBundleUris(baseUrl, resolver, uris, ttl, maxHits) { sent, total, name ->
                _ui.update {
                    it.copy(
                        uploadProgress = UploadProgress(
                            totalFiles = uris.size,
                            currentIndex = uris.size,
                            currentName = name,
                            bytesSent = sent,
                            totalBytes = total
                        )
                    )
                }
            }
            _ui.update { it.copy(uploadProgress = null) }
            if (res.isSuccess) {
                showToast("On the shelf (${uris.size} bundled)")
                refreshState()
            } else {
                showToast(res.exceptionOrNull()?.message ?: "Upload failed")
            }
            return
        }
        var okCount = 0
        for ((idx, uri) in uris.withIndex()) {
            val res = api.uploadUri(baseUrl, resolver, uri, ttl, maxHits) { sent, total, name ->
                _ui.update {
                    it.copy(
                        uploadProgress = UploadProgress(
                            totalFiles = uris.size,
                            currentIndex = idx + 1,
                            currentName = name,
                            bytesSent = sent,
                            totalBytes = total
                        )
                    )
                }
            }
            if (res.isSuccess) {
                okCount++
            } else {
                showToast(res.exceptionOrNull()?.message ?: "Upload failed")
            }
        }
        _ui.update { it.copy(uploadProgress = null) }
        if (okCount > 0) {
            showToast(if (okCount == 1) "On the shelf" else "Dropped $okCount files")
            refreshState()
        }
    }

    fun requestClipboardPaste() {
        _ui.update { it.copy(pendingClipboardPaste = true) }
    }

    fun consumeClipboardPaste() {
        _ui.update { it.copy(pendingClipboardPaste = false) }
    }

    fun addNote(text: String, maxHits: Int = 0, subKind: String = "", secret: Boolean = false) {
        val target = _ui.value.paired ?: return
        if (text.isBlank()) return
        viewModelScope.launch {
            api.addNote(target.url, text.trim(), maxHits = maxHits, subKind = subKind, secret = secret).onSuccess {
                showToast("Added to shelf")
                refreshState()
            }.onFailure {
                showToast(it.message ?: "Failed to add note")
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

    fun downloadItem(item: ShelfItem, bundleFile: BundleFile? = null) {
        val target = _ui.value.paired ?: return
        viewModelScope.launch {
            showToast("Downloading ${bundleFile?.name ?: item.name}...")
            api.downloadToDownloads(getApplication(), target.url, item, bundleFile)
                .onSuccess { savedName ->
                    showToast("Saved to Downloads/Shelf/$savedName")
                }
                .onFailure {
                    showToast(it.message ?: "Download failed")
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
        val target = _ui.value.paired ?: return
        val ids = _ui.value.selectedIds.toList()
        if (ids.isEmpty()) return
        clearSelection()
        viewModelScope.launch {
            showToast("Downloading ${ids.size} item(s)...")
            api.downloadSelectedZip(getApplication(), target.url, ids)
                .onSuccess { name -> showToast("Saved to Downloads/Shelf/$name") }
                .onFailure { showToast(it.message ?: "Download failed") }
        }
    }

    fun downloadAllZip() {
        val target = _ui.value.paired ?: return
        viewModelScope.launch {
            showToast("Downloading shelf.zip...")
            api.downloadSelectedZip(getApplication(), target.url, emptyList())
                .onSuccess { name -> showToast("Saved to Downloads/Shelf/$name") }
                .onFailure { showToast(it.message ?: "Download failed") }
        }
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
