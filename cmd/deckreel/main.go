package main

import (
	"fmt"
	"os"

	"deckreel/internal/app"
)

func main() {
	if err := app.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}
