package cred

import (
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"

	"github.com/z-pr/bron/internal/domain"
)

const testSecret = "0123456789abcdefghij-secret-key"

func TestRoleSurvivesTheToken(t *testing.T) {
	id := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")

	for _, role := range []domain.Role{domain.RoleUser, domain.RoleManager, domain.RoleAdmin} {
		token, err := GenerateToken(id, role, time.Minute, testSecret)
		if err != nil {
			t.Fatalf("%s: %v", role, err)
		}

		claims, err := VerifyToken(token, testSecret)
		if err != nil {
			t.Fatalf("%s verify: %v", role, err)
		}
		if claims.Role != role {
			t.Errorf("role = %q, want %q", claims.Role, role)
		}
		if claims.Subject != id.String() {
			t.Errorf("subject = %q, want %q", claims.Subject, id)
		}
	}
}

// A token minted before roles existed must still verify, with an empty role.
// Nothing routes on a role yet, so this is what keeps live sessions working
// across the deploy.
func TestTokenWithoutRoleVerifies(t *testing.T) {
	claims := jwt.RegisteredClaims{
		Subject: uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642").
			String(),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
	}

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).
		SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}

	got, err := VerifyToken(token, testSecret)
	if err != nil {
		t.Fatalf("legacy token rejected: %v", err)
	}
	if got.Role != "" {
		t.Errorf("role = %q, want empty", got.Role)
	}
	if got.Subject != claims.Subject {
		t.Errorf("subject = %q", got.Subject)
	}
}

func TestExpiredTokenRejected(t *testing.T) {
	token, err := GenerateToken(
		uuid.New(),
		domain.RoleAdmin,
		-time.Minute,
		testSecret,
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := VerifyToken(token, testSecret); err == nil {
		t.Fatal("expired token accepted")
	}
}

func TestWrongSecretRejected(t *testing.T) {
	token, err := GenerateToken(
		uuid.New(),
		domain.RoleAdmin,
		time.Minute,
		testSecret,
	)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := VerifyToken(
		token,
		"another-secret-key-0123456789ab",
	); err == nil {
		t.Fatal("token verified under a different secret")
	}
}
