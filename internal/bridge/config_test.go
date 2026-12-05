package bridge

import "testing"

func TestConfigValidateRequiresLoopbackAndBlueStacksCommands(t *testing.T) {
	base := Config{
		ListenAddr:          "127.0.0.1:8765",
		APIKey:              "a-valid-test-api-key-with-32-chars",
		ADBPath:             "adb",
		Adapter:             "waydroid",
		StartTimeoutSeconds: 180,
		IdleTimeoutSeconds:  180,
	}
	if err := base.Validate(); err != nil {
		t.Fatalf("valid Waydroid config: %v", err)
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
