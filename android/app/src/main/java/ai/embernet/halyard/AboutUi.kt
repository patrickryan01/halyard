package ai.embernet.halyard

import android.content.Intent
import android.net.Uri
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.Image
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import org.json.JSONObject

/** One bundled third party component, as the core lists it. */
data class Notice(val id: String, val name: String, val version: String, val license: String, val group: String)

private enum class AboutView { Main, License, Notices, Notice }

/**
 * About Halyard: the version, the license and every third party component that ships in the app. The text comes from the core's own
 * files (/api/about), the same ones the desktop app shows, plus the Android libraries the app is built with.
 */
@Composable
fun AboutPanel() {
    val ctx = LocalContext.current
    var view by remember { mutableStateOf(AboutView.Main) }
    var info by remember { mutableStateOf<JSONObject?>(null) }
    var failed by remember { mutableStateOf(false) }
    var license by remember { mutableStateOf("") }
    var picked by remember { mutableStateOf<Notice?>(null) }
    var pickedText by remember { mutableStateOf("") }
    var find by remember { mutableStateOf("") }
    LaunchedEffect(Unit) {
        try { info = Api.getObj("/api/about", "platform" to "android") } catch (_: Exception) { failed = true }
    }
    BackHandler(enabled = view != AboutView.Main) { view = if (view == AboutView.Notice) AboutView.Notices else AboutView.Main }
    val a = info
    if (a == null) { Text(if (failed) t("This notice is not available.") else t("Loading..."), Modifier.padding(16.dp)); return }
    val notices = remember(a) {
        val arr = a.getJSONArray("notices")
        (0 until arr.length()).map { arr.getJSONObject(it) }.map { Notice(it.getString("id"), it.getString("name"), it.optString("version"), it.getString("license"), it.getString("group")) }
    }
    when (view) {
        AboutView.Main -> Column(Modifier.padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Image(painterResource(R.drawable.halyard_mark), "Halyard", Modifier.size(72.dp).clip(androidx.compose.foundation.shape.RoundedCornerShape(16.dp)))
            Text(a.getString("name"), style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.Bold)
            Text(t("Version {x}").replace("{x}", BuildConfig.VERSION_NAME), fontWeight = FontWeight.SemiBold)
            Text(t("Build {x}").replace("{x}", BuildConfig.VERSION_CODE.toString() + ", " + a.optString("version") + ", " + a.optString("build")), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            Text(t(a.getString("licenseLine")), Modifier.padding(top = 8.dp), fontWeight = FontWeight.SemiBold)
            Text(t("Copyright {x}").replace("{x}", a.getString("copyright")), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            val site = a.getString("website")
            TextButton({ ctx.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(site)).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }, contentPadding = PaddingValues(0.dp)) { Text(site) }
            Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedButton({ view = AboutView.License }) { Text(t("Read the full license")) }
                OutlinedButton({ view = AboutView.Notices }) { Text(t("Open source notices")) }
            }
        }
        AboutView.License -> {
            LaunchedEffect(Unit) { if (license.isEmpty()) license = try { Api.getObj("/api/about/license").getString("text") } catch (_: Exception) { t("This notice is not available.") } }
            Column(Modifier.padding(16.dp)) {
                Text(t("License"), style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                Text(t(a.getString("licenseLine")), Modifier.padding(vertical = 8.dp))
                SelectionContainer { Text(license, fontFamily = FontFamily.Monospace, fontSize = 12.sp, lineHeight = 17.sp) }
            }
        }
        AboutView.Notices -> Column {
            Text(t("Halyard is built with these components, and each one keeps its own license."), Modifier.padding(16.dp, 12.dp, 16.dp, 4.dp), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            OutlinedTextField(find, { find = it }, Modifier.fillMaxWidth().padding(horizontal = 16.dp), singleLine = true, placeholder = { Text(t("Search")) })
            val q = find.trim().lowercase()
            val shown = notices.filter { q.isEmpty() || (it.name + " " + it.version + " " + it.license).lowercase().contains(q) }
            Text(t("{x} components").replace("{x}", shown.size.toString()), Modifier.padding(16.dp, 8.dp), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            shown.groupBy { it.group }.forEach { (g, items) ->
                Text(t(g), Modifier.padding(16.dp, 12.dp, 16.dp, 0.dp), style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.primary, fontWeight = FontWeight.SemiBold)
                items.forEach { n ->
                    ListItem(headlineContent = { Text(n.name + if (n.version.isNotEmpty()) " " + n.version else "") }, supportingContent = { Text(n.license) },
                        modifier = Modifier.clickable2 { picked = n; pickedText = ""; view = AboutView.Notice })
                }
            }
        }
        AboutView.Notice -> {
            val n = picked
            if (n != null) {
                LaunchedEffect(n.id) { pickedText = try { Api.getObj("/api/about/notice", "platform" to "android", "id" to n.id).getString("text") } catch (_: Exception) { t("This notice is not available.") } }
                Column(Modifier.padding(16.dp)) {
                    Text(n.name + if (n.version.isNotEmpty()) " " + n.version else "", style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.SemiBold)
                    Text(n.license, Modifier.padding(bottom = 8.dp), color = MaterialTheme.colorScheme.onSurfaceVariant)
                    SelectionContainer { Text(pickedText, fontFamily = FontFamily.Monospace, fontSize = 12.sp, lineHeight = 17.sp) }
                }
            }
        }
    }
}

private fun Modifier.clickable2(f: () -> Unit) = this.then(Modifier.clickable { f() })
