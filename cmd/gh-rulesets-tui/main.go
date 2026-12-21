package main

import (
	"os"

	"github.com/wallentx/gh-rulesets-tui/internal/app"
)

func main() {
	os.Exit(app.Run(os.Args))
}
