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
                if (!payload.isEmpty) vm.handleIncomingShare(payload)
            }

            Intent.ACTION_SEND_MULTIPLE -> {
                val uris = parcelableArrayListExtra<Uri>(intent, Intent.EXTRA_STREAM).orEmpty()
                val text = intent.getStringExtra(Intent.EXTRA_TEXT)
                val payload = SharePayload(uris = uris, text = text)
                if (!payload.isEmpty) vm.handleIncomingShare(payload)
            }
        }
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
