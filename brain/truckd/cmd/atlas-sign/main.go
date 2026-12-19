// Command atlas-sign makes the Atlas update key and signs releases.
//
//	atlas-sign keygen              # prints ATLAS_UPDATE_KEY (public) and ATLAS_SIGN_KEY (secret)
//	ATLAS_SIGN_KEY=... atlas-sign sign SHA256SUMS   # writes SHA256SUMS.sig
//	atlas-sign verify SHA256SUMS <public key>       # checks a signature
//
// Keep ATLAS_SIGN_KEY only in the Forgejo secret (and a backup). Anyone with
// it can push programs to the truck.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"

	"github.com/Wizard815/A.T.L.A.S/brain/truckd/internal/update"
)

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "keygen":
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		check(err)
		fmt.Println("ATLAS_UPDATE_KEY=" + base64.StdEncoding.EncodeToString(pub))
		fmt.Println("ATLAS_SIGN_KEY=" + base64.StdEncoding.EncodeToString(priv.Seed()))
	case "sign":
		if len(os.Args) != 3 {
			usage()
		}
		priv, err := update.ParsePrivate(os.Getenv("ATLAS_SIGN_KEY"))
		check(err)
		msg, err := os.ReadFile(os.Args[2])
		check(err)
		if _, err := update.ParseSums(msg); err != nil {
			check(err)
		}
		sig := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, msg))
		check(os.WriteFile(os.Args[2]+".sig", []byte(sig+"\n"), 0o644))
	case "verify":
		if len(os.Args) != 4 {
			usage()
		}
		pub, err := update.ParseKey(os.Args[3])
		check(err)
		msg, err := os.ReadFile(os.Args[2])
		check(err)
		sig, err := os.ReadFile(os.Args[2] + ".sig")
		check(err)
		if !update.Verify(pub, msg, sig) {
			fmt.Fprintln(os.Stderr, "bad signature: this wasn't signed with that key")
			os.Exit(1)
		}
		fmt.Println("signature ok")
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: atlas-sign keygen | sign SHA256SUMS | verify SHA256SUMS <public key>")
	os.Exit(2)
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
