package services

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/texauhq/texau-v3-workflows/pkg/clients/edition"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/events"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/models"
	"github.com/texauhq/texau-v3-workflows/services/backend/entities/requests"
	backendErrors "github.com/texauhq/texau-v3-workflows/services/backend/errors"
)

type inviteSignupRepo struct {
	localAuthRepo
	byHash map[string]*models.WorkspaceInvite
}

func (r *inviteSignupRepo) GetWorkspaceInviteByAcceptanceTokenHash(ctx context.Context, hash string) (*models.WorkspaceInvite, error) {
	if r.byHash == nil {
		return nil, backendErrors.NewNotFoundError("Invite not found")
	}
	inv, ok := r.byHash[hash]
	if !ok || inv == nil {
		return nil, backendErrors.NewNotFoundError("Invite not found")
	}
	return inv, nil
}

func TestLocalSignup_ClosedAdmitsMatchingInviteToken(t *testing.T) {
	token, err := newInviteAcceptanceToken()
	require.NoError(t, err)
	repo := &inviteSignupRepo{
		localAuthRepo: localAuthRepo{total: 1},
		byHash: map[string]*models.WorkspaceInvite{
			hashInviteAcceptanceToken(token): {
				Email:     "b@x.io",
				ExpiresAt: time.Now().Add(time.Hour),
			},
		},
	}
	svc := newLocalAuthService(&repo.localAuthRepo)
	svc.repo = repo
	svc.config.AllowSignup = false
	svc.config.Features.AuthProvider = edition.AuthProviderLocal

	_, err = svc.LocalSignup(context.Background(), &requests.LocalSignupRequest{
		Email: "b@x.io", Password: "correct horse", Name: "Bea",
	})
	assert.Equal(t, backendErrors.CodeSignupClosed, domainCode(t, err))
	assert.Empty(t, repo.created)

	_, err = svc.LocalSignup(context.Background(), &requests.LocalSignupRequest{
		Email: "other@x.io", Password: "correct horse", Name: "Bea", InviteToken: token,
	})
	assert.Equal(t, backendErrors.CodeSignupClosed, domainCode(t, err), "token for a different email must not open signup")

	resp, err := svc.LocalSignup(context.Background(), &requests.LocalSignupRequest{
		Email: "b@x.io", Password: "correct horse", Name: "Bea", InviteToken: token,
	})
	require.NoError(t, err)
	assert.NotEmpty(t, resp.Token)
	require.Len(t, repo.created, 1)
	assert.Equal(t, "b@x.io", repo.created[0].Email)
}

func TestLocalLogin_FailureCapIsPerIPAndResets(t *testing.T) {
	repo := seedLoginUser(t, "correct horse", false)
	svc := newLocalAuthService(repo)
	redis := &memRedisClient{data: map[string]string{}}
	svc.redisClient = redis

	attacker := &requests.LocalLoginRequest{Email: "a@x.io", Password: "wrong horse", ClientIP: "203.0.113.8"}
	for i := 0; i < localAuthEmailAttemptLimit; i++ {
		_, err := svc.LocalLogin(context.Background(), attacker)
		assert.Equal(t, backendErrors.CodeInvalidCredentials, domainCode(t, err))
	}
	_, err := svc.LocalLogin(context.Background(), attacker)
	assert.Equal(t, backendErrors.CodeRateLimited, domainCode(t, err))

	victim, err := svc.LocalLogin(context.Background(), &requests.LocalLoginRequest{
		Email: "a@x.io", Password: "correct horse", ClientIP: "203.0.113.9",
	})
	require.NoError(t, err, "another IP must not inherit the attacker's failure bucket")
	assert.NotEmpty(t, victim.Token)

	// The victim's own bucket was empty, then success deleted it. A later failure
	// from that IP starts again at 1, which is the reset.
	_, err = svc.LocalLogin(context.Background(), &requests.LocalLoginRequest{
		Email: "a@x.io", Password: "wrong horse", ClientIP: "203.0.113.9",
	})
	assert.Equal(t, backendErrors.CodeInvalidCredentials, domainCode(t, err))
	n, err := redis.Get(context.Background(), localAuthFailKey("login", "a@x.io", "203.0.113.9"))
	require.NoError(t, err)
	assert.Equal(t, "1", n)
}

func TestLocalAuthFail_ConcurrentIncrementsCountEveryCall(t *testing.T) {
	svc := newLocalAuthService(&localAuthRepo{})
	redis := &memRedisClient{data: map[string]string{}}
	svc.redisClient = redis
	key := localAuthFailKey("login", "a@x.io", "203.0.113.8")

	const n = 20
	errCh := make(chan error, n)
	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go func() {
			defer wg.Done()
			errCh <- svc.localAuthFail(context.Background(), key)
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		require.NoError(t, err)
	}

	got, err := redis.Get(context.Background(), key)
	require.NoError(t, err)
	assert.Equal(t, "20", got, "IncrExpire must count a parallel burst, not collapse it to 1")
}

