package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"transmission_web_ui/internal/geoip"
	"transmission_web_ui/internal/rpc"
	"transmission_web_ui/internal/system"
	"transmission_web_ui/internal/tunnel"
	"transmission_web_ui/internal/vpn"
)

//go:embed all:web/dist
var embeddedDist embed.FS

func main() {
	listenAddr := flag.String("listen", "192.168.8.1:9092", "HTTP listen address")
	rpcTarget := flag.String("rpc", "http://127.0.0.1:9091", "Transmission RPC target URL")
	mmdbPath := flag.String("mmdb", "/etc/transmission-ui/dbip-country-lite.mmdb", "Path to GeoIP MMDB file")
	settingsPath := flag.String("settings", "/etc/transmission/settings.json", "Path to transmission settings.json")
	restoreScript := flag.String("restore-script", "/usr/libexec/transmission-ui/restore.sh", "Path to restore.sh (used to switch the VPN tunnel)")
	stateDir := flag.String("state-dir", "/etc/transmission-ui", "Directory with tunnel.applied/tunnel.conf")
	flag.Parse()

	geoLookup, err := geoip.New(*mmdbPath)
	if err != nil {
		log.Printf("warning: failed to open GeoIP DB %q: %v (peer countries will show Unknown)", *mmdbPath, err)
		geoLookup, _ = geoip.New("")
	}
	defer geoLookup.Close()

	rpcProxy, err := rpc.NewProxy(*rpcTarget)
	if err != nil {
		log.Fatalf("invalid rpc target %q: %v", *rpcTarget, err)
	}

	vpnService := vpn.NewService(geoLookup, *settingsPath)

	distFS, err := fs.Sub(embeddedDist, "web/dist")
	if err != nil {
		log.Fatalf("embedded dist error: %v", err)
	}
	fileServer := http.FileServer(http.FS(distFS))

	mux := http.NewServeMux()
	mux.Handle("/transmission/rpc", rpcProxy)
	mux.HandleFunc("/api/vpn-status", vpnService.Handler())
	mux.HandleFunc("/api/geoip", geoLookup.Handler())
	tunnels := tunnel.New(geoLookup, *restoreScript, *stateDir)
	mux.HandleFunc("/api/tunnels", tunnels.ListHandler())
	mux.HandleFunc("/api/tunnels/switch", tunnels.SwitchHandler())
	mux.HandleFunc("/api/system", system.Handler(*settingsPath))
	mux.HandleFunc("/api/directories", system.DirectoriesHandler(*settingsPath))
	mux.Handle("/", fileServer)

	srv := &http.Server{
		Addr:              *listenAddr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		_ = srv.Close()
	}()

	log.Printf("transmission-ui listening on http://%s (rpc=%s)", *listenAddr, *rpcTarget)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}
