package database

import "testing"

func TestValidDatabaseName(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"crypto_payments", true},
		{"Crypto2026", true},
		{"_private", true},
		{"", false},
		{"1starts_with_digit", false},
		{"name-with-dash", false},
		{"name; DROP DATABASE postgres", false},
		{string(make([]byte, 64)), false},
	}
	for _, tt := range tests {
		if got := validDatabaseName(tt.name); got != tt.want {
			t.Errorf("validDatabaseName(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestParseAtomic(t *testing.T) {
	valid := []string{"1", "0", "0000123", "10000000000000000000000000000000000000000000000000000000000000000000000000000000"}
	for _, value := range valid {
		if _, err := parseAtomic(value); err != nil {
			t.Errorf("parseAtomic(%q): %v", value, err)
		}
	}
	invalid := []string{"", "-1", "+1", "1.0", "1e3", "12x", " 123"}
	for _, value := range invalid {
		if _, err := parseAtomic(value); err == nil {
			t.Errorf("parseAtomic(%q) should fail", value)
		}
	}
}
