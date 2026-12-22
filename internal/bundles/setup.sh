# Runs in the person's terminal. bundles.go puts the variables above it and waits for $WORK/exit.
finish() { echo "$1" > "$WORK/exit.new" && mv "$WORK/exit.new" "$WORK/exit"; }
trap 'exit 1' HUP TERM
echo $$ > "$WORK/pid.new" && mv "$WORK/pid.new" "$WORK/pid"

# A long download outlasts sudo's memory, and nobody may be there to type the password again.
while sleep 50 && kill -0 $$; do sudo -n -v; done 2> /dev/null &
awake=$!
trap 'kill "$awake" 2> /dev/null' EXIT

setup() {
  cd "$BUNDLE" || return
  if ! command -v mise > /dev/null; then
    ryoku-pkg-add mise || return
  fi
  # newer versions first, so the bundle's own steps run on those
  mise upgrade --yes && mise bootstrap --yes
}

printf '\n  Setting up %s. You may be asked for your password.\n\n' "$BUNDLE_NAME"
if setup; then
  printf '\n  %s is ready.\n' "$BUNDLE_NAME"
  finish 0
  sleep 2
else
  finish 1
  printf '\n  %s is not finished. The lines above say why.\n  Press Enter to close this window. ' "$BUNDLE_NAME"
  read -r
fi
