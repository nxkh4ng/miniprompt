package main

import (
	"fmt"
	"os"

	"github.com/nxkh4ng/miniprompt"
)

func main() {
	cities := []string{
		"Ha Noi", "Hai Phong", "Hue",
		"Da Nang", "Quy Nhon",
		"Dong Nai", "HCM", "Ca Mau",
	}

	_, err := miniprompt.Select[string]{
		Label:    "City",
		MaxItems: 5,
		Options:  cities,
	}.Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
