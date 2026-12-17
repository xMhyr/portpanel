// Command portpanel is a lightweight web panel for managing port forwards.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"syscall"
	"time"

	"portpanel/internal/api"
	"portpanel/internal/auth"
	"portpanel/internal/config"
	"portpanel/internal/core"
	"portpanel/internal/db"
	"portpanel/internal/events"
	"portpanel/internal/forwarder"
	"portpanel/internal/forwarder/nft"
	"portpanel/internal/hostcompat"
	"portpanel/internal/stats"
	"portpanel/internal/sysinfo"
	"portpanel/internal/webui"
)

// version is set at build time: -ldflags "-X main.version=v1.0.0"
var version = "dev"

const usage = `PortPanel %s — web panel for port forwarding

Usage: portpanel [-data DIR] <command> [flags]

Commands:
  run                         start the panel (default)
  init  [-port N] [-path P] [-user U] [-pass X]
                              first-time setup; missing values are randomised
  info                        show panel address and admin username
  admin [-user U] [-pass X]   change admin credentials (no flags = new random password)
  set   [-port N] [-path P] [-listen IP] [-cert F -key F] [-no-tls]
                              change panel settings (restart the service afterwards)
  teardown                    remove all forwarding rules from the kernel
  version                     print version

Data directory: -data flag, $PORTPANEL_DATA, or /etc/portpanel
`

func main() {
	dataDir := os.Getenv("PORTPANEL_DATA")
	if dataDir == "" {
		dataDir = "/etc/portpanel"
	}
	gf := flag.NewFlagSet("portpanel", flag.ExitOnError)
	gf.StringVar(&dataDir, "data", dataDir, "data directory")
	gf.Usage = func() { fmt.Fprintf(os.Stderr, usage, version) }
	_ = gf.Parse(os.Args[1:])
	args := gf.Args()
	cmd := "run"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	dbPath := filepath.Join(dataDir, "portpanel.db")

	var err error
	switch cmd {
	case "run":
		err = run(dataDir, dbPath)
	case "init":
		err = cmdInit(dbPath, args)
	case "info":
		err = cmdInfo(dbPath)
	case "admin":
		err = cmdAdmin(dbPath, args)
	case "set":
		err = cmdSet(dbPath, args)
	case "teardown":
		err = nft.New().Teardown(context.Background())
	case "version", "-v", "--version":
		fmt.Println(version)
	case "help", "-h", "--help":
		gf.Usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		gf.Usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(dataDir, dbPath string) error {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	// Keep memory small on tiny VPSes; the panel needs only a few MB.
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(64 << 20)
	}

	d, err := db.Open(dbPath)
	if err != nil {
		return err
	}
	defer d.Close()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if d.Get(ctx, auth.KeyHash, "") == "" {
		return errors.New("panel is not initialised; run: portpanel init")
	}
	panel := config.Load(ctx, d)
	// applied by the engine on start (hostcompat.Ensure) and on every repair
	hostcompat.SetConntrackPolicy(config.LoadConntrack(ctx, d))
	a, err := auth.New(ctx, d)
	if err != nil {
		return err
	}
	files, err := webui.Load()
	if err != nil {
		return err
	}

	bus := &events.Bus{}
	bus.Subscribe(func(e events.Event) {
		log.Info("event", "type", e.Type, "forward", e.ForwardID, "msg", e.Message)
	})
	mgr := forwarder.NewManager(nft.New())
	defer mgr.Close()
	hub := stats.NewHub()
	sampler := sysinfo.NewSampler()
	col := stats.New(d, mgr, sampler, hub, log)
	svc := core.New(d, mgr, col, bus, log, dataDir, panel.Port)
	if err := svc.Start(ctx); err != nil {
		return err
	}

	colCtx, colCancel := context.WithCancel(context.Background())
	defer colCancel()
	colDone := make(chan struct{})
	go func() { col.Run(colCtx); close(colDone) }()

	restart := make(chan struct{}, 1)
	srv := &api.Server{
		Version: version, DB: d, Core: svc, Auth: a, Hub: hub, Files: files,
		Panel: panel, Static: sysinfo.ReadStatic(), Log: log,
		Restart: func() { restart <- struct{}{} },
	}
	hs := &http.Server{
		Addr:              panel.Addr(),
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelDebug),
	}
	ln, err := net.Listen("tcp", hs.Addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", hs.Addr, err)
	}
	log.Info("panel started", "version", version, "addr", hs.Addr, "path", panel.BasePath, "tls", panel.TLS())

	srvErr := make(chan error, 1)
	go func() {
		if panel.TLS() {
			srvErr <- hs.ServeTLS(ln, panel.TLSCert, panel.TLSKey)
		} else {
			srvErr <- hs.Serve(ln)
		}
	}()

	exitCode := 0
	select {
	case <-ctx.Done():
	case <-restart:
		log.Info("restarting to apply panel settings")
		exitCode = 3 // systemd (Restart=always) starts us again
	case err := <-srvErr:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Error("http server", "err", err)
			exitCode = 1
		}
	}
	shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = hs.Shutdown(shCtx)
	colCancel()
	<-colDone // final traffic flush
	// Forwarding rules stay in the kernel on purpose: traffic keeps flowing
	// while the panel restarts or is upgraded.
	if exitCode != 0 {
		d.Close()
		os.Exit(exitCode)
	}
	return nil
}

