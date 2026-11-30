//go:build !windows

package webui

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/kehsiaocuba-ux/imon/internal/cli"
	"github.com/kehsiaocuba-ux/imon/internal/monitor"
	"github.com/kehsiaocuba-ux/imon/internal/service"
	"github.com/kehsiaocuba-ux/imon/internal/version"
)

const usage = `imon %s - Internet and website availability monitor

Usage:
  imon            open the imon window (starts imon in the background first if needed)
  imon serve      run imon in the foreground (what the automatic start runs)
  imon stop       stop imon (monitoring stops)
  imon status     tell whether imon runs and the address of its window
  imon <command>  the command line: check, watch, report, export, forget, speed
                  (imon help-cli lists them)
  imon guide      the complete guide: running and administering imon, with examples

Options: --data FOLDER (default %s), --no-browser (print the address instead
of opening the window).
`

// Ports tried for the window, in order. On a Chromebook, Chrome reaches
// these ports of the Linux environment as "localhost" without any setting
// (ChromeOS forwards common development ports by default); others need
// Settings > About ChromeOS > Developers > Linux > Port forwarding.
var defaultPorts = []int{8008, 8080, 8000, 3000, 5000, 4200, 8888, 9005, 8085}

// runtimeInfo is written to web.json while imon runs (readable by this user only).
type runtimeInfo struct {
	PID     int    `json:"pid"`
	Port    int    `json:"port"`
	Key     string `json:"key"`
	Started string `json:"started"`
}

// Main runs the imon command on Linux, Chromebooks and macOS.
func Main(args []string) int {
	var kept []string
	for _, a := range args {
		if !strings.HasPrefix(a, "-psn_") { // older macOS versions add it when opening an app
			kept = append(kept, a)
		}
	}
	args = kept
	if len(args) > 0 {
		switch args[0] {
		case "check", "watch", "report", "export", "forget", "speed", "guide", "version", "--version", "-version":
			return cli.Main(args)
		case "help-cli":
			return cli.Main([]string{"help"})
		}
	}
	cmd := "open"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		cmd, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet("imon", flag.ContinueOnError)
	dataDir := fs.String("data", monitor.DefaultDataDir(), "data folder")
	noBrowser := fs.Bool("no-browser", false, "print the address of the window instead of opening it")
	background := fs.Bool("background", false, "start without opening the window (the start at login uses it)")
	fs.Usage = func() { fmt.Fprintf(os.Stderr, usage, version.Version, monitor.DefaultDataDir()) }
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	switch cmd {
	case "open":
		return open(*dataDir, *noBrowser, *background)
	case "serve":
		return serve(*dataDir)
	case "stop":
		return stop(*dataDir)
	case "status":
		return status(*dataDir)
	case "help":
		fs.Usage()
		return 0
	}
	fmt.Fprintf(os.Stderr, "imon: unknown command %q\n\n", cmd)
	fs.Usage()
	return 2
}

// IsChromeOS reports whether imon runs in a Chromebook's Linux environment.
func IsChromeOS() bool {
	for _, p := range []string{"/dev/.cros_milestone", "/opt/google/cros-containers"} {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

func infoPath(dataDir string) string { return filepath.Join(dataDir, "web.json") }

func readInfo(dataDir string) (runtimeInfo, bool) {
	var info runtimeInfo
	b, err := os.ReadFile(infoPath(dataDir))
	if err != nil || json.Unmarshal(b, &info) != nil || info.Port == 0 {
		return info, false
	}
	return info, true
}

// running checks that an imon answers on the port of info.
func running(info runtimeInfo) bool {
	c := http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/api/ping", info.Port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	var p struct{ App string }
	return json.NewDecoder(resp.Body).Decode(&p) == nil && p.App == "imon"
}

func windowURL(info runtimeInfo) string {
	return fmt.Sprintf("http://localhost:%d/?key=%s", info.Port, info.Key)
}

// openBrowser opens u in the web browser (Chrome on a Chromebook).
func openBrowser(u string) bool {
	var candidates [][]string
	for _, b := range strings.Split(os.Getenv("BROWSER"), ":") {
		if b != "" {
			candidates = append(candidates, []string{b})
		}
	}
	candidates = append(candidates, []string{"garcon-url-handler"}, []string{"xdg-open"}, []string{"sensible-browser"},
		[]string{"x-www-browser"}, []string{"gio", "open"}, []string{"open"})
	for _, c := range candidates {
		path, err := exec.LookPath(c[0])
		if err != nil {
			continue
		}
		cmd := exec.Command(path, append(c[1:], u)...)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if cmd.Start() == nil {
			go cmd.Wait() //nolint:errcheck
			return true
		}
	}
	return false
}

func stop(dataDir string) int {
	info, ok := readInfo(dataDir)
	if !ok || !running(info) {
		fmt.Println("imon is not running.")
		return 0
	}
	req, _ := http.NewRequest(http.MethodPost, fmt.Sprintf("http://127.0.0.1:%d/api/quit", info.Port), strings.NewReader("{}"))
	req.Host = "localhost"
	req.Header.Set("X-Imon", "1")
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: cookieName, Value: info.Key})
	c := http.Client{Timeout: 5 * time.Second}
	if resp, err := c.Do(req); err == nil {
		resp.Body.Close()
	} else if p, err := os.FindProcess(info.PID); err == nil {
		p.Signal(syscall.SIGTERM) //nolint:errcheck
	}
	for i := 0; i < 50 && running(info); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	fmt.Println("imon is stopped.")
	return 0
}

