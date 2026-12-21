#!/bin/bash
# The hardware rows, on a real desktop session: Arch in QEMU/KVM with sway, a bar with a tray (waybar) and a notification daemon (mako).
# Installs the built package, starts the app in that session, adds a lab account, sends the account a new message and shoots the toast,
# then closes the window and shoots the tray icon still there with the app still running.
#   run-desktop.sh PKGFILE OUTDIR      (one VM at a time; the lab must be up: lab/stalwart.sh up)
set -euo pipefail
KIND=arch; PKG=${1:?package file}; OUT=${2:?outdir}
W=${VMDIR:-$HOME/halyard-build/vm}; mkdir -p "$W" "$OUT"
case $KIND in
arch) BASE_URL=https://geo.mirror.pkgbuild.com/images/latest/Arch-Linux-x86_64-cloudimg.qcow2 ;;
suse) BASE_URL=https://download.opensuse.org/tumbleweed/appliances/openSUSE-Tumbleweed-Minimal-VM.x86_64-Cloud.qcow2 ;;
esac
BASE=$W/base-$KIND.qcow2
[ -f "$BASE" ] || curl -fL --retry 3 -o "$BASE" "$BASE_URL"
DISK=$W/$KIND.qcow2; rm -f "$DISK"; qemu-img create -q -f qcow2 -F qcow2 -b "$BASE" "$DISK" 12G
[ -f "$W/key" ] || ssh-keygen -q -t ed25519 -N '' -f "$W/key"
PUB=$(cat "$W/key.pub")
# serve the package to the guest at 10.0.2.2:8099
SERVE=$W/serve; rm -rf "$SERVE"; mkdir -p "$SERVE"; cp "$PKG" "$SERVE/"
(cd "$SERVE" && exec python3 -m http.server 8099 --bind 127.0.0.1 >/dev/null 2>&1) & HTTP=$!
trap 'kill $HTTP $QEMU 2>/dev/null || true' EXIT
PKGNAME=$(basename "$PKG")
# seatd: Arch's own unit is locked down and no longer starts here, and openSUSE ships none, so both get this unit and the video group
SEATGRP=video; SEATUNIT=true
if [ $KIND = arch ]; then
  INSTALL="pacman -Syu --noconfirm --needed sway waybar mako seatd mesa ttf-dejavu libinput xorg-xwayland python dbus && pacman -U --noconfirm /tmp/$PKGNAME"
else
  INSTALL="zypper -n install --no-recommends cage seatd Mesa-dri dejavu-fonts libinput10 python3 libwebkit2gtk-4_1-0 libgtk-3-0 && rpm -i --nodeps /tmp/$PKGNAME"
fi
SEED=$W/seed-$KIND; rm -rf "$SEED"; mkdir -p "$SEED"
cat > "$SEED/meta-data" <<M
instance-id: halyard-$KIND-$RANDOM
local-hostname: halyard-$KIND
M
cat > "$SEED/user-data" <<U
#cloud-config
users:
  - name: tester
    shell: /bin/bash
    sudo: ALL=(ALL) NOPASSWD:ALL
    lock_passwd: false
    plain_text_passwd: tester
    groups: [wheel]
    ssh_authorized_keys: ["$PUB"]
ssh_pwauth: true
write_files:
  - path: /etc/systemd/system/halyard-desktop.service
    content: |
      [Unit]
      Description=A desktop session with a bar, a tray and notifications
      After=systemd-user-sessions.service seatd.service getty@tty1.service
      Wants=seatd.service
      Conflicts=getty@tty1.service
      [Service]
      User=tester
      SupplementaryGroups=$SEATGRP
      TTYPath=/dev/tty1
      StandardInput=tty
      StandardOutput=journal
      StandardError=journal
      Environment=HOME=/home/tester XDG_RUNTIME_DIR=/run/user/1000 WLR_RENDERER=pixman WLR_NO_HARDWARE_CURSORS=1 LIBSEAT_BACKEND=seatd WEBKIT_DISABLE_COMPOSITING_MODE=1 WEBKIT_DISABLE_DMABUF_RENDERER=1
      ExecStartPre=+/usr/bin/mkdir -p /run/user/1000
      ExecStartPre=+/usr/bin/chown tester /run/user/1000
      ExecStart=/usr/bin/dbus-run-session /usr/bin/sway -c /etc/halyard-sway.conf
      Restart=on-failure
      [Install]
      WantedBy=multi-user.target
