package integration

import (
	"bytes"
	"context"
	"ipcr/internal/app"
	"ipcr/internal/multiplexapp"
	"ipcr/internal/nestedapp"
	"ipcr/internal/probeapp"
	"ipcr/internal/thermoapp"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The commands printed by --examples must work as shown.
func TestExamplesRun(t *testing.T) {
	dir := t.TempDir()
	for name, run := range map[string]runFunc{
		"ipcr": app.RunContext, "ipcr-multiplex": multiplexapp.RunContext, "ipcr-probe": probeapp.RunContext,
		"ipcr-nested": nestedapp.RunContext, "ipcr-thermo": thermoapp.RunContext,
	} {
		var help, errB bytes.Buffer
		if code := run(context.Background(), []string{"--examples"}, &help, &errB); code != 0 {
			t.Fatalf("%s --examples: exit %d", name, code)
		}
		_, cmd, _ := strings.Cut(help.String(), "Example:\n")
		cmd, _, _ = strings.Cut(cmd, "\n\n")
		if strings.Contains(cmd, "\\ ") {
			t.Errorf("%s: a space after a backslash breaks the command:\n%s", name, cmd)
		}
		args := strings.Fields(strings.ReplaceAll(cmd, "\\\n", " "))[1:]
		for i, a := range args {
			data := ""
			switch filepath.Ext(a) {
			case ".gz":
				data = ">s\nACGT\n"
			case ".tsv":
				data = "p\tACGTACGTAC\tTTGGCCAATT\n"
			default:
				continue
			}
			args[i] = filepath.Join(dir, a)
			if err := os.WriteFile(args[i], []byte(data), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		errB.Reset()
		if code := run(context.Background(), args, &help, &errB); code != 0 {
			t.Errorf("%s example: exit %d: %s", name, code, errB.String())
		}
	}
}
