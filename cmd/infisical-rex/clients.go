package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func localListener(report string, pid int) string {
	var names, pids []string
	for _, line := range strings.Split(report, "\n") {
		if strings.HasPrefix(line, "p") {
			pids = append(pids, line[1:])
		}
		if strings.HasPrefix(line, "n") {
			names = append(names, line[1:])
		}
	}
	if len(pids) != 1 || pids[0] != strconv.Itoa(pid) || len(names) != 1 {
		return ""
	}
	host, port, err := net.SplitHostPort(names[0])
	n, e := strconv.ParseUint(port, 10, 16)
	if err != nil || e != nil || n == 0 || host != "127.0.0.1" && host != "::1" {
		return ""
	}
	return names[0]
}
func waitProxy(ctx context.Context, session, block string) (string, int, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	legacy := false
	for {
		var proc process
		if err := describe(ctx, session, block, "process", &proc); err != nil {
			return "", 0, err
		}
		if proc.finished() {
			return "", 0, errors.New("PAM stopped before the client could start.")
		}
		if pid := proc.proxyPID(); pid > 0 {
			var ports portReport
			if !legacy {
				if err := describe(ctx, session, block, "ports", &ports); err != nil {
					if runtime.GOOS != "darwin" {
						return "", 0, err
					}
					legacy = true
				}
			}
			addr := ports.endpoint(pid)
			if legacy {
				probe, stop := context.WithTimeout(ctx, 3*time.Second)
				b, err := exec.CommandContext(probe, "/usr/sbin/lsof", "-nP", "-a", "-p", strconv.Itoa(pid), "-iTCP", "-sTCP:LISTEN", "-Fn").Output()
				stop()
				if err == nil {
					addr = localListener(string(b), pid)
				}
			}
			if addr != "" {
				var verify process
				if describe(ctx, session, block, "process", &verify) != nil || verify.proxyPID() != pid {
					return "", 0, errors.New("The PAM process changed.")
				}
				return addr, pid, nil
			}
		}
		select {
		case <-ctx.Done():
			return "", 0, errors.New("Cancelled or timed out. Check the proxy pane.")
		case <-time.After(750 * time.Millisecond):
		}
	}
}