func status(dataDir string) int {
	info, ok := readInfo(dataDir)
	if !ok || !running(info) {
		fmt.Println("imon is not running. Start it with: imon")
		return 3
	}
	fmt.Printf("imon runs (process %d) since %s.\nWindow: %s\n", info.PID, info.Started, windowURL(info))
	return 0
}

// --- serve ------------------------------------------------------------------------------

// lockInstance makes sure only one imon uses dataDir.
func lockInstance(dataDir string) (*os.File, bool, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, false, err
	}
	f, err := os.OpenFile(filepath.Join(dataDir, "imon.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, false, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, false, nil // another imon has it
	}
	return f, true, nil
}

// accessKey returns the key of the window, kept between runs so an
// installed app window and bookmarks keep working.
func accessKey(dataDir string) string {
	path := filepath.Join(dataDir, "web-key")
	if b, err := os.ReadFile(path); err == nil && len(strings.TrimSpace(string(b))) >= 32 {
		return strings.TrimSpace(string(b))
	}
	key := NewKey()
	os.WriteFile(path, []byte(key+"\n"), 0o600) //nolint:errcheck // a new key next time otherwise
	return key
}

// listen opens the window's port on this computer: the preferred one, then
// the defaults, then any free port.
func listen(preferred int) ([]net.Listener, int, error) {
	ports := append([]int{}, defaultPorts...)
	if preferred > 0 {
		ports = append([]int{preferred}, ports...)
	}
	ports = append(ports, 0)
	for _, p := range ports {
		ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(p)))
		if err != nil {
			continue
		}
		port := ln.Addr().(*net.TCPAddr).Port
		lns := []net.Listener{ln}
		if ln6, err := net.Listen("tcp", net.JoinHostPort("::1", strconv.Itoa(port))); err == nil {
			lns = append(lns, ln6) // "localhost" may mean the IPv6 address
		}
		return lns, port, nil
	}
	return nil, 0, errors.New("no free port for the imon window")
}

// containerAddresses are the addresses of a Chromebook's Linux environment
// (reachable as penguin.linux.test from Chrome, and from nowhere else).
func containerAddresses() []string {
	var out []string
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.To4() == nil || n.IP.IsLoopback() {
			continue
		}
		if n.IP.IsPrivate() || isCGNAT(a) {
			out = append(out, n.IP.String())
		}
	}
	return out
}

// isCGNAT: ChromeOS gives its Linux environment an address in 100.64.0.0/10.
func isCGNAT(a net.Addr) bool {
	n, ok := a.(*net.IPNet)
	if !ok || n.IP.To4() == nil {
		return false
	}
	ip := n.IP.To4()
	return ip[0] == 100 && ip[1]&0xc0 == 64
}

// instance is a running imon: its history, monitoring and window server.
type instance struct {
	dataDir string
	core    *service.Core
	srv     *Server
	http    *http.Server
	lock    *os.File
	info    runtimeInfo
}

