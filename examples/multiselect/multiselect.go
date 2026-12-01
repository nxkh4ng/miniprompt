package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/nxkh4ng/miniprompt"
)

func main() {
	genres := []string{
		"Classic", "Metal", "Pop",
		"Breakcore", "Hi-tech", "Midtempo",
		"Dubstep", "Hip-hop", "Jazz",
	}

	picked, err := miniprompt.MultiSelect[string]{
		Label:    "Music genres",
		MaxItems: 5,
		Options:  genres,
		Validate: func(s []string) error {
			if len(s) == 0 {
				return errors.New("choose at least 1 genre")
			}
			if len(s) > 3 {
				return errors.New("choose at most 3 genres")
			}
			return nil
		},
	}.Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	fmt.Printf("Genres: %q\n", picked)
}
