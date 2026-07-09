# ⚓ Kaptan

> Sunucunun dümeni sende.

**Kaptan**, cPanel / aaPanel benzeri modern bir Linux sunucu yönetim panelidir —
ama onların şişkinliği ve bağımlılık cehennemi olmadan. Tek bir statik binary
olarak derlenir, arayüzü içine gömülüdür, çalışması için Python, PHP, Node veya
harici bir veritabanı **gerektirmez**.

```
┌────────────────────────────────────────────┐
│  Tek binary · Sıfır bağımlılık · SQLite yok │
│  Go stdlib + gömülü vanilla JS ön yüz       │
└────────────────────────────────────────────┘
```

## Özellikler

| Modül | Ne yapar |
|-------|----------|
| **Panel** | Canlı CPU, bellek, swap, ağ ve disk grafikleri (SSE ile akan, CVD-güvenli renkler) |
| **Süreçler** | `/proc` tabanlı süreç listesi, CPU/bellek sıralaması, süreç sonlandırma |
| **Dosyalar** | Tarayıcıdan gezinme, düzenleme, yeniden adlandırma, silme, yükleme, indirme |
| **Docker** | Konteyner ve imaj listesi; başlat/durdur/yeniden başlat/sil; canlı log |
| **Servisler** | `systemd` birimlerini listele ve yönet (start/stop/restart) |
| **Terminal** | Tarayıcı içinden komut çalıştırma (`sh -c`, 60 sn sınırlı) |
| **Zamanlanmış** | Kullanıcı crontab'ını görsel düzenleme |
| **Ayarlar** | Parola değiştirme (tüm oturumları düşürür), koyu/açık tema |

## Kurulum

### Tek satırla (önerilen)

Kurulum betiği binary'yi derler/kurar, bir **systemd servisi** oluşturur,
başlatır ve ilk kurulum parolasını ekrana yazar:

```bash
curl -fsSL https://raw.githubusercontent.com/mwlih28/gitth/main/install.sh | sudo bash
```

Ya da depoyu klonladıysanız:

```bash
git clone https://github.com/mwlih28/gitth && cd gitth
sudo ./install.sh
```

Betik açılışta otomatik başlayan bir servis kurar. Özelleştirme (ortam değişkeni):

```bash
KAPTAN_ADDR=:8080 KAPTAN_USER=yonetici sudo -E ./install.sh
```

Kaldırmak için:

```bash
sudo ./install.sh --uninstall   # veriyi korur; silmek için: sudo rm -rf /var/lib/kaptan
```

### Elle derleme

```bash
make build        # veya: go build -o kaptan ./cmd/kaptan
./kaptan          # varsayılan :9443, ./kaptan-data
```

İlk açılışta bir `admin` hesabı oluşturulur ve parola **yalnızca bir kez**
konsola (servis kurulumunda `journalctl -u kaptan`) yazdırılır — kaydedin.

### Servis yönetimi

```bash
systemctl status kaptan     # durum
systemctl restart kaptan    # yeniden başlat
journalctl -u kaptan -f     # canlı günlük
```

### Seçenekler

```
kaptan -addr :8080            # farklı port
kaptan -data /var/lib/kaptan  # yapılandırma dizini (kök için varsayılan)
kaptan -user yonetici         # ilk kurulumdaki yönetici adı
kaptan -version               # sürüm
```

Ortam değişkeni: `KAPTAN_DATA` veri dizinini belirler.

## Güvenlik

- Parolalar **PBKDF2-SHA256** (210k iterasyon) ile özetlenir; düz metin saklanmaz.
- Oturumlar `HttpOnly` + `SameSite=Lax` çerezle taşınır, bellek içinde tutulur.
- Durum değiştiren tüm istekler `X-Kaptan` başlığı ister → **CSRF koruması**.
- Giriş denemeleri IP başına hız sınırlıdır (5 dakikada 10 deneme).
- Panel çerçevelemeye kapalıdır (`X-Frame-Options: DENY`).

> ⚠️ Kaptan sunucu üzerinde tam yetkiyle iş görür. Yalnızca güvendiğiniz ağlarda,
> tercihen bir ters proxy arkasında TLS ile yayınlayın.

## Mimari

```
cmd/kaptan/          → giriş noktası, bayraklar, ilk kurulum, zarif kapanış
internal/config/     → config.json yönetimi (atomik yazma)
internal/auth/       → PBKDF2 özet, oturum deposu, hız sınırlayıcı
internal/sysinfo/    → /proc metrik toplayıcı + süreç listesi
internal/api/        → HTTP API, middleware (auth, CSRF), tüm uç noktalar
internal/web/        → gömülü (go:embed) tek dosyalık ön yüz
```

Ön yüz **derleme adımı olmayan** vanilla ES modülleridir (`app.js`, `chart.js`,
`util.js`) ve grafikler bağımlılıksız SVG'dir. Her şey binary'ye gömülür.

## Lisans

MIT
