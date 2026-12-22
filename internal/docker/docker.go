// Package docker abstracts running docker commands so callers can be tested without Docker.
package docker

import (
	"bytes"
	"os/exec"
	"strings"
)

// Runner runs the docker CLI with the given arguments, optionally feeding stdin.
type Runner interface {
	Run(stdin string, args ...string) (stdout, stderr string, err error)
}

// CLI runs the real docker binary.
type CLI struct{}

func (CLI) Run(stdin string, args ...string) (string, string, error) {
	cmd := exec.Command("docker", args...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}
