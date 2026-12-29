package security

import "testing"

func BenchmarkEvaluateCommand(b *testing.B) {
	cmd := "sudo docker system prune -a && rm -rf ./tmp"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		a := EvaluateCommand(cmd)
		if a.Risk != RiskHigh {
			b.Fatal("expected RiskHigh")
		}
	}
}
