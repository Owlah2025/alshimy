package main

import (
	"bytes"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Owlah2025/alshimy/backend/internal/config"
	"github.com/Owlah2025/alshimy/backend/internal/edgecache"
	"github.com/Owlah2025/alshimy/backend/internal/outbox"
	"github.com/Owlah2025/alshimy/backend/internal/storage"
)

func workerConfig(t *testing.T, emailEnabled bool, emailProvider string) *config.Config {
	t.Helper()
	return workerConfigWith(t, emailEnabled, emailProvider, nil)
}

func workerConfigWith(t *testing.T, emailEnabled bool, emailProvider string, more map[string]string) *config.Config {
	t.Helper()
	values := map[string]string{
		"APP_ENV": "development", "SERVICE_ROLE": "worker", "REDIS_ADDR": "localhost:6379",
		"PUBLIC_ORIGIN": "http://localhost:3000",
		"S3_ENDPOINT":   "http://localhost:9000", "S3_BUCKET": "alshimy-test",
		"EMAIL_PROVIDER": emailProvider, "OUTBOX_PROTECTED_PAYLOAD_KEY_VERSION": "test-v1",
	}
	if emailProvider == string(config.EmailProviderMailpit) {
		values["EMAIL_SMTP_ADDR"] = "127.0.0.1:1025"
	}
	if emailEnabled {
		values["EMAIL_ENABLED"] = "true"
	}
	for name, value := range more {
		values[name] = value
	}
	settings, err := config.LoadFrom(config.MapLookup(values), config.MapSecretResolver{
		"DATABASE_URL": "postgres://x", "S3_ACCESS_KEY": "a", "S3_SECRET_KEY": "b",
		"OUTBOX_PROTECTED_PAYLOAD_KEY": "12345678901234567890123456789012",
		"CLOUDFLARE_PURGE_TOKEN":       "token",
	})
	if err != nil {
		t.Fatalf("loading worker configuration: %v", err)
	}
	return settings
}

func TestWorkerBuildsConfiguredFakeTransactionalEmailDispatcher(t *testing.T) {
	settings := workerConfig(t, true, string(config.EmailProviderFake))
	writer, err := outbox.NewWriter("test-v1", bytes.Repeat([]byte{0x42}, 32))
	if err != nil {
		t.Fatal(err)
	}
	dispatcher, err := buildTransactionalEmailDispatcher(transactionalEmailDependencies{
		pool: &pgxpool.Pool{}, config: settings, outbox: writer,
	})
	if err != nil {
		t.Fatalf("building dispatcher: %v", err)
	}
	if dispatcher == nil {
		t.Fatal("enabled development email produced no dispatcher")
	}
}

func TestWorkerOmitsTransactionalEmailDispatcherWhenDisabledOutsideProduction(t *testing.T) {
	dispatcher, err := buildTransactionalEmailDispatcher(transactionalEmailDependencies{config: workerConfig(t, false, string(config.EmailProviderFake))})
	if err != nil {
		t.Fatal(err)
	}
	if dispatcher != nil {
		t.Fatal("disabled development email produced a dispatcher")
	}
}

func TestWorkerBuildsConfiguredMailpitTransactionalEmailSender(t *testing.T) {
	sender, err := transactionalEmailSender(workerConfig(t, true, string(config.EmailProviderMailpit)).Email())
	if err != nil {
		t.Fatalf("building Mailpit sender: %v", err)
	}
	if sender.Provider() != string(config.EmailProviderMailpit) {
		t.Fatalf("provider = %q", sender.Provider())
	}
}

// With Cloudflare in front, the purge has to clear its copies too (009, FR-032).
func TestWorkerClearsTheEdgeWhenItIsConfigured(t *testing.T) {
	files := &storage.Client{}
	plain, err := buildRetiredFileStore(workerConfig(t, false, string(config.EmailProviderFake)), files)
	if err != nil || plain != files {
		t.Fatalf("without Cloudflare the purge uses %T, %v", plain, err)
	}
	cleared, err := buildRetiredFileStore(workerConfigWith(t, false, string(config.EmailProviderFake), map[string]string{
		"EDGE_PURGE_MODE": "cloudflare", "CLOUDFLARE_ZONE_ID": "0123456789abcdef0123456789abcdef",
	}), files)
	if err != nil {
		t.Fatal(err)
	}
	if _, wrapped := cleared.(*edgecache.Store); !wrapped {
		t.Fatalf("with Cloudflare the purge uses %T", cleared)
	}
}

// Without emails answers stay where they are, and the worker still starts.
func TestWorkerBuildsTheCourierWithTheEmails(t *testing.T) {
	courier, err := buildCourier(&pgxpool.Pool{}, workerConfig(t, true, string(config.EmailProviderMailpit)))
	if err != nil || courier == nil {
		t.Fatalf("with emails: %v, %v", courier, err)
	}
	if courier, err := buildCourier(&pgxpool.Pool{}, workerConfig(t, false, string(config.EmailProviderFake))); err != nil || courier != nil {
		t.Fatalf("without emails: %v, %v", courier, err)
	}
}
