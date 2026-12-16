package setting

import "testing"

func TestValidatePasskeyRPID(t *testing.T) {
	tests := []struct {
		value   string
		wantErr bool
	}{
		{value: "example.com"},
		{value: "localhost"},
		{value: "auth.example.com"},
		{value: "https://example.com", wantErr: true},
		{value: "example.com:443", wantErr: true},
		{value: ".example.com", wantErr: true},
		{value: "example..com", wantErr: true},
		{value: "example.com/path", wantErr: true},
		{value: "", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			err := validatePasskeyRPID(test.value)
			if (err != nil) != test.wantErr {
				t.Fatalf("validatePasskeyRPID(%q) error = %v, wantErr %v", test.value, err, test.wantErr)
			}
		})
	}
}

func TestValidatePasskeyOrigin(t *testing.T) {
	tests := []struct {
		name    string
		origin  string
		rpID    string
		wantErr bool
	}{
		{name: "root", origin: "https://example.com", rpID: "example.com"},
		{name: "subdomain", origin: "https://app.example.com", rpID: "example.com"},
		{name: "localhost http", origin: "http://localhost:5173", rpID: "localhost"},
		{name: "loopback http", origin: "http://127.0.0.1:3000", rpID: "127.0.0.1"},
		{name: "trailing slash", origin: "https://example.com/", rpID: "example.com"},
		{name: "http outside localhost", origin: "http://example.com", rpID: "example.com", wantErr: true},
		{name: "other domain", origin: "https://evil.com", rpID: "example.com", wantErr: true},
		{name: "suffix trap", origin: "https://notexample.com", rpID: "example.com", wantErr: true},
		{name: "path", origin: "https://example.com/login", rpID: "example.com", wantErr: true},
		{name: "credentials", origin: "https://user@example.com", rpID: "example.com", wantErr: true},
		{name: "scheme", origin: "ftp://example.com", rpID: "example.com", wantErr: true},
		{name: "empty", origin: "", rpID: "example.com", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validatePasskeyOrigin(test.origin, test.rpID)
			if (err != nil) != test.wantErr {
				t.Fatalf("validatePasskeyOrigin(%q, %q) error = %v, wantErr %v", test.origin, test.rpID, err, test.wantErr)
			}
		})
	}
}
