package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/vasfvitor/nanci/internal/app"
	"github.com/vasfvitor/nanci/internal/company"
	"github.com/vasfvitor/nanci/internal/dfe"
	cnpjpkg "github.com/vasfvitor/nanci/internal/foundation/cnpj"
	"github.com/vasfvitor/nanci/internal/syncstate"
)

// newCompanyCommand builds the `company` subcommand tree from the given env.
// All flag vars are local to this constructor; the four leaves (add, list,
// assign-credential, ...) share the env.AppFactory seam to reach the app.
func newCompanyCommand(env CommandEnv) *cobra.Command {
	companyCmd := &cobra.Command{
		Use:   "company",
		Short: "Gerencia empresas (contribuintes)",
	}

	companyCmd.AddCommand(newCompanyAddCmd(env))
	companyCmd.AddCommand(newCompanyUpdateCmd(env))
	companyCmd.AddCommand(newCompanyListCmd(env))
	companyCmd.AddCommand(newCompanyAssignCredentialCmd(env))
	return companyCmd
}

// printCompanyJSON prints the company as stored now: the --json answer of the
// commands that write one.
func printCompanyJSON(ctx context.Context, out io.Writer, application *app.App, rawCNPJ string) error {
	c, err := application.Companies.CompanyByCNPJ(ctx, rawCNPJ)
	if err != nil {
		return fmt.Errorf("erro ao ler empresa: %w", err)
	}
	return printJSON(out, newCompanyOutput(*c))
}

func newCompanyAddCmd(env CommandEnv) *cobra.Command {
	var (
		cnpj            string
		name            string
		cert            string
		envName         string
		uf              string
		credentialID    string
		credentialLabel string
		syncStartPolicy string
		syncStartDate   string
		last12Months    bool
		last5Years      bool
	)
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Adiciona uma nova empresa",
		RunE: func(cmd *cobra.Command, args []string) error {
			environment, err := dfe.ParseEnvironment(envName)
			if err != nil {
				return fmt.Errorf("erro no ambiente: %w", err)
			}
			rawSyncStartPolicy, rawSyncStartDate := resolveCompanySyncStartFlags(syncStartPolicy, syncStartDate, last12Months, last5Years)
			policy, date, err := company.ParseSyncStartPolicyInput(rawSyncStartPolicy, rawSyncStartDate)
			if err != nil {
				return fmt.Errorf("erro na política de sincronização: %w", err)
			}

			application, cleanup, err := env.AppFactory(cmd.Context())
			if err != nil {
				return fmt.Errorf("inicializar: %w", err)
			}
			defer cleanup()

			if err := application.Companies.AddCompany(cmd.Context(), company.AddCompanyInput{
				CNPJ:            cnpj,
				Name:            name,
				CredentialID:    credentialID,
				CredentialLabel: credentialLabel,
				CertPath:        cert,
				Environment:     environment,
				UF:              uf,
				SyncStartPolicy: policy,
				SyncStartDate:   date,
			}); err != nil {
				return fmt.Errorf("erro ao adicionar empresa: %w", err)
			}

			if env.jsonOutput() {
				return printCompanyJSON(cmd.Context(), cmd.OutOrStdout(), application, cnpj)
			}
			cleanedCNPJ := cnpjpkg.Clean(cnpj)
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Empresa '%s' (%s) adicionada com sucesso.\n", name, cnpjpkg.Format(cleanedCNPJ))
			return nil
		},
	}
	cmd.Flags().StringVarP(&cnpj, "cnpj", "c", "", "CNPJ da empresa, numérico ou alfanumérico, com DV válido")
	cmd.Flags().StringVarP(&name, "name", "n", "", "Nome ou Razão Social")
	cmd.Flags().StringVarP(&cert, "cert", "p", "", "Caminho para o certificado .pfx/.p12")
	cmd.Flags().StringVar(&credentialID, "credential-id", "", "ID de uma credencial existente")
	cmd.Flags().StringVar(&credentialLabel, "credential-label", "", "Rótulo da nova credencial quando criada inline")
	cmd.Flags().StringVarP(&envName, "env", "e", "producao", "Ambiente: producao ou producao_restrita (testes)")
	cmd.Flags().StringVar(&uf, "uf", "", "Sigla da UF da empresa (ex.: SP), usada na distribuição de NF-e")
	cmd.Flags().StringVar(&syncStartPolicy, "sync-start-policy", "from_now", "Política inicial: all, since_date ou from_now")
	cmd.Flags().StringVar(&syncStartDate, "sync-start-date", "", "Data de corte inicial YYYY-MM-DD para since_date")
	cmd.Flags().BoolVar(&last12Months, "last-12-months", false, "Atalho para importar somente os últimos 12 meses no primeiro sync")
	cmd.Flags().BoolVar(&last5Years, "last-5-years", false, "Atalho para importar somente os últimos 5 anos no primeiro sync")
	_ = cmd.MarkFlagRequired("cnpj")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

