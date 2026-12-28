# Ohara

A self-hosted, single-binary manga server for organizing and reading CBZ archives—upload them to your server, or stream them straight from any machine you own.

## Highlights

- **Read your way** — flip page-by-page (left-to-right or right-to-left) or scroll continuously, jump between chapters, zoom on desktop, and pick up right where you left off.
- **Stream from your own devices** — leave your CBZ collection where it already lives and read it through your Ohara server without re-uploading or duplicating files. Duplicate chapters merge into one entry, reading progress stays in sync, you can filter your library by device, and you can upload any streamed chapter or folder directly to your server with one click.
- **Direct LAN reading** — serve local folders straight to other devices on your LAN, standalone or synced back to your main server.
- **Folders, uploads & accounts** — organize your library into folders, upload CBZs from the browser with resumable transfers and automatic covers, and keep separate accounts and reading progress for everyone.
- **Zero-fuss setup** — one binary with everything included. Drop it on a machine and start reading.

## Quick start

### Linux & macOS

```bash
curl -sSL https://raw.githubusercontent.com/emirrcaglar/ohara/main/install.sh | bash
```

Downloads the latest pre-built binary to `/usr/local/bin/ohara`. On Linux systems with systemd, it also sets up and starts an `ohara` service:

- **Binary:** `/usr/local/bin/ohara`
- **Data:** `/var/lib/ohara`
- **Config:** `/etc/ohara`

### Docker

```bash
docker compose up -d
```

Builds the image, serves Ohara on `http://localhost:3000`, and persists data in the `ohara-data` volume (`/var/lib/ohara`).

### Manual download

Grab the archive for your platform from [GitHub Releases](https://github.com/emirrcaglar/ohara/releases):

```text
ohara_<version>_linux_amd64.tar.gz
ohara_<version>_darwin_arm64.tar.gz
ohara_<version>_windows_amd64.zip
```

Extract `ohara` onto your `PATH` and run it:

```bash
ohara
```

Ohara stores its database, cache, and uploads under `app-data/` in its working directory and listens on `http://localhost:3000` (the systemd service and Docker image both use `/var/lib/ohara` as their working directory).

### First login

On first startup, Ohara creates a default admin account:

- **Username:** `admin`
- **Password:** `admin`

Change this password right away after signing in.

## Stream CBZs from your devices

Instead of uploading your entire library to your server, connect whichever machine holds your CBZ folders. Your files stay where they are and stream on demand whenever it is online.

### Windows companion

1. On the Windows machine holding your manga, open your Ohara site and go to **Settings → Connected devices → Download Ohara Companion** (`/downloads/ohara-companion.exe`).
2. Double-click `ohara-companion.exe`. The server URL is pre-filled automatically—click **Pair via browser** and approve the one-time pairing code in Ohara.
3. Click **Add folder** to share one or more local CBZ directories, and optionally toggle **Start with Windows**.

Closing the window keeps the companion running quietly in the system tray. Device tokens are encrypted with Windows DPAPI, folders rescan automatically, and the app checks your server for updates on its own.

Need a streamed chapter or folder stored permanently on the server? Click the **Upload to server** button on any locally streamed card, folder, or reader page to transfer it straight from your PC through Ohara's resumable upload pipeline.

### CLI (`ohara sync`)

Open **Settings → Connected devices → Add device manually** on your Ohara site, create a token, and drop it into `.env`:

```dotenv
OHARA_DEVICE_TOKEN=your-per-device-token
```

Start syncing:

```bash
ohara sync --server https://<your-ohara-host> --folder "/path/to/manga"
```

- Pass `--folder` more than once to share multiple directories.
- Ohara rescans every 30 seconds and pushes changes automatically.
- Add `--lan` to turn on direct local-network access alongside server sync.
- Behind a reverse proxy? Make sure it forwards WebSocket upgrades (`Upgrade` and `Connection` headers) for `/api/devices/connect`.

### Direct LAN mode (`ohara lan`)

Serve folders directly over your local network—standalone, or synced with your hosted server. Put your credentials in `.env`:

```dotenv
OHARA_LAN_PASSWORD=your-lan-password
OHARA_LAN_TOKEN=your-optional-lan-sync-token
```

Then start the LAN server:

```powershell
ohara lan --listen <device-lan-ip>:8787 --folder 'D:\Manga' --folder 'E:\Comics' --server https://<your-ohara-host>
```

Open `http://<device-lan-ip>:8787` from any other device on the same network and sign in as `reader` with `OHARA_LAN_PASSWORD` (12–72 bytes). Drop `--server` and `OHARA_LAN_TOKEN` if you just want standalone LAN reading.

## Development

### Requirements

- Go `1.26+`
- Node.js `20.19+` or `22.12+`
- npm

### Build from source

```bash
npm --prefix src/frontend install
npm --prefix src/frontend run build:embed
go -C src/backend build -o ../../dist/ohara ./cmd
```

Run the server:

```bash
./dist/ohara
```

To build the native Windows desktop companion (`ohara-companion.exe`):

```powershell
npm --prefix src/frontend run build:companion
go -C src/backend build -tags desktop,production -ldflags '-s -w -H=windowsgui' -o ../../dist/ohara-companion.exe ./cmd/companion
```

<details>
<summary>Deploy from source</summary>

Create a local deploy config (gitignored; see `deploy/deploy.conf.example` for path and service-name overrides):

```bash
cp deploy/deploy.conf.example deploy/deploy.conf
```

Set your target server and password in `deploy/deploy.conf`:

```bash
DEPLOY_SERVER="user@your-vps"
DEPLOY_PASSWORD="your-ssh-and-sudo-password"
```

**Linux / macOS** (requires `sshpass`):

```bash
./deploy/deploy.sh
```

**Windows** (PowerShell, using native Go, Node.js/npm, and OpenSSH `ssh`/`scp`):

```powershell
.\deploy\deploy.ps1
```

Both scripts build the frontend, Linux `amd64` server binary, and Windows `ohara-companion.exe` locally, upload them to the target server (`/opt/ohara` and `/opt/ohara/downloads/ohara-companion.exe`), and register/restart the systemd service. `DEPLOY_PASSWORD` is reused for SSH, SCP, and `sudo`; if it is missing or empty, deployment stops before building without prompting.

On Windows, you can override the target with `.\deploy\deploy.ps1 user@your-vps`, or build locally without connecting via `.\deploy\deploy.ps1 -BuildOnly`.

</details>
