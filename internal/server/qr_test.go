package server

import (
	"crypto/sha256"
	"fmt"
	"testing"
)

func TestConnectionQR(t *testing.T) {
	// Reference matrix for version 4-L byte mode and mask 0.
	address := Addresses("127.0.0.1", "18768", false)[0]
	var modules []byte
	for _, row := range qr(address) {
		for _, dark := range row {
			var b byte
			if dark {
				b = 1
			}
			modules = append(modules, b)
		}
	}
	if fmt.Sprintf("%x", sha256.Sum256(modules)) != "5972de104425d65a5aaaaeb36208265d1a24f4c0dd63aa48ea659ae04f8239e1" {
		t.Fatal("unexpected QR matrix")
	}
	if got := Addresses("::1", "443", true)[0]; got != "https://[::1]:443/" {
		t.Fatal(got)
	}
}
