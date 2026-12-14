// Command smc is the social media CLI.
package main

import (
	"os"

	"github.com/HsnSaboor/social-media-cli/internal/cli"
)

func main() {
	os.Exit(cli.Execute())
}
