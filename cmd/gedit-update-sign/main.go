// gedit-update-sign signs an update asset with an ed25519 seed for the
// optional manifest signature field. It is a release-tooling helper, not part
// of the shipped CLI: verification happens in internal/update on the client.
//
// Usage:
//
//	GEDIT_UPDATE_SIGN_KEY=<base64-32-byte-seed> gedit-update-sign -file <asset>
package main

import (
	"encoding/base64"
	"flag"
	"fmt"
	"os"

	"github.com/gexiaosen/gedit/internal/update"
)

func main() {
	file := flag.String("file", "", "asset file to sign")
	key := flag.String("key", os.Getenv("GEDIT_UPDATE_SIGN_KEY"), "base64 ed25519 seed (32 bytes); defaults to GEDIT_UPDATE_SIGN_KEY")
	flag.Parse()
	if *file == "" || *key == "" {
		fmt.Fprintln(os.Stderr, "gedit-update-sign: -file and key (flag or GEDIT_UPDATE_SIGN_KEY) are required")
		os.Exit(2)
	}
	data, err := os.ReadFile(*file)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read asset: %v\n", err)
		os.Exit(1)
	}
	seed, err := base64.StdEncoding.DecodeString(*key)
	if err != nil {
		fmt.Fprintf(os.Stderr, "decode sign key: %v\n", err)
		os.Exit(1)
	}
	sig, err := update.Sign(seed, data)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sign: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(sig)
}
