package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/nxkh4ng/miniprompt"
)

func main() {
	name, err := miniprompt.Input{
		Label:       "Name",
		Placeholder: "nxkh4ng",
		Validate: func(s string) error {
			if strings.TrimSpace(s) == "" {
				return errors.New("name cannot be empty")
			}
			return nil
		},
	}.Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Printf("Name %q\n", name)
}
