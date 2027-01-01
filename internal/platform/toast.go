package platform

import (
	"fmt"
	"html"
)

// ToastXML is the Windows toast for a message. With the sound setting on it plays Windows' own new-mail sound, and with it off the
// toast is silent, because Windows rings the default sound on any toast that does not say otherwise.
func ToastXML(title, body string, sound bool) string {
	audio := `<audio silent="true"/>`
	if sound {
		audio = `<audio src="ms-winsoundevent:Notification.Mail"/>`
	}
	return fmt.Sprintf(`<toast><visual><binding template="ToastGeneric"><text>%s</text><text>%s</text></binding></visual>%s</toast>`, html.EscapeString(title), html.EscapeString(body), audio)
}
