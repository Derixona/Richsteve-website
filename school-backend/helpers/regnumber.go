package helpers

import (
	"fmt"
	"sync"
	"time"
)

var (
	mu      sync.Mutex
	counter int
)

func GenerateRegNumber() string {
	mu.Lock()
	defer mu.Unlock()
	counter++
	currentDate := time.Now().Year()
	regNumber := fmt.Sprintf("STU-%d-%05d", currentDate, counter)
	return regNumber
}