// startServer starts imon for dataDir: one instance per data folder
// (running is true when another one has it), the window server, then the
// history and the monitoring in the background.
func startServer(dataDir string, logToStderr bool) (in *instance, running bool, err error) {
	lock, ok, err := lockInstance(dataDir)
	if err != nil {
		return nil, false, err
	}
	if !ok {
		return nil, true, nil
	}
	monitor.PeriodLocation = time.Local
	core := service.New(dataDir) // one processor core and a lower priority by default
	settings := core.Settings()
	lns, port, err := listen(settings.WebPort)
	if err != nil {
		lock.Close()
		return nil, false, err
	}
	if port != settings.WebPort { // keep the same address next time (an installed app window uses it)
		if err := core.UpdateSettings(func(s *monitor.Settings) { s.WebPort = port }); err != nil {
			fmt.Fprintln(os.Stderr, "imon: saving settings:", err)
		}
	}
	srv := New(core, accessKey(dataDir))
	srv.Port = port
	srv.ChromeOS = IsChromeOS()
	if _, err := autostart(nil); err == nil {
		srv.Autostart = autostart
	}
	srv.OnAlert = desktopNotify
	if srv.ChromeOS {
		for _, ip := range containerAddresses() {
			if ln, err := net.Listen("tcp", net.JoinHostPort(ip, strconv.Itoa(port))); err == nil {
				lns = append(lns, ln)
				srv.AllowHost(ip)
			}
		}
		firstRunOnChromeOS(dataDir)
	}
	httpServer := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second}
	for _, ln := range lns {
		go httpServer.Serve(ln) //nolint:errcheck // ends with Shutdown
	}
	info := runtimeInfo{PID: os.Getpid(), Port: port, Key: srv.Key(), Started: time.Now().Format("2006-01-02 15:04:05")}
	b, _ := json.MarshalIndent(info, "", "  ")
	if err := os.WriteFile(infoPath(dataDir), b, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "imon:", err)
	}
	go func() {
		err := core.Open(logToStderr)
		if err == nil {
			if err = core.StartMonitor(); err == nil {
				go core.ScheduleLoop()
			}
		}
		srv.Loaded(err)
	}()
	return &instance{dataDir: dataDir, core: core, srv: srv, http: httpServer, lock: lock, info: info}, false, nil
}

// stop ends monitoring and the window server; reason (a monitor.Stop...
// constant) is why, recorded for the time imon does not run.
func (in *instance) stop(reason string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	in.http.Shutdown(ctx) //nolint:errcheck
	if in.core.Store != nil {
		in.core.Shutdown(reason)
	}
	os.Remove(infoPath(in.dataDir))
	in.lock.Close()
}

// stopReason tells why a signal stops imon: SIGTERM comes from the system
// (shutdown, restart, or the session ending), SIGHUP from signing out (the
// terminal or session closed), SIGINT from the user (Ctrl+C).
func stopReason(sig os.Signal) string {
	switch sig {
	case syscall.SIGTERM:
		return monitor.StopSystem
	case syscall.SIGHUP:
		return monitor.StopSignOut
	}
	return monitor.StopClosed
}

// serve runs imon in the foreground until it is stopped (Ctrl+C, the
// window's "Stop imon", imon stop, or the system).
func serve(dataDir string) int {
	in, running, err := startServer(dataDir, true)
	if err != nil {
		fmt.Fprintln(os.Stderr, "imon:", err)
		return 1
	}
	if running {
		fmt.Println("imon is already running (imon status shows its address).")
		return 0
	}
	fmt.Printf("imon %s runs. Window: %s\n", version.Version, windowURL(in.info))
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	reason := monitor.StopClosed
	select {
	case sig := <-signals:
		reason = stopReason(sig)
	case <-in.srv.Quit:
	}
	in.stop(reason)
	fmt.Println("imon stopped.")
	return 0
}

// waitWindow waits until the imon of dataDir answers and returns its address.
func waitWindow(dataDir string) (runtimeInfo, error) {
	deadline := time.Now().Add(20 * time.Second)
	for {
		if info, ok := readInfo(dataDir); ok && running(info) {
			return info, nil
		}
		if time.Now().After(deadline) {
			return runtimeInfo{}, fmt.Errorf("imon did not start; see %s", filepath.Join(dataDir, "imon.log"))
		}
		time.Sleep(200 * time.Millisecond)
	}
}
