package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func main() {
	role := flag.String("role", "master", "role: master or admin")
	masterID := flag.Int64("master-id", 0, "master id for role=master")
	branchID := flag.Int64("branch-id", 0, "branch id for role=master")
	ttl := flag.Duration("ttl", 24*time.Hour, "token ttl")
	secret := flag.String("secret", os.Getenv("JWT_SECRET"), "jwt secret (defaults to JWT_SECRET env var)")
	flag.Parse()

	if *secret == "" {
		log.Fatal("JWT secret is required")
	}

	now := time.Now()
	claims := jwt.MapClaims{
		"role": *role,
		"exp":  now.Add(*ttl).Unix(),
		"iat":  now.Unix(),
	}
	if *role == "master" {
		if *masterID == 0 {
			log.Fatal("master-id is required for role=master")
		}
		claims["master_id"] = *masterID
		if *branchID != 0 {
			claims["branch_id"] = *branchID
		}
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	str, err := token.SignedString([]byte(*secret))
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(str)
}
