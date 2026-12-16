package commands

import (
	"os"
	"os/exec"

	"github.com/urfave/cli/v2"
)

var TestCommand cli.Command = cli.Command{
	Name:  "test",
	Usage: "Run tests",
	Action: func(c *cli.Context) error {
		cmd := exec.Command("go", "test", "./...")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	},
}
