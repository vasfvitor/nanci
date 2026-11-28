package cli

import (
	"fmt"
	"io"
	"log/slog"

	"github.com/spf13/cobra"
)

// newNFSeCommand builds the `nfse` subcommand tree, the NFS-e counterpart of
// `nfe` and `cte`. Each leaf keeps its own --cnpj flag.
func newNFSeCommand(env CommandEnv) *cobra.Command {
	nfseCmd := &cobra.Command{
		Use:   "nfse",
		Short: "Sincroniza, lista, exporta e redefine NFS-e da API ADN (NFS-e Nacional)",
	}
	nfseCmd.AddCommand(newPullCommand(env))
	nfseCmd.AddCommand(newStatusCommand(env))
	nfseCmd.AddCommand(newListCommand(env))
	nfseCmd.AddCommand(newExportCommand(env))
	nfseCmd.AddCommand(newResetCommand(env))
	return nfseCmd
}

// legacyNFSeCommand keeps an NFS-e command reachable by its old top-level
// name (`nanci pull` for `nanci nfse pull`), hidden from the help, with a
// warning on stderr. Cobra's Deprecated field is not used: it prints in
// English to the root's out writer, which is stdout and would break --json.
//
// Cobra runs only the nearest PersistentPreRun, so a hook added to the root
// later would not run for these commands: call it from here too.
func legacyNFSeCommand(env CommandEnv, cmd *cobra.Command) *cobra.Command {
	cmd.Hidden = true
	cmd.PersistentPreRun = func(c *cobra.Command, args []string) {
		warnLegacyNFSeCommand(env, c.ErrOrStderr(), cmd.Name())
	}
	return cmd
}

// warnLegacyNFSeCommand writes the rename warning: a sentence in text mode,
// or a WARN log record with --json, so stderr stays JSON Lines.
func warnLegacyNFSeCommand(env CommandEnv, w io.Writer, name string) {
	replacement := "nanci nfse " + name
	msg := fmt.Sprintf("\"nanci %s\" agora é \"%s\"; o nome antigo sai numa próxima versão", name, replacement)
	if env.jsonOutput() {
		slog.New(slog.NewJSONHandler(w, nil)).Warn(msg,
			slog.String("command", "nanci "+name), slog.String("replacement", replacement))
		return
	}
	_, _ = fmt.Fprintf(w, "Aviso: %s.\n", msg)
}
