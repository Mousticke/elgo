package engine

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"testing"
	"time"
)

func token(secret []byte, iat int64) string {
	enc := base64.RawURLEncoding.EncodeToString
	msg := enc([]byte(`{"alg":"HS256","typ":"JWT"}`)) + "." + enc(fmt.Appendf(nil, `{"iat":%d}`, iat))
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(msg))
	return msg + "." + enc(mac.Sum(nil))
}

func TestJWT(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	good := []byte("secret")
	if !validToken(token(good, now.Unix()), good, now) {
		t.Error("jeton valide refusé")
	}
	if validToken(token([]byte("autre"), now.Unix()), good, now) {
		t.Error("mauvaise signature acceptée")
	}
	if validToken(token(good, now.Unix()-3600), good, now) {
		t.Error("jeton périmé accepté")
	}
}
