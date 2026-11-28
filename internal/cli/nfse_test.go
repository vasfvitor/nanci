package cli

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// TestNFSe_LegacyNameWarnsOnStderr checks that an NFS-e command still runs by
// its old top-level name and says on stderr that it moved under `nfse`.
func TestNFSe_LegacyNameWarnsOnStderr(t *testing.T) {
	env := newNFeTestRoot(t)
	var errOut bytes.Buffer
	env.root.SetErr(&errOut)
	if err := env.run("status", "-c", nfeTestCNPJ); err != nil {
		t.Fatalf("status: %v", err)
	}
	if !strings.Contains(env.out.String(), "Status NFS-e para:") {
		t.Errorf("stdout = %q, want the NFS-e status", env.out.String())
	}
	if want := `Aviso: "nanci status" agora é "nanci nfse status"`; !strings.Contains(errOut.String(), want) {
		t.Errorf("stderr = %q, want it to contain %q", errOut.String(), want)
	}
	if strings.Contains(env.out.String(), "Aviso") {
		t.Errorf("the warning reached stdout: %q", env.out.String())
	}
}

// TestNFSe_LegacyNameWithJSON checks that with --json stdout holds only the
// result and the warning is one JSON log record on stderr.
func TestNFSe_LegacyNameWithJSON(t *testing.T) {
	cases := [][]string{
		{"status", "-c", nfeTestCNPJ, "--json"},
		// export is a group: the warning comes from its PersistentPreRun.
		{"export", "csv", "-c", nfeTestCNPJ, "-o", filepath.Join(t.TempDir(), "out.csv"), "--json"},
	}
	for _, args := range cases {
		t.Run(args[0], func(t *testing.T) {
			env := newNFeTestRoot(t)
			var errOut bytes.Buffer
			env.root.SetErr(&errOut)
			if err := env.run(args...); err != nil {
				t.Fatalf("%v: %v", args, err)
			}
			var result map[string]any
			decodeJSONOutput(t, env.out, &result)

			var record struct {
				Level       string `json:"level"`
				Msg         string `json:"msg"`
				Command     string `json:"command"`
				Replacement string `json:"replacement"`
			}
			if err := json.Unmarshal(errOut.Bytes(), &record); err != nil {
				t.Fatalf("stderr is not one JSON record: %v\n%s", err, errOut.String())
			}
			if record.Level != "WARN" || record.Command != "nanci "+args[0] || record.Replacement != "nanci nfse "+args[0] {
				t.Errorf("warning = %+v", record)
			}
			// msg is for a person reading the log: it names the new command.
			if !strings.Contains(record.Msg, `"nanci nfse `+args[0]+`"`) {
				t.Errorf("msg = %q, want it to name the new command", record.Msg)
			}
		})
	}
}

// TestNFSe_NewNameDoesNotWarn checks that `nanci nfse ...` runs quietly.
func TestNFSe_NewNameDoesNotWarn(t *testing.T) {
	env := newNFeTestRoot(t)
	var errOut bytes.Buffer
	env.root.SetErr(&errOut)
	if err := env.run("nfse", "status", "-c", nfeTestCNPJ); err != nil {
		t.Fatalf("nfse status: %v", err)
	}
	if errOut.Len() != 0 {
		t.Errorf("stderr = %q, want empty", errOut.String())
	}
}

// TestNFSe_Help checks that the help lists the NFS-e commands under `nfse`
// and no longer at the top level.
func TestNFSe_Help(t *testing.T) {
	names := []string{"pull", "status", "list", "export", "reset"}

	env := newNFeTestRoot(t)
	if err := env.run("--help"); err != nil {
		t.Fatalf("--help: %v", err)
	}
	commands := helpCommandNames(env.out.String())
	if !commands["nfse"] {
		t.Errorf("nanci --help does not list nfse:\n%s", env.out.String())
	}
	for _, name := range names {
		if commands[name] {
			t.Errorf("nanci --help still lists %q at the top level", name)
		}
	}

	env = newNFeTestRoot(t)
	if err := env.run("nfse", "--help"); err != nil {
		t.Fatalf("nfse --help: %v", err)
	}
	commands = helpCommandNames(env.out.String())
	for _, name := range names {
		if !commands[name] {
			t.Errorf("nanci nfse --help does not list %q:\n%s", name, env.out.String())
		}
	}
}

// helpCommandNames returns the first word of each line of the "Available
// Commands" section of a Cobra help text.
func helpCommandNames(help string) map[string]bool {
	names := map[string]bool{}
	_, section, found := strings.Cut(help, "Available Commands:\n")
	if !found {
		return names
	}
	for _, line := range strings.Split(section, "\n") {
		if strings.TrimSpace(line) == "" {
			break
		}
		names[strings.Fields(line)[0]] = true
	}
	return names
}
