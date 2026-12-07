package app.shelf.android

import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.graphics.Color
import app.shelf.android.model.SharePayload
import app.shelf.android.ui.ShelfApp
import app.shelf.android.ui.ShelfTheme
import app.shelf.android.ui.ShelfViewModel
import kotlin.concurrent.thread

class MainActivity : ComponentActivity() {
    private val vm: ShelfViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge()
        super.onCreate(savedInstanceState)
        handleShareIntent(intent)
        setContent {
            val ui by vm.ui.collectAsState()
            ShelfTheme(accent = Color(ui.accentHex)) {
                ShelfApp(vm)
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        handleShareIntent(intent)
    }

    private fun handleShareIntent(intent: Intent?) {
        if (intent == null) return
        when (intent.action) {
            ShelfPasteTileService.ACTION_PASTE_TO_SHELF -> {
                vm.requestClipboardPaste()
            }

            Intent.ACTION_SEND -> {
                val uri = parcelableExtra<Uri>(intent, Intent.EXTRA_STREAM)
                val text = intent.getStringExtra(Intent.EXTRA_TEXT)
                val payload = SharePayload(
                    uris = listOfNotNull(uri),
                    text = text
                )
                if (!payload.isEmpty) {
                    if (uri == null && text != null && isBareUrl(text)) {
                        // Enrich a shared link with its page title, fetched now while
                        // (usually) online. Still zero-cloud: the note only carries
                        // whatever servers the link itself points to.
                        enrichAndShareUrl(text.trim())
                    } else {
                        vm.handleIncomingShare(payload)
                    }
                }
            }

            Intent.ACTION_SEND_MULTIPLE -> {
                val uris = parcelableArrayListExtra<Uri>(intent, Intent.EXTRA_STREAM).orEmpty()
                val text = intent.getStringExtra(Intent.EXTRA_TEXT)
                val payload = SharePayload(uris = uris, text = text)
                if (!payload.isEmpty) vm.handleIncomingShare(payload)
            }
        }
    }

    /**
     * Fetches the <title> of a shared link in the background and shares it as a
     * note of the form "Title\nhttps://…". Falls back to the bare URL if the
     * fetch fails (offline, no title, timeout) — never blocks or drops the share.
     */
    private fun enrichAndShareUrl(url: String) {
        vm.handleIncomingShare(SharePayload(text = url)) // stage immediately, so nothing is lost
        thread {
            val title = runCatching { fetchPageTitle(url) }.getOrNull()
            // Hand the enriched text to the VM only if the user hasn't replaced the
            // pending share in the meantime.
            if (!title.isNullOrBlank() && vm.ui.value.pendingShare?.text == url) {
                vm.updatePendingShareText(url, title)
            }
        }
    }

    private fun fetchPageTitle(url: String): String? {
        val conn = (java.net.URL(url).openConnection() as java.net.HttpURLConnection).apply {
            connectTimeout = 4000
            readTimeout = 4000
            instanceFollowRedirects = true
            setRequestProperty("User-Agent", "Mozilla/5.0 (Shelf)")
            setRequestProperty("Accept", "text/html")
        }
        return try {
            conn.connect()
            val ctype = conn.contentType.orEmpty().lowercase()
            if (ctype.isNotEmpty() && !ctype.contains("text/html")) return null
            val html = conn.inputStream.bufferedReader().use { r ->
                val buf = CharArray(24 * 1024)
                val n = r.read(buf)
                if (n <= 0) "" else String(buf, 0, n)
            }
            Regex(
                "<title[^>]*>(.*?)</title>",
                setOf(RegexOption.IGNORE_CASE, RegexOption.DOT_MATCHES_ALL)
            ).find(html)?.groupValues?.get(1)
                ?.replace(Regex("\\s+"), " ")
                ?.trim()
                ?.takeIf { it.isNotEmpty() }
        } finally {
            conn.disconnect()
        }
    }

    /** True when the text is a single bare http(s) URL (what a browser shares). */
    private fun isBareUrl(text: String): Boolean {
        val t = text.trim()
        if (t.isEmpty() || t.any { it.isWhitespace() }) return false
        return t.startsWith("http://", true) || t.startsWith("https://", true)
    }

    @Suppress("DEPRECATION")
    private inline fun <reified T : android.os.Parcelable> parcelableExtra(intent: Intent, key: String): T? {
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            intent.getParcelableExtra(key, T::class.java)
        } else {
            intent.getParcelableExtra(key) as? T
        }
    }

    @Suppress("DEPRECATION")
    private inline fun <reified T : android.os.Parcelable> parcelableArrayListExtra(intent: Intent, key: String): ArrayList<T>? {
        return if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            intent.getParcelableArrayListExtra(key, T::class.java)
        } else {
            intent.getParcelableArrayListExtra(key)
        }
    }
}
