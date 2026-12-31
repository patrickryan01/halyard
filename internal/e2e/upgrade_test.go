package e2e

// An upgrade, and signing in again after it, keep everything a person set. This runs the real daemon of each earlier release
// (HALYARD_OLD_BINS="1.0.13=/path/halyardd,1.0.14=/path,1.0.15=/path") against the lab on one data folder: it adds an account, sets the name,
// signature and identities, stops it, starts the build under test (HALYARD_NEW_BIN) on the same folder, and checks every setting and every
// message are there. It then adds the same address again and signs in again, as a person does when the window asks, and checks again.
// MAIL_LAB_HOST and MAIL_LAB_IMAP_PORT point at the lab (lab/stalwart.sh).

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

type daemon struct {
	t     *testing.T
	cmd   *exec.Cmd
	base  string
	token string
}

func startDaemon(t *testing.T, bin, dir string) *daemon {
	return startDaemonEnv(t, bin, dir, "HALYARD_NO_MCP_HTTP=1")
}

// startDaemonEnv starts a daemon with extra environment; the connections test turns the MCP server on.
func startDaemonEnv(t *testing.T, bin, dir string, extra ...string) *daemon {
	t.Helper()
	cmd := exec.Command(bin, "--data", dir)
	cmd.Env = append(append(os.Environ(), "HALYARD_NO_KEYRING=1"), extra...)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	d := &daemon{t: t, cmd: cmd}
	re := regexp.MustCompile(`open (http://[^/]+)/\?token=(\S+)`)
	line := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			if m := re.FindStringSubmatch(sc.Text()); m != nil {
				line <- m[1] + " " + m[2]
				return
			}
		}
	}()
	select {
	case s := <-line:
		f := strings.Fields(s)
		d.base, d.token = f[0], f[1]
	case <-time.After(30 * time.Second):
		cmd.Process.Kill()
		t.Fatal("the daemon did not start")
	}
	return d
}

func (d *daemon) stop() {
	_ = d.cmd.Process.Signal(syscall.SIGTERM)
	done := make(chan struct{})
	go func() { _ = d.cmd.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
		d.cmd.Process.Kill()
		<-done
	}
}

func (d *daemon) call(method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, d.base+path, body)
	req.Header.Set("X-Token", d.token)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, b)
	}
	if out != nil {
		return json.Unmarshal(b, out)
	}
	return nil
}

type upAcct struct {
	ID, Email, Name, Signature, Color, LastError string
	Settings                                     map[string]string
	NeedsSignIn                                  bool
}
type upIdent struct {
	ID, AccountID, Name, Email, ReplyTo, Signature string
	Default                                        bool
}

func (d *daemon) state() (accts []upAcct, total int) {
	var st struct {
		Accounts []upAcct
		Folders  []struct{ Total int }
	}
	if err := d.call("GET", "/api/state", nil, &st); err != nil {
		d.t.Fatal(err)
	}
	for _, f := range st.Folders {
		total += f.Total
	}
	return st.Accounts, total
}

func (d *daemon) idents(acct string) []upIdent {
	var out []upIdent
	if err := d.call("GET", "/api/identities?account="+url.QueryEscape(acct), nil, &out); err != nil {
		d.t.Fatal(err)
	}
	return out
}

