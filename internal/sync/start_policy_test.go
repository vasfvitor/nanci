package sync

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/vasfvitor/nanci/internal/company"
	"github.com/vasfvitor/nanci/internal/credential"
	"github.com/vasfvitor/nanci/internal/syncstate"
)

// blockingPasswords holds the password prompt until release is closed.
type blockingPasswords struct{ asked, release chan struct{} }

func (p *blockingPasswords) GetCertPassword(context.Context, CertPasswordRequest) ([]byte, error) {
	close(p.asked)
	<-p.release
	return []byte("secret"), nil
}

// usedStartDate makes the pull record the start date it ran with and create
// the NFS-e cursor, as the first sync does.
func usedStartDate(t *testing.T, used *string) {
	t.Helper()
	original := newSyncRunner
	t.Cleanup(func() { newSyncRunner = original })
	newSyncRunner = func(st *Store, src Source, _ *slog.Logger) syncRunner {
		return syncRunnerStub{sync: func(ctx context.Context, c *company.Company, _ *credential.Credential, _ string, _ syncstate.SyncMode, _ syncstate.ProgressFunc) error {
			*used = c.SyncStartDate.Format(time.DateOnly)
			_, err := st.GetOrCreateState(ctx, syncstate.GetOrCreateSyncStateParams{CompanyID: c.ID, Source: src.Kind(), Environment: c.Environment, ConsultationCNPJ: c.CNPJ})
			return err
		}}
	}
}

func startPolicyTestCompanies(t *testing.T, mgr *Manager, comp *company.Company) *company.Manager {
	t.Helper()
	if _, err := mgr.SyncRepo.db.ExecContext(context.Background(),
		`UPDATE companies SET sync_start_policy = 'since_date', sync_start_date = '2026-01-01' WHERE id = ?`, string(comp.ID)); err != nil {
		t.Fatal(err)
	}
	companies := company.NewManager(company.NewStore(mgr.SyncRepo.db), credential.NewStore(mgr.SyncRepo.db), mgr.SyncRepo)
	companies.Sources = mgr
	return companies
}

func moveStartDate(ctx context.Context, companies *company.Manager, comp *company.Company) error {
	date := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	return companies.UpdateCompany(ctx, company.UpdateCompanyInput{
		CNPJ: comp.CNPJ, Name: comp.Name, Environment: comp.Environment,
		SyncStartPolicy: syncstate.SyncStartPolicySinceDate, SyncStartDate: &date,
	})
}

// TestUpdateCompanyRefusesANewStartDateDuringAPull: a pull waiting at the
// password prompt has read the start date but not created its cursor yet.
// Changing the date then would make it skip the documents of the new range.
func TestUpdateCompanyRefusesANewStartDateDuringAPull(t *testing.T) {
	ctx := context.Background()
	passwords := &blockingPasswords{asked: make(chan struct{}), release: make(chan struct{})}
	mgr, comp := newPullTestManager(t, passwords)
	companies := startPolicyTestCompanies(t, mgr, comp)
	var used string
	usedStartDate(t, &used)

	done := make(chan error, 1)
	go func() {
		_, err := mgr.Pull(ctx, PullInput{CNPJ: comp.CNPJ})
		done <- err
	}()
	<-passwords.asked

	err := moveStartDate(ctx, companies, comp)
	close(passwords.release)
	if pullErr := <-done; pullErr != nil {
		t.Fatalf("Pull: %v", pullErr)
	}
	if !errors.Is(err, ErrSyncRunning) {
		t.Fatalf("UpdateCompany during the pull = %v, want ErrSyncRunning", err)
	}
	stored, err := companies.CompanyByCNPJ(ctx, comp.CNPJ)
	if err != nil {
		t.Fatal(err)
	}
	if got := stored.SyncStartDate.Format(time.DateOnly); got != "2026-01-01" || used != "2026-01-01" {
		t.Errorf("stored start date %s, pull used %s; want both 2026-01-01", got, used)
	}
}

// staleFirstRead returns the company as it was, then lets update run before
// the pull goes on, as an update between the pull's first read and its hold.
type staleFirstRead struct {
	companyProvider
	update func()
	done   bool
}

func (p *staleFirstRead) CompanyByCNPJ(ctx context.Context, cnpj string) (*company.Company, error) {
	c, err := p.companyProvider.CompanyByCNPJ(ctx, cnpj)
	if !p.done {
		p.done = true
		p.update()
	}
	return c, err
}

// TestPullRunsWithTheStartDateStoredWhenItHoldsTheSource: an update that
// lands between the pull's first read of the company and its hold on the
// source must be the date the pull runs with.
func TestPullRunsWithTheStartDateStoredWhenItHoldsTheSource(t *testing.T) {
	ctx := context.Background()
	mgr, comp := newPullTestManager(t, &countingProvider{})
	companies := startPolicyTestCompanies(t, mgr, comp)
	var used string
	usedStartDate(t, &used)
	mgr.CompanyProvider = &staleFirstRead{companyProvider: mgr.CompanyProvider, update: func() {
		if err := moveStartDate(ctx, companies, comp); err != nil {
			t.Errorf("UpdateCompany before the hold: %v", err)
		}
	}}

	if _, err := mgr.Pull(ctx, PullInput{CNPJ: comp.CNPJ}); err != nil {
		t.Fatalf("Pull: %v", err)
	}
	if used != "2024-01-01" {
		t.Errorf("pull used %s, want the 2024-01-01 stored before it held the source", used)
	}
}
