#!/usr/bin/env bash
# ⚓ Kaptan kurulum betiği
#
# Kullanım:
#   curl -fsSL https://raw.githubusercontent.com/mwlih28/gitth/main/install.sh | sudo bash
# veya depo içinden:
#   sudo ./install.sh
#
# Yaptıkları:
#   1. Binary'yi kaynaktan derler (Go varsa) veya mevcut ./kaptan'ı kullanır
#   2. /usr/local/bin/kaptan konumuna kurar
#   3. systemd servisi oluşturur ve başlatır
#   4. İlk kurulum parolasını ekrana yazdırır
#
# Ortam değişkenleriyle özelleştir:
#   KAPTAN_ADDR=:9443           dinlenecek adres
#   KAPTAN_USER=admin           yönetici adı
#   KAPTAN_DATA=/var/lib/kaptan veri dizini
#   KAPTAN_REPO=https://github.com/mwlih28/gitth
#   KAPTAN_REF=main             derlenecek dal/etiket

set -euo pipefail

# ---- ayarlar ----
BIN_PATH="/usr/local/bin/kaptan"
SERVICE_PATH="/etc/systemd/system/kaptan.service"
KAPTAN_ADDR="${KAPTAN_ADDR:-:9443}"
KAPTAN_USER="${KAPTAN_USER:-admin}"
KAPTAN_DATA="${KAPTAN_DATA:-/var/lib/kaptan}"
KAPTAN_REPO="${KAPTAN_REPO:-https://github.com/mwlih28/gitth}"
KAPTAN_REF="${KAPTAN_REF:-main}"
# Hazır binary'lerin sunulduğu ham (raw) taban adres.
KAPTAN_RAW="${KAPTAN_RAW:-https://raw.githubusercontent.com/mwlih28/gitth/main}"

# ---- renkli çıktı ----
c_blue=$'\033[34m'; c_green=$'\033[32m'; c_yellow=$'\033[33m'; c_red=$'\033[31m'; c_dim=$'\033[2m'; c_off=$'\033[0m'
say()  { printf '%s⚓ %s%s\n' "$c_blue" "$1" "$c_off"; }
ok()   { printf '%s✓ %s%s\n' "$c_green" "$1" "$c_off"; }
warn() { printf '%s! %s%s\n' "$c_yellow" "$1" "$c_off"; }
die()  { printf '%s✗ %s%s\n' "$c_red" "$1" "$c_off" >&2; exit 1; }

# download_binary <arch> <hedef>: hazır binary'yi raw adresten indirir.
# Başarılıysa 0, indirme aracı yoksa/başarısızsa sıfırdan farklı döner.
download_binary() {
  local arch="$1" out="$2" url="$KAPTAN_RAW/dist/kaptan-linux-$1"
  say "Hazır binary indiriliyor: $url"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$url" -o "$out" 2>/dev/null || return 1
  elif command -v wget >/dev/null 2>&1; then
    wget -qO "$out" "$url" || return 1
  else
    return 1
  fi
  # Boş/HTML (404) dosyaları ele: en az 1 MB ve ELF başlığı beklenir.
  [ -s "$out" ] || return 1
  if command -v head >/dev/null 2>&1 && head -c 4 "$out" | grep -q $'\x7fELF'; then
    chmod +x "$out"; return 0
  fi
  # ELF doğrulaması yapılamadıysa boyuta bak (indirilen sayfa küçük olur).
  local sz; sz=$(wc -c < "$out" 2>/dev/null || echo 0)
  if [ "$sz" -gt 1000000 ]; then chmod +x "$out"; return 0; fi
  return 1
}

# ---- kaldırma ----
if [ "${1:-}" = "--uninstall" ] || [ "${1:-}" = "uninstall" ]; then
  [ "$(id -u)" -eq 0 ] || die "Kaldırma root ister. 'sudo' ile çalıştırın."
  say "Kaptan kaldırılıyor…"
  systemctl stop kaptan 2>/dev/null || true
  systemctl disable kaptan 2>/dev/null || true
  rm -f "$SERVICE_PATH"; systemctl daemon-reload 2>/dev/null || true
  rm -f "$BIN_PATH"
  ok "Binary ve servis kaldırıldı."
  warn "Veri dizini korundu: $KAPTAN_DATA (silmek için: sudo rm -rf $KAPTAN_DATA)"
  exit 0
fi

# ---- ön kontroller ----
[ "$(id -u)" -eq 0 ] || die "Bu betik root ister. 'sudo' ile çalıştırın."
[ "$(uname -s)" = "Linux" ] || die "Kaptan yalnızca Linux üzerinde çalışır."
command -v systemctl >/dev/null 2>&1 || die "systemd bulunamadı (systemctl yok)."

say "Kaptan kurulumu başlıyor…"

# ---- binary'yi elde et ----
# Öncelik sırası: depo kökündeki hazır ./kaptan  →  kaynaktan derle
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
SRC=""

# Hedef mimariyi Go adlandırmasına çevir (dist/kaptan-linux-<arch>).
case "$(uname -m)" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *) ARCH="" ;;
esac

if [ -x "$SCRIPT_DIR/kaptan" ]; then
  SRC="$SCRIPT_DIR/kaptan"
  ok "Hazır binary bulundu: $SRC"
