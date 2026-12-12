package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"io"
	"layerferry/internal/brand"
	"layerferry/internal/database"
	"layerferry/internal/registry"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Opt-in read-only acceptance check. Never migrate the real database or
// write images/tags to production registries.
func TestMountedRegistryReadOnly(t *testing.T) {
	file := brand.Env("LIVE_DB")
	if file == "" {
		t.Skip("set LAYERFERRY_LIVE_DB to an existing metadata.db")
	}
	if _, err := os.Stat(file); err != nil {
		t.Skip("no existing metadata database")
	}
	abs, err := filepath.Abs(file)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.ToSlash(abs)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version int
	if err = db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version < 2 {
		t.Skip("legacy database has no provider configuration")
	}
	trust := "''"
	if version >= 5 {
		trust = "trusted_origins"
	}
	rows, err := db.Query("SELECT id,name,address,provider,api_address,namespace,ca_file," + trust + " FROM registries WHERE provider IN ('harbor','nexus')")
	if err != nil {
		t.Fatal(err)
	}
	var mounts []database.Registry
	for rows.Next() {
		var r database.Registry
		if err = rows.Scan(&r.ID, &r.Name, &r.Address, &r.Provider, &r.APIAddress, &r.Namespace, &r.CAFile, &r.TrustedOrigins); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		mounts = append(mounts, r)
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil {
		t.Fatal(rowsErr)
	}
	if len(mounts) == 0 {
		t.Skip("no mounted Harbor or Nexus registry in existing database")
	}
	for _, r := range mounts {
		t.Run(r.Provider, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			c, cred, err := syncClient(r, false)
			if err != nil {
				t.Fatal("client initialization failed (check saved credentials and TLS)")
			}
			repos, err := c.BrowseCatalog(ctx, registry.CatalogOptions{Provider: r.Provider, APIAddress: r.APIAddress, Namespace: r.Namespace}, cred)
			if err != nil {
				t.Fatalf("catalog read failed (%T); check management API and permissions", err)
			}
			t.Logf("provider catalog read: %d repositories", len(repos))
			if len(repos) == 0 {
				t.Skip("no repositories available to test tags and manifest")
			}
			tags, err := c.Tags(ctx, repos[0])
			if err != nil {
				t.Fatalf("tag read failed (%T)", err)
			}
			t.Logf("tag list read: %d tags", len(tags))
			if len(tags) == 0 {
				t.Skip("first repository has no tags")
			}
			info, err := c.Manifest(ctx, repos[0], tags[0])
			if err != nil || info.Digest == "" {
				t.Fatalf("manifest read failed (%T)", err)
			}
			t.Log("manifest read succeeded; no remote writes attempted")
			src, err := c.ImageSource(repos[0])
			if err != nil {
				t.Fatal("source initialization failed")
			}
			raw := []byte(info.Raw)
			if strings.Contains(info.MediaType, "image.index") || strings.Contains(info.MediaType, "manifest.list") {
				var idx v1.IndexManifest
				if err = json.Unmarshal(raw, &idx); err != nil {
					t.Fatal("invalid index")
				}
				found := false
				for _, child := range idx.Manifests {
					if !child.MediaType.IsImage() {
						continue
					}
					_, raw, err = src.Manifest(ctx, child.Digest.String())
					if err != nil {
						t.Fatal("child manifest read failed")
					}
					found = true
					break
				}
				if !found {
					t.Log("no direct image child for sample blob")
					return
				}
			}
			var im v1.Manifest
			if err = json.Unmarshal(raw, &im); err != nil {
				t.Fatal("invalid image manifest")
			}
			d := im.Config
			if d.Size < 2 || d.Size > 1<<20 || d.Digest.Algorithm != "sha256" {
				t.Log("no small sample config blob")
				return
			}
			read := func(offset int64) ([]byte, int64) {
				r, start, err := src.BlobFrom(ctx, d, offset)
				if err != nil {
					t.Fatalf("blob read failed (%T)", err)
				}
				defer r.Close()
				b, err := io.ReadAll(io.LimitReader(r, d.Size+1))
				if err != nil || int64(len(b)) != d.Size-start {
					t.Fatal("invalid sample blob length")
				}
				return b, start
			}
			full, start := read(0)
			if start != 0 || fmt.Sprintf("%x", sha256.Sum256(full)) != d.Digest.Hex {
				t.Fatal("sample blob SHA256 mismatch")
			}
			suffix, offset := read(1)
			if (offset != 0 && offset != 1) || !bytes.Equal(suffix, full[offset:]) {
				t.Fatal("sample blob range mismatch")
			}
			t.Logf("sample config blob SHA256 verified; HTTP Range honored: %v", offset == 1)
		})
	}
}
