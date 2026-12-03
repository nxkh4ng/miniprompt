package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/nxkh4ng/miniprompt"
)

func main() {
	_, err := miniprompt.Password{
		Label:       "Password",
		Placeholder: "password",
		Mask:        '*',
		Validate: func(s string) error {
			if len(s) < 8 {
				return errors.New("need at least 8 characters")
			}
			return nil
		},
	}.Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
