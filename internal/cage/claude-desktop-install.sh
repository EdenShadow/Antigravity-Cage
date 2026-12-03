#!/usr/bin/env bash
set -euo pipefail
mkdir -p "$HOME/.config/claude-cage"
exec 9>"$HOME/.config/claude-cage/desktop-install.lock"
flock -n 9 || { echo '另一个桌面安装正在进行。' >&2; exit 1; }
if systemctl is-active --quiet cage-claude-desktop.service; then
  echo '请先保存工作并关闭 Antigravity Desktop，再更新或修复安装。' >&2
  exit 1
fi
case "$(dpkg --print-architecture)" in
  arm64) platform=linux-arm; digest=2c322f0a77dbd0591cdaaa28b1be4ca49e56b137bb3410f43e9c510e5600d83f ;;
  amd64) platform=linux-x64; digest=6fe418f08e760c0b7f2975df9daef6eb6cbc47c65161251349e0ce255c608fb6 ;;
  *) echo '不支持此桌面架构。' >&2; exit 1 ;;
esac
cage_desktop_apt update
cage_desktop_apt install -y --no-install-recommends ca-certificates curl dbus-x11 xauth x11-utils x11-xserver-utils tigervnc-standalone-server tigervnc-tools openbox gnome-keyring gcr bubblewrap socat openssh-client libglib2.0-bin ibus ibus-gtk3 gir1.2-ibus-1.0 gir1.2-gtk-3.0 python3-gi python3-pil python3-xlib xsettingsd firefox-esr xdg-utils desktop-file-utils libgtk-3-0t64 libnss3 libxss1 libgbm1 libasound2t64 libatk-bridge2.0-0t64 libdrm2 libxkbcommon0 libxshmfence1 libgl1-mesa-dri fonts-noto-cjk
release=/opt/google/antigravity-2.36.0
if ! test -x "$release/antigravity"; then
  temp=$(mktemp -d)
  stage=
  trap 'rm -rf -- "$temp"; if [[ -n "$stage" ]]; then sudo rm -rf -- "$stage"; fi' EXIT
  echo '正在下载 Google Antigravity Desktop 2.36.0…'
  cage_curl_download "$temp/app.tar.gz" --proto '=https' --proto-redir '=https' -fSL --retry 3 --connect-timeout 25 "https://storage.googleapis.com/antigravity-public/antigravity-hub/2.36.0-5596661662220288/$platform/Antigravity.tar.gz" -o "$temp/app.tar.gz"
  echo "$digest  $temp/app.tar.gz" | sha256sum --check -
  sudo install -d -m 0755 /opt/google
  stage=$(sudo mktemp -d /opt/google/.antigravity.XXXXXX)
  sudo tar --no-same-owner --strip-components=1 -xzf "$temp/app.tar.gz" -C "$stage"
  sudo test -x "$stage/antigravity"
  sudo chmod 0755 "$stage"
  sudo chmod 4755 "$stage/chrome-sandbox"
  sudo mv -T "$stage" "$release"
fi
sudo ln -sfnT "$release" /opt/google/antigravity
printf 'Google Antigravity Desktop 2.36.0 已安装。\n'
