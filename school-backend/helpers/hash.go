package helpers

import (
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

func HashPassword(password string) (string, error) {
	hased, err := bcrypt.GenerateFromPassword([]byte(password), 14)
	if err != nil {
		return "", fmt.Errorf("password hash failed %w", err)
	}
	return string(hased), nil
}

func CheckPasswordMatch(hash, password string) bool {
	matched := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return matched == nil

}
