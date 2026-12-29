package playground

import (
	"strings"
	"testing"
)

func TestAllPlaygroundTopics(t *testing.T) {
	topics := Topics()
	if len(topics) < 4 {
		t.Fatalf("expected at least 4 demo topics, got %v", topics)
	}
	for _, topic := range topics {
		sc, err := Get(topic)
		if err != nil {
			t.Fatalf("Get(%q) failed: %v", topic, err)
		}
		if !sc.Diagnosis.Matched {
			t.Fatalf("demo %q did not trigger deterministic diagnosis", topic)
		}
		if strings.TrimSpace(sc.Diagnosis.Problem) == "" || strings.TrimSpace(sc.Diagnosis.Command) == "" {
			t.Fatalf("demo %q incomplete diagnosis: %+v", topic, sc.Diagnosis)
		}
		if sc.Risk.Risk == "" {
			t.Fatalf("demo %q missing risk assessment", topic)
		}
	}
	if _, err := Get("nonexistent-topic"); err == nil {
		t.Fatal("expected error for unknown demo topic")
	}
}
