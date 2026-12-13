package app.shelf.android.ui

import android.Manifest
import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.media.MediaDataSource
import android.media.MediaPlayer
import android.net.Uri
import android.view.SurfaceHolder
import android.view.SurfaceView
import androidx.compose.ui.viewinterop.AndroidView
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import okhttp3.OkHttpClient
import okhttp3.Request
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.ContextCompat
import androidx.core.content.FileProvider
import java.io.File
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.shelf.android.R
import app.shelf.android.data.ShelfApiClient
import app.shelf.android.data.OutboxStore
import app.shelf.android.host.HostedItem
import app.shelf.android.host.PhoneHostManager
import app.shelf.android.host.PhoneHostState
import app.shelf.android.model.*
import kotlinx.coroutines.delay
import java.util.Locale
import kotlin.math.ln
import kotlin.math.pow

private enum class DockTab { SHELF, LIVE, DEVICES, SETTINGS }
private enum class HomeFilter(val label: String) { ALL("All"), FILES("Files"), NOTES("Notes"), LIVE("Live") }

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ShelfApp(vm: ShelfViewModel) {
    val ui by vm.ui.collectAsState()
    val hostState by vm.hostState.collectAsState()
    val context = LocalContext.current
    val accent = shelfAccent()

    var activeTab by remember { mutableStateOf(DockTab.SHELF) }
    var homeFilter by remember { mutableStateOf(HomeFilter.ALL) }
    var fabOpen by remember { mutableStateOf(false) }
    var showNoteSheet by remember { mutableStateOf(false) }
    var showVoiceSheet by remember { mutableStateOf(false) }
    var showQrScanner by remember { mutableStateOf(false) }
    var detailItem by remember { mutableStateOf<ShelfItem?>(null) }
    var fullImageItem by remember { mutableStateOf<ShelfItem?>(null) }
    var streamItem by remember { mutableStateOf<ShelfItem?>(null) }
    var isRefreshing by remember { mutableStateOf(false) }
    var pendingPhotoFile by remember { mutableStateOf<File?>(null) }
    var showOutbox by remember { mutableStateOf(false) }
    var showPhoneHostSheet by remember { mutableStateOf(false) }

    val hostFilePicker = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenMultipleDocuments()
    ) { uris ->
        if (uris.isNotEmpty()) PhoneHostManager.addUris(uris)
    }

    val notifPermLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) {
        vm.startPhoneHost()
        showPhoneHostSheet = true
    }

    fun launchPhoneHost() {
        if (android.os.Build.VERSION.SDK_INT >= android.os.Build.VERSION_CODES.TIRAMISU) {
            val granted = ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) == PackageManager.PERMISSION_GRANTED
            if (!granted) {
                notifPermLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
                return
            }
        }
        vm.startPhoneHost()
        showPhoneHostSheet = true
    }

    val filePicker = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenMultipleDocuments()
    ) { uris ->
        if (uris.isNotEmpty()) vm.uploadPickedUris(uris)
    }

    val folderPicker = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenDocumentTree()
    ) { uri ->
        if (uri != null) vm.uploadFolderTree(uri)
    }

    val cameraLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.TakePicture()
    ) { ok ->
        val file = pendingPhotoFile
        pendingPhotoFile = null
        if (ok && file != null && file.exists()) {
            val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", file)
            vm.uploadPickedUris(listOf(uri))
        } else {
            file?.delete()
        }
    }

    val micPermLauncher = rememberLauncherForActivityResult(
        ActivityResultContracts.RequestPermission()
    ) { granted ->
        if (granted) showVoiceSheet = true
        else vm.showToast("Microphone permission required for voice memos")
    }

    fun pasteFromClipboard() {
        val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as? ClipboardManager
        val clip = cm?.primaryClip
        if (clip == null || clip.itemCount == 0) {
            vm.showToast("Clipboard is empty")
            return
        }
        val item = clip.getItemAt(0)
        val uri = item.uri
        if (uri != null) {
            vm.uploadPickedUris(listOf(uri))
            return
        }
        val txt = item.coerceToText(context)?.toString().orEmpty()
        if (txt.isNotBlank()) {
            vm.addNote(txt)
        } else {
            vm.showToast("Clipboard is empty")
        }
    }

    val windowFocus = androidx.compose.ui.platform.LocalWindowInfo.current.isWindowFocused
    LaunchedEffect(ui.pendingClipboardPaste, windowFocus) {
        // Works offline too: files/notes are staged in the outbox.
        if (ui.pendingClipboardPaste && windowFocus) {
            vm.consumeClipboardPaste()
            pasteFromClipboard()
        }
    }

    LaunchedEffect(ui.toastMessage) {
        if (ui.toastMessage != null) {
            delay(2000)
            vm.clearToast()
        }
    }

    LaunchedEffect(isRefreshing) {
        if (isRefreshing) {
            vm.refreshState()
            delay(450)
            isRefreshing = false
        }
    }

    // "Open the app → sync": every time the app comes back to the foreground,
    // reconnect (which drains the outbox on success). This is the only wake-up;
    // there is no background service or scheduler, by design.
    val lifecycleOwner = androidx.lifecycle.compose.LocalLifecycleOwner.current
    DisposableEffect(lifecycleOwner) {
        val observer = androidx.lifecycle.LifecycleEventObserver { _, event ->
            if (event == androidx.lifecycle.Lifecycle.Event.ON_RESUME || event == androidx.lifecycle.Lifecycle.Event.ON_START) {
                if (ui.paired != null && ui.status == ConnStatus.DISCONNECTED) vm.autoConnect()
                else if (ui.paired != null && ui.outbox.isNotEmpty()) vm.flushOutbox()
            }
        }
        lifecycleOwner.lifecycle.addObserver(observer)
        onDispose { lifecycleOwner.lifecycle.removeObserver(observer) }
    }

    Box(
        modifier = Modifier
            .fillMaxSize()
            .background(ShelfColors.Bg)
    ) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
        ) {
            // Upload progress banner
            AnimatedVisibility(visible = ui.uploadProgress != null) {
                ui.uploadProgress?.let { prog ->
                    Surface(
                        color = ShelfColors.Surface,
                        border = BorderStroke(1.dp, ShelfColors.Border),
                        shape = RoundedCornerShape(16.dp),
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 6.dp)
                    ) {
                        Column(modifier = Modifier.padding(12.dp)) {
                            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                                Text(
                                    text = "Dropping (${prog.currentIndex}/${prog.totalFiles}): ${prog.currentName}",
                                    color = ShelfColors.Text,
                                    fontSize = 12.5.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f)
                                )
                                Text(
                                    text = "${(prog.fraction * 100).toInt()}%",
                                    color = accent,
                                    fontSize = 12.sp,
                                    fontFamily = FontFamily.Monospace
                                )
                            }
                            Spacer(Modifier.height(7.dp))
                            LinearProgressIndicator(
                                progress = { prog.fraction },
                                modifier = Modifier.fillMaxWidth().height(4.dp).clip(CircleShape),
                                color = accent,
                                trackColor = ShelfColors.Border
                            )
                        }
                    }
                }
            }

            // Download progress banner
            AnimatedVisibility(visible = ui.downloadProgress != null) {
                ui.downloadProgress?.let { prog ->
                    Surface(
                        color = ShelfColors.Surface,
                        border = BorderStroke(1.dp, ShelfColors.Border),
                        shape = RoundedCornerShape(16.dp),
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 16.dp, vertical = 6.dp)
                    ) {
                        Column(modifier = Modifier.padding(12.dp)) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween,
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Text(
                                    text = if (prog.queuedCount > 0) "Pulling (+${prog.queuedCount} queued): ${prog.name}" else "Pulling: ${prog.name}",
                                    color = ShelfColors.Text,
                                    fontSize = 12.5.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f)
                                )
                                Spacer(Modifier.width(8.dp))
                                Text(
                                    text = if (prog.knownTotal) {
                                        "${(prog.fraction * 100).toInt()}% · ${formatBytes(prog.bytesReceived)} / ${formatBytes(prog.totalBytes)}"
                                    } else {
                                        formatBytes(prog.bytesReceived)
                                    },
                                    color = accent,
                                    fontSize = 11.5.sp,
                                    fontFamily = FontFamily.Monospace
                                )
                                Spacer(Modifier.width(8.dp))
                                Icon(
                                    imageVector = Icons.Outlined.Close,
                                    contentDescription = "Cancel download",
                                    tint = ShelfColors.Muted,
                                    modifier = Modifier
                                        .size(18.dp)
                                        .clickable { vm.cancelDownload() }
                                )
                            }
                            Spacer(Modifier.height(7.dp))
                            if (prog.knownTotal) {
                                LinearProgressIndicator(
                                    progress = { prog.fraction },
                                    modifier = Modifier.fillMaxWidth().height(4.dp).clip(CircleShape),
                                    color = accent,
                                    trackColor = ShelfColors.Border
                                )
                            } else {
                                LinearProgressIndicator(
                                    modifier = Modifier.fillMaxWidth().height(4.dp).clip(CircleShape),
                                    color = accent,
                                    trackColor = ShelfColors.Border
                                )
                            }
                        }
                    }
                }
            }

            Box(modifier = Modifier.weight(1f).fillMaxWidth()) {
                when (activeTab) {
                    DockTab.SHELF -> ShelfHomeTab(
                        ui = ui,
                        hostState = hostState,
                        vm = vm,
                        filter = homeFilter,
                        onFilter = { homeFilter = it },
                        isRefreshing = isRefreshing,
                        onRefresh = { isRefreshing = true },
                        onOpenItem = { detailItem = it },
                        onOpenPair = { vm.setShowPairSheet(true) },
                        onOpenOutbox = { showOutbox = true },
                        onOpenPhoneHost = {
                            if (hostState.running) showPhoneHostSheet = true else launchPhoneHost()
                        },
                        onStartPhoneHost = { launchPhoneHost() },
                        onPickFiles = {
                            if (hostState.running) hostFilePicker.launch(arrayOf("*/*"))
                            else filePicker.launch(arrayOf("*/*"))
                        },
                        onPickFolder = { folderPicker.launch(null) },
                        onSnapPhoto = {
                            val photoFile = File(context.cacheDir, "snap-${System.currentTimeMillis()}.jpg")
                            pendingPhotoFile = photoFile
                            val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", photoFile)
                            cameraLauncher.launch(uri)
                        },
                        onVoiceMemo = {
                            val granted = ContextCompat.checkSelfPermission(context, Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED
                            if (granted) showVoiceSheet = true else micPermLauncher.launch(Manifest.permission.RECORD_AUDIO)
                        },
                        onPasteClipboard = { pasteFromClipboard() },
                        onNewNote = { showNoteSheet = true }
                    )
                    DockTab.LIVE -> LiveSyncTab(
                        ui = ui,
                        vm = vm,
                        onOpenItem = { detailItem = it }
                    )
                    DockTab.DEVICES -> DevicesTab(
                        ui = ui,
                        hostState = hostState,
                        vm = vm,
                        onScanQr = { showQrScanner = true },
                        onOpenPair = { vm.setShowPairSheet(true) },
                        onOpenPhoneHost = {
                            if (hostState.running) showPhoneHostSheet = true else launchPhoneHost()
                        }
                    )
                    DockTab.SETTINGS -> SettingsTab(
                        ui = ui,
                        vm = vm
                    )
                }
            }
        }

        // Speed-dial scrim
        AnimatedVisibility(visible = fabOpen, enter = fadeIn(), exit = fadeOut()) {
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .background(Color(0x99000000))
                    .clickable { fabOpen = false }
            )
        }

        // Speed-dial options above FAB
        AnimatedVisibility(
            visible = fabOpen,
            enter = fadeIn() + slideInVertically { it / 2 },
            exit = fadeOut() + slideOutVertically { it / 2 },
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .navigationBarsPadding()
                .padding(bottom = 96.dp)
        ) {
            Column(
                horizontalAlignment = Alignment.CenterHorizontally,
                verticalArrangement = Arrangement.spacedBy(10.dp)
            ) {
                SpeedDialPill(Icons.Outlined.UploadFile, "Upload files") {
                    fabOpen = false
                    // Works offline: staged in the outbox and sent when reachable.
                    filePicker.launch(arrayOf("*/*"))
                }
                SpeedDialPill(Icons.Outlined.CreateNewFolder, "Upload folder") {
                    fabOpen = false
                    folderPicker.launch(null)
                }
                SpeedDialPill(Icons.Outlined.PhotoCamera, "Snap photo") {
                    fabOpen = false
                    val photoFile = File(context.cacheDir, "snap-${System.currentTimeMillis()}.jpg")
                    pendingPhotoFile = photoFile
                    val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", photoFile)
                    cameraLauncher.launch(uri)
                }
                SpeedDialPill(Icons.Outlined.Mic, "Voice memo") {
                    fabOpen = false
                    val granted = ContextCompat.checkSelfPermission(context, Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED
                    if (granted) showVoiceSheet = true else micPermLauncher.launch(Manifest.permission.RECORD_AUDIO)
                }
                SpeedDialPill(Icons.Outlined.ContentPaste, "Paste clipboard") {
                    fabOpen = false
                    pasteFromClipboard()
                }
                SpeedDialPill(Icons.Outlined.EditNote, "New note / card") {
                    fabOpen = false
                    showNoteSheet = true
                }
                SpeedDialPill(Icons.Outlined.QrCodeScanner, "Scan QR") {
                    fabOpen = false
                    showQrScanner = true
                }
            }
        }

        // Bottom Floating Dock or Multi-select Action Bar
        Box(
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .navigationBarsPadding()
                .padding(horizontal = 14.dp, vertical = 12.dp)
        ) {
            if (ui.selectedIds.isNotEmpty()) {
                MultiSelectDock(
                    ui = ui,
                    onDownload = { vm.downloadSelected() },
                    onDelete = { vm.deleteSelected() },
                    onCancel = { vm.clearSelection() }
                )
            } else {
                FloatingDock(
                    activeTab = activeTab,
                    fabOpen = fabOpen,
                    onSelectTab = {
                        fabOpen = false
                        activeTab = it
                    },
                    onToggleFab = { fabOpen = !fabOpen }
                )
            }
        }

        // Top floating pill toast (matching HTML .tt)
        AnimatedVisibility(
            visible = ui.toastMessage != null,
            enter = fadeIn() + slideInVertically { -it },
            exit = fadeOut() + slideOutVertically { -it },
            modifier = Modifier
                .align(Alignment.TopCenter)
                .statusBarsPadding()
                .padding(top = 12.dp)
        ) {
            Surface(
                color = ShelfColors.Text,
                shape = CircleShape,
                shadowElevation = 8.dp
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = 16.dp, vertical = 9.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(7.dp)
                ) {
                    Icon(Icons.Outlined.Check, contentDescription = null, tint = ShelfColors.Bg, modifier = Modifier.size(16.dp))
                    Text(ui.toastMessage.orEmpty(), color = ShelfColors.Bg, fontWeight = FontWeight.SemiBold, fontSize = 13.sp)
                }
            }
        }
    }

    // Sheets & Dialogs
    detailItem?.let { item ->
        val freshItem = ui.state?.items?.firstOrNull { it.id == item.id } ?: item
        val canDelete = ui.state?.me?.let { it.host || it.guestDelete } ?: false
        val isHost = ui.state?.me?.host == true
        val scope = rememberCoroutineScope()
        ItemDetailSheet(
            item = freshItem,
            baseUrl = ui.paired?.url.orEmpty(),
            api = vm.api,
            revealedText = ui.revealedNotes[freshItem.id],
            nowMs = ui.state?.now ?: System.currentTimeMillis(),
            canDelete = canDelete,
            isHost = isHost,
            onDismiss = { detailItem = null },
            onDownload = { vm.downloadItem(freshItem) },
            onDownloadBundleFile = { bf -> vm.downloadItem(freshItem, bf) },
            onRevealNote = { vm.revealNote(freshItem) },
            onCopyText = { txt ->
                copyToClipboard(context, txt)
                vm.showToast("Copied note")
            },
            onCopyLink = {
                val base = ui.paired?.url.orEmpty().trimEnd('/')
                copyToClipboard(context, "$base/dl/${freshItem.id}")
                vm.showToast("Link copied")
            },
            onOpenFullImage = { fullImageItem = freshItem },
            onStreamMedia = { streamItem = freshItem },
            onSetPassword = { pw ->
                val base = ui.paired?.url.orEmpty()
                if (base.isNotEmpty()) {
                    scope.launch {
                        vm.api.setItemPassword(base, freshItem.id, pw)
                            .onSuccess {
                                vm.showToast(if (pw.isBlank()) "Password cleared" else "Password set")
                                vm.refreshState()
                            }
                            .onFailure { vm.showToast(it.message ?: "Failed") }
                    }
                }
            },
            onOpenUrl = { url ->
                runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url))) }
            },
            onDelete = { vm.deleteItem(freshItem) }
        )
    }

    fullImageItem?.let { imgItem ->
        ImagePreviewDialog(
            item = imgItem,
            baseUrl = ui.paired?.url.orEmpty(),
            api = vm.api,
            onDownload = { vm.downloadItem(imgItem) },
            onDismiss = { fullImageItem = null }
        )
    }

    streamItem?.let { mediaItem ->
        StreamMediaDialog(
            item = mediaItem,
            baseUrl = ui.paired?.url.orEmpty(),
            httpClient = vm.api.httpClient,
            onDismiss = { streamItem = null }
        )
    }

    ui.lockedDownloadItem?.let { (lockedItem, _) ->
        var pw by remember(lockedItem.id) { mutableStateOf("") }
        AlertDialog(
            onDismissRequest = { vm.dismissLockedDownload() },
            containerColor = ShelfColors.Surface,
            titleContentColor = ShelfColors.Text,
            textContentColor = ShelfColors.Muted,
            title = { Text("Password Required") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("${lockedItem.name} is protected. Enter its download password:", fontSize = 13.sp)
                    OutlinedTextField(
                        value = pw,
                        onValueChange = { pw = it },
                        placeholder = { Text("Password") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                }
            },
            confirmButton = {
                TextButton(onClick = { vm.unlockAndRetryDownload(pw) }) {
                    Text("Unlock & Download", color = shelfAccent())
                }
            },
            dismissButton = {
                TextButton(onClick = { vm.dismissLockedDownload() }) {
                    Text("Cancel", color = ShelfColors.Muted)
                }
            }
        )
    }

    if (showNoteSheet) {
        NewNoteSheet(
            onDismiss = { showNoteSheet = false },
            onAdd = { text, burn, subKind, secret ->
                vm.addNote(text, maxHits = if (burn) 1 else 0, subKind = subKind, secret = secret)
                showNoteSheet = false
            }
        )
    }

    if (showVoiceSheet) {
        VoiceMemoSheet(
            onDismiss = { showVoiceSheet = false },
            onRecorded = { file ->
                showVoiceSheet = false
                val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", file)
                vm.uploadPickedUris(listOf(uri))
            }
        )
    }

    ui.pendingShare?.let { payload ->
        ShareToShelfSheet(
            payload = payload,
            pcName = ui.paired?.name ?: "No PC paired",
            api = vm.api,
            onDismiss = { vm.clearPendingShare() },
            onDrop = { ttl, burn, bundle -> vm.submitPendingShare(ttl, burn, bundle) },
            onHostOnPhone = { ttl, burn, bundle ->
                vm.hostPendingShare(ttl, burn, bundle)
                showPhoneHostSheet = true
            }
        )
    }

    if (showPhoneHostSheet) {
        PhoneHostSheet(
            hostState = hostState,
            onDismiss = { showPhoneHostSheet = false },
            onCopyUrl = { u ->
                copyToClipboard(context, u)
                vm.showToast("Host URL copied")
            },
            onAddFiles = { hostFilePicker.launch(arrayOf("*/*")) },
            onAddNote = { txt -> PhoneHostManager.addNote(txt) },
            onStopHost = { vm.stopPhoneHost() }
        )
    }

    if (ui.showPairSheet) {
        PairDeviceSheet(
            ui = ui,
            onDismiss = { vm.setShowPairSheet(false) },
            onScanLan = { vm.scanLan() },
            onScanQr = { showQrScanner = true },
            onConnectUrl = { url, name -> vm.pairAndConnect(url, name) },
            onUnpair = { vm.unpair() },
            onSwitchHost = { vm.switchHost(it) },
            onForgetHost = { vm.forgetHost(it) }
        )
    }

    if (showQrScanner) {
        QrScannerDialog(
            onResult = { code ->
                showQrScanner = false
                vm.pairAndConnect(code)
            },
            onDismiss = { showQrScanner = false }
        )
    }

    if (showOutbox) {
        OutboxSheet(
            ui = ui,
            onDismiss = { showOutbox = false },
            onSync = { vm.flushOutbox() },
            onRetry = { vm.retryOutbox() },
            onRemove = { vm.removeOutboxEntry(it) }
        )
    }
}

