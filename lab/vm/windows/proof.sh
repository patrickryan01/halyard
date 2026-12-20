#!/bin/bash
# Host side of the Windows proof. Run on the test host with the lab up (lab/stalwart.sh up) and the installer at $W/files.
#   proof.sh INSTALLER_EXE OUTDIR
set -euo pipefail
W=${PHONEDESK:-$HOME/work/MAIL/win}; export PHONEDESK=$W
INST=${1:?installer}; OUT=${2:?outdir}; HERE=$(cd "$(dirname "$0")" && pwd); mkdir -p "$OUT"
V="python3 $W/winvm.py"
export WINVM_PORT=8800; ss -ltn | grep -q ":8800 " && { echo "port 8800 is busy: the guest agent in this disk always calls 10.0.2.2:8800, so only one crew can run it at a time"; exit 1; }
$V put "$INST"; $V put "${CER:?CER=path to fireball-codesign.cer}"
($V serve >/dev/null 2>&1 &) ; sleep 1
$V start
for i in $(seq 1 90); do [ "$(curl -s http://127.0.0.1:$WINVM_PORT/admin/seen | cut -d. -f1)" -gt $(( $(date +%s) - 30 )) ] 2>/dev/null && break; sleep 5; done
# the installer and uninstaller need admin; the host answers the UAC prompt with alt-y while the job runs
# the guest can take minutes to reach the UAC prompt, so the host keeps answering for as long as the job may run
clearscr() { $V run "$HERE/clearscreen.ps1" 30 >/dev/null 2>&1 || true; }
uac() { (for i in $(seq 1 150); do sleep 4; $V key alt-y >/dev/null 2>&1; done) & KP=$!; "$@"; kill $KP 2>/dev/null || true; wait $KP 2>/dev/null || true; }
# the scripts name the installer; they follow the file being proved, so no version is written into them
NAME=$(basename "$INST")
for f in admin-install.ps1 admin-uninstall.ps1; do sed "s/halyard-VERSION-setup\.exe/$NAME/g" "$HERE/$f" > "$W/files/$f"; done
sed "s/halyard-VERSION-setup\.exe/$NAME/g" "$HERE/install.ps1" > "$W/install-run.ps1"
echo "== install"; uac $V run "$W/install-run.ps1" 600 | tee "$OUT/windows-install.txt"
echo "== launch"; $V run "$HERE/launch.ps1" 120 | tee -a "$OUT/windows-install.txt"; sleep 5; clearscr; $V shot "$OUT/win-1-first-run.png"
echo "== account"; $V run "$HERE/account.ps1" 120 | tee -a "$OUT/windows-install.txt"; sleep 40; clearscr; $V shot "$OUT/win-2-inbox.png"
echo "== rail, PDF tool, open a PDF"; python3 "$HERE/mkpdf.py" "$W/files/Quote-4417.pdf"
clearscr; $V click 800 450; sleep 1; $V key ctrl-2; sleep 3; clearscr; $V shot "$OUT/win-3-rail-pdf-tool.png"
$V run "$HERE/getpdf.ps1" 60 | tee -a "$OUT/windows-install.txt"
clearscr; $V click 800 450; $V key ctrl-o; sleep 4; clearscr; $V shot "$OUT/win-3-file-dialog.png"
$V run "$HERE/sendpath.ps1" 60 | tee -a "$OUT/windows-install.txt"; sleep 10; clearscr; $V shot "$OUT/win-3-pdf-open.png"
clearscr; $V click 800 450; $V key ctrl-1; sleep 3; clearscr; $V shot "$OUT/win-3-mail-again.png"
for t in dark light; do sed "s/@THEME@/$t/" "$HERE/settings.ps1.tmpl" > "$W/settings-$t.ps1"; $V run "$W/settings-$t.ps1" 60 >/dev/null; sleep 5; clearscr; $V shot "$OUT/win-3-$t-theme.png"; done
echo "== notification"; python3 "$HERE/mail.py"; for n in a b c d e f; do sleep 3; $V shot "$OUT/win-4$n-notification.png"; done
echo "== mailto"; $V run "$HERE/mailto.ps1" 60 | tee -a "$OUT/windows-install.txt"; sleep 4; clearscr; $V shot "$OUT/win-5-mailto.png"
echo "== uninstall"; uac $V run "$HERE/uninstall.ps1" 120 | tee -a "$OUT/windows-install.txt"; sleep 3; clearscr; $V shot "$OUT/win-6-uninstalled.png"
$V stop; pkill -f "winvm.py serve" || true
echo "windows proof done: $OUT"
