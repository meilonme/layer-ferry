package credential

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/vivaui/viva/app"
	"layerferry/internal/registry"
	"os"
	"runtime"
	"testing"
)

func TestWindowsCredentialRoundTrip(t *testing.T) {
	if runtime.GOOS != "windows" || os.Getenv("DOCKER_UI_TEST_CREDENTIALS") != "1" {
		t.Skip("opt-in native credential integration")
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	address := "https://docker-ui-test-" + hex.EncodeToString(nonce[:]) + ".invalid"
	t.Cleanup(func() {
		if err := Delete(address); err != nil && !errors.Is(err, app.ErrSecretNotFound) {
			t.Error(err)
		}
	})
	want := registry.Credentials{Username: "integration-test", Password: "synthetic-test-secret"}
	// Seed the exact previous version's Windows Credential Manager namespace.
	key, err := account(address)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if err = app.StoreSecret("DockerUI.Registry.v1", key, raw); err != nil {
		t.Fatal(err)
	}
	got, err := Load(address)
	if err != nil || got != want {
		t.Fatal("credential round trip failed", err)
	}
	want.Password = "synthetic-updated-secret"
	if err = Save(address, want); err != nil {
		t.Fatal(err)
	}
	raw, err = app.LoadSecret("DockerUI.Registry.v1", key)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &got); err != nil || got != want {
		t.Fatal("legacy namespace update failed", err)
	}
	if err = Delete(address); err != nil {
		t.Fatal(err)
	}
	if _, err = Load(address); !errors.Is(err, app.ErrSecretNotFound) {
		t.Fatal("expected missing credential", err)
	}
}
func TestOriginKey(t *testing.T) {
	a, err := account("REGISTRY.example.com:443")
	if err != nil {
		t.Fatal(err)
	}
	b, err := account("https://registry.example.com:443/")
	if err != nil || a != b {
		t.Fatalf("keys differ: %v", err)
	}
	c, err := account("https://other.example.com:443")
	if err != nil || c == a {
		t.Fatal("different origins share key")
	}
	if _, err := account("http://registry.example.com"); err == nil {
		t.Fatal("HTTP accepted")
	}
}
