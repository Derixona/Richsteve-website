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
	fmt.Println("Copy these lines into your .env file:")
	fmt.Println("ADMIN_ID=admin@rccu.ng")
	fmt.Printf("ADMIN_PASSWORD_HASH=%s\n", hash)
	fmt.Println()
	fmt.Println("Test login with:")
	fmt.Println("Email: admin@rccu.ng")
	fmt.Printf("Password: %s\n", os.Args[1])
}
