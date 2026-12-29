package privacy

import "testing"

func BenchmarkSanitizeClean(b *testing.B) {
	input := "main.go:42:5: undefined: fmt.PrintLn\nFAIL\tgithub.com/example/pkg\t0.123s"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = Sanitize(input)
	}
}

func BenchmarkSanitizeWithSecrets(b *testing.B) {
	input := "Authorization: Bearer eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.abc123def456\nAI_API_KEY=sk-proj-abcdef1234567890abcdef123456\ndb=postgres://admin:secret99@db.local:5432/app"
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = Sanitize(input)
	}
}
