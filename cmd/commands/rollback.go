package commands

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"simple-api/config"
	"simple-api/database/migrations"
	"simple-api/database/migrator"

	"github.com/urfave/cli/v2"
)

// errRollbackNeedsForce is returned when rollback has no interactive answer and
// was not forced. Refusing beats blocking a deploy on a stdin nobody writes to.
var errRollbackNeedsForce = errors.New("no confirmation on stdin; pass --force to roll back without a prompt")

// confirmRollback asks for a y/n answer. An empty or closed stdin is treated as
// a refusal, so a non-interactive run cannot hang waiting for input.
func confirmRollback(reader io.Reader) (bool, error) {
	if reader == nil {
		return false, errRollbackNeedsForce
	}

	fmt.Print("Roll back the last batch of migrations? [y/N] ")

	line, err := bufio.NewReader(reader).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	if line == "" {
		return false, errRollbackNeedsForce
	}

	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true, nil
	}
	return false, nil
}

var RollbackCommand cli.Command = cli.Command{
	Name:  "migrate:rollback",
	Usage: "Roll back the last batch of migrations",
	Flags: []cli.Flag{
		&cli.BoolFlag{Name: "force", Usage: "Run in production or skip the confirmation prompt"},
	},
	Action: func(c *cli.Context) error {
		if err := productionGuard(config.AppInstance().APP_ENV, c.Bool("force")); err != nil {
			return err
		}

		if !c.Bool("force") {
			confirmed, err := confirmRollback(c.App.Reader)
			if err != nil {
				return err
			}
			if !confirmed {
				fmt.Println("Rollback cancelled.")
				return nil
			}
		}

		db := mustDatabase()

		rolled, err := migrator.Down(db.DB, migrations.All())
		if err != nil {
			return err
		}

		if len(rolled) == 0 {
			fmt.Println("Nothing to roll back.")
			return nil
		}

		for _, version := range rolled {
			fmt.Println("Rolled back:", version)
		}
		return nil
	},
}