$([ -n "$SEATUNIT" ] && printf '  - path: /etc/systemd/system/seatd.service\n    content: |\n      [Unit]\n      Description=Seat management daemon\n      [Service]\n      ExecStart=/usr/bin/seatd -g video\n      Restart=always\n      [Install]\n      WantedBy=multi-user.target\n')
  - path: /etc/halyard-sway.conf
    content: |
      output * bg #dfe7ef solid_color
      bar swaybar_command waybar
      exec mako
      exec /usr/bin/halyard
  - path: /etc/xdg/waybar/config
    content: |
      {"layer": "top", "position": "top", "height": 30, "modules-left": [], "modules-right": ["tray", "clock"], "tray": {"icon-size": 20, "spacing": 8}}
  - path: /usr/local/bin/add-lab-account
    permissions: '0755'
    content: |
      #!/usr/bin/env python3
      # add the lab IMAP account through the app's own MCP endpoint, as another program would
      import json, urllib.request, os, sys
      cfg = json.load(open(os.path.expanduser('/home/tester/.config/halyard/mcp.json')))
      def rpc(body, sid=None):
          h = {'Content-Type': 'application/json', 'Accept': 'application/json, text/event-stream', 'Authorization': 'Bearer ' + cfg['token']}
          if sid: h['Mcp-Session-Id'] = sid
          r = urllib.request.urlopen(urllib.request.Request(cfg['url'], json.dumps(body).encode(), h), timeout=60)
          return r.headers.get('Mcp-Session-Id'), r.read().decode()
      sid, _ = rpc({'jsonrpc': '2.0', 'id': 1, 'method': 'initialize', 'params': {'protocolVersion': '2025-06-18', 'capabilities': {}, 'clientInfo': {'name': 'vm-proof', 'version': '1'}}})
      rpc({'jsonrpc': '2.0', 'method': 'notifications/initialized'}, sid)
      for u in sys.argv[1:]:
          _, out = rpc({'jsonrpc': '2.0', 'id': 2, 'method': 'tools/call', 'params': {'name': 'add_account_password', 'arguments': {'kind': 'imap', 'email': u + '@lab.test', 'password': 'labpass-' + u, 'imapHost': '127.0.0.1', 'imapPort': 1993, 'imapSecurity': 'ssl', 'smtpHost': '127.0.0.1', 'smtpPort': 1465, 'smtpSecurity': 'ssl', 'skipVerify': True}}}, sid)
          print(out[:300])
runcmd:
  - [sh, -c, "curl -fsS -o /tmp/$PKGNAME http://10.0.2.2:8099/$PKGNAME"]
  - [sh, -c, "$INSTALL > /var/log/halyard-install.log 2>&1; echo INSTALL-EXIT=\$? >> /var/log/halyard-install.log"]
  - [sh, -c, "usermod -aG $SEATGRP tester; loginctl enable-linger tester; systemctl daemon-reload; systemctl enable --now seatd; systemctl mask getty@tty1.service; systemctl enable --now halyard-desktop.service"]
  - [sh, -c, "touch /var/lib/halyard-ready"]
U
xorriso -as mkisofs -quiet -V cidata -J -r -o "$W/seed-$KIND.iso" "$SEED" >/dev/null 2>&1
MON=$W/mon-$KIND.sock; rm -f "$MON"
qemu-system-x86_64 -enable-kvm -cpu host -smp 2 -m 3072 -machine q35 \
  -drive file="$DISK",if=virtio -drive file="$W/seed-$KIND.iso",if=virtio,media=cdrom,readonly=on \
  -netdev user,id=n0,hostfwd=tcp:127.0.0.1:2222-:22 \
  -device virtio-net-pci,netdev=n0 -device virtio-vga -display none -monitor unix:"$MON",server,nowait -daemonize -pidfile "$W/qemu-$KIND.pid"
