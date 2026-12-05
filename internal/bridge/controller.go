package bridge

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"strings"
	"sync"
	"time"
)

var ErrNoGIFAccess = errors.New("GIF comments are not available in the active account")
var ErrADBDeviceOffline = errors.New("ADB device is offline")

type Controller struct {
	cfg    Config
	logger *log.Logger
	queue  sync.Mutex

	stateMu      sync.Mutex
	timer        *time.Timer
	pickerTimer  *time.Timer
	timerVersion uint64
	startedByUs  bool
	picker       *pickerSession
}

func NewController(cfg Config, logger *log.Logger) *Controller {
	if logger == nil {
		logger = log.Default()
	}
	return &Controller{cfg: cfg, logger: logger}
}

func (c *Controller) Post(ctx context.Context, request postRequest) error {
	c.cancelShutdown()
	c.queue.Lock()
	defer c.queue.Unlock()
	c.cancelShutdown()
	if c.picker != nil {
		return ErrPickerInProgress
	}

	workCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	defer c.scheduleShutdown()
	serial, err := c.ensureDevice(workCtx)
	if err != nil {
		return err
	}
	return c.postGIF(workCtx, serial, request)
}

func (c *Controller) ensureDevice(ctx context.Context) (string, error) {
	if c.cfg.ADBConnect != "" {
		if output, err := c.runADB(ctx, "", "devices"); err == nil {
			_, _, stateErr := selectADBDevice(output, c.cfg.ADBSerial)
			if stateErr != nil && !c.canStartEmulator() {
				return "", stateErr
			}
		}
		if _, err := c.runADB(ctx, "", "connect", c.cfg.ADBConnect); err != nil {
			if !c.canStartEmulator() {
				return "", fmt.Errorf("connect ADB endpoint %q: %w", c.cfg.ADBConnect, err)
			}
			c.logger.Printf("pre-start ADB connection failed: %v", err)
		}
	}

	serial, found, ready, err := c.findDevice(ctx)
	if err != nil {
		if !errors.Is(err, ErrADBDeviceOffline) || !c.canStartEmulator() {
			return "", err
		}
		found = false
	}
	if found && ready {
		return serial, nil
	}
	if found {
		return c.waitUntilReady(ctx)
	}

	if len(c.cfg.LaunchCommand) > 0 {
		if err := c.launchDetached(ctx, c.cfg.LaunchCommand); err != nil {
			return "", fmt.Errorf("launch emulator: %w", err)
		}
		c.setStartedByUs(true)
	}
	commands := c.startCommands()
	if len(commands) == 0 && len(c.cfg.LaunchCommand) == 0 {
		return "", errors.New("no Android device is connected and no start_commands are configured")
	}
	for _, command := range commands {
		if err := c.runCommand(ctx, command); err != nil {
			return "", fmt.Errorf("start emulator command %q: %w", command[0], err)
		}
		c.setStartedByUs(true)
	}
	return c.waitUntilReady(ctx)
}

