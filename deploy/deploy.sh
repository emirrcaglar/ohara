#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
CONFIG_FILE="$SCRIPT_DIR/deploy.conf"
if [[ ! -f "$CONFIG_FILE" && -f "$SCRIPT_DIR/.deploy.conf" ]]; then
	CONFIG_FILE="$SCRIPT_DIR/.deploy.conf"
fi

# Only accept the deployment password from the local config.
DEPLOY_PASSWORD=""
# Normalize Windows line endings before loading the local config.
# shellcheck source=/dev/null
if [[ -f "$CONFIG_FILE" ]]; then
	source <(sed 's/\r$//' "$CONFIG_FILE")
fi

SERVER="${1:-${DEPLOY_SERVER:-}}"
REMOTE_DIR="${DEPLOY_DIR:-/opt/ohara}"
DATA_DIR="${DEPLOY_DATA_DIR:-/var/lib/ohara}"
CONFIG_DIR="${DEPLOY_CONFIG_DIR:-/etc/ohara}"
BINARY_NAME="${DEPLOY_BINARY_NAME:-ohara}"
SERVICE_NAME="${DEPLOY_SERVICE_NAME:-ohara}"
PUBLIC_ORIGIN="${DEPLOY_PUBLIC_ORIGIN:-}"
DEPLOY_PASSWORD="${DEPLOY_PASSWORD:-}"
DEPLOYED_AT="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
INSTALL_SCRIPT_TMP=""
BUNDLED_COMPANION=""
DEPLOY_START_SECONDS=$SECONDS

SERVER="${SERVER//$'\r'/}"
REMOTE_DIR="${REMOTE_DIR//$'\r'/}"
DATA_DIR="${DATA_DIR//$'\r'/}"
CONFIG_DIR="${CONFIG_DIR//$'\r'/}"
BINARY_NAME="${BINARY_NAME//$'\r'/}"
SERVICE_NAME="${SERVICE_NAME//$'\r'/}"
DEPLOY_PASSWORD="${DEPLOY_PASSWORD//$'\r'/}"

cleanup() {
	if [[ -n "$INSTALL_SCRIPT_TMP" && -f "$INSTALL_SCRIPT_TMP" ]]; then
		rm -f "$INSTALL_SCRIPT_TMP"
	fi
	if [[ -n "$BUNDLED_COMPANION" && -f "$BUNDLED_COMPANION" ]]; then
		rm -f "$BUNDLED_COMPANION"
	fi
}
trap cleanup EXIT

format_duration() {
	local total_seconds=$1
	local minutes=$((total_seconds / 60))
	local seconds=$((total_seconds % 60))

	printf '%dm %02ds' "$minutes" "$seconds"
}

if [[ -z "$SERVER" ]]; then
	echo "Error: No deploy target specified."
	echo "Usage: $0 user@host"
	echo "Or set DEPLOY_SERVER in $CONFIG_FILE"
	exit 1
fi

if [[ "$SERVER" == *"://"* ]]; then
	echo "Error: Invalid deploy target '$SERVER'."
	echo "Use user@host (without http:// or https://)."
	exit 1
