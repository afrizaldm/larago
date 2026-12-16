package commands

import (
	"os"
	"os/exec"

	"github.com/urfave/cli/v2"
)

var ServeCommand cli.Command = cli.Command{
	Name:  "serve",
	Usage: "Run the application in development mode",
	Action: func(c *cli.Context) error {
		cmd := exec.Command("go", "run", "./cmd/main.go")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmd.Stdin = os.Stdin
		return cmd.Run()
	},
}
