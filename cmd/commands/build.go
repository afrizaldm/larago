package commands

import (
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"simple-api/config"
	"strings"
	"time"

	"github.com/urfave/cli/v2"
)

var BuildCommand cli.Command = cli.Command{
	Name:  "build",
	Usage: "Build the application binary",
	Action: func(c *cli.Context) error {
		start := time.Now()
		log.Println("Building...")

		if err := os.MkdirAll("build", 0755); err != nil {
			return err
		}

		appConfig := config.AppInstance()
		filename := filepath.Join("build", appConfig.APP_NAME)
		if runtime.GOOS == "windows" {
			filename += ".exe"
		}

		version, buildTime := buildVersion()
		ldflags := fmt.Sprintf("-X main.version=%s -X main.buildTime=%s", version, buildTime)

		cmd := exec.Command("go", "build", "-ldflags", ldflags, "-o", filename, "./cmd/main.go")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			return err
		}

		if err := copyDir(appConfig.APP_PUBLIC, filepath.Join("build", appConfig.APP_PUBLIC)); err != nil && !os.IsNotExist(err) {
			return err
		}

		log.Println("Build successful in", time.Since(start))
		return nil
	},
}

// buildVersion gets the git version + UTC time; falls back to "dev" when git is absent.
func buildVersion() (string, string) {
	version := "dev"
	if out, err := exec.Command("git", "describe", "--tags", "--always", "--dirty").Output(); err == nil {
		if v := strings.TrimSpace(string(out)); v != "" {
			version = v
		}
	}
	return version, time.Now().UTC().Format(time.RFC3339)
}

// copyDir copies a folder portably, without xcopy.
func copyDir(src string, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return nil
	}

	if err := os.MkdirAll(dst, 0755); err != nil {
		return err
	}

	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		srcPath := filepath.Join(src, entry.Name())
		dstPath := filepath.Join(dst, entry.Name())
		if entry.IsDir() {
			if err := copyDir(srcPath, dstPath); err != nil {
				return err
			}
			continue
		}

		from, err := os.Open(srcPath)
		if err != nil {
			return err
		}

		to, err := os.Create(dstPath)
		if err != nil {
			from.Close()
			return err
		}

		_, copyErr := io.Copy(to, from)
		from.Close()
		to.Close()
		if copyErr != nil {
			return copyErr
		}
	}

	return nil
}
