package commands

import (
	"fmt"
	"os"
	"text/tabwriter"

	"simple-api/database/migrations"
	"simple-api/database/migrator"

	"github.com/urfave/cli/v2"
)

var MigrateStatusCommand cli.Command = cli.Command{
	Name:  "migrate:status",
	Usage: "Show migration status",
	Action: func(c *cli.Context) error {
		db := mustDatabase()

		entries, err := migrator.Status(db.DB, migrations.All())
		if err != nil {
			return err
		}

		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "MIGRATION\tBATCH\tSTATUS")
		for _, entry := range entries {
			status := "pending"
			batch := "-"
			if entry.Applied {
				status = "applied"
				batch = fmt.Sprintf("%d", entry.Batch)
			}
			fmt.Fprintf(w, "%s\t%s\t%s\n", entry.Version, batch, status)
		}
		return w.Flush()
	},
}