func (c *Controller) waitUntilReady(ctx context.Context) (string, error) {
	deadline := time.Now().Add(c.cfg.startTimeout())
	for time.Now().Before(deadline) {
		if c.cfg.ADBConnect != "" {
			if _, err := c.runADB(ctx, "", "connect", c.cfg.ADBConnect); err != nil {
				c.logger.Printf("ADB reconnect: %v", err)
			}
		}
		if serial, found, ready, err := c.findDevice(ctx); err == nil && found && ready {
			return serial, nil
		} else if err != nil {
			c.logger.Printf("waiting for Android device: %v", err)
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return "", fmt.Errorf("Android device did not become ready within %s", c.cfg.startTimeout())
}

func (c *Controller) findDevice(ctx context.Context) (string, bool, bool, error) {
	output, err := c.runADB(ctx, "", "devices")
	if err != nil {
		return "", false, false, fmt.Errorf("list ADB devices: %w", err)
	}
	serial, found, err := selectADBDevice(output, c.cfg.ADBSerial)
	if err != nil {
		return "", false, false, err
	}
	if !found {
		return "", false, false, nil
	}

	state, err := c.runADB(ctx, serial, "get-state")
	if err != nil || strings.TrimSpace(string(state)) != "device" {
		return serial, true, false, nil
	}
	boot, err := c.runADB(ctx, serial, "shell", "getprop", "sys.boot_completed")
	if err != nil {
		return serial, true, false, nil
	}
	return serial, true, strings.TrimSpace(string(boot)) == "1", nil
}

func (c *Controller) postGIF(ctx context.Context, serial string, request postRequest) error {
	url := "https://www.youtube.com/watch?v=" + request.VideoID
	output, err := c.runADB(ctx, serial, "shell", "am", "start", "-a",
		"android.intent.action.VIEW", "-d", shellQuote(url), "-p", "com.google.android.youtube")
	if err != nil {
		return fmt.Errorf("open video in YouTube: %w", err)
	}
	if err := validateActivityStartOutput(output); err != nil {
		return fmt.Errorf("open video in YouTube: %w", err)
	}

	ui := uiAutomator{runADB: func(args ...string) ([]byte, error) {
		return c.runADB(ctx, serial, args...)
	}}
	if err := ui.waitTap(ctx, "comment", 25*time.Second); err != nil {
		return fmt.Errorf("open video comments: %w", err)
	}
	if err := ui.waitTap(ctx, "add a comment", 12*time.Second); err != nil {
		return fmt.Errorf("open comment composer: %w", err)
	}
	if err := ui.waitTap(ctx, "gif", 8*time.Second); err != nil {
		if errors.Is(err, errUINodeNotFound) {
			return ErrNoGIFAccess
		}
		return fmt.Errorf("open GIF picker: %w", err)
	}
	if err := ui.waitTap(ctx, "search", 10*time.Second); err != nil {
		return fmt.Errorf("open GIF search: %w", err)
	}
	if err := ui.inputText(request.GIFQuery); err != nil {
		return fmt.Errorf("enter GIF search: %w", err)
	}
	if _, err := c.runADB(ctx, serial, "shell", "input", "keyevent", "66"); err != nil {
		return fmt.Errorf("submit GIF search: %w", err)
	}
	if err := ui.waitTapFirstGIF(ctx, 20*time.Second); err != nil {
		return fmt.Errorf("select GIF result: %w", err)
	}

	if request.CommentText != "" {
		if err := ui.waitTap(ctx, "add a comment", 12*time.Second); err != nil {
			return fmt.Errorf("focus comment field: %w", err)
		}
		if err := ui.inputText(request.CommentText); err != nil {
			return fmt.Errorf("enter comment text: %w", err)
		}
	}
	if err := ui.waitTap(ctx, "post", 12*time.Second); err != nil {
		return fmt.Errorf("submit comment: %w", err)
	}
	if err := ui.waitAbsent(ctx, "post", 15*time.Second); err != nil {
		return fmt.Errorf("could not verify comment submission: %w", err)
	}
	return nil
}

func validateActivityStartOutput(output []byte) error {
	message := strings.TrimSpace(string(output))
	lowerMessage := strings.ToLower(message)
	if strings.Contains(lowerMessage, "unable to resolve intent") ||
		strings.Contains(lowerMessage, "no activity found") ||
		strings.Contains(lowerMessage, "error: activity not started") {
		return fmt.Errorf("Android could not resolve the YouTube activity: %s", message)
	}
	return nil
}

func (c *Controller) runADB(ctx context.Context, serial string, args ...string) ([]byte, error) {
	fullArgs := make([]string, 0, len(args)+2)
	if serial != "" {
		fullArgs = append(fullArgs, "-s", serial)
	}
	fullArgs = append(fullArgs, args...)
	commandCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(commandCtx, c.cfg.ADBPath, fullArgs...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return output, fmt.Errorf("%s %s: %w: %s", c.cfg.ADBPath, strings.Join(fullArgs, " "), err, strings.TrimSpace(string(output)))
	}
	return output, nil
}

func selectADBDevice(output []byte, preferred string) (string, bool, error) {
	states := make(map[string]string)
	for _, line := range strings.Split(string(output), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] != "List" {
			states[fields[0]] = fields[1]
		}
	}
	if preferred != "" {
		state, found := states[preferred]
		if !found {
			return "", false, nil
		}
		if state != "device" {
			if state == "offline" {
				return "", false, fmt.Errorf("%w: %q; reconnect the emulator", ErrADBDeviceOffline, preferred)
			}
			return "", false, fmt.Errorf("ADB device %q is %s; authorize the Android debugging prompt or reconnect it", preferred, state)
		}
		return preferred, true, nil
	}

	var available []string
	for serial, state := range states {
		if state == "device" {
			available = append(available, serial)
		}
	}
	if len(available) == 0 {
		if len(states) == 1 {
			for serial, state := range states {
				if state == "offline" {
					return "", false, fmt.Errorf("%w: %q; reconnect the emulator", ErrADBDeviceOffline, serial)
				}
				return "", false, fmt.Errorf("ADB device %q is %s; authorize the Android debugging prompt or reconnect it", serial, state)
			}
		}
		return "", false, nil
	}
	if len(available) != 1 {
		return "", false, errors.New("multiple ADB devices found; set adb_serial in config.json")
	}
	return available[0], true, nil
}

func (c *Controller) startCommands() [][]string {
	if c.cfg.Adapter == "waydroid" && len(c.cfg.StartCommands) == 0 {
		return [][]string{{"waydroid", "session", "start"}, {"waydroid", "show-full-ui"}}
	}
	return c.cfg.StartCommands
}

func (c *Controller) canStartEmulator() bool {
	return len(c.cfg.LaunchCommand) > 0 || len(c.startCommands()) > 0
}

func (c *Controller) runCommand(ctx context.Context, args []string) error {
	cmdCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, args[0], args[1:]...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", args[0], err, strings.TrimSpace(string(output)))
	}
	return nil
}