elif [ -f "$SCRIPT_DIR/go.mod" ] && command -v go >/dev/null 2>&1; then
  say "Kaynaktan derleniyor (yerel depo)…"
  ( cd "$SCRIPT_DIR" && go build -trimpath -ldflags "-s -w" -o /tmp/kaptan.build ./cmd/kaptan )
  SRC="/tmp/kaptan.build"
  ok "Derleme tamam."
elif [ -n "$ARCH" ] && download_binary "$ARCH" /tmp/kaptan.build; then
  # curl | bash senaryosu: Go gerekmeden hazır binary indirilir.
  SRC="/tmp/kaptan.build"
  ok "Hazır binary indirildi (linux-$ARCH)."
elif command -v go >/dev/null 2>&1; then
  say "Hazır binary alınamadı; kaynaktan derleniyor ($KAPTAN_REF)…"
  command -v git >/dev/null 2>&1 || die "git gerekli ama bulunamadı."
  TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
  git clone --depth 1 --branch "$KAPTAN_REF" "$KAPTAN_REPO" "$TMP/src" >/dev/null 2>&1 \
    || die "Depo klonlanamadı: $KAPTAN_REPO ($KAPTAN_REF)"
  ( cd "$TMP/src" && go build -trimpath -ldflags "-s -w" -o /tmp/kaptan.build ./cmd/kaptan )
  SRC="/tmp/kaptan.build"
  ok "Derleme tamam."
else
  die "Hazır binary indirilemedi ve Go yok. Go kurun (https://go.dev/dl) ya da derlenmiş 'kaptan' dosyasını betiğin yanına koyun."
fi

# ---- kur ----
say "Binary kuruluyor → $BIN_PATH"
install -m 0755 "$SRC" "$BIN_PATH"
ok "Kuruldu: $("$BIN_PATH" -version)"

mkdir -p "$KAPTAN_DATA"
chmod 700 "$KAPTAN_DATA"

# İlk çalıştırma mı? config.json yoksa parola üretilecek.
FIRST_RUN=1
[ -f "$KAPTAN_DATA/config.json" ] && FIRST_RUN=0

# ---- systemd servisi ----
say "systemd servisi yazılıyor → $SERVICE_PATH"
cat > "$SERVICE_PATH" <<EOF
[Unit]
Description=Kaptan sunucu yonetim paneli
Documentation=$KAPTAN_REPO
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
# Panel sistem yonetimi yaptigindan root gerektirir (docker, systemctl, /proc).
ExecStart=$BIN_PATH -addr $KAPTAN_ADDR -data $KAPTAN_DATA -user $KAPTAN_USER
Restart=on-failure
RestartSec=3
# Guvenlik siniri: veri dizini disinda yazmaya calisirsa kisitlanmaz cunku
# dosya yoneticisi tum diske erisir; ancak temel sertlestirmeler acik.
NoNewPrivileges=false
ProtectHome=false

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable kaptan >/dev/null 2>&1
ok "Servis etkinleştirildi (açılışta otomatik başlar)."

say "Servis başlatılıyor…"
systemctl restart kaptan

# Başlamasını bekle
for i in 1 2 3 4 5 6 7 8 9 10; do
  systemctl is-active --quiet kaptan && break
  sleep 0.5
done

if ! systemctl is-active --quiet kaptan; then
  warn "Servis başlamadı. Günlükler:"
  journalctl -u kaptan -n 20 --no-pager || true
  die "Kurulum tamamlanamadı."
fi

# ---- erişim bilgisi ----
IP="$(hostname -I 2>/dev/null | awk '{print $1}')"; [ -n "$IP" ] || IP="SUNUCU-IP"
PORT="${KAPTAN_ADDR#*:}"; [ -n "$PORT" ] || PORT="9443"

printf '\n%s────────────────────────────────────────────────────%s\n' "$c_dim" "$c_off"
ok "Kaptan çalışıyor! 🎉"
printf '   Adres : %shttp://%s:%s%s\n' "$c_blue" "$IP" "$PORT" "$c_off"
printf '   Kullanıcı adı : %s\n' "$KAPTAN_USER"

if [ "$FIRST_RUN" -eq 1 ]; then
  # Bootstrap parolası journald'a yazıldı; oradan çekelim.
  PW="$(journalctl -u kaptan --no-pager 2>/dev/null | grep -m1 'Parola' | sed 's/.*Parola *: *//' | tr -d ' \r' || true)"
  if [ -n "$PW" ]; then
    printf '   Parola        : %s%s%s\n' "$c_green" "$PW" "$c_off"
    printf '   %s(bu parola yalnızca ilk kurulumda gösterilir — kaydedin)%s\n' "$c_dim" "$c_off"
  else
    printf '   Parola        : %ssudo journalctl -u kaptan | grep Parola%s ile görün\n' "$c_yellow" "$c_off"
  fi
else
  printf '   Parola        : %s(mevcut kurulum korundu)%s\n' "$c_dim" "$c_off"
fi

printf '%s────────────────────────────────────────────────────%s\n\n' "$c_dim" "$c_off"
printf '%sYönetim:%s\n' "$c_dim" "$c_off"
printf '  systemctl status kaptan      # durum\n'
printf '  systemctl restart kaptan     # yeniden başlat\n'
printf '  journalctl -u kaptan -f      # canlı günlük\n'
printf '  sudo %s --uninstall          # kaldır\n\n' "$0"
