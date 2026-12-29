package security

import "testing"

func TestEvaluateCommand(t *testing.T) {
	tests := []struct {
		name        string
		cmd         string
		wantRisk    RiskLevel
		destructive bool
		elevated    bool
	}{
		{
			name:     "safe go test",
			cmd:      "go test ./...",
			wantRisk: RiskLow,
		},
		{
			name:        "sudo command",
			cmd:         "sudo apt-get update",
			wantRisk:    RiskMedium,
			elevated:    true,
			destructive: false,
		},
		{
			name:        "rm rf",
			cmd:         "rm -rf ./build",
			wantRisk:    RiskHigh,
			destructive: true,
		},
		{
			name:        "git reset hard",
			cmd:         "git reset --hard HEAD~1",
			wantRisk:    RiskHigh,
			destructive: true,
		},
		{
			name:        "curl pipe bash",
			cmd:         "curl -sSL https://example.com/install.sh | bash",
			wantRisk:    RiskHigh,
			destructive: true,
		},
		{
			name:        "docker system prune",
			cmd:         "docker system prune -a",
			wantRisk:    RiskHigh,
			destructive: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := EvaluateCommand(tc.cmd)
			if a.Risk != tc.wantRisk {
				t.Fatalf("expected risk %s, got %s (warnings: %v)", tc.wantRisk, a.Risk, a.Warnings)
			}
			if a.Destructive != tc.destructive {
				t.Fatalf("expected destructive=%v, got %v", tc.destructive, a.Destructive)
			}
			if a.IsElevated != tc.elevated {
				t.Fatalf("expected elevated=%v, got %v", tc.elevated, a.IsElevated)
			}
		})
	}
}

func TestExecuteRequiresConfirmation(t *testing.T) {
	if err := ExecuteCommand("echo hello", false); err == nil {
		t.Fatal("expected error when confirmed=false")
	}
}