func (c *Controller) launchDetached(ctx context.Context, args []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	cmd := exec.Command(args[0], args[1:]...)
	if err := cmd.Start(); err != nil {
		return err
	}
	c.setStartedByUs(true)
	if err := cmd.Process.Release(); err != nil {
		return fmt.Errorf("release launcher process: %w", err)
	}
	return nil
}

func (c *Controller) setStartedByUs(started bool) {
	c.stateMu.Lock()
	c.startedByUs = started
	c.stateMu.Unlock()
}

func (c *Controller) cancelShutdown() {
	c.stateMu.Lock()
	c.timerVersion++
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	c.stateMu.Unlock()
}

func (c *Controller) scheduleShutdown() {
	c.stateMu.Lock()
	if !c.startedByUs {
		c.stateMu.Unlock()
		return
	}
	c.timerVersion++
	version := c.timerVersion
	c.timer = time.AfterFunc(c.cfg.idleTimeout(), func() {
		c.queue.Lock()
		defer c.queue.Unlock()
		c.stateMu.Lock()
		if version != c.timerVersion || !c.startedByUs {
			c.stateMu.Unlock()
			return
		}
		c.timer = nil
		c.startedByUs = false
		c.stateMu.Unlock()

		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancel()
		commands := c.cfg.StopCommands
		if c.cfg.Adapter == "waydroid" && len(commands) == 0 {
			commands = [][]string{{"waydroid", "session", "stop"}, {"waydroid", "container", "stop"}}
		}
		if len(commands) == 0 {
			c.logger.Printf("idle shutdown skipped: no stop_commands are configured")
			return
		}
		for _, command := range commands {
			if err := c.runCommand(ctx, command); err != nil {
				c.logger.Printf("idle shutdown command %q failed: %v", command[0], err)
			}
		}
	})
	c.stateMu.Unlock()
}

func contains(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}
