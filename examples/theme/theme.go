package main

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/nxkh4ng/miniprompt"
)

func main() {
	theme := miniprompt.Theme{
		Pending:     miniprompt.Bold + miniprompt.Red,
		Label:       miniprompt.Bold + miniprompt.Yellow,
		Placeholder: miniprompt.Dim,
		Error:       miniprompt.Color("#ff4672", false),
	}

	_, err := miniprompt.Input{
		Theme:       theme,
		Label:       "Name",
		Placeholder: "nxkh4ng",
		Validate: func(s string) error {
			if strings.TrimSpace(s) == "" {
				return errors.New("name can not be empty")
			}
			return nil
		},
	}.Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
