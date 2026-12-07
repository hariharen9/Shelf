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

    // --- Offline read cache: the last good /api/state, per host, so the app can
    // browse the already-synced shelf with no connection. Keyed by host so a
    // multi-host phone shows the right board for each. ---

    private fun cacheKey(url: String): String = "state_cache_" + hostOf(url)

    /** Persists the raw /api/state body for the given server URL. */
    fun saveStateCache(url: String, body: String) {
        if (url.isBlank() || body.isBlank()) return
        prefs.edit()
            .putString(cacheKey(url), body)
            .putLong("state_cache_at_" + hostOf(url), System.currentTimeMillis())
            .apply()
    }

    /** Returns the cached /api/state body for the server, or null if none saved. */
    fun loadStateCache(url: String): String? = prefs.getString(cacheKey(url), null)

    /** When the cache for this host was written (unix ms), or 0. */
    fun stateCacheAt(url: String): Long = prefs.getLong("state_cache_at_" + hostOf(url), 0L)

    private fun hostOf(url: String): String =
        runCatching { java.net.URI(url).host }.getOrNull()?.lowercase() ?: url.lowercase()

    // --- Saved hosts (multi-host switch): a recent list of PCs, newest first. ---

    fun getSavedHosts(): List<PairedServer> {
        val raw = prefs.getString("saved_hosts_json", null) ?: return emptyList()
        return runCatching {
            val arr = JSONObject("{\"a\":$raw}").getJSONArray("a")
            (0 until arr.length()).map { i ->
                val o = arr.getJSONObject(i)
                PairedServer(
                    name = o.optString("name", "Shelf PC"),
                    url = o.optString("url", "").trimEnd('/'),
                    fingerprint = o.optString("fp", "")
                )
            }.filter { it.url.isNotBlank() }
        }.getOrDefault(emptyList())
    }

    /** Records (or promotes) a host in the saved list and makes it the active one. */
    fun savePairedServer(server: PairedServer) {
        val clean = server.url.trimEnd('/')
        if (clean.isBlank()) return
        val others = getSavedHosts().filterNot { it.url.trimEnd('/') == clean }
        val list = listOf(server.copy(url = clean)) + others
        writeSavedHosts(list.take(10))
        prefs.edit()
            .putString("paired_url", clean)
            .putString("paired_name", server.name)
            .putString("paired_fp", server.fingerprint.lowercase())
            .apply()
        val host = runCatching { java.net.URI(clean).host }.getOrNull()
        if (!host.isNullOrBlank() && server.fingerprint.isNotBlank()) {
            savePinnedFingerprint(host, server.fingerprint)
        }
    }

    fun removeSavedHost(url: String) {
        val clean = url.trimEnd('/')
        writeSavedHosts(getSavedHosts().filterNot { it.url.trimEnd('/') == clean })
    }

    private fun writeSavedHosts(list: List<PairedServer>) {
        val arr = org.json.JSONArray()
        list.forEach {
            arr.put(JSONObject().put("name", it.name).put("url", it.url).put("fp", it.fingerprint))
        }
        prefs.edit().putString("saved_hosts_json", arr.toString()).apply()
    }
}
