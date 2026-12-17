package auth

import "testing"

func TestHashPasswordAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword() error = %v", err)
	}
	if !VerifyPassword(hash, "correct horse battery staple") {
		t.Fatal("VerifyPassword() rejected the correct password")
	}
	if VerifyPassword(hash, "incorrect password") {
		t.Fatal("VerifyPassword() accepted an incorrect password")
	}
	if VerifyPassword("$argon2id$v=19$m=4294967295,t=3,p=2$c2FsdA$aGFzaA", "password") {
		t.Fatal("VerifyPassword() accepted unsupported parameters")
	}
}
