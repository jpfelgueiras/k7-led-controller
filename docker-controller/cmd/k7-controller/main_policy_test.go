package main

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/config"
)

func TestDataDirForeignOwnerOverrideIsExplicitlyLogged(t *testing.T) {
	var output bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&output, nil))
	logDataDirectoryPolicy(logger, config.Config{DataDirAllowForeignOwner: true})
	if !strings.Contains(output.String(), "foreign-owner override enabled") || !strings.Contains(output.String(), "only ownership mismatch is ignored") {
		t.Fatalf("override warning did not explain its scope: %q", output.String())
	}

	output.Reset()
	logDataDirectoryPolicy(logger, config.Config{})
	if output.Len() != 0 {
		t.Fatalf("disabled override unexpectedly logged a warning: %q", output.String())
	}
}
