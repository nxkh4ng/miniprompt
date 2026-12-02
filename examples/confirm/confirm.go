package main

import (
	"fmt"
	"os"

	"github.com/nxkh4ng/miniprompt"
)

func main() {
	ok, err := miniprompt.Confirm{
		Label:   "Continue",
		Default: true,
	}.Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if !ok {
		fmt.Println("Aborted")
		return
	} else {
		fmt.Println("Proceeding")
	}
}
