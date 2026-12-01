package line_messaging

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"testing"
)

func TestVerifySignature(t *testing.T) {
	body := []byte(`{"destination":"U1","events":[]}`)
	mac := hmac.New(sha256.New, []byte("secret"))
	mac.Write(body)
	valid := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	tests := []struct {
		name      string
		secret    string
		body      []byte
		signature string
		want      bool
	}{
		{"valid", "secret", body, valid, true},
		{"wrong secret", "other", body, valid, false},
		{"tampered body", "secret", []byte(`{"events":[1]}`), valid, false},
		{"not base64", "secret", body, "%%%", false},
		{"missing signature", "secret", body, "", false},
		{"no secret configured", "", body, valid, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := VerifySignature(test.secret, test.body, test.signature); got != test.want {
				t.Fatalf("VerifySignature() = %v, want %v", got, test.want)
			}
		})
	}
}
