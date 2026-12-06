package app.shelf.android.data

import app.shelf.android.model.DiscoveredServer
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.net.DatagramPacket
import java.net.DatagramSocket
import java.net.InetAddress
import java.net.NetworkInterface

object LanDiscovery {
    private const val DISCOVERY_PORT = 7374
    private const val MAGIC = "SHELF_DISCOVER_V1"

    suspend fun discover(timeoutMs: Int = 1100): List<DiscoveredServer> = withContext(Dispatchers.IO) {
        val found = linkedMapOf<String, DiscoveredServer>()
        var socket: DatagramSocket? = null
        try {
            socket = DatagramSocket().apply {
                broadcast = true
                soTimeout = 250
            }
            val probe = MAGIC.toByteArray(Charsets.UTF_8)

            // Send to global broadcast + all active IPv4 interface broadcast addresses.
            val targets = linkedSetOf<InetAddress>()
            runCatching { targets += InetAddress.getByName("255.255.255.255") }
            runCatching {
                val ifaces = NetworkInterface.getNetworkInterfaces()
                while (ifaces.hasMoreElements()) {
                    val nif = ifaces.nextElement()
                    if (!nif.isUp || nif.isLoopback) continue
                    for (ia in nif.interfaceAddresses) {
                        ia.broadcast?.let { targets += it }
                    }
                }
            }

            for (addr in targets) {
                runCatching {
                    socket.send(DatagramPacket(probe, probe.size, addr, DISCOVERY_PORT))
                }
            }

            val deadline = System.currentTimeMillis() + timeoutMs
            val buf = ByteArray(1024)
            while (System.currentTimeMillis() < deadline) {
                val pkt = DatagramPacket(buf, buf.size)
                try {
                    socket.receive(pkt)
                    val text = String(pkt.data, 0, pkt.length, Charsets.UTF_8)
                    val json = JSONObject(text)
                    if (json.optString("proto") == "shelf-discover-v1") {
                        val url = json.optString("url").trimEnd('/')
                        if (url.isNotEmpty()) {
                            found[url] = DiscoveredServer(
                                name = json.optString("name", "Shelf PC"),
                                url = url,
                                port = json.optInt("port", 7373),
                                pinRequired = json.optBoolean("pinRequired", false),
                                fingerprint = json.optString("fingerprint", "")
                            )
                        }
                    }
                } catch (_: Exception) {
                    // socket timeout slice; loop until deadline
                }
            }
        } catch (_: Exception) {
            // Network unavailable
        } finally {
            runCatching { socket?.close() }
        }
        found.values.toList()
    }
}
