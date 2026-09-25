package helpers

import (
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

func HashPassword(password string) (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), 14)
	if err != nil {
		return "", fmt.Errorf("password hash failed %w", err)
	}
	return string(hashed), nil
}

func CheckPasswordMatch(hash, password string) bool {
	matched := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return matched == nil

}