// newCompanyUpdateCmd changes the name, environment, UF or NFS-e start
// policy of a company. Flags left out keep the stored value.
func newCompanyUpdateCmd(env CommandEnv) *cobra.Command {
	var (
		cnpj            string
		name            string
		envName         string
		uf              string
		syncStartPolicy string
		syncStartDate   string
		last12Months    bool
		last5Years      bool
	)
	cmd := &cobra.Command{
		Use:   "update",
		Short: "Atualiza nome, ambiente, UF ou data inicial da NFS-e de uma empresa",
		Long: "Atualiza os dados da empresa; as flags omitidas mantêm o valor atual. A política e a data inicial " +
			"da NFS-e só mudam enquanto a sincronização da NFS-e não começou, ou depois de `nanci nfse reset --confirmar`.",
		RunE: func(cmd *cobra.Command, args []string) error {
			var environment dfe.Environment
			if cmd.Flags().Changed("env") {
				parsed, err := dfe.ParseEnvironment(envName)
				if err != nil {
					return fmt.Errorf("erro no ambiente: %w", err)
				}
				environment = parsed
			}
			flags := cmd.Flags()
			changeStart := flags.Changed("sync-start-policy") || flags.Changed("sync-start-date") || last12Months || last5Years
			var startPolicy syncstate.SyncStartPolicy
			var startDate *time.Time
			if changeStart {
				rawPolicy := syncStartPolicy
				// A date alone means since_date.
				if !flags.Changed("sync-start-policy") && syncStartDate != "" {
					rawPolicy = string(syncstate.SyncStartPolicySinceDate)
				}
				rawPolicy, rawDate := resolveCompanySyncStartFlags(rawPolicy, syncStartDate, last12Months, last5Years)
				parsedPolicy, parsedDate, err := company.ParseSyncStartPolicyInput(rawPolicy, rawDate)
				if err != nil {
					return fmt.Errorf("erro na política de sincronização: %w", err)
				}
				startPolicy, startDate = parsedPolicy, parsedDate
			}

			application, cleanup, err := env.AppFactory(cmd.Context())
			if err != nil {
				return fmt.Errorf("inicializar: %w", err)
			}
			defer cleanup()

			current, err := application.Companies.CompanyByCNPJ(cmd.Context(), cnpj)
			if err != nil {
				return fmt.Errorf("erro ao atualizar empresa: %w", err)
			}
			input := company.UpdateCompanyInput{
				CNPJ:            current.CNPJ,
				Name:            current.Name,
				Environment:     current.Environment,
				UF:              current.UF,
				SyncStartPolicy: current.SyncStartPolicy,
				SyncStartDate:   current.SyncStartDate,
			}
			if cmd.Flags().Changed("name") {
				input.Name = name
			}
			if cmd.Flags().Changed("env") {
				input.Environment = environment
			}
			if cmd.Flags().Changed("uf") {
				input.UF = uf
			}
			if changeStart {
				input.SyncStartPolicy = startPolicy
				input.SyncStartDate = startDate
			}

			if err := application.Companies.UpdateCompany(cmd.Context(), input); err != nil {
				if errors.Is(err, company.ErrSyncStartPolicyLocked) {
					return fmt.Errorf("erro ao atualizar empresa: %w; rode `nanci nfse reset -c %s --confirmar` antes", err, current.CNPJ)
				}
				return fmt.Errorf("erro ao atualizar empresa: %w", err)
			}
			if env.jsonOutput() {
				return printCompanyJSON(cmd.Context(), cmd.OutOrStdout(), application, current.CNPJ)
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Empresa %s atualizada com sucesso.\n", cnpjpkg.Format(current.CNPJ))
			return nil
		},
	}
	cmd.Flags().StringVarP(&cnpj, "cnpj", "c", "", "CNPJ da empresa")
	cmd.Flags().StringVarP(&name, "name", "n", "", "Novo nome ou Razão Social")
	cmd.Flags().StringVarP(&envName, "env", "e", "", "Novo ambiente: producao ou producao_restrita")
	cmd.Flags().StringVar(&uf, "uf", "", "Sigla da UF da empresa (ex.: SP); vazio remove")
	cmd.Flags().StringVar(&syncStartPolicy, "sync-start-policy", "", "Nova política inicial da NFS-e: all, since_date ou from_now")
	cmd.Flags().StringVar(&syncStartDate, "sync-start-date", "", "Nova data de corte YYYY-MM-DD; sozinha, implica since_date")
	cmd.Flags().BoolVar(&last12Months, "last-12-months", false, "Atalho para importar somente os últimos 12 meses no primeiro sync")
	cmd.Flags().BoolVar(&last5Years, "last-5-years", false, "Atalho para importar somente os últimos 5 anos no primeiro sync")
	_ = cmd.MarkFlagRequired("cnpj")
	return cmd
}

func newCompanyListCmd(env CommandEnv) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "list",
		Short: "Lista todas as empresas",
		RunE: func(cmd *cobra.Command, args []string) error {
			application, cleanup, err := env.AppFactory(cmd.Context())
			if err != nil {
				return fmt.Errorf("inicializar: %w", err)
			}
			defer cleanup()

			companies, err := application.Companies.ListCompanies(cmd.Context())
			if err != nil {
				return fmt.Errorf("erro ao listar empresas: %w", err)
			}

			if env.jsonOutput() {
				rows := make([]companyOutput, 0, len(companies))
				for _, c := range companies {
					rows = append(rows, newCompanyOutput(c))
				}
				return printJSON(cmd.OutOrStdout(), rows)
			}

			if len(companies) == 0 {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), "Nenhuma empresa cadastrada.")
				return nil
			}

			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintf(out, "%-20s %-24s %-18s %-18s %-3s\n", "CNPJ", "Nome", "Credencial", "Ambiente", "UF")
			_, _ = fmt.Fprintln(out, "------------------------------------------------------------------------------------------------")
			for _, c := range companies {
				_, _ = fmt.Fprintf(out, "%-20s %-24s %-18s %-18s %-3s\n", cnpjpkg.Format(c.CNPJ), c.Name, c.CredentialLabel, c.Environment, c.UF)
			}
			return nil
		},
	}
	return cmd
}

