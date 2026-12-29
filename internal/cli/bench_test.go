package cli

import "testing"

func BenchmarkNewRootCmd(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		cmd := NewRootCmd(BuildInfo{Version: "1.0.0"})
		if cmd == nil {
			b.Fatal("nil root cmd")
		}
	}
}
