# Ohara

Personal manga server for organizing and reading CBZ archives.

## Installation

### Quick install

```bash
curl -sSL https://raw.githubusercontent.com/emirrcaglar/ohara/main/install.sh | bash
```

The installer downloads the latest pre-built binary for Linux or macOS and installs it to `/usr/local/bin` by default.

On Linux systems with systemd, it also creates and starts an `ohara` service using these paths:

- Binary: `/usr/local/bin/ohara`
- Data: `/var/lib/ohara`
- Config: `/etc/ohara`

### Manual download

Download the appropriate archive from [GitHub Releases](https://github.com/emirrcaglar/ohara/releases). Release assets are named with the version, OS, and architecture, for example:

```text
ohara_<version>_linux_amd64.tar.gz
ohara_<version>_darwin_arm64.tar.gz
ohara_<version>_windows_amd64.zip
```

Then extract the archive and place the `ohara` binary somewhere on your `PATH`.

### Docker

```bash
docker compose up -d
```

This builds the local image and serves Ohara on `http://localhost:3000`, storing data in the `ohara-data` Docker volume.

## Running

```bash
ohara
```

Ohara stores data in its working directory and listens on port `3000`:

```text
http://localhost:3000
```

The installed systemd service and Docker image both use `/var/lib/ohara` as the working directory.

### Read CBZs directly from a PC on your LAN

On the Windows PC with your manga, open your hosted Ohara website and go to
**Settings → PC library → Open sharing setup**. If this is your
first time, use **Download for Windows** and run it once to register the
browser link. Setup opens as a dialog in the existing tab; allow your browser to
open the companion and access the local network if prompted. Deploy builds include the
companion download. Set the public HTTPS origin with `-PublicOrigin` for
`deploy.ps1`, or `DEPLOY_PUBLIC_ORIGIN` for `deploy.sh`, to enable the hosted dialog.

You can also open setup with `ohara lan --setup`. In setup, click **Choose folder…**
and **Start sharing**. Use **Read on this PC** to open the library, or expand
**Read on another device** for the address to use on your home network. Sign in as
`reader` with the password shown in setup. If you already have a LAN password in
`.env`, Ohara reuses it; otherwise it creates one. Keep the PC awake and the
companion running while you read. If you enable reading sync, **Read from PC** on
your hosted Home also opens a synced chapter at its saved page on the PC running
the companion.

To build the double-click Windows executable from the repository:

```powershell
npm --prefix src/frontend run build:embed
go -C src/backend build -ldflags '-H=windowsgui -X main.defaultMode=lan-setup' -o ../../dist/ohara-lan.exe ./cmd
```

#### Command-line setup

Run `ohara lan` on the PC that holds the files. On a laptop or phone connected to the
same network, open the PC’s LAN address to use Ohara’s library and reader. Repeat
`--folder` to share more folders; Ohara scans their subfolders for CBZs every 30 seconds.
The archives stay in place, and Ohara serves JPEG, PNG, and WebP pages directly from
the PC. Keep the PC awake while reading.

To sync with the hosted library, update both the hosted Ohara and the PC binary.
Sign in on your hosted site and select **Settings → PC library → Manage reading
sync → Generate sync token**. On the PC, save the token and a separate password
in a `.env` file in the directory where you run Ohara:

```dotenv
OHARA_LAN_PASSWORD="your LAN-only password, 12–72 bytes"
OHARA_LAN_TOKEN=your-token-from-hosted-ohara-settings
```

Ohara reads that file every time it starts, including after a PC restart. You can
use `--env-file` for a different location. Process environment variables, if set,
override the file. Keep the file private; it contains credentials.

```powershell
ohara lan --listen 192.168.1.42:8787 --folder 'D:\Manga' --folder 'E:\Comics' --server https://ohara.example.com
```

Replace `192.168.1.42` with the PC’s own private IP. Open `http://192.168.1.42:8787`
on your laptop, then sign in as `reader` with `OHARA_LAN_PASSWORD`. For HTTP access,
use a trusted network; you can enable HTTPS with `--cert` and `--key`. If the PC
has a firewall, allow the listener on its private network.

`--server` is the HTTPS URL of your usual Ohara site. Only chapter fingerprints,
filenames, page counts, resume pages, and last-read times are synced. PC-only reads
appear on the hosted home page as **On your PC**. If the hosted copy has identical
pages in the same order, both libraries use the same progress even if the archive
was renamed or repacked. A later upload of the same pages picks up saved progress,
and older offline reads cannot overwrite newer ones. The PC retries sync after a
connection failure; its local state persists in `lan-data/` (override with `--state`).
Use a separate state directory for a different hosted account. Generate a new
token or revoke the old one from hosted Settings. Existing hosted users may need
to sign in again after upgrading.

For local reading without sync, leave out `--server` and `OHARA_LAN_TOKEN`. To use a
name such as `desktop.ohara.example.com` for the local library, add a LAN DNS record
pointing to the PC and pass `--hostname desktop.ohara.example.com`. With HTTPS,
use a certificate your reading devices trust for that name. This does not require
a public tunnel or a reverse proxy.

## First login

On first database setup, Ohara creates a default admin account:

- Username: `admin`
- Password: `admin`

Change this password immediately after logging in.

## Development

See the [reader performance suite](perf/README.md) for setup, baseline measurements and revision comparisons.

### Requirements

- Go `1.24.4` or newer compatible `1.24.x`
- Node.js `20.19+` or `22.12+`
- npm

### Build from source

```bash
npm --prefix src/frontend install
npm --prefix src/frontend run build:embed
go -C src/backend build -o ../../dist/ohara ./cmd
```

Run the built binary:

```bash
./dist/ohara
```

### Deploy from source

Create a local deploy config:

```bash
cp deploy/deploy.conf.example deploy/deploy.conf
```

Edit `deploy/deploy.conf`:

```bash
DEPLOY_SERVER="user@your-vps"
DEPLOY_PASSWORD="your-ssh-and-sudo-password"
```

Then deploy (requires `sshpass` for password authentication):

```bash
./deploy/deploy.sh
```

The deploy script builds the frontend and Linux `amd64` backend locally, uploads the binary to the target server, installs it under `/opt/ohara`, and registers/restarts the systemd service.

Both scripts require `DEPLOY_PASSWORD` in the local config and reuse it for SSH,
SCP, and sudo. If it is missing or empty, deployment stops before building;
neither script prompts for a password.

`deploy/deploy.conf` is gitignored. See `deploy/deploy.conf.example` for optional path and service-name overrides.

On Windows, deploy directly from PowerShell using Windows installations of Go,
Node.js/npm, and OpenSSH (`ssh` and `scp`):

```powershell
.\deploy\deploy.ps1
```

The PowerShell script reads the same `deploy/deploy.conf` settings as literal
values, including `DEPLOY_PASSWORD`. You can override the target
with `.\deploy\deploy.ps1 user@your-vps`, or build locally without connecting
to the VPS with `.\deploy\deploy.ps1 -BuildOnly`.
