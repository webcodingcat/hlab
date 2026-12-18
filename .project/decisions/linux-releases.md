# Decision: supported Linux releases of the Debian family

Status: decided by the user, 2026-12-18 (answers Q33 in STATUS.md)

## Question

Which releases of Debian, Ubuntu, Kubuntu and Linux Mint does hlab v0.2.0
support? The answer sets the remaining work of milestone 2, the number of
test VMs the user sets up by hand, and what the README promises.

Facts behind it are in `research/linux-distributions.md`: one `.deb` can
serve Debian 12 and later and Ubuntu 24.04 and later; Ubuntu 22.04 and Mint
21 cannot run the tray at all; saving the server state at cloud stop uses
QEMU's `mapped-ram`, which needs QEMU 9.0, while Debian 12 has QEMU 7.2 and
Ubuntu 24.04 and Mint 22 have 8.2.

## Decision

A mix of two usual practices: start small and widen on demand, and set the
floor by component versions, not by distribution names.

- **Checked releases.** v0.2.0 is checked on Debian 13, Ubuntu 26.04,
  Kubuntu 26.04 and Linux Mint 27. The README lists exactly these as
  "checked". The checks already decided (package test, hand checks per
  desktop, one full end-to-end run on Ubuntu 26.04; see DECISIONS.md,
  2026-12-18) run on these releases only.
- **Component minimums.** The README also lists the components hlab needs
  with their minimum versions, so a user of any other system can see whether
  it can work. A system that meets the minimums and is not in the checked
  list counts as "should work, not checked". This covers interim releases
  (Ubuntu and Kubuntu 26.10 and later), LMDE 7, other derivatives, and older
  releases on which the user installed a newer QEMU (for example Debian 12
  with QEMU from its backports archive).
- **No block by distribution name.** hlab never refuses a system because of
  its name or release number, neither an older nor a newer one.
- **The package carries the minimums.** The `.deb` declares the minimum
  version of every component as a dependency, QEMU 9.0 included, the same
  way for all of them. Where a component is too old `apt` refuses the
  installation and names it: on Ubuntu 22.04 and Mint 21 (tray libraries),
  and on Ubuntu 24.04, Mint 22 and Debian 12 with their own QEMU. A newer
  QEMU from a package archive (for example Debian backports) fulfils the
  dependency.
- **Building from source.** Whoever compiled QEMU or another component by
  hand builds hlab by hand too. The documentation gets a guide for building
  and installing hlab from source on Linux, which names the component
  minimums.
- **Check at cloud start.** When the cloud is started, hlab checks the
  version of QEMU and, if it is below the minimum, refuses the start and
  says in plain words which version it found and which it needs. With the
  package this cannot happen; it is the guard for an hlab built from source,
  where no package checks anything.
- **One way to save the server state.** v0.2.0 builds no second way to save
  the server state for QEMU below 9.0, and no "shut down only" mode for such
  systems.
- **On demand later.** Support for Ubuntu 24.04 and Linux Mint 22 with their
  own QEMU 8.2 (a second, plain way to save the server state, plus a place
  to check it) is a backlog item, taken up when users ask for it. The main
  session adds it to BACKLOG.md.

### Technical notes

- Minimums known from the research: QEMU 9.0 (`mapped-ram`; the code in
  `internal/platform/qemu/savestate.go` sets `multifd` and `mapped-ram` and
  uses the `file:` transport, not `direct-io`), GTK 4.14 and WebKitGTK 6.0 at
  2.40 (Wails v3.1.0; corrected after the feasibility check E132: the tray
  does not compile against GTK 4.8, so Debian 12 is below the floor for the
  tray as well), polkit with JavaScript rules (122 on Debian and
  Ubuntu; 0.105 does not read them), glibc 2.34 for a tray built in a
  `debian:13` container (E135).
- No minimum has been determined for systemd, nftables and the kernel. For
  these the README names the lowest version hlab was checked with (Debian
  13: systemd 257, nftables 1.1.3, kernel 6.12) and says so.
- The tray is built in a `debian:13` container, the oldest checked system,
  so the binary does not raise the glibc floor above what the libraries
  need.
- The Debian and Ubuntu QEMU packages carry the epoch 1, so the dependency
  reads `qemu-system-x86 (>= 1:9.0)`.
- Only QEMU gets a check in hlab itself: too old libraries stop the tray
  binary from starting at all, a too old QEMU would fail only when the
  server state is saved.
- Still to be tried on a real system, in every variant: whether Ubuntu's
  restriction of unprivileged user namespaces stops the tray window (Ubuntu
  24.04 and later, inherited by Mint).

## Reasons

- v0.2.0 is the first Linux release. On the current releases everything
  works as on Arch, with no second code path and about five hand VMs.
- New projects usually support what their developers use plus the current
  releases and widen when users ask; software that depends on system parts
  usually states minimum versions of those parts. Both together keep the
  work small without locking anyone out by name.
- QEMU is a direct dependency like the tray libraries, so the package treats
  it the same way; failing at installation is better than installing,
  setting up and learning at the first start that it cannot work.
- The user does not know LMDE; it gets no VM of its own and falls under
  "should work, not checked", as do the interim releases.

## Cost of change

Low. Adding a release later means adding checks, and for QEMU below 9.0 a
second way to save the server state; nothing already shipped changes. The
minimum QEMU version is one constant and one line in the README.

## Rejected alternatives

- **(a) as first put: current releases only, older systems named "too
  old".** Replaced by the mix above: the same checked list, but the floor is
  the component version, so other systems are not shut out.
- **(b) also the predecessors Debian 12, Ubuntu and Kubuntu 24.04, Mint
  22.** Needs two more ways to save the server state (QEMU 8.2 has `file:`
  without `mapped-ram`, QEMU 7.2 has neither, and whether the older
  transports resume reliably is unknown), about twice as many hand VMs, and
  brings in Plasma 5 on X11, where hlab never ran. Debian 12 has had only
  LTS security updates since July 2026.
- **(c) current plus Ubuntu 24.04 and Mint 22.** Needs the second way to
  save the server state and a second development VM for the full
  end-to-end run, or leaves that way checked by hand only. Its argument,
  that Mint 27 was released on the day of this decision and many Mint users
  stay on 22 for months, is answered by the backlog item.
- **Shipping an own QEMU with hlab (Flatpak, Snap, AppImage or a bundled
  binary).** A large rebuild for a system service that holds network and
  firewall rights; not needed for the current releases.
- **No minimum QEMU version in the package, only the check at cloud
  start.** It would let the package install on systems where it cannot
  work, and treat QEMU differently from the other components for no reason.
  The one case it would serve, a QEMU compiled by hand, is covered by
  building hlab from source.
