package helpers

import "testing"

func TestRepeatedLoginsHaveIndependentSessionIDs(t *testing.T) {
	t.Setenv("JWT_SECRET", "audit-test-signing-secret-not-production")
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		token, _, err := GenerateJWT("7", "student")
		if err != nil {
			t.Fatal(err)
		}
		claims, err := ParseJWT(token)
		if err != nil {
			t.Fatal(err)
		}
		if claims.ID == "" || seen[claims.ID] {
			t.Fatal("login reused a session ID; logout could revoke another login")
		}
		seen[claims.ID] = true
	}
}
