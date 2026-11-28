package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/vasfvitor/nanci/internal/foundation/buildinfo"
)

// NewRootCommand builds a fresh *cobra.Command tree from the given env.
// A fresh tree is built per Execute call so that repeated invocations
// (and tests) don't share cobra state.
func NewRootCommand(env CommandEnv) *cobra.Command {
	if env.JSON == nil {
		env.JSON = new(bool)
	}
	root := &cobra.Command{
		Use:   "nanci",
		Short: "CLI para sincronização de XMLs de NFS-e Nacional, NF-e e CT-e",
		Long: `nanci (nfse-sync) sincroniza documentos fiscais usando certificado digital A1.

Com "nanci nfse", baixa NFS-e da API ADN (NFS-e Nacional), com extração de
retenções e relatórios.

Com "nanci nfe", baixa NF-e (modelo 55) da distribuição DF-e da SEFAZ e
registra a manifestação do destinatário.

Com "nanci cte", baixa CT-e, CT-e OS e GTV-e (modelos 57, 67 e 64) da
distribuição DF-e da SEFAZ.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
		SilenceUsage:          true,
		SilenceErrors:         true,
		DisableFlagsInUseLine: true,
		DisableSuggestions:    true,
	}
	// --version lets the person compare the CLI with "Sobre o Nanci" in the
	// app: the CLI is a separate download and does not update with the app.
	root.Version = buildinfo.Version
	root.SetVersionTemplate(fmt.Sprintf("nanci %s (commit %s, %s)\n", buildinfo.Version, buildinfo.Commit, buildinfo.Date))
	root.Flags().Bool("version", false, "Mostra a versão do nanci")
	root.SetOut(env.Stdout)
	root.SetErr(env.Stderr)
	root.PersistentFlags().BoolVarP(env.Verbose, "verbose", "v", false, "Habilita log detalhado (debug)")
	root.PersistentFlags().BoolVar(env.Trace, "trace", false, "Habilita log de rastreamento extremo (trace); NANCI_TRACE=1 tem o mesmo efeito")
	root.PersistentFlags().BoolVar(env.JSON, "json", false, "Escreve o resultado como JSON no stdout e os erros como JSON no stderr (para scripts e agentes de IA)")

	root.AddCommand(newInitCommand(env))
	root.AddCommand(newCompanyCommand(env))
	root.AddCommand(newCredentialCommand(env))
	root.AddCommand(newCTeCommand(env))
	root.AddCommand(newNFeCommand(env))
	root.AddCommand(newNFSeCommand(env))
	// The NFS-e commands lived at the top level before `nanci nfse`.
	root.AddCommand(legacyNFSeCommand(env, newExportCommand(env)))
	root.AddCommand(legacyNFSeCommand(env, newListCommand(env)))
	root.AddCommand(legacyNFSeCommand(env, newPullCommand(env)))
	root.AddCommand(legacyNFSeCommand(env, newResetCommand(env)))
	root.AddCommand(legacyNFSeCommand(env, newStatusCommand(env)))
	return root
}
