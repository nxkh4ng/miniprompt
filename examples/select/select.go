package main

import (
	"fmt"
	"os"

	"github.com/nxkh4ng/miniprompt"
)

func main() {
	city, err := miniprompt.Select[string]{
		Label: "City",
		Options: []string{
			"HCM",
			"Ha Noi",
			"Da Nang",
			"Hai Phong",
			"Quy Nhon",
		},
	}.Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Printf("City: %q\n", city)
}
