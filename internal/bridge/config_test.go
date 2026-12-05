package bridge

import (
	"path/filepath"
	"testing"
)

func TestLoadConfigUsesSimpleDefaultsWhenFileIsMissing(t *testing.T) {
	cfg, err := LoadConfig(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatalf("LoadConfig() error = %v", err)
	}
	if cfg.ListenAddr != "127.0.0.1:8765" || cfg.ADBPath == "" || cfg.Adapter != "custom" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.APIKey != "" {
		t.Fatalf("default API key = %q, want empty", cfg.APIKey)
	}
}

func TestConfigValidateRequiresLoopbackAndBlueStacksCommands(t *testing.T) {
	base := Config{
		ListenAddr:          "127.0.0.1:8765",
		ADBPath:             "adb",
		Adapter:             "custom",
		StartTimeoutSeconds: 180,
		IdleTimeoutSeconds:  180,
	}
	if err := base.Validate(); err != nil {
		t.Fatalf("valid default config: %v", err)
	}

	nonLoopback := base
	nonLoopback.ListenAddr = "0.0.0.0:8765"
	if err := nonLoopback.Validate(); err == nil {
		t.Fatal("expected non-loopback listener to be rejected")
	}

	bluestacks := base
	bluestacks.Adapter = "bluestacks"
	if err := bluestacks.Validate(); err == nil {
		t.Fatal("expected BlueStacks config without launch/quit commands to be rejected")
	}
	bluestacks.LaunchCommand = []string{"player.exe", "--instance"}
	bluestacks.StopCommands = [][]string{{"player.exe", "--quit"}}
	if err := bluestacks.Validate(); err != nil {
		t.Fatalf("BlueStacks config with commands: %v", err)
	}
}