func TestLocalLogin_InvalidEmailDoesNotTouchRedis(t *testing.T) {
	svc := newLocalAuthService(&localAuthRepo{})
	redis := &memRedisClient{data: map[string]string{}}
	svc.redisClient = redis

	_, err := svc.LocalLogin(context.Background(), &requests.LocalLoginRequest{
		Email: strings.Repeat("a", 300) + "@x.io", Password: "wrong horse", ClientIP: "203.0.113.8",
	})
	assert.Equal(t, backendErrors.CodeValidationFailed, domainCode(t, err))
	assert.Empty(t, redis.data)
}

type inviteAuditRepo struct {
	localAuthRepo
	logs []models.AuditLog
}

func (r *inviteAuditRepo) CreateAuditLog(ctx context.Context, log models.AuditLog) error {
	r.logs = append(r.logs, log)
	return nil
}

func (r *inviteAuditRepo) GetUserByEmail(ctx context.Context, email string) (*models.User, error) {
	return &models.User{ID: "squatter", Email: email}, nil
}

func (r *inviteAuditRepo) GetWorkspaceByID(ctx context.Context, workspaceID string) (*models.Workspace, error) {
	return &models.Workspace{ID: workspaceID, Name: "Acme"}, nil
}

func (r *inviteAuditRepo) GetUserByID(ctx context.Context, id string) (*models.User, error) {
	return &models.User{ID: id, FirstName: "Ada", LastName: "Admin"}, nil
}

type noteProducer struct {
	*stubEventProducer
	got *events.NotificationPayload
}

func (p *noteProducer) PublishNotification(_ context.Context, n *events.NotificationPayload) error {
	p.got = n
	return nil
}

func TestLocalInvite_SecretNotInAuditOrListableID(t *testing.T) {
	token, err := newInviteAcceptanceToken()
	require.NoError(t, err)
	repo := &inviteAuditRepo{}
	svc := newLocalAuthService(&repo.localAuthRepo)
	svc.repo = repo
	svc.config.Features.AuthProvider = edition.AuthProviderLocal
	svc.config.FrontendURL = "http://localhost:3000"
	svc.eventProducer = &noteProducer{stubEventProducer: &stubEventProducer{}}

	link, err := svc.sendInviteNotification(context.Background(), "ws-1", tenancyInviteID, "cfo@acme.com", "ADMIN", "admin-1", "admin@acme.com", token)
	require.NoError(t, err)
	assert.Contains(t, link, token)
	assert.NotContains(t, link, tenancyInviteID)

	require.Len(t, repo.logs, 1)
	assert.Nil(t, repo.logs[0].AffectedUserID, "a pre-registered account must not be the notification target")
	details, ok := repo.logs[0].Details.(*map[string]interface{})
	require.True(t, ok)
	_, hasID := (*details)["InviteID"]
	assert.False(t, hasID, "audit details must not carry an acceptable id")
	for _, v := range *details {
		s, _ := v.(string)
		assert.NotContains(t, s, token)
	}

	require.NotNil(t, svc.eventProducer.(*noteProducer).got)
	assert.Equal(t, token, svc.eventProducer.(*noteProducer).got.AcceptanceToken, "the email payload still needs the secret")
	assert.Equal(t, tenancyInviteID, svc.eventProducer.(*noteProducer).got.InviteID)
}

func TestEnsureSelfHostSubscription_HealsMissingEntitlement(t *testing.T) {
	existing := &models.Subscription{ID: "sub-existing", WorkspaceId: "ws-1", Status: "trialing"}
	repo := &selfHostRepo{plans: selfHostPlans(), existing: existing}
	s := &service{config: billingOffConfig(), repo: repo, logger: quietLogger()}

	_, err := s.ensureSelfHostSubscription(context.Background(), "ws-1")
	require.NoError(t, err)
	assert.Equal(t, 0, repo.creates, "an existing subscription is not created again")
	assert.Equal(t, 1, repo.upserts, "a missing snapshot is repaired")
	require.NotNil(t, repo.ent)
	assert.Equal(t, "ws-1", repo.ent.WorkspaceID)

	_, err = s.ensureSelfHostSubscription(context.Background(), "ws-1")
	require.NoError(t, err)
	assert.Equal(t, 1, repo.upserts, "a present snapshot is not written again")
}