func newCompanyAssignCredentialCmd(env CommandEnv) *cobra.Command {
	var (
		cnpj         string
		credentialID string
	)
	cmd := &cobra.Command{
		Use:   "assign-credential",
		Short: "Atribui uma credencial existente a uma empresa",
		RunE: func(cmd *cobra.Command, args []string) error {
			application, cleanup, err := env.AppFactory(cmd.Context())
			if err != nil {
				return fmt.Errorf("inicializar: %w", err)
			}
			defer cleanup()

			if err := application.Companies.AssignCredentialToCompany(cmd.Context(), company.AssignCredentialInput{
				CompanyCNPJ:  cnpj,
				CredentialID: credentialID,
			}); err != nil {
				return fmt.Errorf("erro ao atribuir credencial: %w", err)
			}
			if env.jsonOutput() {
				return printCompanyJSON(cmd.Context(), cmd.OutOrStdout(), application, cnpj)
			}

			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "Credencial atribuída com sucesso.")
			return nil
		},
	}
	cmd.Flags().StringVarP(&cnpj, "cnpj", "c", "", "CNPJ da empresa")
	cmd.Flags().StringVar(&credentialID, "credential-id", "", "ID da credencial")
	_ = cmd.MarkFlagRequired("cnpj")
	_ = cmd.MarkFlagRequired("credential-id")
	return cmd
}

// resolveCompanySyncStartFlags collapses the three shortcut flags
// (last-12-months, last-5-years) into the since_date policy.
func resolveCompanySyncStartFlags(policy, date string, last12Months, last5Years bool) (string, string) {
	now := time.Now()
	switch {
	case last12Months:
		return "since_date", now.AddDate(-1, 0, 0).Format("2006-01-02")
	case last5Years:
		return "since_date", now.AddDate(-5, 0, 0).Format("2006-01-02")
	default:
		return policy, date
	}
}