@Composable
private fun FloatingDock(
    activeTab: DockTab,
    fabOpen: Boolean,
    onSelectTab: (DockTab) -> Unit,
    onToggleFab: () -> Unit
) {
    val accent = shelfAccent()
    val fabRot by animateFloatAsState(if (fabOpen) 45f else 0f, label = "fabRot")

    Box(modifier = Modifier.fillMaxWidth().height(76.dp)) {
        Surface(
            color = ShelfColors.Surface.copy(alpha = 0.95f),
            border = BorderStroke(1.dp, ShelfColors.Border2),
            shape = RoundedCornerShape(24.dp),
            shadowElevation = 12.dp,
            modifier = Modifier
                .align(Alignment.BottomCenter)
                .fillMaxWidth()
                .height(64.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxSize().padding(horizontal = 6.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceAround
            ) {
                DockTabItem(Icons.Outlined.FormatListBulleted, "Shelf", activeTab == DockTab.SHELF) { onSelectTab(DockTab.SHELF) }
                DockTabItem(Icons.Outlined.Sync, "Live", activeTab == DockTab.LIVE) { onSelectTab(DockTab.LIVE) }
                Spacer(Modifier.width(60.dp))
                DockTabItem(Icons.Outlined.Computer, "Devices", activeTab == DockTab.DEVICES) { onSelectTab(DockTab.DEVICES) }
                DockTabItem(Icons.Outlined.Tune, "Settings", activeTab == DockTab.SETTINGS) { onSelectTab(DockTab.SETTINGS) }
            }
        }

        Surface(
            color = if (fabOpen) ShelfColors.Text else accent,
            shape = RoundedCornerShape(19.dp),
            border = BorderStroke(5.dp, ShelfColors.Bg),
            shadowElevation = 10.dp,
            modifier = Modifier
                .align(Alignment.TopCenter)
                .size(60.dp)
                .clip(RoundedCornerShape(19.dp))
                .clickable(onClick = onToggleFab)
        ) {
            Box(contentAlignment = Alignment.Center) {
                Icon(
                    Icons.Outlined.Add,
                    contentDescription = "Add",
                    tint = Color(0xFF1A0D05),
                    modifier = Modifier.size(28.dp).rotate(fabRot)
                )
            }
        }
    }
}

@Composable
private fun DockTabItem(icon: ImageVector, label: String, selected: Boolean, onClick: () -> Unit) {
    val accent = shelfAccent()
    Column(
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center,
        modifier = Modifier
            .width(58.dp)
            .clip(RoundedCornerShape(14.dp))
            .clickable(onClick = onClick)
            .padding(vertical = 6.dp)
    ) {
        Icon(icon, contentDescription = label, tint = if (selected) accent else ShelfColors.Faint, modifier = Modifier.size(21.dp))
        Spacer(Modifier.height(2.dp))
        Text(label, color = if (selected) ShelfColors.Text else ShelfColors.Faint, fontSize = 10.5.sp, fontWeight = FontWeight.Medium)
    }
}

@Composable
private fun MultiSelectDock(
    ui: ShelfUiState,
    onDownload: () -> Unit,
    onDelete: () -> Unit,
    onCancel: () -> Unit
) {
    val accent = shelfAccent()
    val allItems = ui.state?.items.orEmpty()
    val picked = allItems.filter { it.id in ui.selectedIds }
    val hasFiles = picked.any { it.kind == "file" || it.kind == "bundle" }
    val canDelete = ui.state?.me?.let { it.host || it.guestDelete } ?: false

    Surface(
        color = ShelfColors.Surface,
        border = BorderStroke(1.dp, accent.copy(alpha = 0.5f)),
        shape = RoundedCornerShape(22.dp),
        shadowElevation = 12.dp,
        modifier = Modifier.fillMaxWidth().height(64.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxSize().padding(horizontal = 16.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            Text(
                "${ui.selectedIds.size} selected",
                color = accent,
                fontSize = 13.5.sp,
                fontWeight = FontWeight.SemiBold,
                fontFamily = FontFamily.Monospace,
                modifier = Modifier.weight(1f)
            )
            if (hasFiles) {
                Button(
                    onClick = onDownload,
                    shape = RoundedCornerShape(12.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = accent, contentColor = Color(0xFF1A0D05))
                ) {
                    Icon(Icons.Outlined.Download, contentDescription = null, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(5.dp))
                    Text("Download .zip", fontWeight = FontWeight.SemiBold, fontSize = 12.5.sp)
                }
            }
            if (canDelete) {
                IconButton(onClick = onDelete) {
                    Icon(Icons.Outlined.DeleteOutline, contentDescription = "Delete", tint = ShelfColors.Danger)
                }
            }
            IconButton(onClick = onCancel) {
                Icon(Icons.Outlined.Close, contentDescription = "Cancel", tint = ShelfColors.Muted)
            }
        }
    }
}

@Composable
private fun SpeedDialPill(icon: ImageVector, label: String, onClick: () -> Unit) {
    val accent = shelfAccent()
    Surface(
        color = ShelfColors.SurfaceAlt,
        border = BorderStroke(1.dp, ShelfColors.Border2),
        shape = RoundedCornerShape(16.dp),
        shadowElevation = 8.dp,
        modifier = Modifier
            .height(48.dp)
            .clip(RoundedCornerShape(16.dp))
            .clickable(onClick = onClick)
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 18.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(10.dp)
        ) {
            Icon(icon, contentDescription = null, tint = accent, modifier = Modifier.size(19.dp))
            Text(label, color = ShelfColors.Text, fontWeight = FontWeight.SemiBold, fontSize = 14.sp)
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
private fun ShelfHomeTab(
    ui: ShelfUiState,
    hostState: PhoneHostState,
    vm: ShelfViewModel,
    filter: HomeFilter,
    onFilter: (HomeFilter) -> Unit,
    isRefreshing: Boolean,
    onRefresh: () -> Unit,
    onOpenItem: (ShelfItem) -> Unit,
    onOpenPair: () -> Unit,
    onOpenOutbox: () -> Unit,
    onOpenPhoneHost: () -> Unit,
    onStartPhoneHost: () -> Unit,
    onPickFiles: () -> Unit,
    onPickFolder: () -> Unit,
    onSnapPhoto: () -> Unit,
    onVoiceMemo: () -> Unit,
    onPasteClipboard: () -> Unit,
    onNewNote: () -> Unit
) {
    val accent = shelfAccent()
    val context = LocalContext.current

    // Automatically show the Phone Host board when hosting starts while no PC is connected,
    // and let the user switch freely between Remote Shelf and This Phone anytime.
    var viewingPhoneHost by remember { mutableStateOf(hostState.running && ui.status != ConnStatus.CONNECTED) }
    LaunchedEffect(hostState.running) {
        if (hostState.running && ui.status != ConnStatus.CONNECTED) {
            viewingPhoneHost = true
        } else if (!hostState.running && ui.status == ConnStatus.CONNECTED) {
            viewingPhoneHost = false
        }
    }

    val pulseTransition = rememberInfiniteTransition(label = "pulse")
    val pulseAlpha by pulseTransition.animateFloat(
        initialValue = 0.35f,
        targetValue = 1f,
        animationSpec = infiniteRepeatable(tween(950), RepeatMode.Reverse),
        label = "pulseAlpha"
    )
    val refreshSpin by animateFloatAsState(
        targetValue = if (isRefreshing) 360f else 0f,
        animationSpec = tween(550),
        label = "refreshSpin"
    )

    val allItems = ui.state?.items.orEmpty()
    val liveItems = remember(allItems) { allItems.filter { it.watching } }
    val nowMs = ui.state?.now ?: System.currentTimeMillis()

    val filtered = remember(allItems, filter, ui.query) {
        val q = ui.query.trim().lowercase(Locale.getDefault())
        allItems.filter { item ->
            val fOk = when (filter) {
                HomeFilter.ALL -> true
                HomeFilter.FILES -> item.kind == "file" || item.kind == "bundle"
                HomeFilter.NOTES -> item.kind == "note"
                HomeFilter.LIVE -> item.watching
            }
            val qOk = q.isEmpty() ||
                item.name.lowercase(Locale.getDefault()).contains(q) ||
                item.text.lowercase(Locale.getDefault()).contains(q) ||
                item.from.lowercase(Locale.getDefault()).contains(q)
            fOk && qOk
        }
    }

    PullToRefreshBox(
        isRefreshing = isRefreshing,
        onRefresh = onRefresh,
        modifier = Modifier.fillMaxSize()
    ) {
        LazyColumn(
            modifier = Modifier.fillMaxSize(),
            contentPadding = PaddingValues(bottom = 118.dp)
        ) {
            // 1. Studio Header + Mode Switcher
            item(key = "header") {
                Column(modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Row(
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(10.dp)
                        ) {
                            Image(
                                painter = painterResource(R.drawable.ic_shelf_logo),
                                contentDescription = "Shelf",
                                modifier = Modifier.size(34.dp).clip(RoundedCornerShape(10.dp))
                            )
                            Column {
                                Text(
                                    "Shelf",
                                    color = ShelfColors.Text,
                                    fontSize = 21.sp,
                                    fontWeight = FontWeight.Bold,
                                    letterSpacing = (-0.5).sp
                                )
                                Text(
                                    if (viewingPhoneHost) "THIS PHONE · DROPBOARD" else (ui.paired?.name ?: "WI-FI DROPBOARD"),
                                    color = ShelfColors.Muted,
                                    fontSize = 10.sp,
                                    fontFamily = FontFamily.Monospace,
                                    letterSpacing = 0.8.sp
                                )
                            }
                        }
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                            if (ui.outbox.isNotEmpty()) {
                                val queued = ui.outbox.count { it.status != OutboxStore.Status.FAILED }
                                Surface(
                                    color = accent.copy(alpha = 0.14f),
                                    border = BorderStroke(1.dp, accent.copy(alpha = 0.5f)),
                                    shape = RoundedCornerShape(12.dp),
                                    modifier = Modifier.size(38.dp).clip(RoundedCornerShape(12.dp)).clickable { onOpenOutbox() }
                                ) {
                                    Box(contentAlignment = Alignment.Center) {
                                        Icon(Icons.Outlined.CloudUpload, contentDescription = "Outbox", tint = accent, modifier = Modifier.size(19.dp))
                                        if (queued > 0) {
                                            Text(
                                                "$queued",
                                                color = Color(0xFF1A0D05),
                                                fontSize = 9.5.sp,
                                                fontWeight = FontWeight.Bold,
                                                modifier = Modifier
                                                    .align(Alignment.TopEnd)
                                                    .padding(2.dp)
                                                    .background(accent, CircleShape)
                                                    .padding(horizontal = 4.dp)
                                            )
                                        }
                                    }
                                }
                            }
                            Surface(
                                color = if (hostState.running) ShelfColors.Live.copy(alpha = 0.14f) else ShelfColors.Surface,
                                border = BorderStroke(1.dp, if (hostState.running) ShelfColors.Live.copy(alpha = 0.5f) else ShelfColors.Border),
                                shape = RoundedCornerShape(12.dp),
                                modifier = Modifier.size(38.dp).clip(RoundedCornerShape(12.dp)).clickable { onOpenPhoneHost() }
                            ) {
                                Box(contentAlignment = Alignment.Center) {
                                    Icon(
                                        Icons.Outlined.QrCode2,
                                        contentDescription = "Host QR",
                                        tint = if (hostState.running) ShelfColors.Live else ShelfColors.Muted,
                                        modifier = Modifier.size(19.dp)
                                    )
                                }
                            }
                            Surface(
                                color = ShelfColors.Surface,
                                border = BorderStroke(1.dp, ShelfColors.Border),
                                shape = RoundedCornerShape(12.dp),
                                modifier = Modifier.size(38.dp).clip(RoundedCornerShape(12.dp)).clickable {
                                    if (ui.status == ConnStatus.CONNECTED) vm.refreshState() else vm.autoConnect()
                                }
                            ) {
                                Box(contentAlignment = Alignment.Center) {
                                    Icon(
                                        Icons.Outlined.Refresh,
                                        contentDescription = "Refresh",
                                        tint = ShelfColors.Muted,
                                        modifier = Modifier.size(19.dp).rotate(refreshSpin)
                                    )
                                }
                            }
                        }
                    }

                    Spacer(Modifier.height(12.dp))

                    // Animated Board Switcher (Remote Host vs This Phone)
                    Surface(
                        color = ShelfColors.Surface,
                        border = BorderStroke(1.dp, ShelfColors.Border),
                        shape = RoundedCornerShape(14.dp),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Row(modifier = Modifier.padding(4.dp), horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                            val remoteBg by animateColorAsState(
                                if (!viewingPhoneHost) ShelfColors.SurfaceAlt else Color.Transparent,
                                label = "remoteBg"
                            )
                            val phoneBg by animateColorAsState(
                                if (viewingPhoneHost) ShelfColors.SurfaceAlt else Color.Transparent,
                                label = "phoneBg"
                            )
                            Surface(
                                color = remoteBg,
                                border = if (!viewingPhoneHost) BorderStroke(1.dp, ShelfColors.Border2) else null,
                                shape = RoundedCornerShape(10.dp),
                                modifier = Modifier.weight(1f).clip(RoundedCornerShape(10.dp)).clickable { viewingPhoneHost = false }
                            ) {
                                Row(
                                    modifier = Modifier.padding(vertical = 9.dp, horizontal = 10.dp),
                                    horizontalArrangement = Arrangement.Center,
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    val dot = if (ui.status == ConnStatus.CONNECTED) ShelfColors.Live else ShelfColors.Faint
                                    Box(modifier = Modifier.size(7.dp).clip(CircleShape).background(dot))
                                    Spacer(Modifier.width(7.dp))
                                    Text(
                                        ui.paired?.name ?: "Remote Shelf",
                                        color = if (!viewingPhoneHost) ShelfColors.Text else ShelfColors.Muted,
                                        fontSize = 12.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
                            Surface(
                                color = phoneBg,
                                border = if (viewingPhoneHost) BorderStroke(1.dp, if (hostState.running) ShelfColors.Live.copy(alpha = 0.45f) else ShelfColors.Border2) else null,
                                shape = RoundedCornerShape(10.dp),
                                modifier = Modifier.weight(1f).clip(RoundedCornerShape(10.dp)).clickable { viewingPhoneHost = true }
                            ) {
                                Row(
                                    modifier = Modifier.padding(vertical = 9.dp, horizontal = 10.dp),
                                    horizontalArrangement = Arrangement.Center,
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Box(
                                        modifier = Modifier
                                            .size(7.dp)
                                            .clip(CircleShape)
                                            .background(if (hostState.running) ShelfColors.Live.copy(alpha = pulseAlpha) else ShelfColors.Faint)
                                    )
                                    Spacer(Modifier.width(7.dp))
                                    Text(
                                        if (hostState.running) "This Phone · ${hostState.items.size}" else "This Phone",
                                        color = if (viewingPhoneHost) ShelfColors.Text else ShelfColors.Muted,
                                        fontSize = 12.5.sp,
                                        fontWeight = FontWeight.SemiBold,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                }
                            }
                        }
                    }
                }
            }

            // 2. Hero Card (Animated Content between Phone Host & Remote Shelf)
            item(key = "hero") {
                AnimatedContent(
                    targetState = viewingPhoneHost,
                    transitionSpec = { fadeIn(tween(200)) togetherWith fadeOut(tween(150)) },
                    label = "heroMode"
                ) { isPhoneMode ->
                    if (isPhoneMode) {
                        PhoneHostHeroCard(
                            hostState = hostState,
                            pulseAlpha = pulseAlpha,
                            onStart = onStartPhoneHost,
                            onOpenQr = onOpenPhoneHost,
                            onCopyUrl = { u ->
                                copyToClipboard(context, u)
                                vm.showToast("Host URL copied")
                            },
                            onStop = { vm.stopPhoneHost() }
                        )
                    } else {
                        RemoteHostHeroCard(
                            ui = ui,
                            pulseAlpha = pulseAlpha,
                            onOpenPair = onOpenPair
                        )
                    }
                }
            }

            // 3. Quick Action Strip (Instant Drop / Host Controls)
            if (viewingPhoneHost && hostState.running || (!viewingPhoneHost && ui.status == ConnStatus.CONNECTED)) {
                item(key = "quick_actions") {
                    LazyRow(
                        contentPadding = PaddingValues(horizontal = 16.dp, vertical = 10.dp),
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        item { QuickActionChip(Icons.Outlined.UploadFile, "Files", accent, onPickFiles) }
                        if (!viewingPhoneHost) {
                            item { QuickActionChip(Icons.Outlined.CreateNewFolder, "Folder", accent, onPickFolder) }
                        }
                        item { QuickActionChip(Icons.Outlined.PhotoCamera, "Snap", ShelfColors.Text, onSnapPhoto) }
                        item { QuickActionChip(Icons.Outlined.Mic, "Voice", ShelfColors.Text, onVoiceMemo) }
                        item { QuickActionChip(Icons.Outlined.ContentPaste, "Paste", ShelfColors.Text, onPasteClipboard) }
                        item { QuickActionChip(Icons.Outlined.EditNote, "Note", ShelfColors.Text, onNewNote) }
                    }
                }
            }

            // 4. Board Body
            if (viewingPhoneHost) {
                if (!hostState.running) {
                    item(key = "phone_idle") {
                        Column(
                            modifier = Modifier.fillMaxWidth().padding(horizontal = 24.dp, vertical = 28.dp),
                            horizontalAlignment = Alignment.CenterHorizontally
                        ) {
                            Icon(Icons.Outlined.WifiTethering, contentDescription = null, tint = accent, modifier = Modifier.size(44.dp))
                            Spacer(Modifier.height(10.dp))
                            Text(
                                "Share from this phone to any screen",
                                color = ShelfColors.Text,
                                fontSize = 16.sp,
                                fontWeight = FontWeight.SemiBold,
                                textAlign = TextAlign.Center
                            )
                            Spacer(Modifier.height(4.dp))
                            Text(
                                "Start hosting to open a local dropboard. Friends on Wi-Fi can scan your QR and pull files in any browser — no app needed.",
                                color = ShelfColors.Muted,
                                fontSize = 13.sp,
                                textAlign = TextAlign.Center,
                                lineHeight = 19.sp
                            )
                        }
                    }
                } else {
                    item(key = "hosted_hdr") {
                        SectionHeader(
                            title = "Hosted on this phone",
                            dotColor = ShelfColors.Live,
                            actionText = if (hostState.items.isNotEmpty()) "Clear all" else "Add files",
                            onAction = {
                                if (hostState.items.isNotEmpty()) PhoneHostManager.clearAll() else onPickFiles()
                            }
                        )
                    }
                    if (hostState.items.isEmpty()) {
                        item(key = "hosted_empty") {
                            Surface(
                                color = ShelfColors.Surface,
                                border = BorderStroke(1.dp, ShelfColors.Border),
                                shape = RoundedCornerShape(18.dp),
                                modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 6.dp).clickable(onClick = onPickFiles)
                            ) {
                                Column(
                                    modifier = Modifier.padding(24.dp),
                                    horizontalAlignment = Alignment.CenterHorizontally
                                ) {
                                    Icon(Icons.Outlined.AddCircleOutline, contentDescription = null, tint = accent, modifier = Modifier.size(32.dp))
                                    Spacer(Modifier.height(8.dp))
                                    Text("Tap to add files or share from Gallery", color = ShelfColors.Text, fontWeight = FontWeight.Medium, fontSize = 14.sp)
                                    Text("Anyone with your QR or URL can pull immediately", color = ShelfColors.Muted, fontSize = 12.sp)
                                }
                            }
                        }
                    } else {
                        items(hostState.items, key = { "host_${it.id}" }) { hItem ->
                            HostedFeedRow(
                                item = hItem,
                                nowMs = System.currentTimeMillis(),
                                onOpen = {
                                    if (hItem.kind == "note") {
                                        val txt = hItem.text.trim()
                                        if (Regex("^https?://\\S+$", RegexOption.IGNORE_CASE).matches(txt)) {
                                            runCatching { context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(txt))) }
                                        } else {
                                            copyToClipboard(context, txt)
                                            vm.showToast("Copied note")
                                        }
                                    } else {
                                        val viewUri = when {
                                            hItem.uri != null -> hItem.uri
                                            hItem.file != null && hItem.file.exists() ->
                                                FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", hItem.file)
                                            else -> null
                                        }
                                        if (viewUri != null) {
                                            val intent = Intent(Intent.ACTION_VIEW).apply {
                                                setDataAndType(viewUri, context.contentResolver.getType(viewUri) ?: "*/*")
                                                addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
                                            }
                                            runCatching { context.startActivity(intent) }
                                                .onFailure { vm.saveHostedItem(hItem) }
                                        }
                                    }
                                },
                                onSave = { vm.saveHostedItem(hItem) },
                                onRemove = { PhoneHostManager.removeItem(hItem.id) },
                                modifier = Modifier.animateItem()
                            )
                        }
                    }
                }
            } else {
                // Remote Shelf Mode
                if (ui.status != ConnStatus.CONNECTED) {
                    item(key = "remote_status") {
                        Box(modifier = Modifier.padding(top = 12.dp)) {
                            when (ui.status) {
                                ConnStatus.CONNECTING -> StatusCenterCard("Connecting...", ui.paired?.url ?: "Searching Wi-Fi", true, "Switch PC", onOpenPair)
                                ConnStatus.PIN_REQUIRED -> PinUnlockCard(ui.paired?.name ?: "Shelf PC", ui.pinError, vm::submitPin, onOpenPair)
                                ConnStatus.DISCONNECTED -> StatusCenterCard("${ui.paired?.name ?: "PC"} is offline", "Open Shelf on your PC on the same Wi-Fi, or host directly from this phone.", false, "Retry", { vm.autoConnect() }, "Switch PC", onOpenPair)
                                ConnStatus.UNPAIRED -> StatusCenterCard("Pair your PC once", "Scan the QR code in Shelf on your PC or pick it from Wi-Fi.", false, "Connect to PC", onOpenPair)
                                else -> {}
                            }
                        }
                    }
                } else {
                    if (ui.showLiveStrip && liveItems.isNotEmpty()) {
                        item(key = "live_strip") {
                            SectionHeader(
                                title = "Live now",
                                dotColor = accent,
                                actionText = "${liveItems.size} syncing",
                                onAction = { onFilter(HomeFilter.LIVE) }
                            )
                            LazyRow(
                                contentPadding = PaddingValues(horizontal = 16.dp),
                                horizontalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                items(liveItems, key = { "live_${it.id}" }) { item ->
                                    LiveNowCard(
                                        item = item,
                                        nowMs = nowMs,
                                        onGetLatest = { vm.downloadItem(item) },
                                        onClick = { onOpenItem(item) }
                                    )
                                }
                            }
                        }
                    }

                    item(key = "search_filters") {
                        SectionHeader(
                            title = "Shelf",
                            actionText = if (allItems.any { it.kind != "note" }) "Download all" else null,
                            onAction = { vm.downloadAllZip() }
                        )
                        OutlinedTextField(
                            value = ui.query,
                            onValueChange = vm::setQuery,
                            placeholder = { Text("Search files, notes, devices…", color = ShelfColors.Muted, fontSize = 14.sp) },
                            leadingIcon = { Icon(Icons.Outlined.Search, contentDescription = null, tint = ShelfColors.Muted, modifier = Modifier.size(19.dp)) },
                            trailingIcon = {
                                if (ui.query.isNotEmpty()) {
                                    IconButton(onClick = { vm.setQuery("") }) {
                                        Icon(Icons.Outlined.Close, contentDescription = "Clear", tint = ShelfColors.Muted, modifier = Modifier.size(16.dp))
                                    }
                                }
                            },
                            singleLine = true,
                            shape = RoundedCornerShape(15.dp),
                            colors = OutlinedTextFieldDefaults.colors(
                                focusedContainerColor = ShelfColors.Surface,
                                unfocusedContainerColor = ShelfColors.Surface,
                                focusedBorderColor = accent,
                                unfocusedBorderColor = ShelfColors.Border,
                                focusedTextColor = ShelfColors.Text,
                                unfocusedTextColor = ShelfColors.Text
                            ),
                            modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp)
                        )
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .horizontalScroll(rememberScrollState())
                                .padding(horizontal = 16.dp, vertical = 12.dp),
                            horizontalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            HomeFilter.entries.forEach { f ->
                                val cnt = when (f) {
                                    HomeFilter.ALL -> allItems.size
                                    HomeFilter.FILES -> allItems.count { it.kind == "file" || it.kind == "bundle" }
                                    HomeFilter.NOTES -> allItems.count { it.kind == "note" }
                                    HomeFilter.LIVE -> allItems.count { it.watching }
                                }
                                val sel = filter == f
                                val chipBg by animateColorAsState(if (sel) ShelfColors.Text else ShelfColors.Surface, label = "chipBg")
                                Surface(
                                    shape = CircleShape,
                                    color = chipBg,
                                    border = BorderStroke(1.dp, if (sel) ShelfColors.Text else ShelfColors.Border),
                                    modifier = Modifier.height(34.dp).clip(CircleShape).clickable { onFilter(f) }
                                ) {
                                    Row(
                                        modifier = Modifier.padding(horizontal = 14.dp),
                                        verticalAlignment = Alignment.CenterVertically,
                                        horizontalArrangement = Arrangement.spacedBy(6.dp)
                                    ) {
                                        Text(f.label, color = if (sel) ShelfColors.Bg else ShelfColors.Muted, fontWeight = FontWeight.Medium, fontSize = 13.sp)
                                        Text("$cnt", color = if (sel) Color(0xFF6B6A62) else ShelfColors.Faint, fontSize = 10.5.sp, fontFamily = FontFamily.Monospace)
                                    }
                                }
                            }
                        }
                    }

                    if (filtered.isEmpty()) {
                        item(key = "empty") {
                            Text(
                                text = if (allItems.isEmpty()) "NOTHING ON THE SHELF YET" else "NO MATCHING ITEMS",
                                color = ShelfColors.Faint,
                                fontSize = 11.5.sp,
                                fontFamily = FontFamily.Monospace,
                                textAlign = TextAlign.Center,
                                modifier = Modifier.fillMaxWidth().padding(vertical = 42.dp)
                            )
                        }
                    } else {
                        val grouped = filtered.groupBy { timeBucket(nowMs - it.time) }
                        grouped.forEach { (bucket, groupItems) ->
                            item(key = "grp_$bucket") {
                                Text(
                                    text = bucket,
                                    color = ShelfColors.Faint,
                                    fontSize = 11.5.sp,
                                    fontFamily = FontFamily.Monospace,
                                    letterSpacing = 1.sp,
                                    modifier = Modifier.padding(start = 20.dp, end = 20.dp, top = 10.dp, bottom = 6.dp)
                                )
                            }
                            items(groupItems, key = { it.id }) { item ->
                                val isSelecting = ui.selectedIds.isNotEmpty()
                                val isSelected = item.id in ui.selectedIds
                                Box(modifier = Modifier.animateItem()) {
                                    ShelfFeedRow(
                                        item = item,
                                        baseUrl = ui.paired?.url.orEmpty(),
                                        api = vm.api,
                                        revealedText = ui.revealedNotes[item.id],
                                        nowMs = nowMs,
                                        compact = ui.compactRows,
                                        isSelected = isSelected,
                                        canDelete = ui.state?.me?.let { it.host || it.guestDelete } ?: false,
                                        onClick = {
                                            if (isSelecting) vm.toggleSelect(item.id) else onOpenItem(item)
                                        },
                                        onLongClick = { vm.toggleSelect(item.id) },
                                        onAction = {
                                            if (item.kind == "note") {
                                                val txt = (ui.revealedNotes[item.id] ?: item.text).trim()
                                                if (txt.isBlank() && item.maxHits > 0) vm.revealNote(item)
                                                else {
                                                    copyToClipboard(context, txt)
                                                    vm.showToast("Copied note")
                                                }
                                            } else {
                                                vm.downloadItem(item)
                                            }
                                        },
                                        onDelete = { vm.deleteItem(item) }
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun RemoteHostHeroCard(
    ui: ShelfUiState,
    pulseAlpha: Float,
    onOpenPair: () -> Unit
) {
    val accent = shelfAccent()
    val dotColor = when (ui.status) {
        ConnStatus.CONNECTED -> ShelfColors.Live.copy(alpha = pulseAlpha)
        ConnStatus.CONNECTING, ConnStatus.PIN_REQUIRED -> accent
        ConnStatus.DISCONNECTED -> ShelfColors.Danger
        ConnStatus.UNPAIRED -> ShelfColors.Faint
    }
    val pcTitle = when (ui.status) {
        ConnStatus.UNPAIRED -> "Tap to pair your PC"
        ConnStatus.DISCONNECTED ->
            if (ui.state != null && ui.offlineCacheAt > 0)
                "${ui.paired?.name ?: "PC"} · offline · cached"
            else "${ui.paired?.name ?: "PC"} · offline"
        ConnStatus.PIN_REQUIRED -> "${ui.paired?.name ?: "PC"} · PIN required"
        ConnStatus.CONNECTING -> "Connecting to ${ui.paired?.name ?: "Shelf"}..."
        ConnStatus.CONNECTED -> ui.paired?.name ?: "Shelf PC"
    }
    val used = ui.state?.storage?.used ?: 0L
    val maxStor = ui.state?.storage?.maxStorage ?: 0L
    val targetFrac = if (maxStor > 0) (used.toFloat() / maxStor.toFloat()).coerceIn(0.04f, 1f) else if (used > 0) 0.14f else 0f
    val animFrac by animateFloatAsState(targetFrac, tween(450), label = "storageFrac")
    val hasTls = !ui.paired?.fingerprint.isNullOrBlank()

    Surface(
        color = ShelfColors.Surface,
        border = BorderStroke(1.dp, if (ui.status == ConnStatus.CONNECTED) ShelfColors.Border2 else ShelfColors.Border),
        shape = RoundedCornerShape(20.dp),
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 4.dp)
            .clip(RoundedCornerShape(20.dp))
            .clickable(onClick = onOpenPair)
    ) {
        Box(
            modifier = Modifier.background(
                Brush.linearGradient(
                    listOf(
                        if (ui.status == ConnStatus.CONNECTED) accent.copy(alpha = 0.08f) else Color.Transparent,
                        ShelfColors.Surface
                    )
                )
            )
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 15.dp, vertical = 14.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Box(modifier = Modifier.size(10.dp).clip(CircleShape).background(dotColor))
                Spacer(Modifier.width(12.dp))
                Column(modifier = Modifier.weight(1f)) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(pcTitle, color = ShelfColors.Text, fontWeight = FontWeight.SemiBold, fontSize = 14.5.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        if (hasTls && ui.status == ConnStatus.CONNECTED) {
                            Surface(color = ShelfColors.Live.copy(alpha = 0.14f), shape = CircleShape) {
                                Text("TLS", color = ShelfColors.Live, fontSize = 9.5.sp, fontWeight = FontWeight.Bold, fontFamily = FontFamily.Monospace, modifier = Modifier.padding(horizontal = 6.dp, vertical = 1.dp))
                            }
                        }
                    }
                    Text(
                        ui.paired?.url?.removePrefix("http://")?.removePrefix("https://") ?: "Same Wi-Fi auto-discovery",
                        color = ShelfColors.Muted,
                        fontSize = 11.5.sp,
                        fontFamily = FontFamily.Monospace,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                }
                if (ui.status == ConnStatus.CONNECTED) {
                    Column(horizontalAlignment = Alignment.End) {
                        Text(formatBytes(used), color = ShelfColors.Text, fontSize = 13.sp, fontWeight = FontWeight.SemiBold, fontFamily = FontFamily.Monospace)
                        Spacer(Modifier.height(5.dp))
                        Box(modifier = Modifier.width(68.dp).height(4.dp).clip(CircleShape).background(ShelfColors.Border)) {
                            Box(modifier = Modifier.fillMaxHeight().fillMaxWidth(animFrac).background(accent))
                        }
                    }
                } else {
                    Icon(Icons.Outlined.ChevronRight, contentDescription = null, tint = ShelfColors.Muted)
                }
            }
        }
    }
}

@Composable
private fun PhoneHostHeroCard(
    hostState: PhoneHostState,
    pulseAlpha: Float,
    onStart: () -> Unit,
    onOpenQr: () -> Unit,
    onCopyUrl: (String) -> Unit,
    onStop: () -> Unit
) {
    val accent = shelfAccent()
    Surface(
        color = ShelfColors.Surface,
        border = BorderStroke(1.dp, if (hostState.running) ShelfColors.Live.copy(alpha = 0.4f) else ShelfColors.Border),
        shape = RoundedCornerShape(20.dp),
        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 4.dp)
    ) {
        Box(
            modifier = Modifier.background(
                Brush.linearGradient(
                    listOf(
                        if (hostState.running) ShelfColors.Live.copy(alpha = 0.12f) else accent.copy(alpha = 0.08f),
                        ShelfColors.Surface
                    )
                )
            )
        ) {
            Column(modifier = Modifier.padding(15.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Box(
                        modifier = Modifier
                            .size(10.dp)
                            .clip(CircleShape)
                            .background(if (hostState.running) ShelfColors.Live.copy(alpha = pulseAlpha) else ShelfColors.Faint)
                    )
                    Spacer(Modifier.width(10.dp))
                    Column(modifier = Modifier.weight(1f)) {
                        Text(
                            if (hostState.running) "Hosting on Wi-Fi" else "Phone Host Ready",
                            color = ShelfColors.Text,
                            fontWeight = FontWeight.Bold,
                            fontSize = 15.sp
                        )
                        Text(
                            if (hostState.running) hostState.url else "Turn your phone into a pull-first dropboard",
                            color = ShelfColors.Muted,
                            fontSize = 12.sp,
                            fontFamily = if (hostState.running) FontFamily.Monospace else FontFamily.Default,
                            maxLines = 1,
                            overflow = TextOverflow.Ellipsis
                        )
                    }
                    if (!hostState.running) {
                        Button(
                            onClick = onStart,
                            shape = RoundedCornerShape(12.dp),
                            colors = ButtonDefaults.buttonColors(containerColor = accent, contentColor = Color(0xFF1A0D05)),
                            contentPadding = PaddingValues(horizontal = 14.dp, vertical = 8.dp)
                        ) {
                            Text("Start", fontWeight = FontWeight.Bold, fontSize = 13.sp)
                        }
                    }
                }
                if (hostState.running) {
                    Spacer(Modifier.height(12.dp))
                    Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Button(
                            onClick = onOpenQr,
                            modifier = Modifier.weight(1f).height(40.dp),
                            shape = RoundedCornerShape(12.dp),
                            colors = ButtonDefaults.buttonColors(containerColor = ShelfColors.Text, contentColor = ShelfColors.Bg)
                        ) {
                            Icon(Icons.Outlined.QrCode2, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(6.dp))
                            Text("Show QR", fontWeight = FontWeight.SemiBold, fontSize = 12.5.sp)
                        }
                        OutlinedButton(
                            onClick = { onCopyUrl(hostState.url) },
                            modifier = Modifier.height(40.dp),
                            shape = RoundedCornerShape(12.dp),
                            border = BorderStroke(1.dp, ShelfColors.Border2)
                        ) {
                            Icon(Icons.Outlined.ContentCopy, contentDescription = null, tint = ShelfColors.Text, modifier = Modifier.size(15.dp))
                            Spacer(Modifier.width(5.dp))
                            Text("Copy", color = ShelfColors.Text, fontSize = 12.5.sp)
                        }
                        OutlinedButton(
                            onClick = onStop,
                            modifier = Modifier.height(40.dp),
                            shape = RoundedCornerShape(12.dp),
                            border = BorderStroke(1.dp, ShelfColors.Danger.copy(alpha = 0.45f))
                        ) {
                            Text("Stop", color = ShelfColors.Danger, fontSize = 12.5.sp, fontWeight = FontWeight.SemiBold)
                        }
                    }
                    Spacer(Modifier.height(10.dp))
                    HorizontalDivider(color = ShelfColors.Border)
                    Spacer(Modifier.height(8.dp))
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text("Guests can upload", color = ShelfColors.Text, fontSize = 13.sp, fontWeight = FontWeight.Medium)
                            Text("Allow other devices to drop files onto this phone", color = ShelfColors.Muted, fontSize = 11.sp)
                        }
                        Switch(
                            checked = hostState.guestUpload,
                            onCheckedChange = { PhoneHostManager.setGuestUpload(it) },
                            colors = SwitchDefaults.colors(checkedThumbColor = Color(0xFF1A0D05), checkedTrackColor = accent)
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun QuickActionChip(
    icon: ImageVector,
    label: String,
    tint: Color,
    onClick: () -> Unit
) {
    Surface(
        color = ShelfColors.Surface,
        border = BorderStroke(1.dp, ShelfColors.Border),
        shape = RoundedCornerShape(13.dp),
        modifier = Modifier.height(38.dp).clip(RoundedCornerShape(13.dp)).clickable(onClick = onClick)
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 12.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            Icon(icon, contentDescription = null, tint = tint, modifier = Modifier.size(16.dp))
            Text(label, color = ShelfColors.Text, fontSize = 12.5.sp, fontWeight = FontWeight.Medium)
        }
    }
}

@Composable
private fun HostedFeedRow(
    item: HostedItem,
    nowMs: Long,
    onOpen: () -> Unit,
    onSave: () -> Unit,
    onRemove: () -> Unit,
    modifier: Modifier = Modifier
) {
    val accent = shelfAccent()
    val icon = when (item.kind) {
        "note" -> Icons.Outlined.Notes
        "bundle" -> Icons.Outlined.FolderZip
        else -> Icons.Outlined.InsertDriveFile
    }
    Surface(
        color = ShelfColors.Surface,
        border = BorderStroke(1.dp, ShelfColors.Border),
        shape = RoundedCornerShape(16.dp),
        modifier = modifier
            .fillMaxWidth()
            .padding(horizontal = 16.dp, vertical = 4.dp)
            .clip(RoundedCornerShape(16.dp))
            .clickable(onClick = onOpen)
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Surface(
                color = accent.copy(alpha = 0.14f),
                shape = RoundedCornerShape(12.dp),
                modifier = Modifier.size(40.dp)
            ) {
                Box(contentAlignment = Alignment.Center) {
                    Icon(icon, contentDescription = null, tint = accent, modifier = Modifier.size(20.dp))
                }
            }
            Spacer(Modifier.width(12.dp))
            Column(modifier = Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                    Text(
                        if (item.kind == "note") item.text.take(80) else item.name,
                        color = ShelfColors.Text,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f, fill = false)
                    )
                    if (item.from == "Guest") {
                        Surface(color = ShelfColors.Live.copy(alpha = 0.14f), shape = CircleShape) {
                            Text(
                                "GUEST",
                                color = ShelfColors.Live,
                                fontSize = 9.sp,
                                fontWeight = FontWeight.Bold,
                                fontFamily = FontFamily.Monospace,
                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 1.dp)
                            )
                        }
                    }
                }
                val meta = buildList {
                    if (item.size > 0L) add(formatBytes(item.size))
                    add("${item.hits} pulls")
                    if (item.maxHits > 0) add("burn")
                    add(relativeTime(nowMs - item.time))
                }.joinToString(" · ")
                Text(meta, color = ShelfColors.Muted, fontSize = 11.5.sp, fontFamily = FontFamily.Monospace)
            }
            if (item.kind == "file") {
                IconButton(onClick = onSave, modifier = Modifier.size(34.dp)) {
                    Icon(Icons.Outlined.Download, contentDescription = "Save to Downloads", tint = accent, modifier = Modifier.size(18.dp))
                }
            }
            IconButton(onClick = onRemove, modifier = Modifier.size(34.dp)) {
                Icon(Icons.Outlined.Close, contentDescription = "Remove", tint = ShelfColors.Muted, modifier = Modifier.size(18.dp))
            }
        }
    }
}

@Composable
private fun LiveNowCard(
    item: ShelfItem,
    nowMs: Long,
    onGetLatest: () -> Unit,
    onClick: () -> Unit
) {
    val accent = shelfAccent()
    Surface(
        color = ShelfColors.Surface,
        border = BorderStroke(1.dp, accent.copy(alpha = 0.28f)),
        shape = RoundedCornerShape(20.dp),
        modifier = Modifier
            .width(226.dp)
            .clip(RoundedCornerShape(20.dp))
            .clickable(onClick = onClick)
    ) {
        Box(
            modifier = Modifier
                .background(Brush.linearGradient(listOf(accent.copy(alpha = 0.12f), ShelfColors.Surface)))
                .padding(14.dp)
        ) {
            Surface(
                color = accent.copy(alpha = 0.14f),
                border = BorderStroke(1.dp, accent.copy(alpha = 0.45f)),
                shape = CircleShape,
                modifier = Modifier.align(Alignment.TopEnd)
            ) {
                Text(
                    "v${item.version.coerceAtLeast(1)}",
                    color = accent,
                    fontSize = 11.sp,
                    fontWeight = FontWeight.SemiBold,
                    fontFamily = FontFamily.Monospace,
                    modifier = Modifier.padding(horizontal = 8.dp, vertical = 2.dp)
                )
            }
            Column {
                Surface(
                    color = accent,
                    shape = RoundedCornerShape(12.dp),
                    modifier = Modifier.size(38.dp)
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Icon(Icons.Outlined.Bolt, contentDescription = null, tint = Color(0xFF1A0D05), modifier = Modifier.size(20.dp))
                    }
                }
                Spacer(Modifier.height(12.dp))
                Text(item.name, color = ShelfColors.Text, fontWeight = FontWeight.SemiBold, fontSize = 15.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Text("${formatBytes(item.size)} · updated ${relativeTime(nowMs - item.time)}", color = ShelfColors.Muted, fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Spacer(Modifier.height(12.dp))
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text("${item.hits} pull${if (item.hits == 1) "" else "s"}", color = ShelfColors.Muted, fontSize = 12.sp)
                    Surface(
                        color = ShelfColors.Text,
                        shape = RoundedCornerShape(9.dp),
                        modifier = Modifier.height(30.dp).clip(RoundedCornerShape(9.dp)).clickable(onClick = onGetLatest)
                    ) {
                        Box(contentAlignment = Alignment.Center, modifier = Modifier.padding(horizontal = 12.dp)) {
                            Text("Get latest", color = ShelfColors.Bg, fontWeight = FontWeight.SemiBold, fontSize = 12.sp)
                        }
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalFoundationApi::class)
@Composable
private fun ShelfFeedRow(
    item: ShelfItem,
    baseUrl: String,
    api: ShelfApiClient,
    revealedText: String?,
    nowMs: Long,
    compact: Boolean,
    isSelected: Boolean,
    onClick: () -> Unit,
    onLongClick: () -> Unit,
    onAction: () -> Unit,
    canDelete: Boolean,
    onDelete: () -> Unit
) {
    val accent = shelfAccent()
    var thumb by remember(item.id, item.version) { mutableStateOf<Bitmap?>(null) }
    LaunchedEffect(item.id, item.version, item.img, item.maxHits) {
        if (item.img && item.maxHits == 0 && baseUrl.isNotEmpty()) {
            thumb = api.fetchBitmap(baseUrl, item.id, item.version, maxDim = 160)
        }
    }

    val dismissState = rememberSwipeToDismissBoxState(
        confirmValueChange = { target ->
            when (target) {
                SwipeToDismissBoxValue.StartToEnd -> {
                    onAction()
                    false
                }
                SwipeToDismissBoxValue.EndToStart -> {
                    if (canDelete) {
                        onDelete()
                        true
                    } else {
                        false
                    }
                }
                SwipeToDismissBoxValue.Settled -> false
            }
        }
    )

    SwipeToDismissBox(
        state = dismissState,
        enableDismissFromEndToStart = canDelete,
        modifier = Modifier.padding(horizontal = 12.dp, vertical = if (compact) 3.dp else 4.dp),
        backgroundContent = {
            val dir = dismissState.dismissDirection
            val bg = when (dir) {
                SwipeToDismissBoxValue.StartToEnd -> accent
                SwipeToDismissBoxValue.EndToStart -> ShelfColors.Danger
                else -> Color.Transparent
            }
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .clip(RoundedCornerShape(20.dp))
                    .background(bg)
                    .padding(horizontal = 22.dp),
                contentAlignment = if (dir == SwipeToDismissBoxValue.StartToEnd) Alignment.CenterStart else Alignment.CenterEnd
            ) {
                if (dir == SwipeToDismissBoxValue.StartToEnd) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Icon(if (item.kind == "note") Icons.Outlined.ContentCopy else Icons.Outlined.Download, contentDescription = null, tint = Color(0xFF1A0D05))
                        Text(if (item.kind == "note") "Copy" else "Download", color = Color(0xFF1A0D05), fontWeight = FontWeight.SemiBold, fontSize = 13.sp)
                    }
                } else if (dir == SwipeToDismissBoxValue.EndToStart) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text("Delete", color = Color.White, fontWeight = FontWeight.SemiBold, fontSize = 13.sp)
                        Icon(Icons.Outlined.DeleteOutline, contentDescription = null, tint = Color.White)
                    }
                }
            }
        }
    ) {
        Surface(
            color = if (isSelected) accent.copy(alpha = 0.12f) else ShelfColors.Surface,
            border = BorderStroke(1.dp, if (isSelected) accent else ShelfColors.Border),
            shape = RoundedCornerShape(20.dp),
            modifier = Modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(20.dp))
                .combinedClickable(onClick = onClick, onLongClick = onLongClick)
        ) {
            Row(
                modifier = Modifier.padding(horizontal = 13.dp, vertical = if (compact) 8.dp else 12.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.spacedBy(12.dp)
            ) {
                ItemBadgeBox(item = item, thumb = thumb, size = if (compact) 38 else 46)

                Column(modifier = Modifier.weight(1f)) {
                    val noteBody = (revealedText ?: item.text).trim()
                    val subKind = effectiveSubKind(item, noteBody)
                    val title = when (item.kind) {
                        "note" -> when {
                            item.maxHits > 0 && revealedText == null -> "One-time secret note"
                            item.secret || subKind == "secret" -> "•••••••••••• (Secret)"
                            subKind == "wifi" -> {
                                val w = parseWifiPayload(noteBody)
                                if (w != null) "Wi-Fi · ${w.ssid}" else "Wi-Fi Network"
                            }
                            subKind == "vcard" -> {
                                val c = parseVCardPayload(noteBody)
                                if (c != null && c.fn.isNotBlank()) "Contact · ${c.fn}" else "Contact Card"
                            }
                            else -> noteBody.lineSequence().firstOrNull { it.isNotBlank() }?.take(64) ?: "Note"
                        }
                        else -> item.name.ifBlank { "Untitled" }
                    }
                    Text(title, color = ShelfColors.Text, fontWeight = FontWeight.SemiBold, fontSize = 14.5.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    val meta = buildList {
                        if (item.kind == "bundle") add("${item.files.size} files")
                        if (item.size > 0) add(formatBytes(item.size))
                        if (item.from.isNotBlank()) add(item.from)
                        if (item.time > 0) add(relativeTime(nowMs - item.time))
                    }.joinToString(" · ")
                    Text(meta, color = ShelfColors.Muted, fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)

                    if (item.watching || item.maxHits > 0 || item.expires > nowMs) {
                        Spacer(Modifier.height(5.dp))
                        Row(horizontalArrangement = Arrangement.spacedBy(5.dp)) {
                            if (item.watching) MiniTag("LIVE · v${item.version.coerceAtLeast(1)}", ShelfColors.Live)
                            if (item.maxHits > 0) MiniTag("BURN", accent)
                            if (item.expires > nowMs) MiniTag(formatLeft(item.expires - nowMs), ShelfColors.Muted)
                        }
                    }
                }

                if (item.maxHits == 0 && (item.img || isTextPreviewFile(item.name))) {
                    Icon(Icons.Outlined.Visibility, contentDescription = null, tint = ShelfColors.Muted, modifier = Modifier.size(18.dp))
                }

                Surface(
                    color = ShelfColors.SurfaceAlt,
                    border = BorderStroke(1.dp, ShelfColors.Border2),
                    shape = RoundedCornerShape(13.dp),
                    modifier = Modifier.size(42.dp).clip(RoundedCornerShape(13.dp)).clickable(onClick = onAction)
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Icon(
                            if (item.kind == "note") Icons.Outlined.ContentCopy else Icons.Outlined.Download,
                            contentDescription = "Action",
                            tint = ShelfColors.Text,
                            modifier = Modifier.size(19.dp)
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun LiveSyncTab(
    ui: ShelfUiState,
    vm: ShelfViewModel,
    onOpenItem: (ShelfItem) -> Unit
) {
    val allItems = ui.state?.items.orEmpty()
    val folders = ui.state?.watchFolders.orEmpty()
    val liveFiles = remember(allItems) { allItems.filter { it.watching } }
    val nowMs = ui.state?.now ?: System.currentTimeMillis()
    val expandedFolders = remember { mutableStateMapOf<String, Boolean>() }

    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(bottom = 112.dp)
    ) {
        item {
            Row(
                modifier = Modifier.fillMaxWidth().padding(horizontal = 18.dp, vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Text("Live Sync", color = ShelfColors.Text, fontSize = 24.sp, fontWeight = FontWeight.Bold)
                Surface(
                    color = Color.Transparent,
                    border = BorderStroke(1.dp, ShelfColors.Live.copy(alpha = 0.45f)),
                    shape = CircleShape
                ) {
                    Text(
                        "● ${folders.size + liveFiles.size} ACTIVE",
                        color = ShelfColors.Live,
                        fontSize = 10.sp,
                        fontFamily = FontFamily.Monospace,
                        fontWeight = FontWeight.SemiBold,
                        modifier = Modifier.padding(horizontal = 9.dp, vertical = 3.dp)
                    )
                }
            }
            Text(
                "Your PC keeps the newest version ready. Pull it whenever.",
                color = ShelfColors.Muted,
                fontSize = 13.5.sp,
                modifier = Modifier.padding(horizontal = 18.dp)
            )
        }

        if (folders.isNotEmpty()) {
            item { SectionHeader("Active folders", dotColor = shelfAccent()) }
            items(folders, key = { it.id }) { wf ->
                val isOpen = expandedFolders[wf.id] ?: true
                val folderFiles = allItems.filter { it.from == "Folder: ${wf.name}" }
                Surface(
                    color = ShelfColors.Surface,
                    border = BorderStroke(1.dp, ShelfColors.Border),
                    shape = RoundedCornerShape(20.dp),
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 5.dp)
                ) {
                    Column {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clickable { expandedFolders[wf.id] = !isOpen }
                                .padding(13.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.spacedBy(12.dp)
                        ) {
                            Surface(
                                color = ShelfColors.Warn.copy(alpha = 0.13f),
                                border = BorderStroke(1.dp, ShelfColors.Warn.copy(alpha = 0.28f)),
                                shape = RoundedCornerShape(14.dp),
                                modifier = Modifier.size(46.dp)
                            ) {
                                Box(contentAlignment = Alignment.Center) {
                                    Text("DIR", color = ShelfColors.Warn, fontWeight = FontWeight.Bold, fontSize = 11.sp, fontFamily = FontFamily.Monospace)
                                }
                            }
                            Column(modifier = Modifier.weight(1f)) {
                                Text(wf.name, color = ShelfColors.Text, fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                                Text("${folderFiles.size} synced file${if (folderFiles.size == 1) "" else "s"}", color = ShelfColors.Muted, fontSize = 12.sp)
                            }
                            Icon(if (isOpen) Icons.Outlined.ExpandLess else Icons.Outlined.ExpandMore, contentDescription = null, tint = ShelfColors.Muted)
                        }
                        if (isOpen && folderFiles.isNotEmpty()) {
                            HorizontalDivider(color = ShelfColors.Border)
                            Column(modifier = Modifier.padding(horizontal = 14.dp, vertical = 8.dp)) {
                                folderFiles.forEach { ff ->
                                    Row(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .clickable { onOpenItem(ff) }
                                            .padding(vertical = 8.dp),
                                        horizontalArrangement = Arrangement.SpaceBetween
                                    ) {
                                        Text(ff.name, color = ShelfColors.Text, fontSize = 13.sp, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
                                        Text("${formatBytes(ff.size)} · ${relativeTime(nowMs - ff.time)}", color = ShelfColors.Muted, fontSize = 11.5.sp, fontFamily = FontFamily.Monospace)
                                    }
                                    HorizontalDivider(color = ShelfColors.Border)
                                }
                                Spacer(Modifier.height(10.dp))
                                Button(
                                    onClick = { vm.downloadAllZip() },
                                    modifier = Modifier.fillMaxWidth().height(42.dp),
                                    shape = RoundedCornerShape(13.dp),
                                    colors = ButtonDefaults.buttonColors(containerColor = ShelfColors.Text, contentColor = ShelfColors.Bg)
                                ) {
                                    Text("Get all synced files", fontWeight = FontWeight.SemiBold, fontSize = 13.5.sp)
                                }
                            }
                        }
                    }
                }
            }
        }

        if (liveFiles.isNotEmpty()) {
            item { SectionHeader("Live files") }
            items(liveFiles, key = { "lf_${it.id}" }) { lf ->
                Surface(
                    color = ShelfColors.Surface,
                    border = BorderStroke(1.dp, ShelfColors.Border),
                    shape = RoundedCornerShape(20.dp),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 16.dp, vertical = 5.dp)
                        .clip(RoundedCornerShape(20.dp))
                        .clickable { onOpenItem(lf) }
                ) {
                    Column(modifier = Modifier.padding(13.dp)) {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                            ItemBadgeBox(item = lf, thumb = null, size = 44)
                            Column(modifier = Modifier.weight(1f)) {
                                Text(lf.name, color = ShelfColors.Text, fontWeight = FontWeight.SemiBold, fontSize = 14.5.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                Text("${formatBytes(lf.size)} · updated ${relativeTime(nowMs - lf.time)} · ${lf.hits} pulls", color = ShelfColors.Muted, fontSize = 12.sp)
                            }
                            MiniTag("LIVE · v${lf.version.coerceAtLeast(1)}", ShelfColors.Live)
                        }
                        Spacer(Modifier.height(11.dp))
                        Button(
                            onClick = { vm.downloadItem(lf) },
                            modifier = Modifier.fillMaxWidth().height(42.dp),
                            shape = RoundedCornerShape(13.dp),
                            colors = ButtonDefaults.buttonColors(containerColor = ShelfColors.Text, contentColor = ShelfColors.Bg)
                        ) {
                            Text("Get latest", fontWeight = FontWeight.SemiBold, fontSize = 13.5.sp)
                        }
                    }
                }
            }
        }

        item {
            Spacer(Modifier.height(10.dp))
            Surface(
                color = ShelfColors.Surface,
                border = BorderStroke(1.dp, ShelfColors.Border),
                shape = RoundedCornerShape(20.dp),
                modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp)
            ) {
                Column(modifier = Modifier.padding(20.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Icon(Icons.Outlined.Sync, contentDescription = null, tint = shelfAccent(), modifier = Modifier.size(24.dp))
                    Spacer(Modifier.height(8.dp))
                    Text("Managed on your PC", color = ShelfColors.Text, fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                    Spacer(Modifier.height(3.dp))
                    Text("Add or stop watching files and folders from the Live Sync tab on Windows.", color = ShelfColors.Muted, fontSize = 12.5.sp, textAlign = TextAlign.Center)
                }
            }
        }
    }
}

@Composable
private fun DevicesTab(
    ui: ShelfUiState,
    hostState: PhoneHostState,
    vm: ShelfViewModel,
    onScanQr: () -> Unit,
    onOpenPair: () -> Unit,
    onOpenPhoneHost: () -> Unit
) {
    val accent = shelfAccent()
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(bottom = 112.dp)
    ) {
        item {
            Row(
                modifier = Modifier.fillMaxWidth().padding(horizontal = 18.dp, vertical = 8.dp),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Text("Devices", color = ShelfColors.Text, fontSize = 24.sp, fontWeight = FontWeight.Bold)
                Surface(
                    color = ShelfColors.Surface,
                    border = BorderStroke(1.dp, ShelfColors.Border),
                    shape = RoundedCornerShape(12.dp),
                    modifier = Modifier.size(38.dp).clip(RoundedCornerShape(12.dp)).clickable(onClick = onScanQr)
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Icon(Icons.Outlined.QrCodeScanner, contentDescription = "Scan QR", tint = ShelfColors.Muted, modifier = Modifier.size(19.dp))
                    }
                }
            }
            Text("Everything seen on this shelf", color = ShelfColors.Muted, fontSize = 13.5.sp, modifier = Modifier.padding(horizontal = 18.dp))
        }

        item { SectionHeader("This Wi-Fi", actionText = if (ui.isScanning) "Scanning…" else "Scan", onAction = { vm.scanLan() }) }

        if (ui.paired != null) {
            item {
                val fp = ui.paired.fingerprint
                val fpShort = if (fp.length >= 12) " · TLS ${fp.take(12).uppercase().chunked(4).joinToString("·")}" else ""
                DeviceCard(
                    icon = Icons.Outlined.Computer,
                    name = ui.paired.name,
                    pill = if (fp.isNotBlank()) "VERIFIED" else "HOST",
                    pillColor = if (fp.isNotBlank()) ShelfColors.Live else accent,
                    subtitle = ui.paired.url.removePrefix("http://").removePrefix("https://") + fpShort,
                    online = ui.status == ConnStatus.CONNECTED,
                    actionLabel = if (ui.status == ConnStatus.CONNECTED) "CONNECTED" else "Retry",
                    actionColor = if (ui.status == ConnStatus.CONNECTED) ShelfColors.Live else ShelfColors.Text,
                    onAction = { if (ui.status != ConnStatus.CONNECTED) vm.autoConnect() }
                )
            }
        }

        item {
            DeviceCard(
                icon = Icons.Outlined.Smartphone,
                name = android.os.Build.MODEL ?: "This phone",
                pill = if (hostState.running) "HOSTING" else "YOU",
                pillColor = if (hostState.running) ShelfColors.Live else accent,
                subtitle = if (hostState.running) hostState.url else "Tap to host a Wi-Fi shelf from this phone",
                online = true,
                actionLabel = if (hostState.running) "Open QR" else "Start Host",
                actionColor = if (hostState.running) ShelfColors.Live else accent,
                onAction = onOpenPhoneHost
            )
        }

        items(ui.discovered.filter { it.url != ui.paired?.url }, key = { it.url }) { d ->
            DeviceCard(
                icon = Icons.Outlined.Computer,
                name = d.name,
                pill = if (d.pinRequired) "PIN" else null,
                pillColor = ShelfColors.Muted,
                subtitle = d.url.removePrefix("http://"),
                online = true,
                actionLabel = "Connect",
                actionColor = ShelfColors.Text,
                onAction = { vm.pairAndConnect(d.url, d.name) }
            )
        }

        item {
            Spacer(Modifier.height(10.dp))
            Row(modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Button(
                    onClick = onScanQr,
                    modifier = Modifier.weight(1f).height(48.dp),
                    shape = RoundedCornerShape(15.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = ShelfColors.SurfaceAlt, contentColor = ShelfColors.Text)
                ) {
                    Icon(Icons.Outlined.QrCodeScanner, contentDescription = null, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(7.dp))
                    Text("Scan QR", fontWeight = FontWeight.SemiBold)
                }
                OutlinedButton(
                    onClick = onOpenPair,
                    modifier = Modifier.height(48.dp),
                    shape = RoundedCornerShape(15.dp),
                    border = BorderStroke(1.dp, ShelfColors.Border2)
                ) {
                    Text("Manual IP", color = ShelfColors.Text)
                }
            }
        }

        if (ui.state?.me?.host == true) {
            item {
                LaunchedEffect(Unit) { vm.loadAudit() }
                SectionHeader("Activity", actionText = "Refresh", onAction = { vm.loadAudit() })
            }
            if (ui.auditEvents.isEmpty()) {
                item {
                    Text(
                        "No recent activity yet.",
                        color = ShelfColors.Muted,
                        fontSize = 12.5.sp,
                        modifier = Modifier.padding(horizontal = 18.dp, vertical = 6.dp)
                    )
                }
            } else {
                items(ui.auditEvents.take(25)) { ev ->
                    Surface(
                        color = ShelfColors.Surface,
                        border = BorderStroke(1.dp, ShelfColors.Border),
                        shape = RoundedCornerShape(14.dp),
                        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 4.dp)
                    ) {
                        Row(
                            modifier = Modifier.padding(horizontal = 12.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    "${ev.type.uppercase()}${if (ev.itemName.isNotBlank()) " · ${ev.itemName}" else ""}",
                                    color = ShelfColors.Text,
                                    fontSize = 12.5.sp,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                                val sub = listOfNotNull(
                                    ev.actor.takeIf { it.isNotBlank() },
                                    ev.size.takeIf { it > 0L }?.let { formatBytes(it) },
                                    ev.message.takeIf { it.isNotBlank() }
                                ).joinToString(" · ")
                                if (sub.isNotBlank()) {
                                    Text(sub, color = ShelfColors.Muted, fontSize = 11.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun DeviceCard(
    icon: ImageVector,
    name: String,
    pill: String?,
    pillColor: Color,
    subtitle: String,
    online: Boolean,
    actionLabel: String? = null,
    actionColor: Color = ShelfColors.Text,
    onAction: (() -> Unit)? = null
) {
    Surface(
        color = ShelfColors.Surface,
        border = BorderStroke(1.dp, ShelfColors.Border),
        shape = RoundedCornerShape(20.dp),
        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 5.dp)
    ) {
        Row(
            modifier = Modifier.padding(13.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(13.dp)
        ) {
            Box(modifier = Modifier.size(46.dp)) {
                Surface(
                    color = ShelfColors.SurfaceAlt,
                    border = BorderStroke(1.dp, ShelfColors.Border2),
                    shape = RoundedCornerShape(15.dp),
                    modifier = Modifier.fillMaxSize()
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Icon(icon, contentDescription = null, tint = ShelfColors.Text)
                    }
                }
                Box(
                    modifier = Modifier
                        .align(Alignment.BottomEnd)
                        .offset(x = 2.dp, y = 2.dp)
                        .size(12.dp)
                        .clip(CircleShape)
                        .background(if (online) ShelfColors.Live else ShelfColors.Faint)
                        .border(2.dp, ShelfColors.Surface, CircleShape)
                )
            }
            Column(modifier = Modifier.weight(1f)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                    Text(name, color = ShelfColors.Text, fontWeight = FontWeight.SemiBold, fontSize = 14.5.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    pill?.let {
                        Surface(
                            color = Color.Transparent,
                            border = BorderStroke(1.dp, pillColor.copy(alpha = 0.45f)),
                            shape = CircleShape
                        ) {
                            Text(it, color = pillColor, fontSize = 9.5.sp, fontFamily = FontFamily.Monospace, fontWeight = FontWeight.SemiBold, modifier = Modifier.padding(horizontal = 7.dp, vertical = 1.dp))
                        }
                    }
                }
                Text(subtitle, color = ShelfColors.Muted, fontSize = 12.sp, fontFamily = FontFamily.Monospace, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            if (actionLabel != null && onAction != null) {
                if (actionLabel == "CONNECTED") {
                    MiniTag("CONNECTED", ShelfColors.Live)
                } else {
                    Button(
                        onClick = onAction,
                        shape = RoundedCornerShape(12.dp),
                        colors = ButtonDefaults.buttonColors(containerColor = actionColor, contentColor = ShelfColors.Bg),
                        contentPadding = PaddingValues(horizontal = 14.dp, vertical = 0.dp),
                        modifier = Modifier.height(34.dp)
                    ) {
                        Text(actionLabel, fontWeight = FontWeight.SemiBold, fontSize = 12.5.sp)
                    }
                }
            }
        }
    }
}

@Composable
private fun SettingsTab(ui: ShelfUiState, vm: ShelfViewModel) {
    val accent = shelfAccent()
    val uriHandler = LocalUriHandler.current
    LazyColumn(
        modifier = Modifier.fillMaxSize(),
        contentPadding = PaddingValues(bottom = 112.dp)
    ) {
        item {
            Text(
                "Settings",
                color = ShelfColors.Text,
                fontSize = 24.sp,
                fontWeight = FontWeight.Bold,
                modifier = Modifier.padding(horizontal = 18.dp, vertical = 8.dp)
            )
        }

        item { SectionHeader("Connection") }
        item {
            SettingsCard {
                SheetSwitchRow(Icons.Outlined.Wifi, "Auto-connect on Wi-Fi", "Finds your PC via UDP 7374", ui.autoConnect, vm::setAutoConnect)
                HorizontalDivider(color = ShelfColors.Border)
                SheetSwitchRow(Icons.Outlined.Lock, "Remember PIN", "Keep session cookie across launches", ui.rememberPin, vm::setRememberPin)
            }
        }

        item { SectionHeader("Transfers") }
        item {
            SettingsCard {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Icon(Icons.Outlined.Download, contentDescription = null, tint = ShelfColors.Muted, modifier = Modifier.size(20.dp))
                    Spacer(Modifier.width(12.dp))
                    Text("Save to", color = ShelfColors.Text, fontWeight = FontWeight.Medium, modifier = Modifier.weight(1f))
                    Text("Downloads/Shelf", color = ShelfColors.Muted, fontSize = 12.5.sp, fontFamily = FontFamily.Monospace)
                }
            }
        }

        item { SectionHeader("Appearance") }
        item {
            SettingsCard {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(vertical = 12.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Icon(Icons.Outlined.Bolt, contentDescription = null, tint = ShelfColors.Muted, modifier = Modifier.size(20.dp))
                    Spacer(Modifier.width(12.dp))
                    Text("Accent", color = ShelfColors.Text, fontWeight = FontWeight.Medium, modifier = Modifier.weight(1f))
                    Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                        ShelfColors.AccentSwatches.forEach { hex ->
                            val c = Color(hex)
                            val sel = ui.accentHex == hex
                            Box(
                                modifier = Modifier
                                    .size(26.dp)
                                    .clip(CircleShape)
                                    .background(c)
                                    .then(if (sel) Modifier.border(2.5.dp, ShelfColors.Surface, CircleShape).padding(2.dp).border(2.dp, c, CircleShape) else Modifier)
                                    .clickable { vm.setAccentHex(hex) }
                            )
                        }
                    }
                }
                HorizontalDivider(color = ShelfColors.Border)
                SheetSwitchRow(Icons.Outlined.ViewAgenda, "Compact rows", "More items per screen", ui.compactRows, vm::setCompactRows)
                HorizontalDivider(color = ShelfColors.Border)
                SheetSwitchRow(Icons.Outlined.Sync, "Live strip on Shelf", "Show synced files carousel on top", ui.showLiveStrip, vm::setShowLiveStrip)
            }
        }

        item {
            Spacer(Modifier.height(14.dp))
            Surface(
                color = ShelfColors.Surface,
                border = BorderStroke(1.dp, ShelfColors.Border),
                shape = RoundedCornerShape(20.dp),
                modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp)
            ) {
                Column(modifier = Modifier.padding(20.dp), horizontalAlignment = Alignment.CenterHorizontally) {
                    Image(
                        painter = painterResource(R.drawable.ic_shelf_logo),
                        contentDescription = "Shelf",
                        modifier = Modifier.size(40.dp).clip(RoundedCornerShape(12.dp))
                    )
                    Spacer(Modifier.height(8.dp))
                    Text("Shelf Mobile", color = ShelfColors.Text, fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                    Spacer(Modifier.height(3.dp))
                    Text("No cloud · no accounts · zero background drain", color = ShelfColors.Muted, fontSize = 12.5.sp, textAlign = TextAlign.Center)
                    Spacer(Modifier.height(14.dp))
                    HorizontalDivider(color = ShelfColors.Border)
                    Spacer(Modifier.height(12.dp))
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.Center
                    ) {
                        Text(
                            "Built by Hariharen · ",
                            color = ShelfColors.Muted,
                            fontSize = 12.5.sp
                        )
                        Text(
                            "hariharen.space",
                            color = accent,
                            fontSize = 12.5.sp,
                            fontWeight = FontWeight.SemiBold,
                            textDecoration = TextDecoration.Underline,
                            modifier = Modifier
                                .clip(RoundedCornerShape(6.dp))
                                .clickable { runCatching { uriHandler.openUri("https://hariharen.space") } }
                                .padding(horizontal = 4.dp, vertical = 2.dp)
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun SettingsCard(content: @Composable ColumnScope.() -> Unit) {
    Surface(
        color = ShelfColors.Surface,
        border = BorderStroke(1.dp, ShelfColors.Border),
        shape = RoundedCornerShape(20.dp),
        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp)
    ) {
        Column(modifier = Modifier.padding(horizontal = 16.dp, vertical = 2.dp), content = content)
    }
}

@Composable
private fun SectionHeader(
    title: String,
    dotColor: Color? = null,
    actionText: String? = null,
    onAction: (() -> Unit)? = null
) {
    Row(
        modifier = Modifier.fillMaxWidth().padding(start = 20.dp, end = 20.dp, top = 18.dp, bottom = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween
    ) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            if (dotColor != null) {
                Box(modifier = Modifier.size(7.dp).clip(CircleShape).background(dotColor))
            }
            Text(
                title.uppercase(Locale.getDefault()),
                color = ShelfColors.Muted,
                fontSize = 11.sp,
                fontWeight = FontWeight.SemiBold,
                fontFamily = FontFamily.Monospace,
                letterSpacing = 1.4.sp
            )
        }
        if (actionText != null && onAction != null) {
            Text(
                actionText,
                color = shelfAccent(),
                fontSize = 12.sp,
                fontWeight = FontWeight.Medium,
                modifier = Modifier.clickable(onClick = onAction)
            )
        }
    }
}

@Composable
private fun MiniTag(text: String, color: Color) {
    Surface(
        color = Color.Transparent,
        border = BorderStroke(1.dp, color.copy(alpha = 0.55f)),
        shape = RoundedCornerShape(6.dp)
    ) {
        Text(
            text = text,
            color = color,
            fontSize = 10.sp,
            fontWeight = FontWeight.Medium,
            fontFamily = FontFamily.Monospace,
            modifier = Modifier.padding(horizontal = 7.dp, vertical = 2.dp)
        )
    }
}

@Composable
private fun StatusCenterCard(
    title: String,
    subtitle: String,
    loading: Boolean,
    primaryLabel: String,
    onPrimary: () -> Unit,
    secondaryLabel: String? = null,
    onSecondary: (() -> Unit)? = null
) {
    val accent = shelfAccent()
    Surface(
        color = ShelfColors.Surface,
        border = BorderStroke(1.dp, ShelfColors.Border),
        shape = RoundedCornerShape(20.dp),
        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp)
    ) {
        Column(modifier = Modifier.padding(24.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            Image(painter = painterResource(R.drawable.ic_shelf_logo), contentDescription = "Shelf", modifier = Modifier.size(46.dp).clip(RoundedCornerShape(12.dp)))
            Spacer(Modifier.height(12.dp))
            if (loading) {
                CircularProgressIndicator(color = accent, modifier = Modifier.size(24.dp), strokeWidth = 2.5.dp)
                Spacer(Modifier.height(10.dp))
            }
            Text(title, color = ShelfColors.Text, fontSize = 17.sp, fontWeight = FontWeight.SemiBold, textAlign = TextAlign.Center)
            Spacer(Modifier.height(5.dp))
            Text(subtitle, color = ShelfColors.Muted, fontSize = 13.sp, textAlign = TextAlign.Center)
            Spacer(Modifier.height(16.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Button(onClick = onPrimary, shape = RoundedCornerShape(12.dp), colors = ButtonDefaults.buttonColors(containerColor = accent, contentColor = Color(0xFF1A0D05))) {
                    Text(primaryLabel, fontWeight = FontWeight.SemiBold)
                }
                if (secondaryLabel != null && onSecondary != null) {
                    OutlinedButton(onClick = onSecondary, shape = RoundedCornerShape(12.dp), border = BorderStroke(1.dp, ShelfColors.Border2)) {
                        Text(secondaryLabel, color = ShelfColors.Text)
                    }
                }
            }
        }
    }
}

@Composable
private fun PinUnlockCard(pcName: String, error: String?, onSubmit: (String) -> Unit, onSwitchPc: () -> Unit) {
    val accent = shelfAccent()
    var pin by remember { mutableStateOf("") }
    Surface(
        color = ShelfColors.Surface,
        border = BorderStroke(1.dp, ShelfColors.Border),
        shape = RoundedCornerShape(20.dp),
        modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp)
    ) {
        Column(modifier = Modifier.padding(20.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            Text("PIN Required", color = ShelfColors.Text, fontSize = 17.sp, fontWeight = FontWeight.SemiBold)
            Text("Enter the PIN shown on $pcName.", color = ShelfColors.Muted, fontSize = 13.sp)
            OutlinedTextField(
                value = pin,
                onValueChange = { pin = it },
                placeholder = { Text("PIN", fontFamily = FontFamily.Monospace) },
                singleLine = true,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number, imeAction = ImeAction.Done),
                keyboardActions = KeyboardActions(onDone = { onSubmit(pin) }),
                shape = RoundedCornerShape(12.dp),
                modifier = Modifier.fillMaxWidth()
            )
            error?.let { Text(it, color = ShelfColors.Danger, fontSize = 12.sp) }
            Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                Button(onClick = { onSubmit(pin) }, enabled = pin.isNotBlank(), shape = RoundedCornerShape(11.dp), colors = ButtonDefaults.buttonColors(containerColor = accent, contentColor = Color(0xFF1A0D05))) {
                    Text("Unlock", fontWeight = FontWeight.SemiBold)
                }
                TextButton(onClick = onSwitchPc) { Text("Switch PC", color = ShelfColors.Muted) }
            }
        }
    }
}

@Composable
fun ItemBadgeBox(item: ShelfItem, thumb: Bitmap?, size: Int) {
    if (thumb != null) {
        Image(
            bitmap = thumb.asImageBitmap(),
            contentDescription = item.name,
            contentScale = ContentScale.Crop,
            modifier = Modifier.size(size.dp).clip(RoundedCornerShape(14.dp))
        )
    } else {
        val (label, color) = badgeStyle(item)
        Surface(
            color = color.copy(alpha = 0.13f),
            border = BorderStroke(1.dp, color.copy(alpha = 0.26f)),
            shape = RoundedCornerShape(14.dp),
            modifier = Modifier.size(size.dp)
        ) {
            Box(contentAlignment = Alignment.Center) {
                Text(label, color = color, fontSize = 10.5.sp, fontWeight = FontWeight.Bold, fontFamily = FontFamily.Monospace)
            }
        }
    }
}

private fun badgeStyle(item: ShelfItem): Pair<String, Color> {
    if (item.kind == "note") return if (item.maxHits > 0) "BURN" to Color(0xFFFF6A2C) else "NOTE" to ShelfColors.NoteGold
    if (item.kind == "bundle") return "ZIP" to ShelfColors.ZipAmber
    val ext = item.name.substringAfterLast('.', "").lowercase(Locale.getDefault())
    return when {
        ext == "pdf" -> "PDF" to ShelfColors.PdfRed
        ext in setOf("zip", "rar", "7z", "tar", "gz") -> ext.uppercase(Locale.getDefault()) to ShelfColors.ZipAmber
        ext in setOf("mp4", "m4v", "webm", "mov", "mkv") -> "VID" to ShelfColors.VidTeal
        ext in setOf("mp3", "wav", "flac", "m4a", "ogg", "aac") -> "AUD" to ShelfColors.AudPurple
        ext in setOf("md", "markdown") -> "MD" to ShelfColors.CodeBlue
        ext == "apk" -> "APK" to ShelfColors.Live
        item.img -> "IMG" to ShelfColors.ImgCoral
        ext in setOf("go", "kt", "js", "ts", "py", "rs", "json", "yaml", "yml", "html", "css", "sh", "ps1") ->
            ext.uppercase(Locale.getDefault()).take(4) to ShelfColors.CodeBlue
        ext.isNotEmpty() -> ext.uppercase(Locale.getDefault()).take(4) to ShelfColors.Muted
        else -> "FILE" to ShelfColors.Muted
    }
}

fun isTextPreviewFile(name: String): Boolean {
    val ext = name.substringAfterLast('.', "").lowercase(Locale.getDefault())
    return ext in setOf(
        "txt", "md", "markdown", "json", "yaml", "yml", "toml", "xml", "csv", "log",
        "go", "kt", "js", "jsx", "ts", "tsx", "py", "rs", "c", "cpp", "h", "java",
        "sh", "ps1", "css", "html", "sql", "env", "ini", "conf", "gitignore"
    )
}

private fun copyToClipboard(context: Context, text: String) {
    val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
    cm.setPrimaryClip(ClipData.newPlainText("Shelf", text))
}

fun formatBytes(bytes: Long): String {
    if (bytes < 1024) return "$bytes B"
    val exp = (ln(bytes.toDouble()) / ln(1024.0)).toInt().coerceAtMost(4)
    val unit = "KMGT"[exp - 1]
    val value = bytes / 1024.0.pow(exp.toDouble())
    return String.format(Locale.US, "%.1f %sB", value, unit)
}

fun relativeTime(diffMs: Long): String {
    val sec = (diffMs / 1000L).coerceAtLeast(0)
    return when {
        sec < 60 -> "just now"
        sec < 3600 -> "${sec / 60}m ago"
        sec < 86400 -> "${sec / 3600}h ago"
        else -> "${sec / 86400}d ago"
    }
}

fun formatLeft(ms: Long): String {
    val s = (ms / 1000L).coerceAtLeast(0)
    return when {
        s < 60 -> "${s}s"
        s < 3600 -> "${s / 60}m"
        s < 86400 -> "${s / 3600}h"
        else -> "${s / 86400}d"
    }
}

private fun timeBucket(diffMs: Long): String {
    val min = (diffMs / 60000L).coerceAtLeast(0)
    return when {
        min < 30 -> "JUST NOW"
        min < 1440 -> "TODAY"
        else -> "EARLIER"
    }
}

@Composable
private fun StreamMediaDialog(
    item: ShelfItem,
    baseUrl: String,
    httpClient: OkHttpClient,
    onDismiss: () -> Unit
) {
    val accent = shelfAccent()
    val url = "${baseUrl.trimEnd('/')}/dl/${item.id}?inline=1"
    var isPlaying by remember { mutableStateOf(false) }
    var durationMs by remember { mutableIntStateOf(0) }
    var positionMs by remember { mutableIntStateOf(0) }
    var errorMsg by remember { mutableStateOf<String?>(null) }
    val playerRef = remember { mutableStateOf<MediaPlayer?>(null) }

    LaunchedEffect(isPlaying) {
        while (isPlaying) {
            playerRef.value?.let { mp ->
                runCatching {
                    if (mp.isPlaying) positionMs = mp.currentPosition
                }
            }
            delay(400L)
        }
    }

    DisposableEffect(item.id) {
        val mp = MediaPlayer()
        playerRef.value = mp
        runCatching {
            mp.setDataSource(OkHttpMediaDataSource(httpClient, url, item.size))
            mp.setOnPreparedListener {
                durationMs = it.duration.coerceAtLeast(0)
                it.start()
                isPlaying = true
            }
            mp.setOnCompletionListener { isPlaying = false }
            mp.setOnErrorListener { _, what, extra ->
                errorMsg = "Playback error ($what/$extra)"
                true
            }
            mp.prepareAsync()
        }.onFailure {
            errorMsg = it.message ?: "Unable to stream"
        }
        onDispose {
            runCatching { mp.release() }
            playerRef.value = null
        }
    }

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false)
    ) {
        Surface(
            color = Color.Black,
            modifier = Modifier.fillMaxSize()
        ) {
            Column(
                modifier = Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding()
            ) {
                Row(
                    modifier = Modifier.fillMaxWidth().padding(horizontal = 14.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Text(
                        item.name,
                        color = Color.White,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.SemiBold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.weight(1f)
                    )
                    IconButton(onClick = onDismiss) {
                        Icon(Icons.Outlined.Close, contentDescription = "Close", tint = Color.White)
                    }
                }
                Box(modifier = Modifier.weight(1f).fillMaxWidth(), contentAlignment = Alignment.Center) {
                    if (errorMsg != null) {
                        Text(errorMsg.orEmpty(), color = ShelfColors.Danger, fontSize = 13.sp)
                    } else {
                        AndroidView(
                            factory = { ctx ->
                                SurfaceView(ctx).apply {
                                    holder.addCallback(object : SurfaceHolder.Callback {
                                        override fun surfaceCreated(holder: SurfaceHolder) {
                                            runCatching { playerRef.value?.setDisplay(holder) }
                                        }
                                        override fun surfaceChanged(holder: SurfaceHolder, format: Int, width: Int, height: Int) = Unit
                                        override fun surfaceDestroyed(holder: SurfaceHolder) {
                                            runCatching { playerRef.value?.setDisplay(null) }
                                        }
                                    })
                                }
                            },
                            modifier = Modifier.fillMaxSize()
                        )
                    }
                }
                Column(modifier = Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 10.dp)) {
                    if (durationMs > 0) {
                        Slider(
                            value = positionMs.toFloat().coerceIn(0f, durationMs.toFloat()),
                            onValueChange = { pos ->
                                positionMs = pos.toInt()
                                runCatching { playerRef.value?.seekTo(positionMs) }
                            },
                            valueRange = 0f..durationMs.toFloat(),
                            colors = SliderDefaults.colors(thumbColor = accent, activeTrackColor = accent)
                        )
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.Center,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        IconButton(onClick = {
                            playerRef.value?.let { mp ->
                                runCatching {
                                    if (mp.isPlaying) {
                                        mp.pause()
                                        isPlaying = false
                                    } else {
                                        mp.start()
                                        isPlaying = true
                                    }
                                }
                            }
                        }) {
                            Icon(
                                if (isPlaying) Icons.Outlined.Pause else Icons.Outlined.PlayArrow,
                                contentDescription = if (isPlaying) "Pause" else "Play",
                                tint = Color.White,
                                modifier = Modifier.size(32.dp)
                            )
                        }
                    }
                }
            }
        }
    }
}

private class OkHttpMediaDataSource(
    private val client: OkHttpClient,
    private val url: String,
    private val knownSize: Long
) : MediaDataSource() {
    private var totalSize: Long = knownSize

    override fun readAt(position: Long, buffer: ByteArray, offset: Int, size: Int): Int {
        if (size <= 0) return 0
        val sz = getSize()
        if (sz > 0 && position >= sz) return -1
        val end = if (sz > 0) minOf(position + size - 1, sz - 1) else position + size - 1
        val req = Request.Builder()
            .url(url)
            .header("Range", "bytes=$position-$end")
            .build()
        return try {
            client.newCall(req).execute().use { resp ->
                if (!resp.isSuccessful) return -1
                val body = resp.body ?: return -1
                val bytes = body.bytes()
                if (bytes.isEmpty()) return -1
                val count = minOf(bytes.size, size)
                System.arraycopy(bytes, 0, buffer, offset, count)
                count
            }
        } catch (_: Exception) {
            -1
        }
    }

    override fun getSize(): Long {
        if (totalSize > 0L) return totalSize
        val req = Request.Builder().url(url).head().build()
        runCatching {
            client.newCall(req).execute().use { resp ->
                val cl = resp.header("Content-Length")?.toLongOrNull() ?: -1L
                if (cl > 0L) totalSize = cl
            }
        }
        return totalSize
    }

    override fun close() = Unit
}
