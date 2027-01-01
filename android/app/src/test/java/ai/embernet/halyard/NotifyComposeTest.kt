package ai.embernet.halyard

import org.junit.Assert.assertEquals
import org.junit.Test

class NotifyComposeTest {
    // the channel follows the setting: loud by default, quiet when the person turned the sound off
    @Test fun channelFollowsTheSetting() {
        assertEquals("mail", NotifySound.channelId("mail", true))
        assertEquals("mail_quiet", NotifySound.channelId("mail", false))
        assertEquals("reminders_quiet", NotifySound.channelId("reminders", false))
        assertEquals("chat", NotifySound.channelId("chat", true))
    }

    // plain text goes out as plain text with no HTML part; the default sends the text with its HTML part, escaped
    @Test fun composeFormatDecidesTheHtmlPart() {
        assertEquals("", bodyHtmlFor("plain", "Bring the torque log."))
        assertEquals("<div><div>Bring the torque log.</div></div>", bodyHtmlFor("html", "Bring the torque log."))
        assertEquals("<div><div>Bring the torque log.</div></div>", bodyHtmlFor(null, "Bring the torque log."))
        assertEquals("<div><div>a &lt;b&gt; &amp; c</div><div><br></div><div>next</div></div>", bodyHtmlFor("html", "a <b> & c\n\nnext"))
    }
}
