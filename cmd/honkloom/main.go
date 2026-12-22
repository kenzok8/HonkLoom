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
	"honkloom/internal/prober"
)

func main() {
	if os.Args[0] == prober.HelperName {
		if err := prober.RunHelper(os.Stdout); err != nil {
			os.Exit(1)
		}
		return
	}

	listen := flag.String("listen", "0.0.0.0:2027", "HTTP listen address (default :2027)")
	dataDir := flag.String("data", "/etc/honkloom", "Persistent state directory")
	engine := flag.String("engine", "auto", "Proxy core engine: auto, honk, or dae")
	configPath := flag.String("config", "/etc/honk/config.dae", "Target honk config.dae path")
	coreBin := flag.String("core", "/usr/bin/honk-core", "Path to honk-core binary")
	daeConfigPath := flag.String("dae-config", "/etc/dae/config.dae", "Target dae config.dae path")
	daeBin := flag.String("dae-core", "/usr/bin/dae", "Path to dae binary")
	assetDir := flag.String("assets", "/usr/share/v2ray", "Geo asset directory for proxy core")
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
	mgr.SetEnginePaths(*coreBin, *configPath, *daeBin, *daeConfigPath)
	mgr.SetAssetDir(*assetDir)
	mgr.SetStateDir(*dataDir)
	statePath := filepath.Join(*dataDir, "state.json")
	srv, err := api.NewServer(statePath, *coreBin, port, *mock, mgr, honkloom.WebFS)
	if err != nil {
		log.Fatalf("HonkLoom failed to initialize: %v", err)
	}
	if *engine != "" && *engine != "auto" {
		mgr.ConfigureEngine(*engine)
	}

	httpSrv := &http.Server{
		Addr:              *listen,
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Printf("HonkLoom %s listening on http://%s (engine=%s, mock=%t)", daemon.PanelVersion, *listen, mgr.Engine(), *mock)
	if err := httpSrv.ListenAndServe(); err != nil {
		log.Fatalf("server error: %v", err)
	}
}