func TestMigratedSchemaCoversModelColumns(t *testing.T) {
	root := repoRoot(t)
	cols := migrationColumns(t, filepath.Join(root, "db/migrations"))

	for _, want := range []string{
		"WorkspaceEntitlement.planKey",
		"SubscriptionItem.createdAt",
		"SubscriptionItem.updatedAt",
		"WorkspaceInvite.acceptanceTokenHash",
	} {
		parts := strings.SplitN(want, ".", 2)
		assert.Contains(t, cols[parts[0]], parts[1], want)
	}

	// PlanEntitlement is a model with no table and no caller. It is not written
	// on the OSS boot path. Every other column: tag must exist after migrations.
	missing := modelColumnsMissingFromSchema(t, filepath.Join(root, "services/backend/entities/models"), cols)
	var want []string // stays nil in the OSS export, which drops the hosted block
	assert.Equal(t, want, missing)
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	require.NoError(t, err)
	for {
		if _, err := os.Stat(filepath.Join(dir, "db/migrations")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("db/migrations not found above the test working directory")
		}
		dir = parent
	}
}

func migrationColumns(t *testing.T, dir string) map[string]map[string]bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	out := map[string]map[string]bool{}
	add := func(table, col string) {
		if out[table] == nil {
			out[table] = map[string]bool{}
		}
		out[table][col] = true
	}
	createRe := regexp.MustCompile(`(?i)^CREATE TABLE(?: IF NOT EXISTS)?\s+(?:public\.)?"?([A-Za-z0-9_]+)"?\s*\(`)
	alterRe := regexp.MustCompile(`(?i)^ALTER TABLE(?: ONLY)?\s+(?:public\.)?"?([A-Za-z0-9_]+)"?`)
	addRe := regexp.MustCompile(`(?i)ADD COLUMN(?: IF NOT EXISTS)?\s+"?([A-Za-z0-9_]+)"?`)
	colRe := regexp.MustCompile(`^"([^"]+)"\s+|^([A-Za-z_][A-Za-z0-9_]*)\s+`)
	for _, ent := range entries {
		if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".sql") {
			continue
		}
		f, err := os.Open(filepath.Join(dir, ent.Name()))
		require.NoError(t, err)
		sc := bufio.NewScanner(f)
		var table string
		var inCreate bool
		var alterTable string
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if inCreate {
				if strings.HasPrefix(line, ");") {
					inCreate = false
					table = ""
					continue
				}
				if line == "" || strings.HasPrefix(line, "--") || strings.HasPrefix(strings.ToUpper(line), "CONSTRAINT") {
					continue
				}
				if m := colRe.FindStringSubmatch(strings.TrimRight(line, ",")); m != nil {
					col := m[1]
					if col == "" {
						col = m[2]
					}
					add(table, col)
				}
				continue
			}
			if m := createRe.FindStringSubmatch(line); m != nil {
				table = m[1]
				inCreate = true
				continue
			}
			if m := alterRe.FindStringSubmatch(line); m != nil {
				alterTable = m[1]
			}
			if alterTable != "" {
				if m := addRe.FindStringSubmatch(line); m != nil {
					add(alterTable, m[1])
				}
				if strings.HasSuffix(line, ";") {
					alterTable = ""
				}
			}
		}
		require.NoError(t, sc.Err())
		require.NoError(t, f.Close())
	}
	return out
}

func modelColumnsMissingFromSchema(t *testing.T, dir string, cols map[string]map[string]bool) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	typeRe := regexp.MustCompile(`type (\w+) struct \{`)
	tableRe := regexp.MustCompile(`func \((\w+)\) TableName\(\) string \{\s*return "([^"]+)"`)
	colRe := regexp.MustCompile(`gorm:"([^"]*)"`)
	var missing []string
	for _, ent := range entries {
		if !strings.HasSuffix(ent.Name(), ".go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, ent.Name()))
		require.NoError(t, err)
		text := string(raw)
		tables := map[string]string{}
		for _, m := range tableRe.FindAllStringSubmatch(text, -1) {
			tables[m[1]] = m[2]
		}
		parts := strings.Split(text, "\ntype ")
		for _, part := range parts[1:] {
			name := strings.Fields(part)[0]
			table, ok := tables[name]
			if !ok {
				continue
			}
			body := part
			if i := strings.Index(part, "{"); i >= 0 {
				body = part[i+1:]
			}
			if j := strings.Index(body, "\n}"); j >= 0 {
				body = body[:j]
			}
			if cols[table] == nil {
				if table == "PlanEntitlement" {
					missing = append(missing, "PlanEntitlement (no table; no caller)")
				} else {
					missing = append(missing, table+" (no table)")
				}
				continue
			}
			for _, line := range strings.Split(body, "\n") {
				if !strings.Contains(line, "gorm:") || strings.Contains(line, "foreignKey") {
					continue
				}
				m := colRe.FindStringSubmatch(line)
				if m == nil {
					continue
				}
				tag := m[1]
				cm := regexp.MustCompile(`column:([^;]+)`).FindStringSubmatch(tag)
				if cm == nil {
					continue
				}
				if !cols[table][cm[1]] {
					missing = append(missing, table+"."+cm[1])
				}
			}
		}
		_ = typeRe
	}
	return missing
}
