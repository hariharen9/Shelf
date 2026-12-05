package app.shelf.android.ui

import android.content.ClipData
import android.content.ClipboardManager
import android.content.Context
import android.widget.Toast
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import app.shelf.android.R
import app.shelf.android.model.BundleFile
import app.shelf.android.model.ItemFilter
import app.shelf.android.model.ShelfItem
import app.shelf.android.model.WatchedFolder
import java.util.Locale
import kotlin.math.ln
import kotlin.math.pow

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ShelfApp(vm: ShelfViewModel) {
    val ui by vm.ui.collectAsState()
    val context = LocalContext.current
    var showNoteDialog by remember { mutableStateOf(false) }
    var showQrScanner by remember { mutableStateOf(false) }
    var inspectNote by remember { mutableStateOf<Pair<String, String>?>(null) }

    val filePicker = rememberLauncherForActivityResult(
        ActivityResultContracts.OpenMultipleDocuments()
    ) { uris ->
        if (uris.isNotEmpty()) vm.uploadPickedUris(uris)
    }

    LaunchedEffect(ui.toastMessage) {
        val msg = ui.toastMessage
        if (msg != null) {
            Toast.makeText(context, msg, Toast.LENGTH_SHORT).show()
            vm.clearToast()
        }
    }

    val allItems = ui.state?.items.orEmpty()
    val filteredItems = remember(allItems, ui.filter, ui.query) {
        allItems.filter { item ->
            val kindOk = when (ui.filter) {
                ItemFilter.ALL -> true
                ItemFilter.FILES -> item.kind == "file"
                ItemFilter.NOTES -> item.kind == "note"
                ItemFilter.BUNDLES -> item.kind == "bundle"
            }
            val q = ui.query.trim().lowercase(Locale.getDefault())
            val qOk = q.isEmpty() ||
                item.name.lowercase(Locale.getDefault()).contains(q) ||
                item.text.lowercase(Locale.getDefault()).contains(q) ||
                item.from.lowercase(Locale.getDefault()).contains(q)
            kindOk && qOk
        }
    }

    Scaffold(
        containerColor = ShelfColors.Bg,
        topBar = {
            ShelfTopBar(
                ui = ui,
                onOpenPair = { vm.setShowPairSheet(true) },
                onRefresh = {
                    if (ui.status == ConnStatus.CONNECTED) vm.refreshState() else vm.autoConnect()
                }
            )
        },
        bottomBar = {
            if (ui.status == ConnStatus.CONNECTED) {
                Surface(
                    color = ShelfColors.Surface,
                    border = BorderStroke(1.dp, ShelfColors.Border)
                ) {
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .navigationBarsPadding()
                            .padding(horizontal = 14.dp, vertical = 10.dp),
                        horizontalArrangement = Arrangement.spacedBy(10.dp)
                    ) {
                        Button(
                            onClick = { filePicker.launch(arrayOf("*/*")) },
                            modifier = Modifier.weight(1f).height(46.dp),
                            shape = RoundedCornerShape(12.dp),
                            colors = ButtonDefaults.buttonColors(
                                containerColor = ShelfColors.Accent,
                                contentColor = Color.Black
                            )
                        ) {
                            Icon(Icons.Outlined.UploadFile, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(8.dp))
                            Text("Upload Files", fontWeight = FontWeight.SemiBold)
                        }
                        OutlinedButton(
                            onClick = { showNoteDialog = true },
                            modifier = Modifier.height(46.dp),
                            shape = RoundedCornerShape(12.dp),
                            border = BorderStroke(1.dp, ShelfColors.Border),
                            colors = ButtonDefaults.outlinedButtonColors(
                                containerColor = ShelfColors.SurfaceAlt,
                                contentColor = ShelfColors.Text
                            )
                        ) {
                            Icon(Icons.Outlined.EditNote, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(6.dp))
                            Text("Note")
                        }
                    }
                }
            }
        }
    ) { padding ->
        Column(
            modifier = Modifier
                .fillMaxSize()
                .padding(padding)
        ) {
            AnimatedVisibility(visible = ui.uploadProgress != null) {
                ui.uploadProgress?.let { prog ->
                    Surface(
                        color = ShelfColors.Surface,
                        border = BorderStroke(1.dp, ShelfColors.Border),
                        shape = RoundedCornerShape(12.dp),
                        modifier = Modifier
                            .fillMaxWidth()
                            .padding(horizontal = 14.dp, vertical = 6.dp)
                    ) {
                        Column(modifier = Modifier.padding(12.dp)) {
                            Row(
                                modifier = Modifier.fillMaxWidth(),
                                horizontalArrangement = Arrangement.SpaceBetween
                            ) {
                                Text(
                                    text = "Uploading (${prog.currentIndex}/${prog.totalFiles}): ${prog.currentName}",
                                    color = ShelfColors.Text,
                                    fontSize = 13.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis,
                                    modifier = Modifier.weight(1f)
                                )
                                Text(
                                    text = "${(prog.fraction * 100).toInt()}%",
                                    color = ShelfColors.Accent,
                                    fontSize = 12.sp,
                                    fontFamily = FontFamily.Monospace
                                )
                            }
                            Spacer(Modifier.height(8.dp))
                            LinearProgressIndicator(
                                progress = { prog.fraction },
                                modifier = Modifier.fillMaxWidth().height(5.dp).clip(CircleShape),
                                color = ShelfColors.Accent,
                                trackColor = ShelfColors.SurfaceAlt
                            )
                        }
                    }
                }
            }

            AnimatedVisibility(visible = ui.pendingShare != null && ui.status != ConnStatus.CONNECTED) {
                Surface(
                    color = ShelfColors.AccentSoft,
                    border = BorderStroke(1.dp, ShelfColors.Accent.copy(alpha = 0.4f)),
                    shape = RoundedCornerShape(12.dp),
                    modifier = Modifier
                        .fillMaxWidth()
                        .padding(horizontal = 14.dp, vertical = 6.dp)
                ) {
                    Row(
                        modifier = Modifier.padding(12.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Icon(Icons.Outlined.Share, contentDescription = null, tint = ShelfColors.Accent, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(10.dp))
                        Text(
                            text = "Shared item ready — connect to your PC to send.",
                            color = ShelfColors.Text,
                            fontSize = 13.sp,
                            modifier = Modifier.weight(1f)
                        )
                        TextButton(onClick = { vm.clearPendingShare() }) {
                            Text("Cancel", color = ShelfColors.Muted)
                        }
                    }
                }
            }

            when (ui.status) {
                ConnStatus.CONNECTED -> {
                    SearchAndFilters(
                        query = ui.query,
                        onQuery = vm::setQuery,
                        filter = ui.filter,
                        onFilter = vm::setFilter,
                        items = allItems
                    )
                    val watchFolders = ui.state?.watchFolders.orEmpty()
                    if (watchFolders.isNotEmpty()) {
                        LiveFoldersStrip(
                            folders = watchFolders,
                            activeQuery = ui.query,
                            onSelectFolder = { wf ->
                                val tag = "Folder: ${wf.name}"
                                vm.setQuery(if (ui.query == tag) "" else tag)
                            }
                        )
                    }
                    if (filteredItems.isEmpty()) {
                        Box(
                            modifier = Modifier.fillMaxSize().padding(24.dp),
                            contentAlignment = Alignment.Center
                        ) {
                            Column(horizontalAlignment = Alignment.CenterHorizontally) {
                                Icon(
                                    Icons.Outlined.Inventory2,
                                    contentDescription = null,
                                    tint = ShelfColors.Muted,
                                    modifier = Modifier.size(38.dp)
                                )
                                Spacer(Modifier.height(10.dp))
                                Text(
                                    text = if (allItems.isEmpty()) "Shelf is empty" else "No matching items",
                                    color = ShelfColors.Text,
                                    fontWeight = FontWeight.Medium
                                )
                                Spacer(Modifier.height(4.dp))
                                Text(
                                    text = if (allItems.isEmpty()) "Upload files or share from any app" else "Try clearing your search or filter",
                                    color = ShelfColors.Muted,
                                    fontSize = 13.sp
                                )
                            }
                        }
                    } else {
                        val canDelete = ui.state?.me?.let { it.host || it.guestDelete } ?: false
                        LazyColumn(
                            modifier = Modifier.fillMaxSize(),
                            contentPadding = PaddingValues(horizontal = 14.dp, vertical = 8.dp),
                            verticalArrangement = Arrangement.spacedBy(8.dp)
                        ) {
                            items(filteredItems, key = { it.id }) { item ->
                                val revealed = ui.revealedNotes[item.id]
                                ShelfItemCard(
                                    item = item,
                                    revealedText = revealed,
                                    nowMs = ui.state?.now ?: System.currentTimeMillis(),
                                    canDelete = canDelete,
                                    onDownload = { vm.downloadItem(item) },
                                    onDownloadBundleFile = { bf -> vm.downloadItem(item, bf) },
                                    onRevealNote = { vm.revealNote(item) },
                                    onCopyNote = { text ->
                                        copyToClipboard(context, text)
                                        vm.showToast("Copied note")
                                    },
                                    onInspectNote = { title, text -> inspectNote = title to text },
                                    onDelete = { vm.deleteItem(item) }
                                )
                            }
                        }
                    }
                }

                ConnStatus.CONNECTING -> {
                    StatusCenterCard(
                        title = "Connecting to ${ui.paired?.name ?: "Shelf"}...",
                        subtitle = ui.paired?.url ?: "Searching Wi-Fi",
                        loading = true,
                        primaryLabel = "Switch PC",
                        onPrimary = { vm.setShowPairSheet(true) }
                    )
                }

                ConnStatus.PIN_REQUIRED -> {
                    PinUnlockCard(
                        pcName = ui.paired?.name ?: "Shelf PC",
                        error = ui.pinError,
                        onSubmit = vm::submitPin,
                        onSwitchPc = { vm.setShowPairSheet(true) }
                    )
                }

                ConnStatus.DISCONNECTED -> {
                    StatusCenterCard(
                        title = "${ui.paired?.name ?: "PC"} is offline",
                        subtitle = "Make sure Shelf is open on your PC on the same Wi-Fi.",
                        loading = false,
                        primaryLabel = "Retry",
                        onPrimary = { vm.autoConnect() },
                        secondaryLabel = "Pair / Switch PC",
                        onSecondary = { vm.setShowPairSheet(true) }
                    )
                }

                ConnStatus.UNPAIRED -> {
                    StatusCenterCard(
                        title = "Pair your PC once",
                        subtitle = "Connect to Shelf on your PC over Wi-Fi to transfer files and share from any app.",
                        loading = false,
                        primaryLabel = "Connect to PC",
                        onPrimary = { vm.setShowPairSheet(true) }
                    )
                }
            }
        }
    }

    if (ui.showPairSheet) {
        PairDeviceSheet(
            ui = ui,
            onDismiss = { vm.setShowPairSheet(false) },
            onScanLan = { vm.scanLan() },
            onScanQr = { showQrScanner = true },
            onConnectUrl = { url, name -> vm.pairAndConnect(url, name) },
            onUnpair = { vm.unpair() }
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

    if (showNoteDialog) {
        NewNoteDialog(
            onDismiss = { showNoteDialog = false },
            onSend = { text ->
                vm.addNote(text)
                showNoteDialog = false
            }
        )
    }

    inspectNote?.let { (title, body) ->
        AlertDialog(
            onDismissRequest = { inspectNote = null },
            containerColor = ShelfColors.Surface,
            title = { Text(title, color = ShelfColors.Text, fontSize = 16.sp) },
            text = {
                Text(
                    text = body,
                    color = ShelfColors.Text,
                    fontSize = 14.sp,
                    fontFamily = FontFamily.Monospace
                )
            },
            confirmButton = {
                TextButton(onClick = {
                    copyToClipboard(context, body)
                    vm.showToast("Copied")
                    inspectNote = null
                }) {
                    Text("Copy", color = ShelfColors.Accent)
                }
            },
            dismissButton = {
                TextButton(onClick = { inspectNote = null }) {
                    Text("Close", color = ShelfColors.Muted)
                }
            }
        )
    }
}

@Composable
private fun ShelfTopBar(
    ui: ShelfUiState,
    onOpenPair: () -> Unit,
    onRefresh: () -> Unit
) {
    Surface(
        color = ShelfColors.Surface,
        border = BorderStroke(1.dp, ShelfColors.Border)
    ) {
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .statusBarsPadding()
                .padding(horizontal = 14.dp, vertical = 10.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            Image(
                painter = painterResource(R.drawable.ic_shelf_logo),
                contentDescription = "Shelf",
                modifier = Modifier
                    .size(30.dp)
                    .clip(RoundedCornerShape(8.dp))
            )
            Spacer(Modifier.width(10.dp))
            Text(
                text = "Shelf",
                color = ShelfColors.Text,
                fontWeight = FontWeight.SemiBold,
                fontSize = 18.sp
            )
            ui.state?.storage?.used?.takeIf { it > 0 && ui.status == ConnStatus.CONNECTED }?.let { used ->
                Spacer(Modifier.width(8.dp))
                Text(
                    text = formatBytes(used),
                    color = ShelfColors.Muted,
                    fontSize = 12.sp,
                    fontFamily = FontFamily.Monospace
                )
            }
            Spacer(Modifier.weight(1f))

            val (dotColor, label) = when (ui.status) {
                ConnStatus.CONNECTED -> ShelfColors.Live to (ui.paired?.name ?: "Live")
                ConnStatus.CONNECTING -> ShelfColors.Accent to "Connecting"
                ConnStatus.PIN_REQUIRED -> ShelfColors.Accent to "PIN"
                ConnStatus.DISCONNECTED -> ShelfColors.Danger to "Offline"
                ConnStatus.UNPAIRED -> ShelfColors.Muted to "Pair PC"
            }

            Surface(
                shape = CircleShape,
                color = ShelfColors.SurfaceAlt,
                border = BorderStroke(1.dp, ShelfColors.Border),
                modifier = Modifier.clip(CircleShape).clickable(onClick = onOpenPair)
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Box(
                        modifier = Modifier
                            .size(7.dp)
                            .clip(CircleShape)
                            .background(dotColor)
                    )
                    Spacer(Modifier.width(6.dp))
                    Text(
                        text = label,
                        color = ShelfColors.Text,
                        fontSize = 12.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = Modifier.widthIn(max = 120.dp)
                    )
                    Spacer(Modifier.width(4.dp))
                    Icon(
                        Icons.Outlined.KeyboardArrowDown,
                        contentDescription = "Device",
                        tint = ShelfColors.Muted,
                        modifier = Modifier.size(15.dp)
                    )
                }
            }

            IconButton(onClick = onRefresh, modifier = Modifier.size(36.dp)) {
                Icon(
                    Icons.Outlined.Refresh,
                    contentDescription = "Refresh",
                    tint = ShelfColors.Muted,
                    modifier = Modifier.size(18.dp)
                )
            }
        }
    }
}

@Composable
private fun SearchAndFilters(
    query: String,
    onQuery: (String) -> Unit,
    filter: ItemFilter,
    onFilter: (ItemFilter) -> Unit,
    items: List<ShelfItem>
) {
    Column(
        modifier = Modifier
            .fillMaxWidth()
            .padding(horizontal = 14.dp, vertical = 8.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp)
    ) {
        OutlinedTextField(
            value = query,
            onValueChange = onQuery,
            placeholder = { Text("Search files, notes, devices...", color = ShelfColors.Muted, fontSize = 13.sp) },
            leadingIcon = { Icon(Icons.Outlined.Search, contentDescription = null, tint = ShelfColors.Muted, modifier = Modifier.size(18.dp)) },
            trailingIcon = {
                if (query.isNotEmpty()) {
                    IconButton(onClick = { onQuery("") }) {
                        Icon(Icons.Outlined.Close, contentDescription = "Clear", tint = ShelfColors.Muted, modifier = Modifier.size(16.dp))
                    }
                }
            },
            singleLine = true,
            shape = RoundedCornerShape(12.dp),
            colors = OutlinedTextFieldDefaults.colors(
                focusedContainerColor = ShelfColors.Surface,
                unfocusedContainerColor = ShelfColors.Surface,
                focusedBorderColor = ShelfColors.Accent,
                unfocusedBorderColor = ShelfColors.Border,
                focusedTextColor = ShelfColors.Text,
                unfocusedTextColor = ShelfColors.Text
            ),
            modifier = Modifier.fillMaxWidth()
        )

        Row(
            modifier = Modifier.horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(6.dp)
        ) {
            ItemFilter.entries.forEach { f ->
                val count = when (f) {
                    ItemFilter.ALL -> items.size
                    ItemFilter.FILES -> items.count { it.kind == "file" }
                    ItemFilter.NOTES -> items.count { it.kind == "note" }
                    ItemFilter.BUNDLES -> items.count { it.kind == "bundle" }
                }
                val selected = filter == f
                Surface(
                    shape = CircleShape,
                    color = if (selected) ShelfColors.AccentSoft else ShelfColors.Surface,
                    border = BorderStroke(1.dp, if (selected) ShelfColors.Accent else ShelfColors.Border),
                    modifier = Modifier.clip(CircleShape).clickable { onFilter(f) }
                ) {
                    Text(
                        text = "${f.label} $count",
                        color = if (selected) ShelfColors.Accent else ShelfColors.Muted,
                        fontSize = 12.sp,
                        fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Normal,
                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 6.dp)
                    )
                }
            }
        }
    }
}

