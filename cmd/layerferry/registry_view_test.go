package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"testing"

	"github.com/vivaui/viva/app"
	"layerferry/internal/credential"
	"layerferry/internal/database"
	"layerferry/internal/registry"
)

func TestRegistryEditorValidation(t *testing.T) {
	e := registryEditor{config: database.Registry{Name: " Nexus ", Address: "nexus.example.com:5000", Provider: registry.ProviderNexus}, auth: authAnonymous}
	if _, err := e.normalized(); err == nil {
		t.Fatal("missing Nexus name accepted")
	}
	e.config.Namespace = " docker-hosted "
	r, err := e.normalized()
	if err != nil || r.Address != "https://nexus.example.com:5000" || r.Namespace != "docker-hosted" || r.Name != "Nexus" {
		t.Fatalf("%+v %v", r, err)
	}
	e.config.Address = "http://nexus.example.com:5000"
	e.auth = authBasic
	if _, err = e.normalized(); err == nil {
		t.Fatal("HTTP credential accepted")
	}
	e.config.Address = "https://nexus.example.com:5000"
	e.user = "demo"
	if _, err = e.credentials(e.config); err == nil {
		t.Fatal("empty password accepted")
	}
}
func TestEditorCredentialRoundTrip(t *testing.T) {
	if os.Getenv("DOCKER_UI_TEST_CREDENTIALS") != "1" {
		t.Skip("opt-in Windows credential test")
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	address := "https://docker-ui-gui-test-" + hex.EncodeToString(nonce[:]) + ".invalid"
	t.Cleanup(func() {
		err := credential.Delete(address)
		if err != nil && !errors.Is(err, app.ErrSecretNotFound) {
			t.Error(err)
		}
	})
	db, err := database.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m := model{store: db}
	m.openRegistry(database.Registry{Name: "Synthetic", Address: address, Provider: registry.ProviderV2})
	m.editor.auth = authToken
	m.editor.user = "test"
	m.editor.password.SetText("synthetic-token")
	m.saveRegistry()
	if m.editor.open || len(m.registries) != 1 {
		t.Fatalf("save failed: %s", m.editor.status)
	}
	got, err := credential.Load(address)
	if err != nil || got.Username != "test" || got.Password != "synthetic-token" {
		t.Fatal("credential did not persist", err)
	}
	m.openRegistry(m.registries[0])
	if m.editor.auth != authKeep || m.editor.password.Text() != "" {
		t.Fatal("saved credential unexpectedly displayed or not retained")
	}
	m.saveRegistry()
	if m.editor.open {
		t.Fatalf("retain failed: %s", m.editor.status)
	}
	got, err = credential.Load(address)
	if err != nil || got.Password != "synthetic-token" {
		t.Fatal("retained credential lost", err)
	}
	m.openRegistry(m.registries[0])
	m.editor.auth = authAnonymous
	m.saveRegistry()
	if m.editor.open {
		t.Fatalf("anonymous save failed: %s", m.editor.status)
	}
	if _, err = credential.Load(address); !errors.Is(err, app.ErrSecretNotFound) {
		t.Fatal("anonymous mode did not remove saved credential", err)
	}
}
