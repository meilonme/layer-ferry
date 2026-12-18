package store

import (
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rawTarBlock(name string, typeflag byte, size int64, body []byte) []byte {
	var hdr [512]byte
	copy(hdr[0:100], name)
	copy(hdr[100:108], "0000644\x00")
	copy(hdr[108:116], "0000000\x00")
	copy(hdr[116:124], "0000000\x00")
	copy(hdr[124:136], fmt.Sprintf("%011o\x00", size))
	copy(hdr[136:148], "00000000000\x00")
	for i := 148; i < 156; i++ {
		hdr[i] = ' '
	}
	hdr[156] = typeflag
	copy(hdr[257:263], "ustar\x00")
	copy(hdr[263:265], "00")
	var sum int
	for _, b := range hdr {
		sum += int(b)
	}
	copy(hdr[148:156], fmt.Sprintf("%06o\x00 ", sum))
	var out bytes.Buffer
	out.Write(hdr[:])
	out.Write(body)
	if rem := len(body) % 512; rem != 0 {
		out.Write(make([]byte, 512-rem))
	}
	return out.Bytes()
}

func writeRawTar(t *testing.T, chunks ...[]byte) string {
	t.Helper()
	var buf bytes.Buffer
	for _, c := range chunks {
		buf.Write(c)
	}
	buf.Write(make([]byte, 1024)) // EOF blocks
	p := filepath.Join(t.TempDir(), "raw.tar")
	if err := os.WriteFile(p, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

func paxRecord(k, v string) string {
	body := " " + k + "=" + v + "\n"
	n := len(body) + 1
	for {
		s := fmt.Sprintf("%d%s", n, body)
		if len(s) == n {
			return s
		}
		n = len(s)
	}
}

func TestScanTarRejectsPAXSparseEntry(t *testing.T) {
	pax := paxRecord("GNU.sparse.major", "1") +
		paxRecord("GNU.sparse.minor", "0") +
		paxRecord("GNU.sparse.name", "bomb.bin") +
		paxRecord("GNU.sparse.realsize", "1099511627776")
	sparseMap := make([]byte, 512)
	copy(sparseMap, "0\n")
	p := writeRawTar(t,
		rawTarBlock("PaxHeaders.0/bomb.bin", tar.TypeXHeader, int64(len(pax)), []byte(pax)),
		rawTarBlock("GNUSparseFile.0/bomb.bin", tar.TypeReg, int64(len(sparseMap)), sparseMap),
	)
	if _, err := scanTar(context.Background(), p); err == nil || !strings.Contains(err.Error(), "稀疏") {
		t.Fatalf("expected sparse tar rejection, got %v", err)
	}
}

func TestScanTarRejectsTrailingSlashRegularFile(t *testing.T) {
	for _, badName := range []string{"layer.tar/", "."} {
		p := writeRawTar(t, rawTarBlock(badName, tar.TypeReg, 4, []byte("data")))
		if _, err := scanTar(context.Background(), p); err == nil {
			t.Fatalf("scanTar accepted regular file named %q", badName)
		}
	}
}

func TestPreflightDockerLayersFailsClosedOnMissingLayer(t *testing.T) {
	p := writeRawTar(t, rawTarBlock("present.tar", tar.TypeReg, 4, []byte("data")))
	err := preflightDockerLayers(context.Background(), p, map[string]bool{
		"present.tar": true,
		"missing.tar": true,
	}, 1<<20)
	if err == nil || !strings.Contains(err.Error(), "预检不完整") {
		t.Fatalf("expected fail-closed preflight error, got %v", err)
	}
}
