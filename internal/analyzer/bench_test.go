package analyzer

import "testing"

func BenchmarkAnalyzeDeterministic(b *testing.B) {
	input := "npm ERR! code ERESOLVE\nnpm ERR! ERESOLVE unable to resolve dependency tree\nnpm ERR! Found: react@19.0.0"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		d := Analyze(input)
		if !d.Matched {
			b.Fatal("expected match")
		}
	}
}