func TestUpgradeKeepsEverySetting(t *testing.T) {
	host := labHost(t)
	bins := os.Getenv("HALYARD_OLD_BINS")
	newBin := os.Getenv("HALYARD_NEW_BIN")
	if bins == "" || newBin == "" {
		t.Skip("HALYARD_OLD_BINS and HALYARD_NEW_BIN not set")
	}
	port := os.Getenv("MAIL_LAB_IMAP_PORT")
	if port == "" {
		port = "18993"
	}
	portN, _ := strconv.Atoi(port)
	for _, spec := range strings.Split(bins, ",") {
		ver, bin, _ := strings.Cut(spec, "=")
		t.Run(ver, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "halyard")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			add := map[string]any{"kind": "imap", "email": "bob@lab.test", "password": "labpass-bob", "imapHost": host, "imapPort": portN, "imapSecurity": "ssl",
				"smtpHost": host, "smtpPort": 18465, "smtpSecurity": "ssl", "skipVerify": true}
			old := startDaemon(t, bin, dir)
			var acct upAcct
			if err := old.call("POST", "/api/accounts/password", add, &acct); err != nil {
				old.stop()
				t.Fatal(err)
			}
			if err := old.call("POST", "/api/accounts/update", map[string]string{"id": acct.ID, "name": "Jeff Ryan, Fireball", "signature": "Jeff Ryan\nSales\n216-555-0100", "color": "#12a594"}, nil); err != nil {
				old.stop()
				t.Fatal(err)
			}
			for _, i := range old.idents(acct.ID) {
				i.Name, i.ReplyTo, i.Signature, i.Default = "Jeff Ryan", "sales@lab.test", "Jeff Ryan\nSales", true
				if err := old.call("POST", "/api/identities", i, nil); err != nil {
					old.stop()
					t.Fatal(err)
				}
			}
			if err := old.call("POST", "/api/identities", map[string]any{"accountId": acct.ID, "name": "Fireball Sales", "email": "sales@lab.test", "signature": "The sales desk"}, nil); err != nil {
				old.stop()
				t.Fatal(err)
			}
			var before int
			for i := 0; i < 240; i++ {
				as, n := old.state()
				before = n
				if len(as) == 1 && n > 0 && !strings.Contains(as[0].LastError, "sync") {
					break
				}
				time.Sleep(500 * time.Millisecond)
			}
			time.Sleep(3 * time.Second)
			_, before = old.state()
			old.stop()
			if before == 0 {
				t.Fatal("the old release synced no mail, so there is nothing to keep")
			}

			check := func(d *daemon, what string) {
				t.Helper()
				as, n := d.state()
				if len(as) != 1 {
					t.Fatalf("%s: %d accounts, want 1", what, len(as))
				}
				a := as[0]
				if a.ID != acct.ID || a.Name != "Jeff Ryan, Fireball" || a.Signature != "Jeff Ryan\nSales\n216-555-0100" || a.Color != "#12a594" {
					t.Fatalf("%s: a setting was lost: %+v", what, a)
				}
				if n < before {
					t.Fatalf("%s: %d messages, there were %d", what, n, before)
				}
				ids := d.idents(a.ID)
				if len(ids) != 2 {
					t.Fatalf("%s: identities %+v", what, ids)
				}
				for _, i := range ids {
					if i.Email == "bob@lab.test" && (i.Name != "Jeff Ryan" || i.ReplyTo != "sales@lab.test" || i.Signature != "Jeff Ryan\nSales" || !i.Default) {
						t.Fatalf("%s: the identity lost a setting: %+v", what, i)
					}
					if i.Email == "sales@lab.test" && (i.Name != "Fireball Sales" || i.Signature != "The sales desk") {
						t.Fatalf("%s: the added identity lost a setting: %+v", what, i)
					}
				}
			}
			nd := startDaemon(t, newBin, dir)
			defer nd.stop()
			check(nd, "after the upgrade")
			if err := nd.call("POST", "/api/accounts/reauth", map[string]string{"id": acct.ID, "password": "labpass-bob"}, nil); err != nil {
				t.Fatal(err)
			}
			check(nd, "after signing in again")
			var again upAcct
			if err := nd.call("POST", "/api/accounts/password", add, &again); err != nil {
				t.Fatal(err)
			}
			if again.ID != acct.ID {
				t.Fatalf("adding the address again made account %s next to %s", again.ID, acct.ID)
			}
			check(nd, "after adding the address again")
			nd.stop()
			nd2 := startDaemon(t, newBin, dir)
			defer nd2.stop()
			check(nd2, "after a restart")
			t.Logf("RESULT %s: %d messages and every setting kept through the upgrade, sign in again, add again and a restart", ver, before)
		})
	}
}
