# Setting up the Raspberry Pi

The Pi runs both the Hearth server and the Chromium kiosk that shows it.
Nothing is ever built on the Pi: everything is cross-compiled on your machine.
The first install goes over SSH (`make deploy`); after that the Pi updates
itself from the GitHub repository's releases (see "Updates" below).

## 1. Install the OS

1. Flash **Raspberry Pi OS (64-bit) with desktop** using Raspberry Pi Imager.
2. In the Imager's settings, set:
   - hostname `hearth` (so the Pi is `hearth.local` on your network),
   - your username,
   - your SSH public key,
   - your time zone (the wall clock uses it; otherwise the Pi defaults to Europe/London).
3. Boot the Pi with the touchscreen connected.

## 2. Configure it (once)

Run these on the Pi, or over `ssh you@hearth.local`:

```bash
sudo raspi-config
#   System Options  > Boot / Auto Login > Desktop Autologin
#   Display Options > Screen Blanking   > No
#   Localisation Options > Timezone     (if you didn't set it in the Imager)

sudo apt install -y sqlite3   # only needed for the backup command below
```

Then check the two values that `deploy/hearth-kiosk.service` assumes:

```bash
ls /run/user/$(id -u)/ | grep wayland    # wayland-0? If it's wayland-1, edit WAYLAND_DISPLAY
command -v chromium chromium-browser     # if only chromium-browser exists, edit CHROMIUM
```

Edit `deploy/hearth-kiosk.service` in this repo if either one differs.

The touchscreen's on-screen keyboard is set in the Pi's desktop settings:
**Raspberry Pi Configuration > Display**.

## 3. Install and deploy (from your dev machine)

```bash
make install-pi PI=you@hearth.local   # installs both services
make deploy PI=you@hearth.local       # installs Hearth itself
```

Reboot the Pi after the first deploy. It should boot straight into the wall.

**Already set up before updates existed?** Run both again: `make install-pi`
(the server's service gained `HEARTH_UPDATES=on`), then `make deploy` (the
Hearth on the Pi is too old to have the updater in it).

To stop typing `PI=...` every time, put `export PI=you@hearth.local` in your shell profile.

## 4. Connect Google (optional)

To show Google Calendars on the wall, follow
[GOOGLE-SETUP.md](GOOGLE-SETUP.md).

## 5. Lock Settings with a PIN

In Settings → Family, mark the parents, then give each parent a PIN. From then
on the wall's gear asks for a PIN, and kids can only tick chores and edit the
grocery list. Settings lock again when you tap "Back to the wall", or after
10 minutes without a change.

**Forgot every PIN?** Remove them all from the Pi; Settings are then open
until a parent sets a new one:

```sh
ssh hearth.local
sudo systemctl stop hearth
sudo HEARTH_DB=/var/lib/hearth/hearth.db /opt/hearth/hearth reset-pins
sudo systemctl start hearth
```

Stop the service first: it runs as its own user, and with it stopped the
database is left with no files owned by root. (This hasn't yet been tried on
the Pi itself.)

## Updates

Hearth updates itself from the repository's GitHub releases, which needs the
repository to be public (so the Pi needs no GitHub sign-in). To ship a change:

```bash
git push                    # main must be pushed: a release is made from it
make release V=0.2.0        # tag, build for the Pi, publish the release (needs `gh auth login` once)
```

The Pi then installs it between 3 and 5 AM, or straight away from
**Settings → Updates → Update now**. Parents can turn the overnight install off
there.

How it works, in case something looks odd:

- The service can't write to `/opt/hearth`, so a release downloads into
  `/var/lib/hearth/update`. It's checked against the release's `SHA256SUMS`
  and test-run before anything changes.
- The database is copied to `/var/lib/hearth/backups/` first (the newest 3 are kept).
- Hearth then exits, systemd starts `/opt/hearth/hearth` again, and that hands
  over to the newer download.
- If the download fails to start 3 times in a row, the installed
  `/opt/hearth/hearth` runs instead, and Settings says so. Fix it and release
  a newer version.
- `make deploy` puts a build in `/opt/hearth`. A download that isn't newer than
  it is thrown away.

The checksum catches a broken download, not a malicious one: whoever can
publish releases on the GitHub repository decides what the Pi runs, so keep
that account secure (two-factor sign-in).

## Day to day

| What | Command |
|---|---|
| Ship an update | `make release V=x.y.z`, then wait for tonight or tap Update now in Settings → Updates |
| Try a build without releasing | `make deploy` (the wall reloads itself within 30 seconds) |
| Watch the server log | `make logs` |
| Restart the kiosk browser | `ssh hearth.local systemctl --user restart hearth-kiosk` |
| Copy the database off the Pi | `ssh hearth.local 'sudo sqlite3 /var/lib/hearth/hearth.db ".backup /tmp/hearth.db"' && scp hearth.local:/tmp/hearth.db .` |
