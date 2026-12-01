// Command keygen prints a fresh Ed25519 key pair for gateway principal tokens.
// Put PRINCIPAL_SIGNING_KEY only on the gateway; PRINCIPAL_VERIFY_KEY on every service.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"log"
)

func main() {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("PRINCIPAL_SIGNING_KEY=%s\n", base64.StdEncoding.EncodeToString(private.Seed()))
	fmt.Printf("PRINCIPAL_VERIFY_KEY=%s\n", base64.StdEncoding.EncodeToString(public))
}
