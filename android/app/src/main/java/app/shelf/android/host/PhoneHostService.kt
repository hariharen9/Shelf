package app.shelf.android.host

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.net.Uri
import android.os.Build
import android.os.IBinder
import androidx.core.app.NotificationCompat
import androidx.core.content.ContextCompat
import app.shelf.android.MainActivity
import app.shelf.android.R
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

object PhoneHostManager {
    private val _state = MutableStateFlow(PhoneHostState())
    val state: StateFlow<PhoneHostState> = _state.asStateFlow()

    @Volatile
    private var activeServer: PhoneHostServer? = null

    internal fun attachServer(server: PhoneHostServer) {
        activeServer = server
    }

    internal fun detachServer() {
        activeServer = null
        _state.value = PhoneHostState()
    }

    internal fun updateState(st: PhoneHostState) {
        _state.value = st
    }

    fun start(context: Context, pin: String = "", guestUpload: Boolean = false) {
        val intent = Intent(context, PhoneHostService::class.java).apply {
            action = PhoneHostService.ACTION_START
            putExtra(PhoneHostService.EXTRA_PIN, pin)
            putExtra(PhoneHostService.EXTRA_GUEST_UPLOAD, guestUpload)
        }
        ContextCompat.startForegroundService(context, intent)
    }

    fun stop(context: Context) {
        val intent = Intent(context, PhoneHostService::class.java).apply {
            action = PhoneHostService.ACTION_STOP
        }
        context.startService(intent)
    }

    fun addUris(uris: List<Uri>, ttlSec: Int = 0, maxHits: Int = 0, bundle: Boolean = false) {
        activeServer?.addUris(uris, ttlSec, maxHits, bundle)
    }

    fun addNote(text: String, subKind: String = "", secret: Boolean = false, ttlSec: Int = 0, maxHits: Int = 0) {
        activeServer?.addNote(text, subKind, secret, ttlSec, maxHits)
    }

    fun removeItem(id: String) {
        activeServer?.removeItem(id)
    }

    fun clearAll() {
        activeServer?.clearAll()
    }

    fun setPin(pin: String) {
        activeServer?.setPin(pin)
    }

    fun generateRandomPin() {
        activeServer?.generateRandomPin()
    }

    fun setGuestUpload(enabled: Boolean) {
        activeServer?.setGuestUpload(enabled)
    }

    fun setGuestDelete(enabled: Boolean) {
        activeServer?.setGuestDelete(enabled)
    }
}

class PhoneHostService : Service() {
    companion object {
        const val ACTION_START = "app.shelf.android.host.START"
        const val ACTION_STOP = "app.shelf.android.host.STOP"
        const val EXTRA_PIN = "pin"
        const val EXTRA_GUEST_UPLOAD = "guest_upload"
        private const val CHANNEL_ID = "shelf_phone_host"
        private const val NOTIF_ID = 7373
        private const val AUTO_STOP_MS = 60L * 60L * 1000L // 1 hour safety auto-stop
    }

    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private var server: PhoneHostServer? = null
    private var stateJob: Job? = null
    private var autoStopJob: Job? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        ensureChannel()
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                stopHostAndSelf()
                return START_NOT_STICKY
            }
            else -> {
                val pin = intent?.getStringExtra(EXTRA_PIN).orEmpty()
                val guestUpload = intent?.getBooleanExtra(EXTRA_GUEST_UPLOAD, false) ?: false
                startHost(pin, guestUpload)
                return START_NOT_STICKY
            }
        }
    }

    private fun startHost(pin: String, guestUpload: Boolean) {
        if (server != null) return
        val srv = PhoneHostServer(applicationContext)
        server = srv
        PhoneHostManager.attachServer(srv)
        if (!srv.start(pin = pin, guestUpload = guestUpload)) {
            PhoneHostManager.updateState(srv.state.value)
            stopHostAndSelf()
            return
        }

        val notif = buildNotification(srv.state.value)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q) {
            startForeground(NOTIF_ID, notif, ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
        } else {
            startForeground(NOTIF_ID, notif)
        }

        stateJob = scope.launch {
            srv.state.collect { st ->
                PhoneHostManager.updateState(st)
                if (st.running) {
                    val nm = getSystemService(NOTIFICATION_SERVICE) as NotificationManager
                    nm.notify(NOTIF_ID, buildNotification(st))
                }
            }
        }

        autoStopJob?.cancel()
        autoStopJob = scope.launch {
            delay(AUTO_STOP_MS)
            stopHostAndSelf()
        }
    }

    private fun stopHostAndSelf() {
        stateJob?.cancel()
        autoStopJob?.cancel()
        server?.stop()
        server = null
        PhoneHostManager.detachServer()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.N) {
            stopForeground(STOP_FOREGROUND_REMOVE)
        } else {
            @Suppress("DEPRECATION")
            stopForeground(true)
        }
        stopSelf()
    }

    override fun onDestroy() {
        stateJob?.cancel()
        autoStopJob?.cancel()
        server?.stop()
        server = null
        PhoneHostManager.detachServer()
        scope.cancel()
        super.onDestroy()
    }

    private fun ensureChannel() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            val nm = getSystemService(NOTIFICATION_SERVICE) as NotificationManager
            val ch = NotificationChannel(
                CHANNEL_ID,
                "Phone Host",
                NotificationManager.IMPORTANCE_LOW
            ).apply {
                description = "Active while your phone is hosting a Shelf board on Wi-Fi"
            }
            nm.createNotificationChannel(ch)
        }
    }

    private fun buildNotification(st: PhoneHostState): Notification {
        val openIntent = PendingIntent.getActivity(
            this,
            0,
            Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
        val stopIntent = PendingIntent.getService(
            this,
            1,
            Intent(this, PhoneHostService::class.java).apply { action = ACTION_STOP },
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE
        )
        val count = st.items.size
        val title = if (count == 1) "Hosting 1 item on Wi-Fi" else "Hosting $count items on Wi-Fi"
        val text = buildString {
            append(st.url.ifBlank { "Starting…" })
            if (st.pin.isNotEmpty()) append(" · PIN: ${st.pin}")
        }
        return NotificationCompat.Builder(this, CHANNEL_ID)
            .setSmallIcon(R.mipmap.ic_launcher)
            .setContentTitle(title)
            .setContentText(text)
            .setOngoing(true)
            .setContentIntent(openIntent)
            .addAction(0, "Stop", stopIntent)
            .build()
    }
}
