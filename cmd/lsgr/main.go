// Command lsgr lists folders in groups, without moving them.
package main

import (
	"os"

	"github.com/Maderaojen/foruli/internal/cli"
)

func main() { os.Exit(cli.Run(os.Args[1:])) }
