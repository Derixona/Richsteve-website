package helpers

import (
	"fmt"
	"sync"
	"time"
)

var (
	mu         sync.Mutex
	counter    int
	empCounter int
)

func GenerateRegNumber() string {
	mu.Lock()
	defer mu.Unlock()
	counter++
	currentDate := time.Now().Year()
	regNumber := fmt.Sprintf("RCCU/%d/%05d", currentDate, counter)
	return regNumber
}

func GenerateEmployeeNumber() string {
	mu.Lock()
	defer mu.Unlock()
	empCounter++
	currentDate := time.Now().Year()
	empNumber := fmt.Sprintf("EMP-%d-%05d", currentDate, empCounter)
	return empNumber
}
