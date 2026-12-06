package app.shelf.android.data

import android.content.Context
import app.shelf.android.model.PairedServer
import org.json.JSONObject

class PrefsStore(context: Context) {
    private val prefs = context.getSharedPreferences("shelf_prefs", Context.MODE_PRIVATE)

    fun getPairedServer(): PairedServer? {
        val url = prefs.getString("paired_url", null) ?: return null
        val name = prefs.getString("paired_name", "Shelf PC") ?: "Shelf PC"
        val fp = prefs.getString("paired_fp", "") ?: ""
        return PairedServer(name = name, url = url, fingerprint = fp)
    }

    fun savePairedServer(server: PairedServer) {
        prefs.edit()
            .putString("paired_url", server.url.trimEnd('/'))
            .putString("paired_name", server.name)
            .putString("paired_fp", server.fingerprint.lowercase())
            .apply()
        val host = runCatching { java.net.URI(server.url).host }.getOrNull()
        if (!host.isNullOrBlank() && server.fingerprint.isNotBlank()) {
            savePinnedFingerprint(host, server.fingerprint)
        }
    }

    fun clearPairedServer() {
        prefs.edit()
            .remove("paired_url")
            .remove("paired_name")
            .remove("paired_fp")
            .remove("cookies_json")
            .apply()
    }

    fun getPinnedFingerprint(host: String): String? {
        val raw = prefs.getString("pinned_fps_json", null) ?: return null
        return runCatching { JSONObject(raw).optString(host, "").ifBlank { null } }.getOrNull()
    }

    fun getAllPinnedFingerprints(): Set<String> {
        val raw = prefs.getString("pinned_fps_json", null) ?: return emptySet()
        return runCatching {
            val root = JSONObject(raw)
            buildSet {
                val keys = root.keys()
                while (keys.hasNext()) {
                    val v = root.optString(keys.next(), "")
                    if (v.isNotBlank()) add(v.lowercase())
                }
            }
        }.getOrDefault(emptySet())
    }

    fun savePinnedFingerprint(host: String, fp: String) {
        val clean = fp.trim().lowercase()
        if (host.isBlank() || clean.isBlank()) return
        val raw = prefs.getString("pinned_fps_json", null)
        val root = runCatching { if (raw != null) JSONObject(raw) else JSONObject() }.getOrDefault(JSONObject())
        root.put(host, clean)
        prefs.edit().putString("pinned_fps_json", root.toString()).apply()
    }

    fun getCookiesForHost(host: String): Map<String, String> {
        val raw = prefs.getString("cookies_json", null) ?: return emptyMap()
        return try {
            val root = JSONObject(raw)
            val obj = root.optJSONObject(host) ?: return emptyMap()
            buildMap {
                val keys = obj.keys()
                while (keys.hasNext()) {
                    val k = keys.next()
                    put(k, obj.optString(k, ""))
                }
            }
        } catch (_: Exception) {
            emptyMap()
        }
    }

    fun saveCookie(host: String, name: String, value: String) {
        val raw = prefs.getString("cookies_json", null)
        val root = try {
            if (raw != null) JSONObject(raw) else JSONObject()
        } catch (_: Exception) {
            JSONObject()
        }
        val hostObj = root.optJSONObject(host) ?: JSONObject()
        hostObj.put(name, value)
        root.put(host, hostObj)
        prefs.edit().putString("cookies_json", root.toString()).apply()
    }

    fun getAccentHex(): Long = prefs.getLong("accent_hex", 0xFFFF6A2CL)
    fun setAccentHex(hex: Long) = prefs.edit().putLong("accent_hex", hex).apply()

    fun getCompactRows(): Boolean = prefs.getBoolean("compact_rows", false)
    fun setCompactRows(v: Boolean) = prefs.edit().putBoolean("compact_rows", v).apply()

    fun getShowLiveStrip(): Boolean = prefs.getBoolean("show_live_strip", true)
    fun setShowLiveStrip(v: Boolean) = prefs.edit().putBoolean("show_live_strip", v).apply()

    fun getAutoConnect(): Boolean = prefs.getBoolean("auto_connect", true)
    fun setAutoConnect(v: Boolean) = prefs.edit().putBoolean("auto_connect", v).apply()

    fun getRememberPin(): Boolean = prefs.getBoolean("remember_pin", true)
    fun setRememberPin(v: Boolean) = prefs.edit().putBoolean("remember_pin", v).apply()
}
