// Kaptan — tek binary, sıfır bağımlılıklı Linux sunucu yönetim paneli.
//
// Çalıştırma:
//
//	kaptan                 # 0.0.0.0:9443 üzerinde başlar
//	kaptan -addr :8080     # farklı port
//	kaptan -data /var/lib/kaptan
//
// İlk açılışta bir admin kullanıcısı oluşturulur ve parola konsola yazdırılır.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/mwlih28/gitth/internal/api"
	"github.com/mwlih28/gitth/internal/auth"
	"github.com/mwlih28/gitth/internal/config"
	"github.com/mwlih28/gitth/internal/sysinfo"
	"github.com/mwlih28/gitth/internal/web"
)

// version, derleme sırasında -ldflags ile atanabilir.
var version = "0.1.0"

func main() {
	addr := flag.String("addr", ":9443", "dinlenecek adres (host:port)")
	dataDir := flag.String("data", defaultDataDir(), "yapılandırma ve durum dizini")
	user := flag.String("user", "admin", "ilk kurulumda oluşturulacak yönetici adı")
	showVersion := flag.Bool("version", false, "sürümü yazdır ve çık")
	flag.Parse()

	if *showVersion {
		fmt.Printf("kaptan %s\n", version)
		return
	}

	cfg, firstRun, err := config.Load(*dataDir)
	if err != nil {
		log.Fatalf("yapılandırma yüklenemedi: %v", err)
	}
	if firstRun {
		if err := bootstrap(cfg, *user); err != nil {
			log.Fatalf("ilk kurulum başarısız: %v", err)
		}
	}

	collector := sysinfo.NewCollector(2 * time.Second)
	go collector.Run()

	apiServer := api.NewServer(version, cfg, collector)

	mux := http.NewServeMux()
	mux.Handle("/api/", apiServer.Routes())
	mux.Handle("/", web.Handler())

	srv := &http.Server{
		Addr:              *addr,
		Handler:           logRequests(mux),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		host := sysinfo.ReadHost()
		log.Printf("⚓ Kaptan %s hazır — http://%s%s (host: %s)",
			version, displayHost(*addr), "", host.Hostname)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("sunucu hatası: %v", err)
		}
	}()

	// Zarif kapanış
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Println("kapanıyor…")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("kapanış hatası: %v", err)
	}
}

// bootstrap, ilk açılışta yönetici hesabını oluşturur ve parolayı gösterir.
func bootstrap(cfg *config.Manager, user string) error {
	pw, err := config.GeneratePassword(16)
	if err != nil {
		return err
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	if err := cfg.Set(config.Config{Username: user, PasswordHash: hash}); err != nil {
		return err
	}
	line := strings.Repeat("─", 52)
	fmt.Printf("\n%s\n  ⚓  KAPTAN İLK KURULUM\n%s\n", line, line)
	fmt.Printf("  Kullanıcı adı : %s\n", user)
	fmt.Printf("  Parola        : %s\n", pw)
	fmt.Printf("%s\n  Bu parola yalnızca bir kez gösterilir — kaydedin.\n%s\n\n", line, line)
	return nil
}

func defaultDataDir() string {
	if dir := os.Getenv("KAPTAN_DATA"); dir != "" {
		return dir
	}
	if os.Geteuid() == 0 {
		return "/var/lib/kaptan"
	}
	if home, err := os.UserHomeDir(); err == nil {
		return home + "/.kaptan"
	}
	return "./kaptan-data"
}

func displayHost(addr string) string {
	if strings.HasPrefix(addr, ":") {
		return "localhost" + addr
	}
	return addr
}

// logRequests, basit erişim günlüğü middleware'idir.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(sw, r)
		// Metrik akışı uzun ömürlüdür; onu her istekte loglamak gürültü olur.
		if !strings.HasSuffix(r.URL.Path, "/stream") {
			log.Printf("%s %s %d %s", r.Method, r.URL.Path, sw.status, time.Since(start).Round(time.Millisecond))
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// Flush, SSE akışının çalışması için http.Flusher'ı ileri taşır.
func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
