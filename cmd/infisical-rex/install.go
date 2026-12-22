package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	assets "github.com/slayerfrieren/infisical-rex-plugin"
)

const managedLua = `local pam = dofile(os.getenv("HOME") .. "/.local/share/infisical-rex/current/infisical.lua")`
const oldLua = `local pam = dofile(os.getenv("HOME") .. "/infisical-rex-plugin/infisical.lua")`
const bindings = `
pam.shortcuts("cmd+alt+k")
rex.bind("cmd+shift+k", "infisical_pam_popup")
`

func configPlan(current string) (string, error) {
	if strings.Count(current, "infisical.lua") == 1 {
		for _, line := range strings.Split(current, "\n") {
			switch strings.TrimSpace(line) {
			case managedLua:
				return current, nil
			case oldLua:
				return strings.Replace(current, oldLua, managedLua, 1), nil
			}
		}
	}
	for _, marker := range []string{"infisical.lua", "infisical_pam", "cmd+alt+k", "cmd+shift+k", "local pam"} {
		if strings.Contains(strings.ToLower(current), marker) {
			return "", errors.New("Custom Rex config or key conflict. Add the import and choose bindings manually.")
		}
	}
	return current + "\n" + managedLua + bindings, nil
}

func configure(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file := filepath.Join(dir, "init.lua")
	data, err := os.ReadFile(file)
	exists := err == nil
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if fi, e := os.Lstat(file); e == nil && !fi.Mode().IsRegular() {
		return errors.New("Edit the Rex configuration symlink target manually.")
	}
	next, err := configPlan(string(data))
	if err != nil {
		return err
	}
	candidate, err := os.CreateTemp(dir, ".rex-install-*.lua")
	if err != nil {
		return err
	}
	defer os.Remove(candidate.Name())
	if _, err = candidate.WriteString(next); err != nil {
		candidate.Close()
		return err
	}
	if err = candidate.Close(); err != nil {
		return err
	}
	if exec.Command("rex", "config", "check", candidate.Name()).Run() != nil {
		return errors.New("Rex config check failed. Your init.lua was left unchanged.")
	}
	if next == string(data) {
		return nil
	}
	if exists {
		backup, e := os.CreateTemp(dir, "init.lua.before-infisical-*")
		if e != nil {
			return e
		}
		if _, e = backup.Write(data); e != nil {
			backup.Close()
			return e
		}
		if e = backup.Close(); e != nil {
			return e
		}
		fmt.Println("Backup", backup.Name())
	}
	if now, e := os.ReadFile(file); (exists && (e != nil || !bytes.Equal(now, data))) || (!exists && !os.IsNotExist(e)) {
		return errors.New("Config changed during installation. Check init.lua before retrying.")
	}
	return os.Rename(candidate.Name(), file)
}

// Stage the binary and Lua files together. A single symlink swap activates
// the complete build. Existing processes keep their original executable.
func install(edit bool) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	base := filepath.Join(home, ".local/share/infisical-rex")
	if err = os.MkdirAll(base, 0700); err != nil {
		return err
	}
	current := filepath.Join(base, "current")
	old, err := os.Readlink(current)
	if err != nil && !os.IsNotExist(err) {
		return errors.New("Expected a managed current symlink. No changes made.")
	}
	stage, err := os.MkdirTemp(base, ".install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err = os.Mkdir(filepath.Join(stage, "bin"), 0700); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(stage, "bin/infisical-rex"), data, 0700); err != nil {
		return err
	}
	err = fs.WalkDir(assets.Files, ".", func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		dst := filepath.Join(stage, p)
		if d.IsDir() {
			return os.MkdirAll(dst, 0700)
		}
		b, e := assets.Files.ReadFile(p)
		if e != nil {
			return e
		}
		return os.WriteFile(dst, b, 0600)
	})
	if err != nil {
		return err
	}
	name := "build-" + digest(string(data))[:20]
	dir := filepath.Join(base, name)
	if _, err = os.Lstat(dir); os.IsNotExist(err) {
		if err = os.Rename(stage, dir); err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else {
		// Don't reuse an incomplete or locally edited build.
		err = filepath.WalkDir(stage, func(p string, d fs.DirEntry, e error) error {
			if e != nil || d.IsDir() {
				return e
			}
			rel, _ := filepath.Rel(stage, p)
			actual, e := os.ReadFile(filepath.Join(dir, rel))
			if e != nil {
				return e
			}
			expected, e := os.ReadFile(p)
			if e != nil || !bytes.Equal(actual, expected) {
				return errors.New("Existing installation has local changes. Move it aside first.")
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	swap := func(target string) error {
		tmp, e := os.MkdirTemp(base, ".link-")
		if e != nil {
			return e
		}
		defer os.RemoveAll(tmp)
		link := filepath.Join(tmp, "current")
		if e = os.Symlink(target, link); e != nil {
			return e
		}
		return os.Rename(link, current)
	}
	if err = swap(name); err != nil {
		return err
	}
	if edit {
		cfg := os.Getenv("XDG_CONFIG_HOME")
		if cfg == "" {
			cfg = filepath.Join(home, ".config")
		}
		if os.Getenv("REX_CONFIG") != "" {
			err = errors.New("Custom REX_CONFIG detected. Use --install and add the import manually.")
		} else {
			err = configure(filepath.Join(cfg, "rex"))
		}
		if err != nil {
			if old != "" {
				return errors.Join(err, swap(old))
			}
			return errors.Join(err, os.Remove(current))
		}
	} else {
		fmt.Print(managedLua + bindings)
	}
	fmt.Println("Installed", version, "at", dir)
	if old != "" && old != name {
		fmt.Println("Previous build", old)
	}
	fmt.Println("Run rex config check && rex config reload")
	return nil
}