@Composable
private fun LiveFoldersStrip(
    folders: List<WatchedFolder>,
    activeQuery: String,
    onSelectFolder: (WatchedFolder) -> Unit
) {
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .horizontalScroll(rememberScrollState())
            .padding(horizontal = 14.dp, vertical = 2.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Text(
            text = "LIVE FOLDERS",
            color = ShelfColors.Muted,
            fontSize = 10.sp,
            fontFamily = FontFamily.Monospace
        )
        folders.forEach { wf ->
            val selected = activeQuery == "Folder: ${wf.name}"
            Surface(
                shape = RoundedCornerShape(10.dp),
                color = if (selected) ShelfColors.Live.copy(alpha = 0.16f) else ShelfColors.Surface,
                border = BorderStroke(
                    1.dp,
                    if (selected) ShelfColors.Live else ShelfColors.Border
                ),
                modifier = Modifier
                    .clip(RoundedCornerShape(10.dp))
                    .clickable { onSelectFolder(wf) }
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = 10.dp, vertical = 6.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Box(
                        modifier = Modifier
                            .size(6.dp)
                            .clip(CircleShape)
                            .background(ShelfColors.Live)
                    )
                    Spacer(Modifier.width(6.dp))
                    Icon(
                        Icons.Outlined.Folder,
                        contentDescription = null,
                        tint = ShelfColors.Live,
                        modifier = Modifier.size(14.dp)
                    )
                    Spacer(Modifier.width(5.dp))
                    Text(
                        text = wf.name,
                        color = ShelfColors.Text,
                        fontSize = 12.sp,
                        fontWeight = FontWeight.Medium
                    )
                }
            }
        }
    }
}

