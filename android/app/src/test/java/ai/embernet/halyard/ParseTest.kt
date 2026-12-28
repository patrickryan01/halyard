package ai.embernet.halyard

import ai.embernet.pdftools.signedName
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ParseTest {
    @Test fun threadFromTheCoreJson() {
        val t = parseThread(JSONObject("""{"id":"a1/t9","accountId":"a1","subject":"Lunch","snippet":"noon?","participants":["Sam","Pat"],"date":"2026-12-20T15:04:05Z","count":3,"unread":1,"starred":true,"hasAttachments":true}"""))
        assertEquals("a1/t9", t.id); assertEquals(listOf("Sam", "Pat"), t.people); assertEquals(3, t.count); assertTrue(t.starred && t.attach)
        assertEquals(1797779045000L, t.date)
    }

    @Test fun messageWithAttachment() {
        val m = parseMsg(JSONObject("""{"id":"a1/m1","accountId":"a1","remoteId":"m1","threadId":"a1/t9","subject":"Form","from":{"name":"Sam","email":"sam@x.test"},
            "to":[{"name":"","email":"me@x.test"}],"date":"2026-12-20T15:04:05.123Z","bodyText":"hi","bodyHtml":"","messageId":"<1@x>","references":["<0@x>"],"read":false,
            "attachments":[{"id":"p1","filename":"form.pdf","contentType":"application/pdf","size":2048}]}"""))
        assertEquals("sam@x.test", m.fromEmail); assertEquals(listOf("me@x.test"), m.to); assertEquals("form.pdf", m.attachments[0].filename)
    }

    @Test fun signedNames() {
        assertEquals("Lease-signed.pdf", signedName("Lease.pdf"))
        assertEquals("Lease-signed.pdf", signedName("Lease-signed.pdf"))
        assertEquals("scan-signed.pdf", signedName("scan"))
    }

    @Test fun sizes() {
        assertEquals("2 KB", sizeText(2048)); assertEquals("1.5 MB", sizeText(1572864)); assertEquals("12 B", sizeText(12))
    }
    @Test fun starLineCarriesACheckWhileStarred() {
        assertEquals("Star", starLabel(false, "Star")); assertEquals("\u2713 Star", starLabel(true, "Star"))
    }
}
