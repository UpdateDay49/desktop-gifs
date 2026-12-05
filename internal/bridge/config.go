package bridge

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ListenAddr          string     `json:"listen_addr"`
	APIKey              string     `json:"api_key"`
	ADBPath             string     `json:"adb_path"`
	Adapter             string     `json:"adapter"`
	ADBSerial           string     `json:"adb_serial"`
	ADBConnect          string     `json:"adb_connect"`
	StartTimeoutSeconds int        `json:"start_timeout_seconds"`
	IdleTimeoutSeconds  int        `json:"idle_timeout_seconds"`
	LaunchCommand       []string   `json:"launch_command"`
	StartCommands       [][]string `json:"start_commands"`
	StopCommands        [][]string `json:"stop_commands"`
}

func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			cfg := defaultConfig()
			if err := cfg.Validate(); err != nil {
				return Config{}, err
			}
			return cfg, nil
		}
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config %q: %w", path, err)
	}
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = "127.0.0.1:8765"
	}
	if cfg.ADBPath == "" {
		cfg.ADBPath = findADB()
	}
	if cfg.Adapter == "" {
		cfg.Adapter = "custom"
	}
	if cfg.StartTimeoutSeconds == 0 {
		cfg.StartTimeoutSeconds = 180
	}
	if cfg.IdleTimeoutSeconds == 0 {
		cfg.IdleTimeoutSeconds = 180
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func defaultConfig() Config {
	return Config{
		ListenAddr:          "127.0.0.1:8765",
		ADBPath:             findADB(),
		Adapter:             "custom",
		StartTimeoutSeconds: 180,
		IdleTimeoutSeconds:  180,
	}
}

func findADB() string {
	executable := "adb"
	if runtime.GOOS == "windows" {
		executable = "adb.exe"
	}
	var sdkRoots []string
	for _, name := range []string{"ANDROID_SDK_ROOT", "ANDROID_HOME"} {
		if value := os.Getenv(name); value != "" {
			sdkRoots = append(sdkRoots, value)
		}
	}
	if runtime.GOOS == "windows" {
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			sdkRoots = append(sdkRoots, filepath.Join(localAppData, "Android", "Sdk"))
		}
	} else if home, err := os.UserHomeDir(); err == nil {
		if runtime.GOOS == "darwin" {
			sdkRoots = append(sdkRoots, filepath.Join(home, "Library", "Android", "sdk"))
		} else {
			sdkRoots = append(sdkRoots, filepath.Join(home, "Android", "Sdk"))
		}
	}
	for _, root := range sdkRoots {
		candidate := filepath.Join(root, "platform-tools", executable)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return "adb"
}

func (c Config) Validate() error {
	host, portText, err := net.SplitHostPort(c.ListenAddr)
	if err != nil || (host != "localhost" && host != "127.0.0.1" && host != "::1") {
		return errors.New("listen_addr must bind to loopback (127.0.0.1 or localhost)")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return errors.New("listen_addr must include a valid TCP port")
	}
	if c.APIKey != "" && (len(c.APIKey) < 24 || strings.ContainsAny(c.APIKey, "\r\n") || c.APIKey == "replace-with-a-long-random-secret") {
		return errors.New("api_key must contain at least 24 characters and no newlines")
	}
	if c.Adapter != "waydroid" && c.Adapter != "bluestacks" && c.Adapter != "custom" {
		return errors.New("adapter must be waydroid, bluestacks, or custom")
	}
	if c.StartTimeoutSeconds < 1 || c.StartTimeoutSeconds > 900 {
		return errors.New("start_timeout_seconds must be between 1 and 900")
	}
	if c.IdleTimeoutSeconds < 1 || c.IdleTimeoutSeconds > 86400 {
		return errors.New("idle_timeout_seconds must be between 1 and 86400")
	}
	for _, commands := range [][][]string{c.StartCommands, c.StopCommands} {
		for _, command := range commands {
			if len(command) == 0 {
				return errors.New("commands must be non-empty argument arrays")
			}
			if err := validateCommand(command); err != nil {
				return err
			}
		}
	}
	if err := validateCommand(c.LaunchCommand); err != nil {
		return err
	}
	if c.Adapter == "bluestacks" && (len(c.LaunchCommand) == 0 || len(c.StopCommands) == 0) {
		return errors.New("bluestacks requires launch_command and stop_commands; see README.md")
	}
	return nil
}

func validateCommand(command []string) error {
	if len(command) == 0 {
		return nil
	}
	if strings.TrimSpace(command[0]) == "" {
		return errors.New("commands must be non-empty argument arrays")
	}
	for _, arg := range command {
		if strings.ContainsAny(arg, "\r\n\x00") {
			return errors.New("command arguments cannot contain newlines or NUL")
		}
	}
	return nil
}

func (c Config) startTimeout() time.Duration {
	return time.Duration(c.StartTimeoutSeconds) * time.Second
}

func (c Config) idleTimeout() time.Duration {
	return time.Duration(c.IdleTimeoutSeconds) * time.Second
}
