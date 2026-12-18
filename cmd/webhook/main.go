// Command webhook receives GitHub webhook deliveries on a loopback listener and nudges the
// watcher, which keeps polling as its safety net (docs/remote.md). It verifies the delivery's
// X-Hub-Signature-256 with the secret in ~/.config/dots/webhook.env and starts at most one
// bin/tick run awf-gh pass per 30 seconds.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	root := flag.String("root", projectRoot(), "repository root holding bin/tick")
	addr := flag.String("addr", envOr("DOTS_WEBHOOK_ADDR", "127.0.0.1:8097"), "loopback address the webhook listener binds")
	envFile := flag.String("env", envOr("DOTS_WEBHOOK_ENV", defaultEnvFile()), "file holding DOTS_WEBHOOK_SECRET, the GitHub webhook secret")
	flag.Parse()
	if err := checkAddr(*addr); err != nil {
		log.Fatal(err)
	}
	env, err := readEnvFile(*envFile)
	if err != nil {
		log.Fatalf("webhook settings: %v", err)
	}
	secret := env["DOTS_WEBHOOK_SECRET"]
	if secret == "" {
		log.Fatalf("webhook settings: %s has no DOTS_WEBHOOK_SECRET", *envFile)
	}
	w := newWebhookReceiver([]byte(secret), webhookDebounce, func() { go nudge(*root) })
	srv := &http.Server{
		Addr:              *addr,
		Handler:           w.handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       webhookReadTimeout,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("dots webhook receiver on http://%s", *addr)
	log.Fatal(srv.ListenAndServe())
}

// nudge runs one watcher pass through the tick task. bin/tick takes the task lock, so a pass
// already running is left to finish instead of overlapping on the seen file.
func nudge(root string) {
	cmd := exec.Command(filepath.Join(root, "bin", "tick"), "run", "awf-gh")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		log.Printf("webhook: watcher pass: %v: %s", err, strings.TrimSpace(string(out)))
	}
}

// projectRoot finds the repository root: bin/webhook sits one level below it.
func projectRoot() string {
	exe, err := os.Executable()
	if err == nil {
		dir := filepath.Dir(exe)
		if filepath.Base(dir) == "bin" {
			return filepath.Dir(dir)
		}
	}
	cwd, _ := os.Getwd()
	return cwd
}

func defaultEnvFile() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "dots", "webhook.env")
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// checkAddr refuses an address that is not a loopback IP literal with a port.
func checkAddr(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return fmt.Errorf("-addr %q: want an IP address and a port, for example 127.0.0.1:8097", addr)
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("-addr %q: the webhook listener binds a loopback IP address only", addr)
	}
	return nil
}

// readEnvFile parses KEY=VALUE lines: comments and blanks are skipped, values are not expanded.
func readEnvFile(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			out[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return out, sc.Err()
}

func writeJSONStatus(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
