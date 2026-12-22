# Drives Linux Mint's own live-installer engine without its window (E180). Run as root in the live session:
# python3 -O mint-engine.py <password file>
import os, sys
sys.path.insert(0, "/usr/lib/live-installer")
os.chdir("/usr/lib/live-installer")
import gettext
gettext.install("live-installer", "/usr/share/locale")
import partitioning
from installer import InstallerEngine, Setup
s = Setup()
s.is_mint = True
s.oem_config = False
s.language = "en_US"
s.timezone = "UTC"
s.keyboard_model, s.keyboard_layout, s.keyboard_variant = "pc105", "us", ""
s.real_name = s.username = "tester"
s.hostname = "mint-vm"
s.password1 = s.password2 = open(sys.argv[1]).read().strip()
s.autologin = True
s.automated = True
s.disk, s.diskname, s.grub_device = "/dev/vda", "vda", "/dev/vda"
s.gptonefi = partitioning.is_efi_supported()
class Holder: pass
h = Holder(); h.setup = s
partitioning.installer = h
e = InstallerEngine(s)
errors = []
e.set_progress_hook(lambda *a: print("progress", a, flush=True))
def fail(message=None, *a, **k):
    errors.append(message); print("ERROR", message, flush=True)
e.set_error_hook(fail)
e.start_installation()
if not errors:
    e.finish_installation()
print("RESULT", "fail" if errors else "ok", flush=True)
sys.exit(1 if errors else 0)