func openDB(dbPath string) (*db.DB, context.Context, error) {
	d, err := db.Open(dbPath)
	return d, context.Background(), err
}

func freePort() int {
	for i := 0; i < 50; i++ {
		p := 10000 + int(randUint()%50000)
		if ln, err := net.Listen("tcp", ":"+strconv.Itoa(p)); err == nil {
			ln.Close()
			return p
		}
	}
	return config.DefaultPort
}

func randUint() uint32 {
	var n uint32
	for _, c := range auth.RandomHex(4) {
		n = n*16 + uint32(hexVal(c))
	}
	return n
}

func hexVal(c rune) int {
	if c >= 'a' {
		return int(c-'a') + 10
	}
	return int(c - '0')
}

func cmdInit(dbPath string, args []string) error {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	port := fs.Int("port", 0, "panel port (random if 0)")
	path := fs.String("path", "", "secret base path (random if empty)")
	user := fs.String("user", "", "admin username (random if empty)")
	pass := fs.String("pass", "", "admin password (random if empty)")
	_ = fs.Parse(args)

	d, ctx, err := openDB(dbPath)
	if err != nil {
		return err
	}
	defer d.Close()
	if d.Get(ctx, auth.KeyHash, "") != "" {
		fmt.Println("already initialised; current settings kept")
		return printInfo(ctx, d, "")
	}
	p := config.Panel{Port: *port, BasePath: *path}
	if p.Port == 0 {
		p.Port = freePort()
	}
	if p.BasePath == "" {
		p.BasePath = auth.RandomString(12)
	}
	if err := p.Validate(); err != nil {
		return err
	}
	if *user == "" {
		*user = "admin" + auth.RandomString(4)
	}
	if *pass == "" {
		*pass = auth.RandomString(16)
	}
	if err := config.Save(ctx, d, p); err != nil {
		return err
	}
	if err := auth.SetCredentials(ctx, d, *user, *pass); err != nil {
		return err
	}
	return printInfo(ctx, d, *pass)
}

func cmdInfo(dbPath string) error {
	d, ctx, err := openDB(dbPath)
	if err != nil {
		return err
	}
	defer d.Close()
	return printInfo(ctx, d, "")
}

func printInfo(ctx context.Context, d *db.DB, pass string) error {
	p := config.Load(ctx, d)
	scheme := "http"
	if p.TLS() {
		scheme = "https"
	}
	host := p.Listen
	if host == "" {
		host = outboundIP()
	}
	if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
		host = "[" + host + "]"
	}
	fmt.Printf("URL:      %s://%s:%d%s\n", scheme, host, p.Port, p.BasePath)
	fmt.Printf("Username: %s\n", d.Get(ctx, auth.KeyUser, ""))
	if pass != "" {
		fmt.Printf("Password: %s\n", pass)
	}
	return nil
}

// outboundIP guesses the server's address (no packet is sent).
func outboundIP() string {
	c, err := net.Dial("udp", "1.1.1.1:53")
	if err != nil {
		return "SERVER_IP"
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).IP.String()
}

func cmdAdmin(dbPath string, args []string) error {
	fs := flag.NewFlagSet("admin", flag.ExitOnError)
	user := fs.String("user", "", "new username (unchanged if empty)")
	pass := fs.String("pass", "", "new password (random if empty)")
	_ = fs.Parse(args)
	d, ctx, err := openDB(dbPath)
	if err != nil {
		return err
	}
	defer d.Close()
	// only a new username given: keep the password; nothing given: new random password
	if *pass == "" && *user == "" {
		*pass = auth.RandomString(16)
	}
	if *user != "" && (len(*user) < 3 || len(*user) > 32) {
		return errors.New("username must be 3-32 characters")
	}
	if err := auth.SetCredentials(ctx, d, *user, *pass); err != nil {
		return err
	}
	fmt.Println("credentials updated (restart the service to log out old sessions)")
	return printInfo(ctx, d, *pass)
}

func cmdSet(dbPath string, args []string) error {
	fs := flag.NewFlagSet("set", flag.ExitOnError)
	port := fs.Int("port", 0, "panel port")
	path := fs.String("path", "\x00", "base path ('/' for none)")
	listen := fs.String("listen", "\x00", "listen IP ('' for all)")
	cert := fs.String("cert", "", "TLS certificate file")
	key := fs.String("key", "", "TLS key file")
	noTLS := fs.Bool("no-tls", false, "disable HTTPS")
	_ = fs.Parse(args)
	d, ctx, err := openDB(dbPath)
	if err != nil {
		return err
	}
	defer d.Close()
	p := config.Load(ctx, d)
	if *port != 0 {
		p.Port = *port
	}
	if *path != "\x00" {
		p.BasePath = *path
	}
	if *listen != "\x00" {
		p.Listen = *listen
	}
	if *cert != "" || *key != "" {
		p.TLSCert, p.TLSKey = *cert, *key
	}
	if *noTLS {
		p.TLSCert, p.TLSKey = "", ""
	}
	if err := p.Validate(); err != nil {
		return err
	}
	if err := config.Save(ctx, d, p); err != nil {
		return err
	}
	fmt.Println("saved; restart the service to apply")
	return printInfo(ctx, d, "")
}
