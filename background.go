package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// service says where the parts of the background service go. systemd, the
// part of Linux that runs services, does the rest: it starts Thaw again
// after a crash or a reboot.
type service struct {
	program string   // our own copy of Thaw
	unit    string   // the file that describes the service to systemd
	secret  string   // the file with the webhook address
	target  string   // when to start it
	user    []string // the extra word that systemd needs for a user's service
}

// findService picks the places. With sudo it's a service of the machine, which
// also runs when nobody is logged in. Without, it belongs to the user.
func findService() (service, error) {
	if os.Getuid() == 0 {
		return service{
			program: "/usr/local/bin/thaw",
			unit:    "/etc/systemd/system/thaw.service",
			secret:  "/etc/thaw.env",
			target:  "multi-user.target",
		}, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return service{}, err
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return service{}, err
	}
	return service{
		program: filepath.Join(home, ".local/bin/thaw"),
		unit:    filepath.Join(config, "systemd/user/thaw.service"),
		secret:  filepath.Join(config, "thaw.env"),
		target:  "default.target",
		user:    []string{"--user"},
	}, nil
}

// start runs "thaw watch" in the background.
func start(webhook string) error {
	if !exists("/run/systemd/system") {
		return errors.New("running in the background needs systemd, use thaw watch here")
	}
	s, err := findService()
	if err != nil {
		return err
	}
	if err := s.copyProgram(); err != nil {
		return err
	}
	if err := s.saveWebhook(webhook); err != nil {
		return err
	}
	if err := writeFile(s.unit, s.describe(), 0o644); err != nil {
		return err
	}
	for _, command := range []string{"daemon-reload", "enable --quiet thaw", "restart thaw"} {
		if err := s.systemctl(command); err != nil {
			return err
		}
	}

	logs := "journalctl " + strings.Join(append(s.user, "-u", "thaw", "-f"), " ")
	time.Sleep(3 * time.Second) // a wrong webhook address makes it stop right away
	if s.systemctl("is-active --quiet thaw") != nil {
		return errors.New("it started but stopped again, see why with: " + logs)
	}
	fmt.Println("Thaw is running in the background.")
	fmt.Println("  see what it does:", logs)
	if len(s.user) > 0 {
		fmt.Println("  stop it:         ", s.program, "stop")
		fmt.Println("It runs while you are logged in. On a server, start it with sudo instead.")
	} else {
		fmt.Println("  stop it:          sudo", s.program, "stop")
	}
	if !exists(s.secret) {
		fmt.Println("There is no webhook address yet, so alerts only go to that log.")
	}
	return nil
}

// stop ends the background service. It won't come back after a reboot.
func stop() error {
	s, err := findService()
	if err != nil {
		return err
	}
	if !exists(s.unit) {
		return errors.New("Thaw isn't running in the background here (did you start it with sudo?)")
	}
	if err := s.systemctl("disable --quiet --now thaw"); err != nil {
		return err
	}
	fmt.Println("Thaw stopped.")
	return nil
}

// describe returns the unit file.
func (s service) describe() string {
	return fmt.Sprintf(`[Unit]
Description=Thaw sends an alert when an app is throttled
Documentation=https://github.com/jouhariya/thaw

[Service]
ExecStart="%s" watch
EnvironmentFile=-%s
Restart=always
RestartSec=30

[Install]
WantedBy=%s
`, s.program, s.secret, s.target)
}

// copyProgram keeps a copy, because run.sh deletes its download at the end.
func (s service) copyProgram() error {
	self, err := os.Executable()
	if err != nil || self == s.program {
		return err
	}
	data, err := os.ReadFile(self)
	if err != nil {
		return err
	}
	return writeFile(s.program, string(data), 0o755)
}

// saveWebhook stores the address where only its owner can read it. Without a
// new address, the one from last time stays.
func (s service) saveWebhook(webhook string) error {
	if webhook == "" {
		return nil
	}
	if !strings.HasPrefix(webhook, "http") || strings.ContainsAny(webhook, " \t\r\n\"'\\") {
		return errors.New("the webhook address looks wrong, it should start with https:// and have no spaces")
	}
	return writeFile(s.secret, "THAW_WEBHOOK="+webhook+"\n", 0o600)
}

func (s service) systemctl(command string) error {
	run := exec.Command("systemctl", append(s.user, strings.Fields(command)...)...)
	run.Stderr = os.Stderr
	if err := run.Run(); err != nil {
		return fmt.Errorf("systemctl %s: %w", command, err)
	}
	return nil
}

// writeFile writes a new file and then puts it in place in one go, so it also
// works while the old program is still running.
func writeFile(name, text string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(name+".new", []byte(text), mode); err != nil {
		return err
	}
	return os.Rename(name+".new", name)
}
