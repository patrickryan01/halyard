package ai.embernet.halyard

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.*
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.*
import androidx.compose.material3.*
import androidx.compose.runtime.*
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import org.json.JSONObject

/** The address book of the account's contacts server, plus the people mail has learned, as desktop Halyard shows them. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ContactsScreen(m: Model) {
    val scope = rememberCoroutineScope()
    var account by remember { mutableStateOf(m.accounts.firstOrNull()?.id ?: "") }
    var all by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    var q by remember { mutableStateOf("") }
    var error by remember { mutableStateOf("") }
    var loading by remember { mutableStateOf(false) }
    var editing by remember { mutableStateOf<JSONObject?>(null) }
    var menu by remember { mutableStateOf(false) }

    fun load() = scope.launch {
        loading = true; error = ""
        try {
            val book = try { Api.getArr("/api/addressbook", "account" to account).objects() } catch (e: Exception) { error = e.message ?: ""; emptyList() }
            val learned = try { Api.getArr("/api/contacts/all").objects() } catch (_: Exception) { emptyList() }
            all = (book + learned).distinctBy { it.str("email").lowercase().ifEmpty { it.str("id") + it.str("name") } }
                .sortedBy { it.str("name").ifEmpty { it.str("email") }.lowercase() }
        } catch (e: Exception) { error = e.message ?: "error" }
        loading = false
    }
    LaunchedEffect(account) { load() }
    val shown = all.filter { q.isBlank() || it.str("name").contains(q, true) || it.str("email").contains(q, true) || it.str("org").contains(q, true) }

    Scaffold(topBar = {
        Column {
            TopAppBar(title = { Text(t("Contacts")) }, actions = {
                if (m.accounts.size > 1) Box {
                    TextButton({ menu = true }) { Text(m.accounts.firstOrNull { it.id == account }?.email ?: "", maxLines = 1) }
                    DropdownMenu(menu, { menu = false }) { m.accounts.forEach { a -> DropdownMenuItem({ Text(a.email) }, { account = a.id; menu = false }) } }
                }
            })
            OutlinedTextField(q, { q = it }, Modifier.fillMaxWidth().padding(horizontal = 12.dp), singleLine = true, placeholder = { Text(t("Search")) }, leadingIcon = { Icon(Icons.Filled.Search, null) })
        }
    }, floatingActionButton = {
        FloatingActionButton({ editing = JSONObject().put("name", "").put("email", "") }) { Icon(Icons.Filled.PersonAdd, t("New contact")) }
    }) { pad ->
        Column(Modifier.padding(pad).fillMaxSize()) {
            if (loading) LinearProgressIndicator(Modifier.fillMaxWidth())
            if (error.isNotEmpty() && all.isEmpty()) DavSetup(m, account, error) { load() }
            else LazyColumn(Modifier.fillMaxSize()) {
                items(shown, key = { it.str("id") + it.str("email") + it.str("name") }) { c ->
                    ListItem(
                        headlineContent = { Text(c.str("name").ifEmpty { c.str("email") }) },
                        supportingContent = { Text(listOf(c.str("email"), c.str("phone"), c.str("org")).filter { it.isNotEmpty() }.joinToString("  ")) },
                        leadingContent = { Surface(shape = MaterialTheme.shapes.extraLarge, color = MaterialTheme.colorScheme.primaryContainer) { Box(Modifier.size(40.dp), contentAlignment = Alignment.Center) { Text((c.str("name").ifEmpty { c.str("email") }.firstOrNull() ?: '?').uppercase()) } } },
                        trailingContent = { if (c.str("email").isNotEmpty()) IconButton({ m.compose(Draft(to = c.str("email"))) }) { Icon(Icons.Filled.Mail, t("Compose")) } },
                        modifier = Modifier.clickable { editing = c },
                    )
                    HorizontalDivider(color = MaterialTheme.colorScheme.outline)
                }
            }
        }
    }
    editing?.let { c ->
        var name by remember(c) { mutableStateOf(c.str("name")) }
        var email by remember(c) { mutableStateOf(c.str("email")) }
        var phone by remember(c) { mutableStateOf(c.str("phone")) }
        var org by remember(c) { mutableStateOf(c.str("org")) }
        val inBook = c.str("id").isNotEmpty()
        AlertDialog({ editing = null }, title = { Text(if (inBook || name.isNotEmpty()) t("Contact") else t("New contact")) }, text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(name, { name = it }, Modifier.fillMaxWidth(), label = { Text(t("Name")) }, singleLine = true)
                OutlinedTextField(email, { email = it }, Modifier.fillMaxWidth(), label = { Text(t("Email address")) }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email))
                OutlinedTextField(phone, { phone = it }, Modifier.fillMaxWidth(), label = { Text(t("Phone")) }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Phone))
                OutlinedTextField(org, { org = it }, Modifier.fillMaxWidth(), label = { Text(t("Company")) }, singleLine = true)
            }
        }, confirmButton = {
            TextButton({
                scope.launch {
                    try {
                        Api.post("/api/contacts/save", JSONObject().put("accountId", account).put("id", c.str("id")).put("name", name).put("email", email).put("phone", phone).put("org", org))
                        editing = null; load()
                    } catch (e: Exception) { m.say(e.message ?: "error") }
                }
            }, enabled = name.isNotBlank() || email.isNotBlank()) { Text(t("Save")) }
        }, dismissButton = {
            Row {
                if (inBook) TextButton({ scope.launch { try { Api.post("/api/contacts/delete", JSONObject().put("AccountID", account).put("ID", c.str("id"))); editing = null; load() } catch (e: Exception) { m.say(e.message ?: "error") } } }) { Text(t("Delete")) }
                TextButton({ editing = null }) { Text(t("Cancel")) }
            }
        })
    }
}