@Composable
private fun ShelfItemCard(
    item: ShelfItem,
    revealedText: String?,
    nowMs: Long,
    canDelete: Boolean,
    onDownload: () -> Unit,
    onDownloadBundleFile: (BundleFile) -> Unit,
    onRevealNote: () -> Unit,
    onCopyNote: (String) -> Unit,
    onInspectNote: (String, String) -> Unit,
    onDelete: () -> Unit
) {
    var expanded by remember { mutableStateOf(false) }

    Surface(
        color = ShelfColors.Surface,
        border = BorderStroke(1.dp, ShelfColors.Border),
        shape = RoundedCornerShape(14.dp),
        modifier = Modifier.fillMaxWidth()
    ) {
        Column(modifier = Modifier.padding(12.dp)) {
            Row(
                verticalAlignment = Alignment.CenterVertically,
                modifier = Modifier.fillMaxWidth()
            ) {
                val badge = when {
                    item.kind == "note" -> "NOTE"
                    item.kind == "bundle" -> "ZIP"
                    item.img -> "IMG"
                    else -> item.name.substringAfterLast('.', "FILE").uppercase(Locale.getDefault()).take(4)
                }
                Surface(
                    color = ShelfColors.SurfaceAlt,
                    border = BorderStroke(1.dp, ShelfColors.Border),
                    shape = RoundedCornerShape(8.dp),
                    modifier = Modifier.size(38.dp)
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Text(
                            text = badge,
                            color = if (item.kind == "note") ShelfColors.Accent else ShelfColors.Muted,
                            fontSize = 10.sp,
                            fontWeight = FontWeight.Bold,
                            fontFamily = FontFamily.Monospace
                        )
                    }
                }

                Spacer(Modifier.width(10.dp))

                Column(modifier = Modifier.weight(1f)) {
                    val title = when (item.kind) {
                        "note" -> (revealedText ?: item.text).ifBlank { "Protected note (tap to reveal)" }
                        else -> item.name.ifBlank { "Untitled" }
                    }
                    Text(
                        text = title,
                        color = ShelfColors.Text,
                        fontSize = 14.sp,
                        fontWeight = FontWeight.Medium,
                        maxLines = if (item.kind == "note") 2 else 1,
                        overflow = TextOverflow.Ellipsis,
                        modifier = if (item.kind == "note") {
                            Modifier.clickable {
                                val text = revealedText ?: item.text
                                if (text.isBlank() && item.maxHits > 0) onRevealNote()
                                else onInspectNote("Note from ${item.from.ifBlank { "Shelf" }}", text)
                            }
                        } else if (item.kind == "bundle") {
                            Modifier.clickable { expanded = !expanded }
                        } else Modifier
                    )
                    Spacer(Modifier.height(2.dp))
                    val metaParts = buildList {
                        if (item.kind == "bundle") add("${item.files.size} files")
                        if (item.size > 0) add(formatBytes(item.size))
                        if (item.from.isNotBlank()) add(item.from)
                        if (item.time > 0) add(relativeTime(nowMs - item.time))
                    }
                    Text(
                        text = metaParts.joinToString(" · "),
                        color = ShelfColors.Muted,
                        fontSize = 11.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                    if (item.watching) {
                        Spacer(Modifier.height(4.dp))
                        Surface(
                            color = ShelfColors.Live.copy(alpha = 0.14f),
                            border = BorderStroke(1.dp, ShelfColors.Live.copy(alpha = 0.4f)),
                            shape = RoundedCornerShape(6.dp)
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 6.dp, vertical = 2.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Box(
                                    modifier = Modifier
                                        .size(6.dp)
                                        .clip(CircleShape)
                                        .background(ShelfColors.Live)
                                )
                                Spacer(Modifier.width(5.dp))
                                Text(
                                    text = "LIVE · v${item.version.coerceAtLeast(1)}",
                                    color = ShelfColors.Live,
                                    fontSize = 10.sp,
                                    fontWeight = FontWeight.SemiBold,
                                    fontFamily = FontFamily.Monospace
                                )
                            }
                        }
                    }
                }

                if (item.kind == "note") {
                    val text = revealedText ?: item.text
                    if (text.isBlank() && item.maxHits > 0) {
                        IconButton(onClick = onRevealNote) {
                            Icon(Icons.Outlined.Visibility, contentDescription = "Reveal", tint = ShelfColors.Accent)
                        }
                    } else {
                        IconButton(onClick = { onCopyNote(text) }) {
                            Icon(Icons.Outlined.ContentCopy, contentDescription = "Copy", tint = ShelfColors.Text, modifier = Modifier.size(19.dp))
                        }
                    }
                } else {
                    if (item.kind == "bundle") {
                        IconButton(onClick = { expanded = !expanded }) {
                            Icon(
                                if (expanded) Icons.Outlined.ExpandLess else Icons.Outlined.ExpandMore,
                                contentDescription = "Expand",
                                tint = ShelfColors.Muted
                            )
                        }
                    }
                    IconButton(onClick = onDownload) {
                        Icon(Icons.Outlined.Download, contentDescription = "Download", tint = ShelfColors.Accent, modifier = Modifier.size(20.dp))
                    }
                }

                if (canDelete) {
                    IconButton(onClick = onDelete) {
                        Icon(Icons.Outlined.DeleteOutline, contentDescription = "Delete", tint = ShelfColors.Muted, modifier = Modifier.size(19.dp))
                    }
                }
            }

            if (item.kind == "bundle" && expanded && item.files.isNotEmpty()) {
                HorizontalDivider(color = ShelfColors.Border, modifier = Modifier.padding(vertical = 8.dp))
                Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                    item.files.forEach { bf ->
                        Row(
                            modifier = Modifier.fillMaxWidth().padding(vertical = 2.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Text(
                                text = bf.name,
                                color = ShelfColors.Text,
                                fontSize = 12.sp,
                                maxLines = 1,
                                overflow = TextOverflow.Ellipsis,
                                modifier = Modifier.weight(1f)
                            )
                            Text(
                                text = formatBytes(bf.size),
                                color = ShelfColors.Muted,
                                fontSize = 11.sp,
                                fontFamily = FontFamily.Monospace
                            )
                            IconButton(onClick = { onDownloadBundleFile(bf) }, modifier = Modifier.size(30.dp)) {
                                Icon(Icons.Outlined.Download, contentDescription = "Download file", tint = ShelfColors.Accent, modifier = Modifier.size(16.dp))
                            }
                        }
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun PairDeviceSheet(
    ui: ShelfUiState,
    onDismiss: () -> Unit,
    onScanLan: () -> Unit,
    onScanQr: () -> Unit,
    onConnectUrl: (String, String?) -> Unit,
    onUnpair: () -> Unit
) {
    var manualUrl by remember(ui.paired?.url) { mutableStateOf(ui.paired?.url ?: "") }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        containerColor = ShelfColors.Surface,
        contentColor = ShelfColors.Text
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(horizontal = 18.dp, vertical = 8.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
                Text("Connect to PC", fontSize = 18.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
                Button(
                    onClick = onScanQr,
                    shape = RoundedCornerShape(10.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = ShelfColors.Accent, contentColor = Color.Black)
                ) {
                    Icon(Icons.Outlined.QrCodeScanner, contentDescription = null, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(6.dp))
                    Text("Scan QR", fontWeight = FontWeight.SemiBold)
                }
            }

            ui.paired?.let { p ->
                Surface(
                    color = ShelfColors.SurfaceAlt,
                    border = BorderStroke(1.dp, ShelfColors.Border),
                    shape = RoundedCornerShape(12.dp),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Row(
                        modifier = Modifier.padding(12.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text("PAIRED DEVICE", color = ShelfColors.Muted, fontSize = 10.sp, fontFamily = FontFamily.Monospace)
                            Text(p.name, color = ShelfColors.Text, fontWeight = FontWeight.Medium)
                            Text(p.url, color = ShelfColors.Muted, fontSize = 12.sp, fontFamily = FontFamily.Monospace)
                        }
                        TextButton(onClick = onUnpair) {
                            Text("Unpair", color = ShelfColors.Danger)
                        }
                    }
                }
            }

            Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
                Text("DISCOVERED ON WI-FI", color = ShelfColors.Muted, fontSize = 11.sp, fontFamily = FontFamily.Monospace, modifier = Modifier.weight(1f))
                if (ui.isScanning) {
                    CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp, color = ShelfColors.Accent)
                } else {
                    TextButton(onClick = onScanLan) {
                        Text("Scan", color = ShelfColors.Accent, fontSize = 12.sp)
                    }
                }
            }

            if (ui.discovered.isEmpty()) {
                Text(
                    text = if (ui.isScanning) "Searching local network..." else "No Shelf PCs found on Wi-Fi yet. Open Shelf on your PC or scan its QR code.",
                    color = ShelfColors.Muted,
                    fontSize = 13.sp
                )
            } else {
                ui.discovered.forEach { d ->
                    Surface(
                        color = ShelfColors.SurfaceAlt,
                        border = BorderStroke(1.dp, ShelfColors.Border),
                        shape = RoundedCornerShape(12.dp),
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(12.dp))
                            .clickable { onConnectUrl(d.url, d.name) }
                    ) {
                        Row(
                            modifier = Modifier.padding(12.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Icon(Icons.Outlined.Computer, contentDescription = null, tint = ShelfColors.Accent)
                            Spacer(Modifier.width(10.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Text(d.name, color = ShelfColors.Text, fontWeight = FontWeight.Medium)
                                Text(d.url, color = ShelfColors.Muted, fontSize = 12.sp, fontFamily = FontFamily.Monospace)
                            }
                            if (d.pinRequired) {
                                Icon(Icons.Outlined.Lock, contentDescription = "PIN", tint = ShelfColors.Muted, modifier = Modifier.size(16.dp))
                            }
                        }
                    }
                }
            }

            OutlinedTextField(
                value = manualUrl,
                onValueChange = { manualUrl = it },
                label = { Text("Manual address (e.g. 192.168.0.100:7373)", fontSize = 12.sp) },
                singleLine = true,
                keyboardOptions = KeyboardOptions(imeAction = ImeAction.Go),
                keyboardActions = KeyboardActions(onGo = { onConnectUrl(manualUrl, null) }),
                shape = RoundedCornerShape(12.dp),
                colors = OutlinedTextFieldDefaults.colors(
                    focusedBorderColor = ShelfColors.Accent,
                    unfocusedBorderColor = ShelfColors.Border,
                    focusedTextColor = ShelfColors.Text,
                    unfocusedTextColor = ShelfColors.Text
                ),
                modifier = Modifier.fillMaxWidth()
            )

            Button(
                onClick = { onConnectUrl(manualUrl, null) },
                enabled = manualUrl.isNotBlank(),
                modifier = Modifier.fillMaxWidth().height(46.dp),
                shape = RoundedCornerShape(12.dp),
                colors = ButtonDefaults.buttonColors(containerColor = ShelfColors.SurfaceAlt, contentColor = ShelfColors.Text)
            ) {
                Text("Connect")
            }
            Spacer(Modifier.height(8.dp))
        }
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
    Box(
        modifier = Modifier.fillMaxSize().padding(24.dp),
        contentAlignment = Alignment.Center
    ) {
        Surface(
            color = ShelfColors.Surface,
            border = BorderStroke(1.dp, ShelfColors.Border),
            shape = RoundedCornerShape(16.dp),
            modifier = Modifier.fillMaxWidth()
        ) {
            Column(
                modifier = Modifier.padding(22.dp),
                horizontalAlignment = Alignment.CenterHorizontally
            ) {
                if (loading) {
                    CircularProgressIndicator(color = ShelfColors.Accent, modifier = Modifier.size(28.dp), strokeWidth = 2.5.dp)
                    Spacer(Modifier.height(14.dp))
                }
                Text(title, color = ShelfColors.Text, fontSize = 17.sp, fontWeight = FontWeight.SemiBold)
                Spacer(Modifier.height(6.dp))
                Text(subtitle, color = ShelfColors.Muted, fontSize = 13.sp)
                Spacer(Modifier.height(16.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    Button(
                        onClick = onPrimary,
                        shape = RoundedCornerShape(10.dp),
                        colors = ButtonDefaults.buttonColors(containerColor = ShelfColors.Accent, contentColor = Color.Black)
                    ) {
                        Text(primaryLabel, fontWeight = FontWeight.SemiBold)
                    }
                    if (secondaryLabel != null && onSecondary != null) {
                        OutlinedButton(
                            onClick = onSecondary,
                            shape = RoundedCornerShape(10.dp),
                            border = BorderStroke(1.dp, ShelfColors.Border)
                        ) {
                            Text(secondaryLabel, color = ShelfColors.Text)
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun PinUnlockCard(
    pcName: String,
    error: String?,
    onSubmit: (String) -> Unit,
    onSwitchPc: () -> Unit
) {
    var pin by remember { mutableStateOf("") }
    Box(modifier = Modifier.fillMaxSize().padding(24.dp), contentAlignment = Alignment.Center) {
        Surface(
            color = ShelfColors.Surface,
            border = BorderStroke(1.dp, ShelfColors.Border),
            shape = RoundedCornerShape(16.dp),
            modifier = Modifier.fillMaxWidth()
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
                error?.let {
                    Text(it, color = ShelfColors.Danger, fontSize = 12.sp)
                }
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    Button(
                        onClick = { onSubmit(pin) },
                        enabled = pin.isNotBlank(),
                        shape = RoundedCornerShape(10.dp),
                        colors = ButtonDefaults.buttonColors(containerColor = ShelfColors.Accent, contentColor = Color.Black)
                    ) {
                        Text("Unlock", fontWeight = FontWeight.SemiBold)
                    }
                    TextButton(onClick = onSwitchPc) {
                        Text("Switch PC", color = ShelfColors.Muted)
                    }
                }
            }
        }
    }
}

@Composable
private fun NewNoteDialog(onDismiss: () -> Unit, onSend: (String) -> Unit) {
    var text by remember { mutableStateOf("") }
    AlertDialog(
        onDismissRequest = onDismiss,
        containerColor = ShelfColors.Surface,
        title = { Text("New Note", color = ShelfColors.Text, fontSize = 16.sp) },
        text = {
            OutlinedTextField(
                value = text,
                onValueChange = { text = it },
                placeholder = { Text("Paste text or a link...", color = ShelfColors.Muted) },
                minLines = 4,
                maxLines = 8,
                shape = RoundedCornerShape(12.dp),
                modifier = Modifier.fillMaxWidth()
            )
        },
        confirmButton = {
            Button(
                onClick = { onSend(text) },
                enabled = text.isNotBlank(),
                colors = ButtonDefaults.buttonColors(containerColor = ShelfColors.Accent, contentColor = Color.Black)
            ) {
                Text("Send", fontWeight = FontWeight.SemiBold)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) {
                Text("Cancel", color = ShelfColors.Muted)
            }
        }
    )
}

private fun copyToClipboard(context: Context, text: String) {
    val cm = context.getSystemService(Context.CLIPBOARD_SERVICE) as ClipboardManager
    cm.setPrimaryClip(ClipData.newPlainText("Shelf", text))
}

private fun formatBytes(bytes: Long): String {
    if (bytes < 1024) return "$bytes B"
    val exp = (ln(bytes.toDouble()) / ln(1024.0)).toInt().coerceAtMost(4)
    val unit = "KMGT"[exp - 1]
    val value = bytes / 1024.0.pow(exp.toDouble())
    return String.format(Locale.US, "%.1f %sB", value, unit)
}

private fun relativeTime(diffMs: Long): String {
    val sec = (diffMs / 1000L).coerceAtLeast(0)
    return when {
        sec < 60 -> "just now"
        sec < 3600 -> "${sec / 60}m ago"
        sec < 86400 -> "${sec / 3600}h ago"
        else -> "${sec / 86400}d ago"
    }
}
