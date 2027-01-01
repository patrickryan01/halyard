package ai.embernet.halyard

import android.annotation.SuppressLint
import android.content.Intent
import android.net.Uri
import android.view.ViewGroup
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import androidx.compose.ui.viewinterop.AndroidView
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONObject

/**
 * Chat: Hearth's one chat, the same channels and direct messages (#Announcements too) that Hearth, EmberOps and Thoth show. It is Hearth's
 * own chat page, drawn without Hearth's menu and top bar through the loopback door the program already runs for the editors, so every
 * chat feature Hearth has is here as well: the bell with timed mutes, the long-press menu on a message, the full emoji picker, unread and
 * mark all read, and search. There is no second chat. A message that should ring is raised by the sync service, the way new mail is.
 */
@SuppressLint("SetJavaScriptEnabled")
@Composable
fun ChatScreen(m: Model) {
    val ctx = LocalContext.current
    var frame by remember { mutableStateOf<String?>(null) }
    var state by remember { mutableStateOf("loading") } // loading, connected, signedout, offline
    var web by remember { mutableStateOf<WebView?>(null) }
    var canBack by remember { mutableStateOf(false) }
    var pick by remember { mutableStateOf<ValueCallback<Array<Uri>>?>(null) }
    val chooser = rememberLauncherForActivityResult(ActivityResultContracts.GetMultipleContents()) { uris ->
        pick?.onReceiveValue(uris.toTypedArray()); pick = null
    }
    var recheck by remember { mutableStateOf(0) }
    LaunchedEffect(recheck) {
        try {
            val r = Api.getObj("/api/hearth/chat", "frame" to 1, timeoutMs = 20_000)
            if (!r.optBoolean("connected")) state = "signedout"
            else if (r.optBoolean("offline")) state = "offline"
            else { frame = r.optString("frame"); state = "connected"; m.chatUnread = r.optInt("unread", 0) }
        } catch (_: Exception) { state = "offline" }
    }
    // the count Hearth shows on its own Chat entry, kept current while the tab is open
    LaunchedEffect(state) { while (state == "connected") { delay(30_000); m.chatRefresh() } }
    BackHandler(enabled = canBack) { web?.goBack() }
    when (state) {
        "loading" -> Box(Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
        "signedout" -> {
            // a Fireball account has Fireball's Hearth address filled in, so signing in with Vord is one tap
            var url by remember { mutableStateOf(if (m.accounts.any { it.email.endsWith("@fireballz.ai", ignoreCase = true) }) "https://hearth.fireballz.ai" else "") }
            var busy by remember { mutableStateOf(false) }
            var error by remember { mutableStateOf("") }
            val scope = rememberCoroutineScope()
            Column(Modifier.fillMaxSize().padding(24.dp), verticalArrangement = Arrangement.spacedBy(12.dp, Alignment.CenterVertically), horizontalAlignment = Alignment.CenterHorizontally) {
                Text(t("Connect Hearth first"), style = MaterialTheme.typography.titleLarge)
                Text(t("Your channels and direct messages are Hearth's own chat, the same ones you see in Hearth, EmberOps and Thoth. Type your Hearth address and sign in with your Fireball account."))
                OutlinedTextField(url, { url = it }, Modifier.fillMaxWidth(), label = { Text(t("Hearth address")) }, singleLine = true, placeholder = { Text("https://hearth.example.com") })
                if (error.isNotEmpty()) Text(error, color = MaterialTheme.colorScheme.error)
                Button({
                    scope.launch {
                        busy = true; error = ""
                        try {
                            val r = Api.post("/api/hearth/vord/start", JSONObject().put("url", url.trim()))
                            if (r.optString("opened") != "yes") ctx.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(r.optString("url"))).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                            m.say(t("Finish signing in in your browser, then come back here."))
                            Api.getObj("/api/hearth/vord/wait", "id" to r.optString("id"), timeoutMs = 600_000)
                            m.hearthStatus(); state = "loading"; recheck++
                        } catch (e: Exception) { error = e.message ?: "error" }
                        busy = false
                    }
                }, Modifier.fillMaxWidth(), enabled = url.isNotBlank() && !busy) { Text(t("Sign in with Vord")) }
                TextButton({ m.sub = Sub.HearthFiles }) { Text(t("Use a Hearth token instead")) }
            }
        }
        "offline" -> Box(Modifier.fillMaxSize().padding(24.dp), contentAlignment = Alignment.Center) { Text(t("Hearth is not reachable. Chat is back the moment Hearth is.")) }
        else -> // Android 15 draws every app edge to edge and ignores adjustResize, so the soft keyboard sat on top of the page and hid the message box:
        // imePadding shrinks the page by whatever the keyboard covers and navigationBarsPadding keeps the message box clear of the gesture bar on the rail layout (the tab bar on a phone already consumed that inset above)
        AndroidView(modifier = Modifier.fillMaxSize().statusBarsPadding().navigationBarsPadding().imePadding(), factory = { c ->
            WebView(c).apply {
                // a WebView with no layout parameters of its own is measured as if its height were open, and the page then sees a viewport 0 high:
                // every 100vh and 100dvh in Hearth's chat came out as 0 and the channel list and the messages collapsed to nothing
                layoutParams = ViewGroup.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
                settings.javaScriptEnabled = true
                settings.domStorageEnabled = true
                settings.mediaPlaybackRequiresUserGesture = true
                settings.allowFileAccess = false
                settings.allowContentAccess = false
                webViewClient = object : WebViewClient() {
                    override fun shouldOverrideUrlLoading(v: WebView, r: WebResourceRequest): Boolean {
                        val u = r.url
                        if (u.host == "127.0.0.1") return false
                        if (u.scheme == "http" || u.scheme == "https") ctx.startActivity(Intent(Intent.ACTION_VIEW, u).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                        return true
                    }
                    override fun doUpdateVisitedHistory(v: WebView, url: String?, isReload: Boolean) { canBack = v.canGoBack() }
                }
                webChromeClient = object : WebChromeClient() {
                    override fun onShowFileChooser(v: WebView, cb: ValueCallback<Array<Uri>>, p: FileChooserParams): Boolean {
                        pick?.onReceiveValue(null); pick = cb
                        chooser.launch(p.acceptTypes.firstOrNull { it.isNotBlank() } ?: "*/*")
                        return true
                    }
                }
                web = this
                loadUrl(frame!!)
            }
        })
    }
}
