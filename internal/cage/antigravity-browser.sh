#!/bin/bash
# Source inside a Cage Desktop session. Keep OAuth and callback in that desktop's HOME and D-Bus session.
export BROWSER=/usr/bin/firefox-esr
export XDG_CONFIG_HOME="$HOME/.config" XDG_DATA_HOME="$HOME/.local/share" XDG_CACHE_HOME="$HOME/.cache"
mkdir -p "$XDG_CONFIG_HOME" "$XDG_DATA_HOME/applications" "$XDG_CACHE_HOME"
cat > "$XDG_DATA_HOME/applications/com.google.antigravity.desktop" <<'ENTRY'
[Desktop Entry]
Type=Application
Name=Antigravity Desktop
Exec=/usr/local/bin/cage-open %u
MimeType=x-scheme-handler/antigravity;
ENTRY
update-desktop-database "$XDG_DATA_HOME/applications"
xdg-mime default firefox-esr.desktop x-scheme-handler/http x-scheme-handler/https text/html
xdg-mime default com.google.antigravity.desktop x-scheme-handler/antigravity
dbus-update-activation-environment HOME BROWSER XDG_CONFIG_HOME XDG_DATA_HOME XDG_CACHE_HOME DISPLAY XAUTHORITY XDG_RUNTIME_DIR
