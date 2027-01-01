package platform

import (
	"strings"
	"testing"
)

func TestToastSound(t *testing.T) {
	on := ToastXML("Priya", "Lunch <today>", true)
	off := ToastXML("Priya", "Lunch <today>", false)
	if !strings.Contains(on, `ms-winsoundevent:Notification.Mail`) || strings.Contains(on, `silent="true"`) {
		t.Fatalf("sound on must name the mail sound and not be silent: %s", on)
	}
	if !strings.Contains(off, `<audio silent="true"/>`) || strings.Contains(off, "ms-winsoundevent") {
		t.Fatalf("sound off must be silent: %s", off)
	}
	if !strings.Contains(on, "Lunch &lt;today&gt;") {
		t.Fatalf("text must be escaped: %s", on)
	}
}
