package app.shelf.android.data

import android.content.Context
import app.shelf.android.model.PairedServer
import org.json.JSONObject

class PrefsStore(context: Context) {
    private val prefs = context.getSharedPreferences("shelf_prefs", Context.MODE_PRIVATE)

    fun getPairedServer(): PairedServer? {
        val url = prefs.getString("paired_url", null) ?: return null
        val name = prefs.getString("paired_name", "Shelf PC") ?: "Shelf PC"
        return PairedServer(name = name, url = url)
    }

    fun savePairedServer(server: PairedServer) {
        prefs.edit()
            .putString("paired_url", server.url.trimEnd('/'))
            .putString("paired_name", server.name)
            .apply()
    }

    fun clearPairedServer() {
        prefs.edit()
            .remove("paired_url")
            .remove("paired_name")
            .remove("cookies_json")
            .apply()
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
