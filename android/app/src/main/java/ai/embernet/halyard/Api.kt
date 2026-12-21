package ai.embernet.halyard

import android.content.Context
import ai.embernet.mobile.Mobile
import ai.embernet.mobile.Core as GoCore
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.File
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder
import java.util.UUID

class ApiError(message: String) : Exception(message)

/** The running Halyard core. The same Go engine the desktop app runs, started inside this process. */
object Core {
    @Volatile private var core: GoCore? = null

    @Synchronized
    fun start(ctx: Context): GoCore {
        core?.let { return it }
        val dir = File(ctx.filesDir, "halyard").apply { mkdirs() }
        val c = Mobile.start(dir.absolutePath)
        core = c
        return c
    }

    fun started() = core != null
}

/** A thin client for the core's loopback JSON API. */
object Api {
    private fun base() = Core.start(App.instance).url()
    private fun tok() = Core.start(App.instance).token()

    private fun q(params: Array<out Pair<String, Any?>>): String =
        params.filter { it.second != null && it.second.toString().isNotEmpty() }
            .joinToString("&") { it.first + "=" + URLEncoder.encode(it.second.toString(), "UTF-8") }
            .let { if (it.isEmpty()) "" else "?$it" }

    private fun open(path: String, method: String, timeoutMs: Int): HttpURLConnection =
        (URL(base() + path).openConnection() as HttpURLConnection).apply {
            requestMethod = method
            setRequestProperty("X-Token", tok())
            connectTimeout = 10_000
            readTimeout = timeoutMs
        }

    private fun read(c: HttpURLConnection): ByteArray {
        val code = c.responseCode
        val stream = if (code in 200..299) c.inputStream else c.errorStream
        val bytes = stream?.use { it.readBytes() } ?: ByteArray(0)
        if (code !in 200..299) {
            val msg = try { JSONObject(String(bytes)).optString("error") } catch (_: Exception) { "" }
            throw ApiError(msg.ifEmpty { String(bytes).ifEmpty { "error $code" } })
        }
        return bytes
    }

    suspend fun get(path: String, vararg params: Pair<String, Any?>, timeoutMs: Int = 60_000): String = withContext(Dispatchers.IO) {
        String(read(open(path + q(params), "GET", timeoutMs)))
    }

    suspend fun getObj(path: String, vararg params: Pair<String, Any?>, timeoutMs: Int = 60_000) = JSONObject(get(path, *params, timeoutMs = timeoutMs))
    suspend fun getArr(path: String, vararg params: Pair<String, Any?>) = JSONArray(get(path, *params))

    suspend fun bytes(path: String, vararg params: Pair<String, Any?>): ByteArray = withContext(Dispatchers.IO) {
        read(open(path + q(params), "GET", 120_000))
    }

    suspend fun post(path: String, body: JSONObject = JSONObject(), timeoutMs: Int = 60_000, vararg params: Pair<String, Any?>): JSONObject = withContext(Dispatchers.IO) {
        val c = open(path + q(params), "POST", timeoutMs)
        c.doOutput = true
        c.setRequestProperty("Content-Type", "application/json")
        c.outputStream.use { it.write(body.toString().toByteArray()) }
        val b = read(c)
        if (b.isEmpty()) JSONObject() else try { JSONObject(String(b)) } catch (_: Exception) { JSONObject() }
    }

    suspend fun postBytes(path: String, data: ByteArray, vararg params: Pair<String, Any?>): JSONObject = withContext(Dispatchers.IO) {
        val c = open(path + q(params), "POST", 300_000)
        c.doOutput = true
        c.setFixedLengthStreamingMode(data.size)
        c.setRequestProperty("Content-Type", "application/octet-stream")
        c.outputStream.use { it.write(data) }
        val b = read(c)
        if (b.isEmpty()) JSONObject() else try { JSONObject(String(b)) } catch (_: Exception) { JSONObject() }
    }

    class Part(val name: String, val type: String, val data: ByteArray)

    /** The send form: a json field and a file part per attachment. */
    suspend fun send(json: JSONObject, files: List<Part>): JSONObject = withContext(Dispatchers.IO) {
        val boundary = "----halyard" + UUID.randomUUID().toString().replace("-", "")
        val c = open("/api/send", "POST", 300_000)
        c.doOutput = true
        c.setRequestProperty("Content-Type", "multipart/form-data; boundary=$boundary")
        val out = ByteArrayOutputStream()
        fun w(s: String) = out.write(s.toByteArray())
        w("--$boundary\r\nContent-Disposition: form-data; name=\"json\"\r\n\r\n${json}\r\n")
        for (f in files) {
            w("--$boundary\r\nContent-Disposition: form-data; name=\"file\"; filename=\"${f.name.replace("\"", "")}\"\r\nContent-Type: ${f.type}\r\n\r\n")
            out.write(f.data); w("\r\n")
        }
        w("--$boundary--\r\n")
        c.setFixedLengthStreamingMode(out.size())
        c.outputStream.use { out.writeTo(it) }
        JSONObject(String(read(c)))
    }
}

fun JSONArray.objects(): List<JSONObject> = (0 until length()).map { getJSONObject(it) }
fun JSONArray.strings(): List<String> = (0 until length()).map { getString(it) }
