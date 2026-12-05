package bridge

import (
	"strings"
	"testing"
)

func TestValidateActivityStartOutput(t *testing.T) {
	tests := []struct {
		name    string
		output  string
		wantErr bool
	}{
		{name: "started", output: "Starting: Intent { act=android.intent.action.VIEW }"},
		{name: "missing application", output: "Error: Activity not started, unable to resolve Intent { ... }", wantErr: true},
		{name: "no matching activity", output: "No activity found", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validateActivityStartOutput([]byte(test.output))
			if (err != nil) != test.wantErr {
				t.Fatalf("validateActivityStartOutput() error = %v, wantErr %t", err, test.wantErr)
			}
			if err != nil && !strings.Contains(err.Error(), test.output) {
				t.Fatalf("error %q does not include Android output %q", err, test.output)
			}
		})
	}
}

func TestSelectADBDeviceReportsUnavailableAndAmbiguousDevices(t *testing.T) {
	tests := []struct {
		name        string
		output      string
		preferred   string
		wantSerial  string
		wantFound   bool
		wantErrText string
	}{
		{
			name:       "authorized selected device",
			output:     "List of devices attached\n192.168.240.112:5555\tdevice\n",
			preferred:  "192.168.240.112:5555",
			wantSerial: "192.168.240.112:5555",
			wantFound:  true,
		},
		{
			name:        "unauthorized selected device",
			output:      "List of devices attached\n192.168.240.112:5555\tunauthorized\n",
			preferred:   "192.168.240.112:5555",
			wantErrText: "authorize the Android debugging prompt",
		},
		{
			name:        "offline selected device",
			output:      "List of devices attached\n192.168.240.112:5555\toffline\n",
			preferred:   "192.168.240.112:5555",
			wantErrText: "ADB device is offline",
		},
		{
			name:        "multiple devices",
			output:      "List of devices attached\none\tdevice\ntwo\tdevice\n",
			wantErrText: "multiple ADB devices",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			serial, found, err := selectADBDevice([]byte(test.output), test.preferred)
			if serial != test.wantSerial || found != test.wantFound {
				t.Fatalf("selectADBDevice() = (%q, %t, %v)", serial, found, err)
			}
			if test.wantErrText == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if test.wantErrText != "" && (err == nil || !strings.Contains(err.Error(), test.wantErrText)) {
				t.Fatalf("error = %v, want text %q", err, test.wantErrText)
			}
		})
	}
}
