// Author: zhangmengchao

package security

import (
	"strings"
	"testing"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	samples := []string{
		"",
		"simple-password-123",
		"中文密码！测试@#￥%……&*（）——+",
		strings.Repeat("很长的密码串abc123!@#", 500),
	}
	for _, s := range samples {
		enc, err := EncryptString(s)
		if err != nil {
			t.Fatalf("EncryptString(%q) error: %v", s, err)
		}
		if s == "" && enc != "" {
			t.Fatalf("empty string should produce empty cipher, got %q", enc)
		}
		if s != "" {
			if enc == "" || enc == s {
				t.Fatalf("cipher should not be plaintext")
			}
			if strings.Contains(enc, s) {
				t.Fatalf("cipher contains plaintext")
			}
		}
		dec, err := DecryptString(enc)
		if err != nil {
			t.Fatalf("DecryptString error: %v", err)
		}
		if dec != s {
			t.Fatalf("round trip mismatch: got len %d, want len %d", len(dec), len(s))
		}
	}
}
