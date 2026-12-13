package app.shelf.android.ui

import android.content.Intent
import android.graphics.Bitmap
import android.media.MediaRecorder
import android.os.Build
import android.provider.ContactsContract
import kotlinx.coroutines.delay
import java.io.File
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import app.shelf.android.host.HostedItem
import app.shelf.android.host.PhoneHostManager
import app.shelf.android.host.PhoneHostState
import com.google.zxing.BarcodeFormat
import com.google.zxing.qrcode.QRCodeWriter
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.outlined.OpenInNew
import androidx.compose.material.icons.outlined.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.rotate
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import app.shelf.android.R
import app.shelf.android.data.OutboxStore
import app.shelf.android.data.ShelfApiClient
import app.shelf.android.model.*
import java.util.Locale

@Composable
private fun ItemQrImage(
    url: String,
    api: ShelfApiClient,
    contentDescription: String,
    modifier: Modifier = Modifier
) {
    val bmp by produceState<Bitmap?>(null, url) {
        value = api.fetchUrlBitmap(url)
    }
    if (bmp != null) {
        Image(
            bitmap = bmp!!.asImageBitmap(),
            contentDescription = contentDescription,
            contentScale = ContentScale.Fit,
            modifier = modifier
        )
    } else {
        Box(modifier = modifier, contentAlignment = Alignment.Center) {
            CircularProgressIndicator(strokeWidth = 2.dp, modifier = Modifier.size(24.dp))
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ItemDetailSheet(
    item: ShelfItem,
    baseUrl: String,
    api: ShelfApiClient,
    revealedText: String?,
    nowMs: Long,
    canDelete: Boolean,
    isHost: Boolean = false,
    onDismiss: () -> Unit,
    onDownload: () -> Unit,
    onDownloadBundleFile: (BundleFile) -> Unit,
    onRevealNote: () -> Unit,
    onCopyText: (String) -> Unit,
    onCopyLink: () -> Unit,
    onOpenFullImage: () -> Unit,
    onOpenUrl: (String) -> Unit,
    onStreamMedia: () -> Unit = {},
    onSetPassword: (String) -> Unit = {},
    onDelete: () -> Unit
) {
    val accent = shelfAccent()
    val isMd = remember(item.name) {
        val ext = item.name.substringAfterLast('.', "").lowercase(Locale.getDefault())
        ext == "md" || ext == "markdown"
    }
    val isText = remember(item.name, item.kind, item.maxHits) {
        item.kind == "file" && item.maxHits == 0 && isTextPreviewFile(item.name)
    }

    var textBody by remember(item.id, item.version) { mutableStateOf<String?>(null) }
    var imgBmp by remember(item.id, item.version) { mutableStateOf<Bitmap?>(null) }
    var rawMode by remember { mutableStateOf(false) }
    var showPwDialog by remember { mutableStateOf(false) }
    var pwInput by remember { mutableStateOf("") }
    val isMedia = remember(item.name, item.kind, item.maxHits) {
        item.kind == "file" && item.maxHits == 0 && isStreamableMediaFile(item.name)
    }

    LaunchedEffect(item.id, item.version) {
        if (item.img && item.maxHits == 0 && baseUrl.isNotEmpty()) {
            imgBmp = api.fetchBitmap(baseUrl, item.id, item.version, maxDim = 900)
        } else if (isText && baseUrl.isNotEmpty()) {
            api.fetchTextPreview(baseUrl, item.id).onSuccess { textBody = it }
        }
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        containerColor = ShelfColors.Surface,
        contentColor = ShelfColors.Text,
        shape = RoundedCornerShape(topStart = 28.dp, topEnd = 28.dp)
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .navigationBarsPadding()
                .padding(horizontal = 18.dp, vertical = 4.dp)
        ) {
            // Header
            Row(verticalAlignment = Alignment.CenterVertically) {
                ItemBadgeBox(item = item, thumb = if (item.img) imgBmp else null, size = 48)
                Spacer(Modifier.width(13.dp))
                Column(modifier = Modifier.weight(1f)) {
                    val noteBody = (revealedText ?: item.text).trim()
                    val title = when (item.kind) {
                        "note" -> if (item.maxHits > 0 && revealedText == null) "One-time secret note" else noteBody.lineSequence().firstOrNull { it.isNotBlank() }?.take(60) ?: "Note"
                        else -> item.name.ifBlank { "Untitled" }
                    }
                    Text(title, color = ShelfColors.Text, fontSize = 18.sp, fontWeight = FontWeight.SemiBold, maxLines = 2, overflow = TextOverflow.Ellipsis)
                    Spacer(Modifier.height(2.dp))
                    val meta = buildList {
                        if (item.size > 0) add(formatBytes(item.size))
                        if (item.from.isNotBlank()) add(item.from)
                        if (item.time > 0) add(relativeTime(nowMs - item.time))
                    }.joinToString(" · ")
                    Text(meta, color = ShelfColors.Muted, fontSize = 12.sp)
                }
            }

            // Preview area
            if (imgBmp != null || textBody != null || item.kind == "note") {
                Spacer(Modifier.height(16.dp))
                Surface(
                    color = ShelfColors.SurfaceAlt,
                    border = BorderStroke(1.dp, ShelfColors.Border),
                    shape = RoundedCornerShape(16.dp),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Column {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 14.dp, vertical = 8.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text("PREVIEW", color = ShelfColors.Muted, fontSize = 11.sp, fontFamily = FontFamily.Monospace)
                            if (isMd && textBody != null) {
                                Surface(
                                    color = ShelfColors.Bg,
                                    border = BorderStroke(1.dp, ShelfColors.Border),
                                    shape = RoundedCornerShape(9.dp)
                                ) {
                                    Row(modifier = Modifier.padding(2.dp)) {
                                        listOf(false to "Rendered", true to "Raw").forEach { (isR, lbl) ->
                                            val sel = rawMode == isR
                                            Box(
                                                modifier = Modifier
                                                    .clip(RoundedCornerShape(7.dp))
                                                    .background(if (sel) ShelfColors.Border2 else Color.Transparent)
                                                    .clickable { rawMode = isR }
                                                    .padding(horizontal = 10.dp, vertical = 3.dp)
                                            ) {
                                                Text(lbl, color = if (sel) ShelfColors.Text else ShelfColors.Muted, fontSize = 11.sp, fontWeight = FontWeight.Medium)
                                            }
                                        }
                                    }
                                }
                            }
                        }
                        HorizontalDivider(color = ShelfColors.Border)
                        when {
                            imgBmp != null -> {
                                Image(
                                    bitmap = imgBmp!!.asImageBitmap(),
                                    contentDescription = item.name,
                                    contentScale = ContentScale.Fit,
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .heightIn(max = 260.dp)
                                        .clickable(onClick = onOpenFullImage)
                                        .padding(10.dp)
                                )
                            }
                            textBody != null -> {
                                Box(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .heightIn(max = 260.dp)
                                        .verticalScroll(rememberScrollState())
                                        .padding(14.dp)
                                ) {
                                    if (isMd && !rawMode) {
                                        SimpleMarkdownView(textBody!!)
                                    } else {
                                        Text(
                                            text = textBody!!,
                                            color = ShelfColors.Text,
                                            fontSize = 12.sp,
                                            fontFamily = FontFamily.Monospace,
                                            lineHeight = 18.sp
                                        )
                                    }
                                }
                            }
                            item.kind == "note" -> {
                                val noteText = (revealedText ?: item.text).trim()
                                val subKind = effectiveSubKind(item, noteText)
                                val wifi = if (subKind == "wifi") parseWifiPayload(noteText) else null
                                val vcard = if (subKind == "vcard") parseVCardPayload(noteText) else null
                                var showSecret by remember(item.id) { mutableStateOf(false) }
                                var showQr by remember(item.id) { mutableStateOf(false) }

                                Column(modifier = Modifier.fillMaxWidth().padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                                    when {
                                        noteText.isBlank() && item.maxHits > 0 -> {
                                            Text("Hidden one-time note — tap Reveal below.", color = ShelfColors.Muted, fontSize = 13.sp)
                                        }
                                        wifi != null -> {
                                            Text("Wi-Fi Network: ${wifi.ssid}", color = ShelfColors.Text, fontWeight = FontWeight.SemiBold, fontSize = 14.sp)
                                            Text("Security: ${wifi.auth}", color = ShelfColors.Muted, fontSize = 12.sp)
                                            if (wifi.pass.isNotBlank()) {
                                                Text(
                                                    if (showSecret) "Password: ${wifi.pass}" else "Password: ••••••••••",
                                                    color = ShelfColors.Text,
                                                    fontFamily = FontFamily.Monospace,
                                                    fontSize = 12.5.sp
                                                )
                                            }
                                            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                                if (wifi.pass.isNotBlank()) {
                                                    TextButton(onClick = { showSecret = !showSecret }) {
                                                        Text(if (showSecret) "Hide password" else "Show password")
                                                    }
                                                }
                                                TextButton(onClick = { showQr = !showQr }) {
                                                    Text(if (showQr) "Hide QR" else "Show Wi-Fi QR")
                                                }
                                            }
                                            if (showQr) {
                                                ItemQrImage(
                                                    url = "${baseUrl.trimEnd('/')}/api/items/${item.id}/qr.png",
                                                    api = api,
                                                    contentDescription = "Wi-Fi QR",
                                                    modifier = Modifier.size(200.dp).align(Alignment.CenterHorizontally).clip(RoundedCornerShape(12.dp)).background(Color.White).padding(8.dp)
                                                )
                                            }
                                        }
                                        vcard != null -> {
                                            Text("Contact: ${vcard.fn.ifBlank { "vCard" }}", color = ShelfColors.Text, fontWeight = FontWeight.SemiBold, fontSize = 14.sp)
                                            if (vcard.tel.isNotBlank()) Text("Phone: ${vcard.tel}", color = ShelfColors.Muted, fontSize = 12.5.sp, fontFamily = FontFamily.Monospace)
                                            if (vcard.email.isNotBlank()) Text("Email: ${vcard.email}", color = ShelfColors.Muted, fontSize = 12.5.sp, fontFamily = FontFamily.Monospace)
                                            TextButton(onClick = { showQr = !showQr }) {
                                                Text(if (showQr) "Hide QR" else "Show Contact QR")
                                            }
                                            if (showQr) {
                                                ItemQrImage(
                                                    url = "${baseUrl.trimEnd('/')}/api/items/${item.id}/qr.png",
                                                    api = api,
                                                    contentDescription = "Contact QR",
                                                    modifier = Modifier.size(200.dp).align(Alignment.CenterHorizontally).clip(RoundedCornerShape(12.dp)).background(Color.White).padding(8.dp)
                                                )
                                            }
                                        }
                                        (item.secret || subKind == "secret") && item.maxHits == 0 -> {
                                            Text(
                                                if (showSecret) noteText else "••••••••••••••••••••",
                                                color = ShelfColors.Text,
                                                fontSize = 13.sp,
                                                fontFamily = FontFamily.Monospace,
                                                lineHeight = 19.sp
                                            )
                                            TextButton(onClick = { showSecret = !showSecret }) {
                                                Text(if (showSecret) "Hide secret" else "Reveal secret")
                                            }
                                        }
                                        else -> {
                                            Text(noteText, color = ShelfColors.Text, fontSize = 13.sp, fontFamily = FontFamily.Monospace, lineHeight = 19.sp)
                                        }
                                    }
                                }
                            }
                        }
                    }
                }
            }

            // Bundle entries
            if (item.kind == "bundle" && item.files.isNotEmpty()) {
                Spacer(Modifier.height(14.dp))
                Surface(
                    color = ShelfColors.SurfaceAlt,
                    border = BorderStroke(1.dp, ShelfColors.Border),
                    shape = RoundedCornerShape(14.dp),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text("FILES (${item.files.size})", color = ShelfColors.Muted, fontSize = 10.5.sp, fontFamily = FontFamily.Monospace)
                        item.files.forEach { bf ->
                            Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
                                Text(bf.name, color = ShelfColors.Text, fontSize = 12.5.sp, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
                                Text(formatBytes(bf.size), color = ShelfColors.Muted, fontSize = 11.sp, fontFamily = FontFamily.Monospace)
                                IconButton(onClick = { onDownloadBundleFile(bf) }, modifier = Modifier.size(30.dp)) {
                                    Icon(Icons.Outlined.Download, contentDescription = "Download", tint = accent, modifier = Modifier.size(16.dp))
                                }
                            }
                        }
                    }
                }
            }

            // 4-col fact bar
            Spacer(Modifier.height(14.dp))
            Surface(
                color = ShelfColors.SurfaceDeep,
                border = BorderStroke(1.dp, ShelfColors.Border),
                shape = RoundedCornerShape(14.dp),
                modifier = Modifier.fillMaxWidth()
            ) {
                Row(modifier = Modifier.fillMaxWidth()) {
                    val keeps = if (item.expires > nowMs) formatLeft(item.expires - nowMs) else "∞"
                    val sizeLbl = if (item.kind == "note") "${item.text.length} ch" else formatBytes(item.size)
                    val fromLbl = item.from.split(" ").firstOrNull()?.ifBlank { "PC" } ?: "PC"
                    FactCell(sizeLbl, "Size", Modifier.weight(1f))
                    VerticalDivider(color = ShelfColors.Border, modifier = Modifier.height(52.dp))
                    FactCell("${item.hits}", "Pulls", Modifier.weight(1f))
                    VerticalDivider(color = ShelfColors.Border, modifier = Modifier.height(52.dp))
                    FactCell(keeps, "Keeps", Modifier.weight(1f))
                    VerticalDivider(color = ShelfColors.Border, modifier = Modifier.height(52.dp))
                    FactCell(fromLbl, "From", Modifier.weight(1f))
                }
            }

            if (item.sha256.isNotBlank() || item.protected) {
                Spacer(Modifier.height(10.dp))
                Surface(
                    color = ShelfColors.SurfaceAlt,
                    border = BorderStroke(1.dp, ShelfColors.Border),
                    shape = RoundedCornerShape(12.dp),
                    modifier = Modifier.fillMaxWidth().let { mod ->
                        if (item.sha256.isNotBlank()) mod.clickable { onCopyText(item.sha256) } else mod
                    }
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 12.dp, vertical = 9.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        if (item.sha256.isNotBlank()) {
                            Text(
                                "SHA-256: ${item.sha256.take(16)}…",
                                color = ShelfColors.Muted,
                                fontSize = 11.5.sp,
                                fontFamily = FontFamily.Monospace
                            )
                        }
                        if (item.protected) {
                            Text(
                                "LOCKED",
                                color = accent,
                                fontSize = 10.5.sp,
                                fontWeight = FontWeight.Bold,
                                fontFamily = FontFamily.Monospace
                            )
                        }
                    }
                }
            }

            // Primary CTA
            Spacer(Modifier.height(16.dp))
            val noteText = (revealedText ?: item.text).trim()
            val subKind = effectiveSubKind(item, noteText)
            val wifi = if (item.kind == "note" && subKind == "wifi") parseWifiPayload(noteText) else null
            val vcard = if (item.kind == "note" && subKind == "vcard") parseVCardPayload(noteText) else null
            val context = LocalContext.current

            if (item.kind == "note") {
                when {
                    noteText.isBlank() && item.maxHits > 0 -> {
                        Button(
                            onClick = onRevealNote,
                            modifier = Modifier.fillMaxWidth().height(52.dp),
                            shape = RoundedCornerShape(16.dp),
                            colors = ButtonDefaults.buttonColors(containerColor = accent, contentColor = Color(0xFF1A0D05))
                        ) {
                            Icon(Icons.Outlined.Visibility, contentDescription = null)
                            Spacer(Modifier.width(8.dp))
                            Text("Reveal one-time note", fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                        }
                    }
                    subKind == "url" -> {
                        Button(
                            onClick = { onOpenUrl(noteText); onDismiss() },
                            modifier = Modifier.fillMaxWidth().height(52.dp),
                            shape = RoundedCornerShape(16.dp),
                            colors = ButtonDefaults.buttonColors(containerColor = accent, contentColor = Color(0xFF1A0D05))
                        ) {
                            Icon(Icons.AutoMirrored.Outlined.OpenInNew, contentDescription = null)
                            Spacer(Modifier.width(8.dp))
                            Text("Open in browser", fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                        }
                    }
                    wifi != null -> {
                        Button(
                            onClick = { onCopyText(wifi.pass.ifBlank { wifi.ssid }); onDismiss() },
                            modifier = Modifier.fillMaxWidth().height(52.dp),
                            shape = RoundedCornerShape(16.dp),
                            colors = ButtonDefaults.buttonColors(containerColor = accent, contentColor = Color(0xFF1A0D05))
                        ) {
                            Icon(Icons.Outlined.Wifi, contentDescription = null)
                            Spacer(Modifier.width(8.dp))
                            Text(if (wifi.pass.isNotBlank()) "Copy Wi-Fi password" else "Copy network name", fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                        }
                    }
                    vcard != null -> {
                        Button(
                            onClick = {
                                val intent = Intent(ContactsContract.Intents.Insert.ACTION).apply {
                                    type = ContactsContract.RawContacts.CONTENT_TYPE
                                    if (vcard.fn.isNotBlank()) putExtra(ContactsContract.Intents.Insert.NAME, vcard.fn)
                                    if (vcard.tel.isNotBlank()) putExtra(ContactsContract.Intents.Insert.PHONE, vcard.tel)
                                    if (vcard.email.isNotBlank()) putExtra(ContactsContract.Intents.Insert.EMAIL, vcard.email)
                                }
                                runCatching { context.startActivity(intent) }
                                onDismiss()
                            },
                            modifier = Modifier.fillMaxWidth().height(52.dp),
                            shape = RoundedCornerShape(16.dp),
                            colors = ButtonDefaults.buttonColors(containerColor = accent, contentColor = Color(0xFF1A0D05))
                        ) {
                            Icon(Icons.Outlined.PersonAdd, contentDescription = null)
                            Spacer(Modifier.width(8.dp))
                            Text("Save contact", fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                        }
                    }
                    else -> {
                        Button(
                            onClick = { onCopyText(noteText); onDismiss() },
                            modifier = Modifier.fillMaxWidth().height(52.dp),
                            shape = RoundedCornerShape(16.dp),
                            colors = ButtonDefaults.buttonColors(containerColor = accent, contentColor = Color(0xFF1A0D05))
                        ) {
                            Icon(Icons.Outlined.ContentCopy, contentDescription = null)
                            Spacer(Modifier.width(8.dp))
                            Text("Copy note", fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                        }
                    }
                }
            } else {
                Button(
                    onClick = { onDownload(); onDismiss() },
                    modifier = Modifier.fillMaxWidth().height(52.dp),
                    shape = RoundedCornerShape(16.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = accent, contentColor = Color(0xFF1A0D05))
                ) {
                    Icon(Icons.Outlined.Download, contentDescription = null)
                    Spacer(Modifier.width(8.dp))
                    Text("Download to Shelf folder", fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                }
                if (isMedia) {
                    Spacer(Modifier.height(8.dp))
                    OutlinedButton(
                        onClick = { onStreamMedia(); onDismiss() },
                        modifier = Modifier.fillMaxWidth().height(48.dp),
                        shape = RoundedCornerShape(14.dp),
                        border = BorderStroke(1.dp, ShelfColors.Border)
                    ) {
                        Icon(Icons.Outlined.PlayArrow, contentDescription = null, tint = accent)
                        Spacer(Modifier.width(8.dp))
                        Text("Stream / Play", color = ShelfColors.Text, fontWeight = FontWeight.SemiBold)
                    }
                }
                if (isHost) {
                    Spacer(Modifier.height(8.dp))
                    TextButton(
                        onClick = { pwInput = ""; showPwDialog = true },
                        modifier = Modifier.align(Alignment.CenterHorizontally)
                    ) {
                        Text(
                            if (item.protected) "Change / Clear download password" else "Set download password",
                            color = ShelfColors.Muted,
                            fontSize = 12.5.sp
                        )
                    }
                }
            }

            // 3-col secondary actions
            Spacer(Modifier.height(10.dp))
            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                val isUrl = item.kind == "note" && Regex("^https?://\\S+$", RegexOption.IGNORE_CASE).matches(noteText)
                OutlinedButton(
                    onClick = {
                        if (isUrl) onOpenUrl(noteText) else onCopyLink()
                    },
                    modifier = Modifier.weight(1f).height(48.dp),
                    shape = RoundedCornerShape(14.dp),
                    border = BorderStroke(1.dp, ShelfColors.Border2),
                    colors = ButtonDefaults.outlinedButtonColors(containerColor = ShelfColors.SurfaceAlt, contentColor = ShelfColors.Muted)
                ) {
                    Icon(if (isUrl) Icons.AutoMirrored.Outlined.OpenInNew else Icons.Outlined.ContentCopy, contentDescription = null, tint = ShelfColors.Text, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(5.dp))
                    Text(if (isUrl) "Open" else "Copy link", fontSize = 12.sp)
                }
                if (canDelete) {
                    OutlinedButton(
                        onClick = { onDelete(); onDismiss() },
                        modifier = Modifier.weight(1f).height(48.dp),
                        shape = RoundedCornerShape(14.dp),
                        border = BorderStroke(1.dp, ShelfColors.Border2),
                        colors = ButtonDefaults.outlinedButtonColors(containerColor = ShelfColors.SurfaceAlt, contentColor = ShelfColors.Danger)
                    ) {
                        Icon(Icons.Outlined.DeleteOutline, contentDescription = null, tint = ShelfColors.Danger, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(5.dp))
                        Text("Delete", fontSize = 12.sp)
                    }
                }
            }
            Spacer(Modifier.height(16.dp))
        }
    }

    if (showPwDialog) {
        AlertDialog(
            onDismissRequest = { showPwDialog = false },
            containerColor = ShelfColors.Surface,
            titleContentColor = ShelfColors.Text,
            textContentColor = ShelfColors.Muted,
            title = { Text(if (item.protected) "Download Password" else "Set Download Password") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        if (item.protected) "Enter a new password, or leave blank to clear protection."
                        else "Require a password before guests can download this item.",
                        fontSize = 13.sp
                    )
                    OutlinedTextField(
                        value = pwInput,
                        onValueChange = { pwInput = it },
                        placeholder = { Text("Password (blank clears)") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                }
            },
            confirmButton = {
                TextButton(onClick = {
                    showPwDialog = false
                    onSetPassword(pwInput.trim())
                }) {
                    Text("Save", color = accent)
                }
            },
            dismissButton = {
                TextButton(onClick = { showPwDialog = false }) {
                    Text("Cancel", color = ShelfColors.Muted)
                }
            }
        )
    }
}

@Composable
private fun FactCell(value: String, label: String, modifier: Modifier = Modifier) {
    Column(modifier = modifier.padding(horizontal = 10.dp, vertical = 9.dp)) {
        Text(value, color = ShelfColors.Text, fontSize = 13.sp, fontWeight = FontWeight.SemiBold, fontFamily = FontFamily.Monospace, maxLines = 1, overflow = TextOverflow.Ellipsis)
        Text(label, color = ShelfColors.Muted, fontSize = 11.sp)
    }
}

@Composable
private fun SimpleMarkdownView(src: String) {
    val accent = shelfAccent()
    val lines = remember(src) { src.replace("\r\n", "\n").split("\n") }
    Column(verticalArrangement = Arrangement.spacedBy(5.dp)) {
        var inCode = false
        val codeBuf = StringBuilder()
        lines.forEach { raw ->
            if (raw.trimStart().startsWith("```")) {
                if (inCode) {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .clip(RoundedCornerShape(9.dp))
                            .background(ShelfColors.Bg)
                            .border(1.dp, ShelfColors.Border, RoundedCornerShape(9.dp))
                            .padding(10.dp)
                    ) {
                        Text(codeBuf.toString().trimEnd(), color = ShelfColors.Live, fontSize = 11.5.sp, fontFamily = FontFamily.Monospace)
                    }
                    codeBuf.clear()
                    inCode = false
                } else {
                    inCode = true
                }
                return@forEach
            }
            if (inCode) {
                codeBuf.appendLine(raw)
                return@forEach
            }
            val t = raw.trim()
            when {
                t.isEmpty() -> Spacer(Modifier.height(2.dp))
                t.startsWith("# ") -> Text(t.removePrefix("# "), color = ShelfColors.Text, fontSize = 18.sp, fontWeight = FontWeight.Bold)
                t.startsWith("## ") -> Text(t.removePrefix("## "), color = ShelfColors.Text, fontSize = 15.5.sp, fontWeight = FontWeight.SemiBold)
                t.startsWith("### ") -> Text(t.removePrefix("### "), color = ShelfColors.Text, fontSize = 14.sp, fontWeight = FontWeight.SemiBold)
                t.startsWith("- ") || t.startsWith("* ") -> {
                    Row(verticalAlignment = Alignment.Top) {
                        Text("• ", color = accent, fontSize = 13.sp, fontWeight = FontWeight.Bold)
                        Text(t.drop(2).replace("**", ""), color = Color(0xFFC5C2B8), fontSize = 13.sp, lineHeight = 19.sp)
                    }
                }
                t.startsWith("> ") -> {
                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .border(BorderStroke(0.dp, Color.Transparent))
                            .background(ShelfColors.SurfaceDeep, RoundedCornerShape(8.dp))
                            .padding(horizontal = 10.dp, vertical = 6.dp)
                    ) {
                        Text(t.removePrefix("> "), color = ShelfColors.Muted, fontSize = 12.5.sp)
                    }
                }
                else -> Text(t.replace("**", ""), color = Color(0xFFC5C2B8), fontSize = 13.sp, lineHeight = 19.sp)
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ShareToShelfSheet(
    payload: SharePayload,
    pcName: String,
    api: ShelfApiClient,
    onDismiss: () -> Unit,
    onDrop: (ttl: Int, burn: Boolean, bundle: Boolean) -> Unit,
    onHostOnPhone: (ttl: Int, burn: Boolean, bundle: Boolean) -> Unit = { _, _, _ -> }
) {
    val context = LocalContext.current
    val accent = shelfAccent()
    var ttlSeconds by remember { mutableIntStateOf(0) }
    var burn by remember { mutableStateOf(false) }
    var bundle by remember { mutableStateOf(payload.uris.size > 1) }

    val summary = remember(payload) {
        if (payload.uris.isNotEmpty()) {
            var total = 0L
            for (u in payload.uris) {
                val (_, sz) = api.queryFileMeta(context.contentResolver, u)
                if (sz > 0) total += sz
            }
            val countLabel = if (payload.uris.size == 1) "1 file" else "${payload.uris.size} files"
            countLabel to (if (total > 0) "${formatBytes(total)} · ready to drop" else "Ready to drop")
        } else {
            "Shared note" to "${payload.text.orEmpty().length} chars · ready to drop"
        }
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        containerColor = ShelfColors.Surface,
        contentColor = ShelfColors.Text,
        shape = RoundedCornerShape(topStart = 28.dp, topEnd = 28.dp)
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(horizontal = 18.dp, vertical = 4.dp)
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Image(
                    painter = painterResource(R.drawable.ic_shelf_logo),
                    contentDescription = null,
                    modifier = Modifier.size(28.dp).clip(RoundedCornerShape(8.dp))
                )
                Spacer(Modifier.width(10.dp))
                Text("Share to Shelf", color = ShelfColors.Text, fontSize = 16.sp, fontWeight = FontWeight.SemiBold, modifier = Modifier.weight(1f))
                Text("to $pcName", color = ShelfColors.Muted, fontSize = 11.5.sp, fontFamily = FontFamily.Monospace)
            }

            // Stacked card illustration
            Spacer(Modifier.height(14.dp))
            Box(
                modifier = Modifier.fillMaxWidth().height(94.dp),
                contentAlignment = Alignment.Center
            ) {
                if (payload.uris.size > 1) {
                    Box(
                        modifier = Modifier
                            .offset(x = (-32).dp, y = 4.dp)
                            .rotate(-8f)
                            .size(width = 76.dp, height = 84.dp)
                            .clip(RoundedCornerShape(14.dp))
                            .background(Brush.linearGradient(listOf(Color(0xFFF2A65A), Color(0xFFB8431F))))
                            .border(2.dp, ShelfColors.Surface, RoundedCornerShape(14.dp))
                    )
                    Box(
                        modifier = Modifier
                            .offset(x = 32.dp, y = 4.dp)
                            .rotate(8f)
                            .size(width = 76.dp, height = 84.dp)
                            .clip(RoundedCornerShape(14.dp))
                            .background(Brush.linearGradient(listOf(Color(0xFFE9C27A), Color(0xFF7A4E1D))))
                            .border(2.dp, ShelfColors.Surface, RoundedCornerShape(14.dp))
                    )
                }
                Box(
                    modifier = Modifier
                        .size(width = 86.dp, height = 90.dp)
                        .clip(RoundedCornerShape(16.dp))
                        .background(Brush.linearGradient(listOf(accent.copy(alpha = 0.85f), ShelfColors.SurfaceAlt)))
                        .border(2.5.dp, ShelfColors.Surface, RoundedCornerShape(16.dp)),
                    contentAlignment = Alignment.Center
                ) {
                    Icon(
                        if (payload.uris.isNotEmpty()) Icons.Outlined.UploadFile else Icons.Outlined.EditNote,
                        contentDescription = null,
                        tint = ShelfColors.Text,
                        modifier = Modifier.size(32.dp)
                    )
                }
            }

            Column(modifier = Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
                Text(
                    payload.title?.takeIf { it.isNotBlank() } ?: summary.first,
                    color = ShelfColors.Text, fontSize = 17.sp, fontWeight = FontWeight.SemiBold,
                    maxLines = 2, overflow = TextOverflow.Ellipsis
                )
                Text(summary.second, color = ShelfColors.Muted, fontSize = 12.5.sp)
            }

            Spacer(Modifier.height(16.dp))
            Text("KEEP FOR", color = ShelfColors.Muted, fontSize = 11.sp, fontFamily = FontFamily.Monospace)
            Spacer(Modifier.height(8.dp))
            val ttlOptions = listOf(600 to "10m", 3600 to "1h", 86400 to "24h", 604800 to "7d", 0 to "Forever")
            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(7.dp)) {
                ttlOptions.forEach { (sec, lbl) ->
                    val sel = ttlSeconds == sec
                    Surface(
                        color = if (sel) ShelfColors.Text else ShelfColors.SurfaceAlt,
                        border = BorderStroke(1.dp, if (sel) ShelfColors.Text else ShelfColors.Border),
                        shape = RoundedCornerShape(11.dp),
                        modifier = Modifier
                            .weight(1f)
                            .height(38.dp)
                            .clip(RoundedCornerShape(11.dp))
                            .clickable { ttlSeconds = sec }
                    ) {
                        Box(contentAlignment = Alignment.Center) {
                            Text(lbl, color = if (sel) ShelfColors.Bg else ShelfColors.Muted, fontSize = 12.sp, fontWeight = FontWeight.Medium)
                        }
                    }
                }
            }

            Spacer(Modifier.height(10.dp))
            SheetSwitchRow(
                icon = Icons.Outlined.LocalFireDepartment,
                title = "Burn after pull",
                subtitle = "Delete after first download",
                checked = burn,
                onChecked = { burn = it }
            )
            if (payload.uris.size > 1) {
                SheetSwitchRow(
                    icon = Icons.Outlined.FolderZip,
                    title = "Bundle into one",
                    subtitle = "Group as a single .zip item",
                    checked = bundle,
                    onChecked = { bundle = it }
                )
            }

            Spacer(Modifier.height(12.dp))
            Surface(
                color = ShelfColors.SurfaceAlt,
                border = BorderStroke(1.dp, ShelfColors.Border),
                shape = RoundedCornerShape(14.dp),
                modifier = Modifier.fillMaxWidth()
            ) {
                Row(
                    modifier = Modifier.padding(horizontal = 14.dp, vertical = 11.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Box(modifier = Modifier.size(8.dp).clip(CircleShape).background(ShelfColors.Live))
                    Spacer(Modifier.width(10.dp))
                    Text(pcName, color = ShelfColors.Text, fontSize = 13.sp, fontWeight = FontWeight.Medium, modifier = Modifier.weight(1f))
                    Text("Wi-Fi", color = ShelfColors.Muted, fontSize = 12.sp, fontFamily = FontFamily.Monospace)
                }
            }

            Spacer(Modifier.height(14.dp))
            Button(
                onClick = { onDrop(ttlSeconds, burn, bundle) },
                modifier = Modifier.fillMaxWidth().height(52.dp),
                shape = RoundedCornerShape(16.dp),
                colors = ButtonDefaults.buttonColors(containerColor = accent, contentColor = Color(0xFF1A0D05))
            ) {
                Icon(Icons.Outlined.UploadFile, contentDescription = null)
                Spacer(Modifier.width(8.dp))
                Text("Drop on shelf", fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
            }
            Spacer(Modifier.height(8.dp))
            OutlinedButton(
                onClick = { onHostOnPhone(ttlSeconds, burn, bundle) },
                modifier = Modifier.fillMaxWidth().height(48.dp),
                shape = RoundedCornerShape(14.dp),
                border = BorderStroke(1.dp, ShelfColors.Border2)
            ) {
                Icon(Icons.Outlined.WifiTethering, contentDescription = null, tint = accent, modifier = Modifier.size(18.dp))
                Spacer(Modifier.width(8.dp))
                Text("Host on this phone", color = ShelfColors.Text, fontWeight = FontWeight.SemiBold, fontSize = 14.sp)
            }
            Spacer(Modifier.height(16.dp))
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun NewNoteSheet(
    onDismiss: () -> Unit,
    onAdd: (text: String, burn: Boolean, subKind: String, secret: Boolean) -> Unit
) {
    val accent = shelfAccent()
    var mode by remember { mutableStateOf("note") } // "note" | "wifi" | "vcard"
    var text by remember { mutableStateOf("") }
    var wfSsid by remember { mutableStateOf("") }
    var wfPass by remember { mutableStateOf("") }
    var wfAuth by remember { mutableStateOf("WPA") }
    var vcName by remember { mutableStateOf("") }
    var vcPhone by remember { mutableStateOf("") }
    var vcEmail by remember { mutableStateOf("") }
    var burn by remember { mutableStateOf(false) }
    var secret by remember { mutableStateOf(false) }

    val canSubmit = when (mode) {
        "wifi" -> wfSsid.isNotBlank()
        "vcard" -> vcName.isNotBlank() || vcPhone.isNotBlank() || vcEmail.isNotBlank()
        else -> text.isNotBlank()
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        containerColor = ShelfColors.Surface,
        contentColor = ShelfColors.Text,
        shape = RoundedCornerShape(topStart = 28.dp, topEnd = 28.dp)
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(horizontal = 18.dp, vertical = 4.dp)
        ) {
            Text("Add to shelf", color = ShelfColors.Text, fontSize = 18.sp, fontWeight = FontWeight.SemiBold)
            Spacer(Modifier.height(10.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                listOf("note" to "Note / Link", "wifi" to "Wi-Fi QR", "vcard" to "Contact").forEach { (id, lbl) ->
                    FilterChip(
                        selected = mode == id,
                        onClick = { mode = id },
                        label = { Text(lbl, fontSize = 12.5.sp) }
                    )
                }
            }
            Spacer(Modifier.height(10.dp))
            when (mode) {
                "wifi" -> {
                    OutlinedTextField(
                        value = wfSsid,
                        onValueChange = { wfSsid = it },
                        label = { Text("Network name (SSID)") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                    Spacer(Modifier.height(8.dp))
                    OutlinedTextField(
                        value = wfPass,
                        onValueChange = { wfPass = it },
                        label = { Text("Password (optional)") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                    Spacer(Modifier.height(6.dp))
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        listOf("WPA", "WEP", "nopass").forEach { a ->
                            FilterChip(
                                selected = wfAuth == a,
                                onClick = { wfAuth = a },
                                label = { Text(if (a == "nopass") "Open" else a, fontSize = 12.sp) }
                            )
                        }
                    }
                }
                "vcard" -> {
                    OutlinedTextField(
                        value = vcName,
                        onValueChange = { vcName = it },
                        label = { Text("Full name") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                    Spacer(Modifier.height(8.dp))
                    OutlinedTextField(
                        value = vcPhone,
                        onValueChange = { vcPhone = it },
                        label = { Text("Phone") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                    Spacer(Modifier.height(8.dp))
                    OutlinedTextField(
                        value = vcEmail,
                        onValueChange = { vcEmail = it },
                        label = { Text("Email") },
                        singleLine = true,
                        modifier = Modifier.fillMaxWidth()
                    )
                }
                else -> {
                    OutlinedTextField(
                        value = text,
                        onValueChange = { text = it },
                        placeholder = { Text("Paste a link, snippet, .env secret, or note…", color = ShelfColors.Muted) },
                        minLines = 4,
                        maxLines = 8,
                        shape = RoundedCornerShape(16.dp),
                        colors = OutlinedTextFieldDefaults.colors(
                            focusedContainerColor = ShelfColors.SurfaceAlt,
                            unfocusedContainerColor = ShelfColors.SurfaceAlt,
                            focusedBorderColor = accent,
                            unfocusedBorderColor = ShelfColors.Border,
                            focusedTextColor = ShelfColors.Text,
                            unfocusedTextColor = ShelfColors.Text
                        ),
                        modifier = Modifier.fillMaxWidth()
                    )
                }
            }
            Spacer(Modifier.height(6.dp))
            SheetSwitchRow(
                icon = Icons.Outlined.Lock,
                title = "Mask secret",
                subtitle = "Hide text on screen until revealed",
                checked = secret,
                onChecked = { secret = it }
            )
            SheetSwitchRow(
                icon = Icons.Outlined.LocalFireDepartment,
                title = "Burn after pull",
                subtitle = "Delete after first reveal",
                checked = burn,
                onChecked = { burn = it }
            )
            Spacer(Modifier.height(12.dp))
            Button(
                onClick = {
                    val finalText = when (mode) {
                        "wifi" -> "WIFI:T:$wfAuth;S:${wfSsid.trim()};P:${if (wfAuth == "nopass") "" else wfPass};;"
                        "vcard" -> buildList {
                            add("BEGIN:VCARD")
                            add("VERSION:3.0")
                            if (vcName.isNotBlank()) add("FN:${vcName.trim()}")
                            if (vcPhone.isNotBlank()) add("TEL:${vcPhone.trim()}")
                            if (vcEmail.isNotBlank()) add("EMAIL:${vcEmail.trim()}")
                            add("END:VCARD")
                        }.joinToString("\n")
                        else -> text
                    }
                    onAdd(finalText, burn, if (mode == "note") "" else mode, secret)
                },
                enabled = canSubmit,
                modifier = Modifier.fillMaxWidth().height(52.dp),
                shape = RoundedCornerShape(16.dp),
                colors = ButtonDefaults.buttonColors(containerColor = accent, contentColor = Color(0xFF1A0D05))
            ) {
                Icon(Icons.Outlined.ArrowUpward, contentDescription = null)
                Spacer(Modifier.width(8.dp))
                Text("Add to shelf", fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
            }
            Spacer(Modifier.height(16.dp))
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun VoiceMemoSheet(
    onDismiss: () -> Unit,
    onRecorded: (File) -> Unit
) {
    val context = LocalContext.current
    val accent = shelfAccent()
    var recording by remember { mutableStateOf(false) }
    var elapsedSec by remember { mutableStateOf(0) }
    var errorMsg by remember { mutableStateOf<String?>(null) }
    val outFile = remember {
        File(context.cacheDir, "voice-memo-${System.currentTimeMillis()}.m4a")
    }
    var recorder by remember { mutableStateOf<MediaRecorder?>(null) }

    DisposableEffect(Unit) {
        val r = runCatching {
            val mr = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                MediaRecorder(context)
            } else {
                @Suppress("DEPRECATION")
                MediaRecorder()
            }
            mr.setAudioSource(MediaRecorder.AudioSource.MIC)
            mr.setOutputFormat(MediaRecorder.OutputFormat.MPEG_4)
            mr.setAudioEncoder(MediaRecorder.AudioEncoder.AAC)
            mr.setOutputFile(outFile.absolutePath)
            mr.prepare()
            mr.start()
            mr
        }.onFailure {
            errorMsg = it.message ?: "Could not start microphone"
        }.getOrNull()
        recorder = r
        recording = r != null
        onDispose {
            runCatching { r?.stop() }
            runCatching { r?.release() }
        }
    }

    LaunchedEffect(recording) {
        while (recording) {
            delay(1000)
            elapsedSec++
        }
    }

    ModalBottomSheet(
        onDismissRequest = {
            runCatching { recorder?.stop() }
            runCatching { recorder?.release() }
            outFile.delete()
            onDismiss()
        },
        containerColor = ShelfColors.Surface,
        contentColor = ShelfColors.Text,
        shape = RoundedCornerShape(topStart = 28.dp, topEnd = 28.dp)
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(horizontal = 20.dp, vertical = 8.dp),
            horizontalAlignment = Alignment.CenterHorizontally
        ) {
            Icon(Icons.Outlined.Mic, contentDescription = null, tint = if (recording) Color(0xFFEF4444) else accent, modifier = Modifier.size(40.dp))
            Spacer(Modifier.height(8.dp))
            Text(
                if (errorMsg != null) errorMsg!! else "Recording voice memo…",
                color = ShelfColors.Text,
                fontSize = 17.sp,
                fontWeight = FontWeight.SemiBold
            )
            Spacer(Modifier.height(6.dp))
            val mm = (elapsedSec / 60).toString().padStart(2, '0')
            val ss = (elapsedSec % 60).toString().padStart(2, '0')
            Text("$mm:$ss", color = ShelfColors.Muted, fontSize = 28.sp, fontFamily = FontFamily.Monospace)
            Spacer(Modifier.height(18.dp))
            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                OutlinedButton(
                    onClick = {
                        recording = false
                        runCatching { recorder?.stop() }
                        runCatching { recorder?.release() }
                        outFile.delete()
                        onDismiss()
                    },
                    modifier = Modifier.weight(1f).height(50.dp),
                    shape = RoundedCornerShape(16.dp)
                ) {
                    Text("Cancel")
                }
                Button(
                    enabled = recording,
                    onClick = {
                        recording = false
                        runCatching { recorder?.stop() }
                        runCatching { recorder?.release() }
                        recorder = null
                        if (outFile.exists() && outFile.length() > 0) {
                            onRecorded(outFile)
                        } else {
                            outFile.delete()
                            onDismiss()
                        }
                    },
                    modifier = Modifier.weight(1f).height(50.dp),
                    shape = RoundedCornerShape(16.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = accent, contentColor = Color(0xFF1A0D05))
                ) {
                    Text("Stop & Shelf", fontWeight = FontWeight.SemiBold)
                }
            }
            Spacer(Modifier.height(16.dp))
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun PairDeviceSheet(
    ui: ShelfUiState,
    onDismiss: () -> Unit,
    onScanLan: () -> Unit,
    onScanQr: () -> Unit,
    onConnectUrl: (String, String?) -> Unit,
    onUnpair: () -> Unit,
    onSwitchHost: (PairedServer) -> Unit,
    onForgetHost: (String) -> Unit
) {
    val accent = shelfAccent()
    var manualUrl by remember(ui.paired?.url) { mutableStateOf(ui.paired?.url ?: "") }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        containerColor = ShelfColors.Surface,
        contentColor = ShelfColors.Text,
        shape = RoundedCornerShape(topStart = 28.dp, topEnd = 28.dp)
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .navigationBarsPadding()
                .padding(horizontal = 18.dp, vertical = 4.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp)
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
                Column(modifier = Modifier.weight(1f)) {
                    Text("Connect to your PC", fontSize = 21.sp, fontWeight = FontWeight.Bold)
                    Text("Scan QR on Shelf, or pick it from your Wi-Fi.", color = ShelfColors.Muted, fontSize = 12.5.sp)
                }
                Button(
                    onClick = onScanQr,
                    shape = RoundedCornerShape(12.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = accent, contentColor = Color(0xFF1A0D05))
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
                    shape = RoundedCornerShape(16.dp),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Row(modifier = Modifier.padding(13.dp), verticalAlignment = Alignment.CenterVertically) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text("ACTIVE PC", color = ShelfColors.Muted, fontSize = 10.sp, fontFamily = FontFamily.Monospace)
                            Text(p.name, color = ShelfColors.Text, fontWeight = FontWeight.SemiBold)
                            Text(p.url, color = ShelfColors.Muted, fontSize = 12.sp, fontFamily = FontFamily.Monospace)
                        }
                        TextButton(onClick = onUnpair) {
                            Text("Unpair", color = ShelfColors.Danger)
                        }
                    }
                }
            }

            // Saved PCs (multi-host switch): jump between your desktop and laptop
            // without re-scanning. The active host is shown above.
            val others = ui.savedHosts.filter { it.url.trimEnd('/') != ui.paired?.url?.trimEnd('/') }
            if (others.isNotEmpty()) {
                Text("SAVED PCS", color = ShelfColors.Muted, fontSize = 11.sp, fontFamily = FontFamily.Monospace)
                others.forEach { host ->
                    Surface(
                        color = ShelfColors.SurfaceAlt,
                        border = BorderStroke(1.dp, ShelfColors.Border),
                        shape = RoundedCornerShape(14.dp),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Row(modifier = Modifier.padding(horizontal = 12.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                            Icon(Icons.Outlined.Computer, contentDescription = null, tint = ShelfColors.Muted, modifier = Modifier.size(20.dp))
                            Spacer(Modifier.width(10.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Text(host.name, color = ShelfColors.Text, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                                Text(host.url, color = ShelfColors.Muted, fontSize = 11.5.sp, fontFamily = FontFamily.Monospace, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            }
                            TextButton(onClick = { onSwitchHost(host) }) {
                                Text("Switch", color = accent, fontWeight = FontWeight.SemiBold, fontSize = 13.sp)
                            }
                            IconButton(onClick = { onForgetHost(host.url) }, modifier = Modifier.size(32.dp)) {
                                Icon(Icons.Outlined.Close, contentDescription = "Forget ${host.name}", tint = ShelfColors.Faint, modifier = Modifier.size(16.dp))
                            }
                        }
                    }
                }
            }

            Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.fillMaxWidth()) {
                Icon(Icons.Outlined.Wifi, contentDescription = null, tint = ShelfColors.Live, modifier = Modifier.size(15.dp))
                Spacer(Modifier.width(6.dp))
                Text("FOUND ON THIS WI-FI", color = ShelfColors.Muted, fontSize = 11.sp, fontFamily = FontFamily.Monospace, modifier = Modifier.weight(1f))
                if (ui.isScanning) {
                    CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp, color = accent)
                } else {
                    TextButton(onClick = onScanLan) {
                        Text("Scan", color = accent, fontSize = 12.sp)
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
                        color = ShelfColors.Live.copy(alpha = 0.07f),
                        border = BorderStroke(1.dp, ShelfColors.Live.copy(alpha = 0.30f)),
                        shape = RoundedCornerShape(18.dp),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Row(modifier = Modifier.padding(13.dp), verticalAlignment = Alignment.CenterVertically) {
                            Surface(
                                color = ShelfColors.SurfaceAlt,
                                border = BorderStroke(1.dp, ShelfColors.Border2),
                                shape = RoundedCornerShape(13.dp),
                                modifier = Modifier.size(42.dp)
                            ) {
                                Box(contentAlignment = Alignment.Center) {
                                    Icon(Icons.Outlined.Computer, contentDescription = null, tint = ShelfColors.Text)
                                }
                            }
                            Spacer(Modifier.width(12.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Text(d.name, color = ShelfColors.Text, fontWeight = FontWeight.SemiBold)
                                Text(d.url, color = ShelfColors.Muted, fontSize = 11.5.sp, fontFamily = FontFamily.Monospace)
                            }
                            Button(
                                onClick = { onConnectUrl(d.url, d.name) },
                                shape = RoundedCornerShape(12.dp),
                                colors = ButtonDefaults.buttonColors(containerColor = ShelfColors.Text, contentColor = ShelfColors.Bg)
                            ) {
                                Text("Connect", fontWeight = FontWeight.SemiBold, fontSize = 13.sp)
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
                shape = RoundedCornerShape(15.dp),
                colors = OutlinedTextFieldDefaults.colors(
                    focusedBorderColor = accent,
                    unfocusedBorderColor = ShelfColors.Border2,
                    focusedTextColor = ShelfColors.Text,
                    unfocusedTextColor = ShelfColors.Text
                ),
                modifier = Modifier.fillMaxWidth()
            )

            Button(
                onClick = { onConnectUrl(manualUrl, null) },
                enabled = manualUrl.isNotBlank(),
                modifier = Modifier.fillMaxWidth().height(48.dp),
                shape = RoundedCornerShape(14.dp),
                colors = ButtonDefaults.buttonColors(containerColor = ShelfColors.SurfaceAlt, contentColor = ShelfColors.Text)
            ) {
                Text("Connect", fontWeight = FontWeight.SemiBold)
            }
            Spacer(Modifier.height(10.dp))
        }
    }
}

@Composable
fun SheetSwitchRow(
    icon: androidx.compose.ui.graphics.vector.ImageVector,
    title: String,
    subtitle: String,
    checked: Boolean,
    onChecked: (Boolean) -> Unit
) {
    val accent = shelfAccent()
    Row(
        modifier = Modifier
            .fillMaxWidth()
            .clickable { onChecked(!checked) }
            .padding(vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        Icon(icon, contentDescription = null, tint = ShelfColors.Muted, modifier = Modifier.size(20.dp))
        Spacer(Modifier.width(12.dp))
        Column(modifier = Modifier.weight(1f)) {
            Text(title, color = ShelfColors.Text, fontSize = 14.sp, fontWeight = FontWeight.Medium)
            Text(subtitle, color = ShelfColors.Muted, fontSize = 12.sp)
        }
        Switch(
            checked = checked,
            onCheckedChange = onChecked,
            colors = SwitchDefaults.colors(checkedThumbColor = Color.White, checkedTrackColor = accent)
        )
    }
}

@Composable
fun ImagePreviewDialog(
    item: ShelfItem,
    baseUrl: String,
    api: ShelfApiClient,
    onDownload: () -> Unit,
    onDismiss: () -> Unit
) {
    val accent = shelfAccent()
    var bmp by remember(item.id, item.version) { mutableStateOf<Bitmap?>(null) }
    var loading by remember(item.id) { mutableStateOf(true) }

    LaunchedEffect(item.id, item.version) {
        loading = true
        bmp = api.fetchBitmap(baseUrl, item.id, item.version, maxDim = 1600)
        loading = false
    }

    Dialog(
        onDismissRequest = onDismiss,
        properties = DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)
    ) {
        Box(modifier = Modifier.fillMaxSize().background(Color(0xF20B0B0A))) {
            Box(modifier = Modifier.fillMaxSize().padding(16.dp), contentAlignment = Alignment.Center) {
                when {
                    loading -> CircularProgressIndicator(color = accent)
                    bmp != null -> Image(
                        bitmap = bmp!!.asImageBitmap(),
                        contentDescription = item.name,
                        contentScale = ContentScale.Fit,
                        modifier = Modifier.fillMaxSize()
                    )
                    else -> Text("Could not load preview", color = ShelfColors.Muted)
                }
            }
            Row(
                modifier = Modifier.fillMaxWidth().statusBarsPadding().padding(14.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Column(modifier = Modifier.weight(1f)) {
                    Text(item.name, color = ShelfColors.Text, fontWeight = FontWeight.SemiBold, maxLines = 1, overflow = TextOverflow.Ellipsis)
                    Text(formatBytes(item.size), color = ShelfColors.Muted, fontSize = 12.sp, fontFamily = FontFamily.Monospace)
                }
                IconButton(onClick = onDownload) {
                    Icon(Icons.Outlined.Download, contentDescription = "Download", tint = accent)
                }
                IconButton(onClick = onDismiss) {
                    Icon(Icons.Outlined.Close, contentDescription = "Close", tint = ShelfColors.Text)
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun OutboxSheet(
    ui: ShelfUiState,
    onDismiss: () -> Unit,
    onSync: () -> Unit,
    onRetry: () -> Unit,
    onRemove: (String) -> Unit
) {
    val accent = shelfAccent()
    val entries = ui.outbox
    val totalBytes = entries.sumOf { it.totalBytes }
    ModalBottomSheet(
        onDismissRequest = onDismiss,
        containerColor = ShelfColors.Surface,
        contentColor = ShelfColors.Text,
        shape = RoundedCornerShape(topStart = 28.dp, topEnd = 28.dp)
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .navigationBarsPadding()
                .padding(horizontal = 18.dp, vertical = 4.dp)
        ) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Icon(Icons.Outlined.CloudUpload, contentDescription = null, tint = accent, modifier = Modifier.size(26.dp))
                Spacer(Modifier.width(12.dp))
                Column(modifier = Modifier.weight(1f)) {
                    Text("Outbox", color = ShelfColors.Text, fontSize = 19.sp, fontWeight = FontWeight.SemiBold)
                    val online = ui.status == ConnStatus.CONNECTED
                    Text(
                        when {
                            entries.isEmpty() -> "Nothing waiting"
                            !online -> "${entries.size} waiting · sends when your PC is reachable"
                            ui.outboxFlushing -> "Delivering ${entries.size} item(s)..."
                            else -> "${entries.size} waiting · tap Send now"
                        },
                        color = ShelfColors.Muted, fontSize = 12.sp
                    )
                }
            }

            Spacer(Modifier.height(14.dp))

            if (entries.isEmpty()) {
                Surface(
                    color = ShelfColors.SurfaceAlt,
                    border = BorderStroke(1.dp, ShelfColors.Border),
                    shape = RoundedCornerShape(16.dp),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Text(
                        "Anything you share while away is staged here and delivered once Shelf is reachable on your Wi-Fi.",
                        color = ShelfColors.Muted, fontSize = 13.sp,
                        modifier = Modifier.padding(16.dp)
                    )
                }
            } else {
                if (totalBytes > 0) {
                    Text("Using ${formatBytes(totalBytes)} of ${formatBytes(OutboxStore.MAX_BYTES)}", color = ShelfColors.Muted, fontSize = 11.5.sp)
                    Spacer(Modifier.height(8.dp))
                }
                entries.forEach { entry ->
                    OutboxRow(entry = entry, onRemove = { onRemove(entry.id) })
                    Spacer(Modifier.height(8.dp))
                }
                Spacer(Modifier.height(6.dp))
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    Button(
                        onClick = onSync,
                        enabled = ui.status == ConnStatus.CONNECTED && !ui.outboxFlushing,
                        modifier = Modifier.weight(1f),
                        colors = ButtonDefaults.buttonColors(containerColor = accent, contentColor = Color(0xFF1A0D05))
                    ) {
                        Icon(Icons.Outlined.CloudUpload, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(8.dp))
                        Text(if (ui.outboxFlushing) "Sending..." else "Send now")
                    }
                    if (entries.any { it.status == OutboxStore.Status.FAILED }) {
                        OutlinedButton(onClick = onRetry, modifier = Modifier.weight(1f)) {
                            Icon(Icons.Outlined.Refresh, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(8.dp))
                            Text("Retry")
                        }
                    }
                }
            }
            Spacer(Modifier.height(16.dp))
        }
    }
}

@Composable
private fun OutboxRow(entry: OutboxStore.Entry, onRemove: () -> Unit) {
    val (label, tint) = when (entry.status) {
        OutboxStore.Status.UPLOADING -> "Sending" to ShelfColors.Accent
        OutboxStore.Status.FAILED -> "Needs attention" to ShelfColors.Danger
        else -> "Waiting" to ShelfColors.Muted
    }
    Surface(
        color = ShelfColors.SurfaceAlt,
        border = BorderStroke(1.dp, ShelfColors.Border),
        shape = RoundedCornerShape(14.dp),
        modifier = Modifier.fillMaxWidth()
    ) {
        Row(
            modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp),
            verticalAlignment = Alignment.CenterVertically
        ) {
            val icon = when (entry.kind) {
                "note" -> Icons.Outlined.Notes
                "bundle" -> Icons.Outlined.FolderZip
                else -> Icons.Outlined.InsertDriveFile
            }
            Icon(icon, contentDescription = null, tint = ShelfColors.Muted, modifier = Modifier.size(22.dp))
            Spacer(Modifier.width(12.dp))
            Column(modifier = Modifier.weight(1f)) {
                Text(entry.name, color = ShelfColors.Text, fontSize = 14.sp, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis)
                val sub = buildList {
                    if (entry.kind == "note") add("Link / text") else add(formatBytes(entry.size))
                    add(label)
                    if (entry.lastError.isNotBlank() && entry.status == OutboxStore.Status.FAILED) add(entry.lastError)
                }.joinToString(" · ")
                Text(sub, color = tint, fontSize = 11.5.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            IconButton(onClick = onRemove, modifier = Modifier.size(36.dp)) {
                Icon(Icons.Outlined.Close, contentDescription = "Remove from outbox", tint = ShelfColors.Muted, modifier = Modifier.size(18.dp))
            }
        }
    }
}

private fun isStreamableMediaFile(name: String): Boolean {
    val ext = name.substringAfterLast('.', "").lowercase(Locale.getDefault())
    return ext in setOf("mp4", "mkv", "webm", "mov", "m4v", "3gp", "mp3", "m4a", "wav", "ogg", "aac", "flac")
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun PhoneHostSheet(
    hostState: PhoneHostState,
    onDismiss: () -> Unit,
    onCopyUrl: (String) -> Unit,
    onAddFiles: () -> Unit,
    onAddNote: (String) -> Unit,
    onStopHost: () -> Unit
) {
    val accent = shelfAccent()
    var noteInput by remember { mutableStateOf("") }
    var showNoteBox by remember { mutableStateOf(false) }

    val qrBitmap = remember(hostState.url) {
        if (hostState.url.isBlank()) null
        else runCatching {
            val size = 400
            val matrix = QRCodeWriter().encode(hostState.url, BarcodeFormat.QR_CODE, size, size)
            val bmp = Bitmap.createBitmap(size, size, Bitmap.Config.RGB_565)
            for (x in 0 until size) {
                for (y in 0 until size) {
                    bmp.setPixel(x, y, if (matrix.get(x, y)) android.graphics.Color.BLACK else android.graphics.Color.WHITE)
                }
            }
            bmp
        }.getOrNull()
    }

    ModalBottomSheet(
        onDismissRequest = onDismiss,
        containerColor = ShelfColors.Surface,
        contentColor = ShelfColors.Text,
        shape = RoundedCornerShape(topStart = 28.dp, topEnd = 28.dp)
    ) {
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .navigationBarsPadding()
                .padding(horizontal = 18.dp, vertical = 4.dp)
        ) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Column {
                    Text("Phone Host", color = ShelfColors.Text, fontSize = 20.sp, fontWeight = FontWeight.Bold)
                    Text(
                        if (hostState.running) "Scan QR or open URL on any device" else "Starting local server…",
                        color = ShelfColors.Muted,
                        fontSize = 12.5.sp
                    )
                }
                if (hostState.running) {
                    Surface(
                        color = ShelfColors.Live.copy(alpha = 0.14f),
                        shape = CircleShape
                    ) {
                        Text(
                            "LIVE",
                            color = ShelfColors.Live,
                            fontSize = 11.sp,
                            fontWeight = FontWeight.Bold,
                            fontFamily = FontFamily.Monospace,
                            modifier = Modifier.padding(horizontal = 10.dp, vertical = 4.dp)
                        )
                    }
                }
            }

            if (qrBitmap != null) {
                Spacer(Modifier.height(14.dp))
                Box(
                    modifier = Modifier
                        .size(196.dp)
                        .align(Alignment.CenterHorizontally)
                        .clip(RoundedCornerShape(16.dp))
                        .background(Color.White)
                        .padding(10.dp)
                ) {
                    Image(
                        bitmap = qrBitmap.asImageBitmap(),
                        contentDescription = "Host QR",
                        modifier = Modifier.fillMaxSize()
                    )
                }
            }

            if (hostState.url.isNotBlank()) {
                Spacer(Modifier.height(12.dp))
                Surface(
                    color = ShelfColors.SurfaceAlt,
                    border = BorderStroke(1.dp, ShelfColors.Border),
                    shape = RoundedCornerShape(14.dp),
                    modifier = Modifier.fillMaxWidth().clickable { onCopyUrl(hostState.url) }
                ) {
                    Row(
                        modifier = Modifier.padding(horizontal = 14.dp, vertical = 12.dp),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Text(hostState.url, color = ShelfColors.Text, fontSize = 13.sp, fontFamily = FontFamily.Monospace, modifier = Modifier.weight(1f))
                        Icon(Icons.Outlined.ContentCopy, contentDescription = "Copy URL", tint = accent, modifier = Modifier.size(18.dp))
                    }
                }
            }

            Spacer(Modifier.height(12.dp))
            Surface(
                color = ShelfColors.SurfaceAlt,
                border = BorderStroke(1.dp, ShelfColors.Border),
                shape = RoundedCornerShape(14.dp),
                modifier = Modifier.fillMaxWidth()
            ) {
                Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text("PIN Lock", color = ShelfColors.Text, fontSize = 13.5.sp, fontWeight = FontWeight.Medium)
                            Text(
                                if (hostState.pin.isNotEmpty()) "PIN: ${hostState.pin}" else "Open on Wi-Fi",
                                color = if (hostState.pin.isNotEmpty()) accent else ShelfColors.Muted,
                                fontSize = 12.sp,
                                fontFamily = FontFamily.Monospace
                            )
                        }
                        Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                            OutlinedButton(
                                onClick = { PhoneHostManager.generateRandomPin() },
                                shape = RoundedCornerShape(10.dp),
                                contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp)
                            ) {
                                Text("Auto PIN", fontSize = 12.sp)
                            }
                            if (hostState.pin.isNotEmpty()) {
                                OutlinedButton(
                                    onClick = { PhoneHostManager.setPin("") },
                                    shape = RoundedCornerShape(10.dp),
                                    contentPadding = PaddingValues(horizontal = 10.dp, vertical = 4.dp)
                                ) {
                                    Text("Clear", fontSize = 12.sp)
                                }
                            }
                        }
                    }
                    HorizontalDivider(color = ShelfColors.Border)
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text("Guests can upload", color = ShelfColors.Text, fontSize = 13.5.sp, fontWeight = FontWeight.Medium)
                            Text("Let other devices drop files onto this phone", color = ShelfColors.Muted, fontSize = 11.5.sp)
                        }
                        Switch(
                            checked = hostState.guestUpload,
                            onCheckedChange = { PhoneHostManager.setGuestUpload(it) },
                            colors = SwitchDefaults.colors(checkedThumbColor = Color(0xFF1A0D05), checkedTrackColor = accent)
                        )
                    }
                }
            }

            Spacer(Modifier.height(12.dp))
            Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                Button(
                    onClick = onAddFiles,
                    modifier = Modifier.weight(1f).height(46.dp),
                    shape = RoundedCornerShape(14.dp),
                    colors = ButtonDefaults.buttonColors(containerColor = accent, contentColor = Color(0xFF1A0D05))
                ) {
                    Icon(Icons.Outlined.UploadFile, contentDescription = null, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(6.dp))
                    Text("Add files", fontWeight = FontWeight.SemiBold)
                }
                OutlinedButton(
                    onClick = { showNoteBox = !showNoteBox },
                    modifier = Modifier.weight(1f).height(46.dp),
                    shape = RoundedCornerShape(14.dp),
                    border = BorderStroke(1.dp, ShelfColors.Border2)
                ) {
                    Icon(Icons.Outlined.EditNote, contentDescription = null, tint = ShelfColors.Text, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(6.dp))
                    Text("Add note", color = ShelfColors.Text, fontWeight = FontWeight.SemiBold)
                }
            }

            if (showNoteBox) {
                Spacer(Modifier.height(10.dp))
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        value = noteInput,
                        onValueChange = { noteInput = it },
                        placeholder = { Text("Paste link or text…") },
                        singleLine = true,
                        modifier = Modifier.weight(1f)
                    )
                    Button(
                        onClick = {
                            if (noteInput.isNotBlank()) {
                                onAddNote(noteInput)
                                noteInput = ""
                                showNoteBox = false
                            }
                        },
                        shape = RoundedCornerShape(12.dp)
                    ) { Text("Add") }
                }
            }

            if (hostState.items.isNotEmpty()) {
                Spacer(Modifier.height(14.dp))
                Text("HOSTED ITEMS (${hostState.items.size})", color = ShelfColors.Muted, fontSize = 11.sp, fontFamily = FontFamily.Monospace)
                Spacer(Modifier.height(6.dp))
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    hostState.items.forEach { it: HostedItem ->
                        Surface(
                            color = ShelfColors.SurfaceAlt,
                            border = BorderStroke(1.dp, ShelfColors.Border),
                            shape = RoundedCornerShape(12.dp),
                            modifier = Modifier.fillMaxWidth()
                        ) {
                            Row(
                                modifier = Modifier.padding(horizontal = 12.dp, vertical = 9.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(
                                        if (it.kind == "note") it.text.take(60) else it.name,
                                        color = ShelfColors.Text,
                                        fontSize = 13.sp,
                                        fontWeight = FontWeight.Medium,
                                        maxLines = 1,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                    val sub = buildList {
                                        if (it.size > 0L) add(formatBytes(it.size))
                                        add("${it.hits} pulls")
                                    }.joinToString(" · ")
                                    Text(sub, color = ShelfColors.Muted, fontSize = 11.sp, fontFamily = FontFamily.Monospace)
                                }
                                IconButton(onClick = { PhoneHostManager.removeItem(it.id) }, modifier = Modifier.size(32.dp)) {
                                    Icon(Icons.Outlined.Close, contentDescription = "Remove", tint = ShelfColors.Muted, modifier = Modifier.size(16.dp))
                                }
                            }
                        }
                    }
                }
            }

            Spacer(Modifier.height(14.dp))
            OutlinedButton(
                onClick = { onStopHost(); onDismiss() },
                modifier = Modifier.fillMaxWidth().height(48.dp),
                shape = RoundedCornerShape(14.dp),
                border = BorderStroke(1.dp, ShelfColors.Danger.copy(alpha = 0.5f)),
                colors = ButtonDefaults.outlinedButtonColors(contentColor = ShelfColors.Danger)
            ) {
                Text("Stop Hosting", fontWeight = FontWeight.SemiBold)
            }
            Spacer(Modifier.height(16.dp))
        }
    }
}