package helpers

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

type Token struct {
	Token    string
	UserId   string
	ExpireAt time.Time
}

var tokenStore = make(map[string]Token)

func GenerateToken(userID string) (string, error) {
	rawBytes := make([]byte, 32)
	_, err := rand.Read(rawBytes)
	if err != nil {
		return "", fmt.Errorf("error generating token")
	}
	expiryTime := time.Now().Add(10 * time.Second)
	convertedBytes := hex.EncodeToString(rawBytes)

	tokenStore[convertedBytes] = Token{
		Token:    convertedBytes,
		UserId:   userID,
		ExpireAt: expiryTime,
	}
	return convertedBytes, nil
}

func ValidateToken(token string) (string, bool) {
	data, ok := tokenStore[token]
	if !ok {
		return "", false
	}
	currentTime := time.Now()
	if currentTime.After(data.ExpireAt) {
		delete(tokenStore, token)
		return "", false
	}
	return data.UserId, true
}