QEMU=$(cat "$W/qemu-$KIND.pid")
shot() { python3 - "$MON" "$1" <<'PY'
import socket, sys, time
s = socket.socket(socket.AF_UNIX); s.connect(sys.argv[1]); s.settimeout(5)
time.sleep(0.3); s.recv(4096); s.send(('screendump ' + sys.argv[2] + '\n').encode()); time.sleep(1.5)
PY
}
SSH="ssh -i $W/key -p 2222 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o ConnectTimeout=5 -o LogLevel=ERROR tester@127.0.0.1"
echo "waiting for the guest to install and start the app"
# the guest reaches the lab through a reverse tunnel on its own loopback (1993 imaps, 1465 smtps)
SSHT="ssh -i $W/key -p 2222 -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o ConnectTimeout=5 -o LogLevel=ERROR -o ExitOnForwardFailure=yes"
for i in $(seq 1 200); do $SSH 'test -f /var/lib/halyard-ready' 2>/dev/null && break; sleep 5; done
$SSH 'cat /var/log/halyard-install.log | tail -3; systemctl is-active halyard-desktop; pacman -Qi halyard 2>/dev/null | head -3; rpm -qi halyard 2>/dev/null | head -3' || true
for i in $(seq 1 60); do $SSH 'test -f ~/.config/halyard/mcp.json' 2>/dev/null && break; sleep 3; done
sleep 8; shot "$OUT/desktop-1-first-run.ppm"
$SSHT -N -R 1993:127.0.0.1:18993 -R 1465:127.0.0.1:18465 tester@127.0.0.1 & TUN=$!
for i in $(seq 1 30); do $SSH "(ss -ltn 2>/dev/null || netstat -ltn) | grep -q :1993" && break; sleep 2; done
trap 'kill $HTTP $QEMU $TUN 2>/dev/null || true' EXIT
$SSH '/usr/local/bin/add-lab-account alice' | tee "$OUT/desktop-add-account.txt"
sleep 25; shot "$OUT/desktop-2-inbox-and-tray.ppm"
# a new message arrives: the desktop notification
sendmail() { python3 - "$1" <<'PY'
import smtplib, ssl, sys, email.message
ctx = ssl.create_default_context(); ctx.check_hostname = False; ctx.verify_mode = ssl.CERT_NONE
m = email.message.EmailMessage(); m["From"] = "Bob Lab <bob@lab.test>"; m["To"] = "alice@lab.test"; m["Subject"] = sys.argv[1]; m.set_content("This one arrives after Halyard is running.")
with smtplib.SMTP_SSL("127.0.0.1", 18465, context=ctx) as s:
    s.login("bob@lab.test", "labpass-bob"); s.send_message(m)
PY
}
sendmail 'A new message while you work'
sleep 2; shot "$OUT/desktop-3-notification.ppm"; sleep 2; shot "$OUT/desktop-3b-notification.ppm"
$SSH 'journalctl --user --no-pager 2>/dev/null | tail -3; pgrep -x mako >/dev/null && echo "mako running"; busctl --user --no-pager 2>/dev/null | head -0' > "$OUT/desktop-notify.txt" || true
# the window closes, the app keeps running in the tray
$SSH 'export SWAYSOCK=$(ls /run/user/1000/sway-ipc.*.sock | head -1); swaymsg "[app_id=.*] kill"; sleep 3; pgrep -x halyard >/dev/null && echo "halyard still running after the window closed"' | tee "$OUT/desktop-after-close.txt"
sleep 3; shot "$OUT/desktop-4-window-closed-tray.ppm"
sendmail 'A new message after the window closed'
sleep 2; shot "$OUT/desktop-5-notification-window-closed.ppm"; sleep 2; shot "$OUT/desktop-5b-notification-window-closed.ppm"
$SSH 'journalctl -u halyard-desktop --no-pager | grep -i "mako" | tail -5; f=$(find ~ -name halyard.log | head -1); echo "app log $f"; grep -i "notification" "$f" | tail -10; pgrep -a mako || echo "mako is not running"' > "$OUT/desktop-session.log" || true
echo "done: $OUT"
