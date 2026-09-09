package main

import (
	"fmt"
	"os"

	"school-backend/helpers"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintf(os.Stderr, "Usage: go run scripts/generate_admin.go <password>\n")
		os.Exit(1)
	}

	hash, err := helpers.HashPassword(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}

	fmt.Println("Hash generated successfully!")
	fmt.Println()
	fmt.Printf("PASSWORD_HASH=%s\n", hash)
}