func clientArgs(client, address string) []string {
	host, port, _ := net.SplitHostPort(address)
	switch client {
	case "psql":
		return []string{"-X", "-w", "-h", host, "-p", port, "-d", "postgres"}
	case "mysql":
		return []string{"--no-defaults", "--protocol=TCP", "--skip-password", "-h", host, "-P", port}
	case "mongosh":
		return []string{"--norc", "mongodb://" + address + "/?directConnection=true"}
	case "redis-cli":
		return []string{"-h", host, "-p", port}
	}
	return nil
}
func rdpFile(root, addr string, since time.Time) string {
	paths, _ := filepath.Glob(filepath.Join(root, "infisical-rdp-*.rdp"))
	found := ""
	for _, p := range paths {
		fi, e := os.Lstat(p)
		if e != nil || !fi.Mode().IsRegular() || fi.Size() > 4096 || fi.ModTime().Before(since) || fi.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
			continue
		}
		data, e := os.ReadFile(p)
		if e != nil {
			continue
		}
		lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n"), "\n")
		if len(lines) != 3 || lines[0] != "full address:s:"+addr || !strings.HasPrefix(lines[1], "username:s:") || printable(lines[1]) != lines[1] || lines[2] != "authentication level:i:0" {
			continue
		}
		if found != "" {
			return ""
		}
		found = p
	}
	return found
}
func runRDP(ctx context.Context, session, block, addr string, pid int, since time.Time) error {
	for range 12 {
		p := rdpFile(filepath.Join(os.Getenv("HOME"), ".infisical", "rdp"), addr, since)
		if p != "" {
			var proc process
			if describe(ctx, session, block, "process", &proc) == nil && proc.proxyPID() == pid && exec.CommandContext(ctx, "/usr/bin/open", p).Run() == nil {
				fmt.Println("RDP opened. Stop the proxy in Sessions when finished.")
				return nil
			}
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	return errors.New("Could not open RDP. Check the proxy pane.")
}
func clientEnv(database bool) []string {
	keep := []string{"PATH", "TERM", "LANG", "COLORTERM"}
	var env []string
	if database {
		keep = append(keep, "HOME", "TMPDIR")
		env = append(env, "PGPASSFILE=/dev/null")
	}
	for _, v := range os.Environ() {
		k, _, _ := strings.Cut(v, "=")
		if slices.Contains(keep, k) || database && strings.HasPrefix(k, "LC_") {
			env = append(env, v)
		}
	}
	return env
}
func terminal(cmd *exec.Cmd) *exec.Cmd {
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd
}

func databaseClient(ctx context.Context, client string) error {
	since := time.Now().Add(-5 * time.Second)
	if client != "RDP" && clientArgs(client, "") == nil {
		return errors.New("Unsupported client.")
	}
	if !slices.Contains(installedTools(), client) {
		return fmt.Errorf("Install %s on this Rex host or choose Proxy + Shell.", client)
	}
	fmt.Printf("Waiting for PAM in the left pane. Ctrl+C stops waiting for %s.\n", client)
	session, err := sessionID(ctx)
	if err != nil {
		return err
	}
	layout, err := readLayout(ctx, session)
	if err != nil {
		return err
	}
	block, err := proxyPeer(layout, os.Getenv("REX_BLOCK"))
	if err != nil {
		return err
	}
	addr, pid, err := waitProxy(ctx, session, block)
	if err != nil {
		return err
	}
	if client == "RDP" {
		return runRDP(ctx, session, block, addr, pid, since)
	}
	ctx, cancel := signal.NotifyContext(ctx, syscall.SIGHUP, syscall.SIGTERM)
	defer cancel()
	// Ctrl+C belongs to the interactive client. Closing its pane ends the pair.
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	cmd := terminal(exec.CommandContext(ctx, client, clientArgs(client, addr)...))
	cmd.Env = clientEnv(true)
	if client == "mysql" {
		cmd.Env = append(cmd.Env, "MYSQL_TEST_LOGIN_FILE=/dev/null", "MYSQL_HISTFILE=/dev/null")
	}
	err = cmd.Run()
	if stopProxy(context.Background(), session, block, pid) != nil {
		return errors.New("Check Sessions to confirm the paired proxy stopped.")
	}
	return err
}

type workspaceConfig struct {
	file, ready string
	env         []string
}

func scopedConfig(tool, path, dir string) (workspaceConfig, error) {
	c := workspaceConfig{env: append(clientEnv(false), "HOME="+dir, "HISTFILE=/dev/null", "PS1=[PAM "+tool+"] $ ")}
	switch tool {
	case "aws":
		if !regexp.MustCompile(`^[\w. /@+-]+$`).MatchString(path) {
			return c, errors.New("Use Connect for this AWS profile name.")
		}
		c.ready = filepath.Join(dir, "credentials")
		c.file = "AWS_SHARED_CREDENTIALS_FILE=" + c.ready
		c.env = append(c.env, "AWS_PROFILE=infisical-pam/"+strings.TrimLeft(path, "/"), "AWS_EC2_METADATA_DISABLED=true")
	case "gcloud":
		c.file = "CLOUDSDK_CONFIG=" + filepath.Join(dir, "gcloud")
		c.ready = filepath.Join(dir, "gcloud", "configurations", "config_default")
	case "kubectl", "k9s":
		c.ready = filepath.Join(dir, "kubeconfig")
		c.file = "KUBECONFIG=" + c.ready
	default:
		return c, errors.New("Unsupported workspace.")
	}
	c.env = append(c.env, c.file)
	return c, nil
}

func startChild(cmd *exec.Cmd) (<-chan error, error) {
	if err := terminal(cmd).Start(); err != nil {
		return nil, errors.New("Could not start workspace process.")
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait(); close(done) }()
	return done, nil
}
func endChild(cmd *exec.Cmd, done <-chan error) {
	if cmd.Process.Signal(syscall.SIGTERM) != nil {
		return
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		<-done
	}
}
func workspace(tool, path string, args []string) error {
	dir, err := os.MkdirTemp("", "rex-pam-")
	if err != nil {
		return errors.New("Cannot create private workspace.")
	}
	defer os.RemoveAll(dir)
	c, err := scopedConfig(tool, path, dir)
	if err != nil {
		return err
	}
	if _, err := exec.LookPath(tool); err != nil {
		return errors.New("Client unavailable. Install it or choose Connect.")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGHUP, syscall.SIGTERM)
	defer cancel()
	// The foreground process group receives Ctrl+C. Let the interactive
	// client handle it without killing the supervisor and skipping cleanup.
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	helper := exec.Command("infisical", args...)
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "CLOUDSDK_") {
			helper.Env = append(helper.Env, v)
		}
	}
	helper.Env = append(helper.Env, c.file, "TMPDIR="+dir)
	done, err := startChild(helper)
	if err != nil {
		return err
	}
	defer endChild(helper, done)
	deadline := time.NewTimer(10 * time.Minute)
	defer deadline.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-deadline.C:
			return errors.New("Timed out waiting for PAM configuration.")
		case err := <-done:
			return err
		case <-time.After(250 * time.Millisecond):
			fi, e := os.Lstat(c.ready)
			if e != nil || !fi.Mode().IsRegular() || fi.Size() == 0 {
				continue
			}
			if tool == "gcloud" {
				data, _ := os.ReadFile(c.ready)
				if !strings.Contains(string(data), "custom_ca_certs_file") {
					continue
				}
			}
		}
		break
	}
	fmt.Printf("Scoped %s workspace · exit ends the local helper.\n", tool)
	client := exec.Command("/bin/bash", "--noprofile", "--norc", "-i")
	if tool == "k9s" {
		client = exec.Command("k9s")
	}
	client.Dir, client.Env = dir, c.env
	exited, err := startChild(client)
	if err != nil {
		return err
	}
	defer endChild(client, exited)
	select {
	case <-ctx.Done():
		return nil
	case err := <-done:
		return err
	case err := <-exited:
		return err
	}
}