fi
if [[ -n "$PUBLIC_ORIGIN" && ! "$PUBLIC_ORIGIN" =~ ^https://[A-Za-z0-9.-]+(:[0-9]+)?$ ]]; then
	echo "Error: DEPLOY_PUBLIC_ORIGIN must be an HTTPS origin without a URL path."
	exit 1
fi

cd "$REPO_ROOT"

if [[ -z "$DEPLOY_PASSWORD" ]]; then
	echo "Error: Set DEPLOY_PASSWORD in $CONFIG_FILE. A deployment password is required; interactive prompting is disabled."
	exit 1
fi

for cmd in npm go ssh scp sshpass; do
	if ! command -v "$cmd" >/dev/null 2>&1; then
		echo "Error: '$cmd' is required but not installed."
		[[ "$cmd" == "sshpass" ]] && echo "Install it with: sudo apt install sshpass"
		exit 1
	fi
done

SSH_OPTS=(-o ConnectTimeout=15 -o ServerAliveInterval=15 -o ServerAliveCountMax=3 -o StrictHostKeyChecking=accept-new -o PreferredAuthentications=password,keyboard-interactive -o NumberOfPasswordPrompts=1)
# Keep the password out of process arguments and reuse it for every connection.
run_ssh() {
	SSHPASS="$DEPLOY_PASSWORD" sshpass -e ssh "${SSH_OPTS[@]}" "$@"
}
run_scp() {
	SSHPASS="$DEPLOY_PASSWORD" sshpass -e scp "${SSH_OPTS[@]}" "$@"
}

echo "Building the binary..."
if [[ ! -x "src/frontend/node_modules/.bin/vite" ]]; then
	echo "Installing frontend dependencies..."
	npm --prefix src/frontend install
fi
npm --prefix src/frontend run build:embed
npm --prefix src/frontend run build:companion

mkdir -p dist
cd src/backend
echo "Building Windows Desktop Companion (Wails v2)..."
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags desktop,production -ldflags "-s -w -H=windowsgui" -o ../../dist/ohara-companion.exe ./cmd/companion
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-s -w" -o "../../dist/$BINARY_NAME" ./cmd
cd ../..

echo "Step 1/3: Uploading binaries to temporary storage..."
# We upload to /tmp because the non-root users always have permission there.
run_scp "./dist/$BINARY_NAME" "$SERVER:/tmp/$BINARY_NAME.tmp"
run_scp "./dist/ohara-companion.exe" "$SERVER:/tmp/ohara-companion.exe.tmp"

echo "Step 2/3: Generating and uploading service file..."
SERVICE_FILE_TMP="/tmp/$SERVICE_NAME.service"
SERVICE_USER="$(run_ssh "$SERVER" "whoami")"

# Generate the service file using printf to avoid shell expansion issues in heredoc
{
	echo "[Unit]"
	echo "Description=Ohara Backend Service"
	echo "After=network.target"
	echo ""
	echo "[Service]"
	echo "Type=simple"
	echo "User=$SERVICE_USER"
	echo "WorkingDirectory=$DATA_DIR"
	echo "ExecStart=$REMOTE_DIR/$BINARY_NAME"
	echo "Environment=\"OHARA_DEPLOYED_AT=$DEPLOYED_AT\""
	echo "Restart=always"
	echo "RestartSec=3"
	echo ""
	echo "[Install]"
	echo "WantedBy=multi-user.target"
} > "$SERVICE_FILE_TMP"

run_scp "$SERVICE_FILE_TMP" "$SERVER:/tmp/$SERVICE_NAME.service.tmp"
rm "$SERVICE_FILE_TMP"

echo "Step 3/3: Running remote installation..."
REMOTE_DIR_Q=$(printf '%q' "$REMOTE_DIR")
DATA_DIR_Q=$(printf '%q' "$DATA_DIR")
CONFIG_DIR_Q=$(printf '%q' "$CONFIG_DIR")
SERVICE_USER_Q=$(printf '%q' "$SERVICE_USER")
SERVICE_REMOTE_TMP_Q=$(printf '%q' "/tmp/$SERVICE_NAME.service.tmp")
SERVICE_REMOTE_PATH_Q=$(printf '%q' "/etc/systemd/system/$SERVICE_NAME.service")
SERVICE_NAME_Q=$(printf '%q' "$SERVICE_NAME")
BINARY_REMOTE_TMP_Q=$(printf '%q' "/tmp/$BINARY_NAME.tmp")
BINARY_REMOTE_PATH_Q=$(printf '%q' "$REMOTE_DIR/$BINARY_NAME")
REMOTE_INSTALL_TMP="/tmp/$SERVICE_NAME.install.sh"
INSTALL_SCRIPT_TMP="$(mktemp "${TMPDIR:-/tmp}/ohara-install.XXXXXX")"

cat <<EOF > "$INSTALL_SCRIPT_TMP"
#!/usr/bin/env bash
set -euo pipefail
trap 'rm -f "$REMOTE_INSTALL_TMP"' EXIT
echo "Finalizing deployment as root..."
mkdir -p $REMOTE_DIR_Q $REMOTE_DIR_Q/downloads
mkdir -p $DATA_DIR_Q $CONFIG_DIR_Q
mv $SERVICE_REMOTE_TMP_Q $SERVICE_REMOTE_PATH_Q
systemctl daemon-reload
systemctl enable $SERVICE_NAME_Q
systemctl stop $SERVICE_NAME_Q || true
mv $BINARY_REMOTE_TMP_Q $BINARY_REMOTE_PATH_Q
mv /tmp/ohara-companion.exe.tmp $REMOTE_DIR_Q/downloads/ohara-companion.exe
chmod +x $BINARY_REMOTE_PATH_Q
chmod 644 $REMOTE_DIR_Q/downloads/ohara-companion.exe
chown -R $SERVICE_USER_Q:$SERVICE_USER_Q $REMOTE_DIR_Q $DATA_DIR_Q $CONFIG_DIR_Q
systemctl reset-failed $SERVICE_NAME_Q || true
systemctl start $SERVICE_NAME_Q
if ! systemctl is-active --quiet $SERVICE_NAME_Q; then
	echo "Error: $SERVICE_NAME_Q did not stay running."
	systemctl status --no-pager $SERVICE_NAME_Q || true
	journalctl -u $SERVICE_NAME_Q --no-pager -n 50 || true
	exit 1
fi
EOF

chmod 700 "$INSTALL_SCRIPT_TMP"
run_scp "$INSTALL_SCRIPT_TMP" "$SERVER:$REMOTE_INSTALL_TMP"
rm -f "$INSTALL_SCRIPT_TMP"
INSTALL_SCRIPT_TMP=""

printf '%s\n' "$DEPLOY_PASSWORD" | run_ssh -T "$SERVER" "sudo -S -p '' bash '$REMOTE_INSTALL_TMP'"

elapsed_seconds=$((SECONDS - DEPLOY_START_SECONDS))
echo "Deployment complete in $(format_duration "$elapsed_seconds")! Your service is now fully managed by systemd."
