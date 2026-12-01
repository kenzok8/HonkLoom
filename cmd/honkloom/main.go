package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"honkloom"
	"honkloom/internal/api"
	"honkloom/internal/daemon"
)

func main() {
	listen := flag.String("listen", "0.0.0.0:2027", "HTTP listen address (default :2027)")
	dataDir := flag.String("data", "/etc/honkloom", "Persistent state directory")
	configPath := flag.String("config", "/etc/honk/config.dae", "Target honk config.dae path")
	coreBin := flag.String("core", "/usr/bin/honk-core", "Path to honk-core binary")
	assetDir := flag.String("assets", "/usr/share/v2ray", "Geo asset directory for honk-core")
	mock := flag.Bool("mock", false, "Run in local preview mock mode")
	showVer := flag.Bool("version", false, "Print version and exit")
	flag.Parse()

	if *showVer {
		fmt.Printf("honkloom %s\n", daemon.PanelVersion)
		os.Exit(0)
	}

	port := 2027
	if _, p, err := net.SplitHostPort(*listen); err == nil {
		if n, err := strconv.Atoi(p); err == nil && n > 0 {
			port = n
		}
	}

	mgr := daemon.NewManager(*coreBin, *configPath, *mock)
	mgr.SetAssetDir(*assetDir)
	statePath := filepath.Join(*dataDir, "state.json")
	srv, err := api.NewServer(statePath, *coreBin, port, *mock, mgr, honkloom.WebFS)
	if err != nil {
		log.Fatalf("HonkLoom failed to initialize: %v", err)
	}

	httpSrv := &http.Server{
		Addr:              *listen,
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("HonkLoom %s listening on http://%s (mock=%t)", daemon.PanelVersion, *listen, *mock)
	if err := httpSrv.ListenAndServe(); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
