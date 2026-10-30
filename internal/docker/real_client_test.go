package docker

import (
	"testing"
	"time"
)

func TestVULN05_IsAnonymousVolume(t *testing.T) {
	cases := []struct {
		name     string
		expected bool
	}{
		// 64-character lowercase hex (true anonymous volume)
		{"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", true},
		{"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", true},

		// 64 characters but non-hex letters (e.g. g-z)
		{"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b85z", false},
		{"my_custom_named_volume_which_happens_to_be_exactly_64_characters", false},
		{"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", false},

		// Hex characters but wrong length
		{"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b85", false},   // 63 chars
		{"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b8555", false}, // 65 chars
		{"short_anon", false},
		{"", false},
	}

	for _, c := range cases {
		actual := IsAnonymousVolume(c.name)
		if actual != c.expected {
			t.Errorf("IsAnonymousVolume(%q) = %v, expected %v", c.name, actual, c.expected)
		}
	}
}

func TestVULN06_ParseVolumeCreatedAt(t *testing.T) {
	// RFC3339
	rfc3339Str := time.Now().UTC().Format(time.RFC3339)
	t1 := ParseVolumeCreatedAt(rfc3339Str)
	if t1.IsZero() {
		t.Fatalf("expected non-zero time for RFC3339 string: %s", rfc3339Str)
	}

	// RFC3339Nano
	rfc3339NanoStr := time.Now().UTC().Format(time.RFC3339Nano)
	t2 := ParseVolumeCreatedAt(rfc3339NanoStr)
	if t2.IsZero() {
		t.Fatalf("expected non-zero time for RFC3339Nano string: %s", rfc3339NanoStr)
	}

	// Specific timestamp
	t3 := ParseVolumeCreatedAt("2023-10-15T10:30:00Z")
	if t3.Year() != 2023 || t3.Month() != 10 || t3.Day() != 15 {
		t.Errorf("parsed date mismatch: got %v", t3)
	}

	// Invalid strings and empty strings
	t4 := ParseVolumeCreatedAt("invalid-date")
	if !t4.IsZero() {
		t.Errorf("expected zero time for invalid date, got %v", t4)
	}

	t5 := ParseVolumeCreatedAt("")
	if !t5.IsZero() {
		t.Errorf("expected zero time for empty string, got %v", t5)
	}
}

func TestVULN10_RealClient_CloseNilCli(t *testing.T) {
	// RealClient with nil cli should not panic on Close
	rc := &RealClient{cli: nil}
	if err := rc.Close(); err != nil {
		t.Errorf("expected nil error on Close() with nil cli, got %v", err)
	}
}
