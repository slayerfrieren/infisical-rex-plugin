package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	tea "charm.land/bubbletea/v2"
)

// Keep the CLI in the foreground with the original PID for Rex's process
// inspection. Never interpolate user input into a shell command.
func runCLI(args ...string) error {
	exe, err := exec.LookPath("infisical")
	if err != nil {
		return errors.New("Infisical CLI missing. Check your login PATH.")
	}
	fmt.Print(status("clear"))
	return syscall.Exec(exe, append([]string{"infisical"}, args...), os.Environ())
}

type prompts struct{ reader *bufio.Reader }

func startPrompts() prompts {
	fmt.Print(status("blocked:kind=question"))
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	go func() { <-interrupts; fmt.Println(status("idle") + "\nCancelled."); os.Exit(0) }()
	return prompts{bufio.NewReader(os.Stdin)}
}
func (p prompts) read(label, def string) (string, error) {
	fmt.Print("  " + label + "  ")
	v, err := p.reader.ReadString('\n')
	if err != nil {
		return "", errors.New("Cancelled.")
	}
	v = strings.TrimSuffix(v, "\n")
	if printable(v) != v {
		return "", errors.New("Invalid input.")
	}
	if v == "" {
		v = def
	}
	return v, nil
}
func pickAccount(ctx context.Context, flags []string) (*request, error) {
	m := newModel(quick, liveBackend(ctx), false)
	m.pickOnly = true
	for _, v := range flags {
		if x, ok := strings.CutPrefix(v, "--profile="); ok {
			m.profile = x
		}
		if x, ok := strings.CutPrefix(v, "--org="); ok {
			m.org = x
		}
		if v == "--proxy" {
			m.mode = "Proxy"
		}
	}
	_, err := tea.NewProgram(m).Run()
	fmt.Print(status("clear"))
	return m.picked, err
}
func access(ctx context.Context, path, duration string, flags []string) error {
	if _, err := exec.LookPath("infisical"); err != nil {
		return errors.New("Infisical CLI missing. Install it on this Rex host.")
	}
	if path == "" {
		choice, err := pickAccount(ctx, flags)
		if err != nil || choice == nil {
			return err
		}
		path = choice.Path
		if choice.Profile != "" {
			hasProfile := false
			for _, v := range flags {
				hasProfile = hasProfile || strings.HasPrefix(v, "--profile=")
			}
			if !hasProfile {
				flags = append(flags, "--profile="+choice.Profile)
			}
		}
	}
	if strings.HasPrefix(path, "-") || strings.Trim(path, " /") == "" || printable(path) != path {
		return errors.New("Expected a PAM account path.")
	}
	fmt.Printf("\n  Infisical PAM\n\n  Account   %s\n", path)
	var helper string
	var options []string
	reviewed := false
	for _, flag := range flags {
		key, val, _ := strings.Cut(flag, "=")
		if printable(flag) != flag {
			return errors.New("Invalid PAM option.")
		}
		switch key {
		case "--helper":
			helper = val
			continue
		case "--reviewed":
			reviewed = true
			continue
		case "--reason":
		case "--proxy":
			fmt.Println("  Mode      Local proxy or credential helper")
		case "--profile", "--org", "--port", "--target":
			fmt.Printf("  %-9s %s\n", key[2:], val)
		default:
			return errors.New("Unsupported PAM option.")
		}
		options = append(options, flag)
	}
	var prompt prompts
	if !reviewed || duration == "" {
		prompt = startPrompts()
	}
	if duration == "" {
		var err error
		duration, err = prompt.read("Duration (30m, 2h) [1h]", "1h")
		if err != nil {
			return err
		}
	} else {
		fmt.Println("  Duration ", duration)
	}
	if !reviewed {
		fmt.Println("\n  Enter submits the request. Ctrl+C cancels.")
		reason, err := prompt.read("Audit reason (optional)", "")
		if err != nil {
			return err
		}
		if reason != "" {
			options = append(options, "--reason="+reason)
		}
	}
	signal.Reset(os.Interrupt)
	fmt.Print(status("clear"))
	args := append([]string{"pam", "access", path, "--duration=" + duration}, options...)
	if helper != "" {
		return workspace(helper, path, args)
	}
	return runCLI(args...)
}

func environmentShell() error {
	fmt.Println("\n  Infisical · Environment shell")
	prompt := startPrompts()
	var dir string
	for {
		input, err := prompt.read("Linked project directory (blank cancels)", "")
		if err != nil || input == "" {
			return err
		}
		if strings.HasPrefix(input, "~/") {
			input = filepath.Join(os.Getenv("HOME"), input[2:])
		}
		abs, err := filepath.Abs(input)
		if err != nil {
			continue
		}
		for _, f := range []string{".infisical.yaml", ".infisical.json"} {
			if fi, e := os.Stat(filepath.Join(abs, f)); e == nil && fi.Mode().IsRegular() {
				dir = abs
				break
			}
		}
		if dir != "" {
			break
		}
		fmt.Println("  Choose a directory with .infisical.yaml or .infisical.json.")
	}
	env, err := prompt.read("Environment [dev]", "dev")
	if err != nil {
		return err
	}
	folder, err := prompt.read("Secret folder [/]", "/")
	if err != nil {
		return err
	}
	fmt.Printf("\n  Project   %s\n  Scope     %s  %s\n  Bash and its children will receive the selected secrets. Only continue for a trusted project.\n", dir, env, folder)
	answer, err := prompt.read("Type open to continue", "")
	if err != nil || answer != "open" {
		fmt.Print(status("idle"))
		return err
	}
	if os.Chdir(dir) != nil {
		return errors.New("Cannot open project.")
	}
	os.Setenv("PWD", dir)
	return runCLI("run", "--project-config-dir="+dir, "--env="+env, "--path="+folder, "--", "/bin/bash", "--noprofile", "--norc", "-i")
}
