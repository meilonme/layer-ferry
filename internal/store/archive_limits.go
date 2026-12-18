package store

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
)

type archiveContextFile struct {
	*os.File
	ctx context.Context
}

func (f archiveContextFile) Read(p []byte) (int, error) { return contextReader{f.ctx, f.File}.Read(p) }

// Bound cumulative uncompressed layer bytes before the image library
// computes manifests. Only the explicitly supported gzip and plain layers
// are accepted. No tar member is extracted to a user-controlled path.
func preflightDockerLayers(ctx context.Context, filename string, layers map[string]bool, limit int64) error {
	f, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer f.Close()
	tr := tar.NewReader(contextReader{ctx, f})
	remaining := limit
	seen := map[string]bool{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if !layers[h.Name] {
			continue
		}
		seen[h.Name] = true
		br := bufio.NewReader(tr)
		magic, _ := br.Peek(4)
		var reader io.Reader = br
		var gz *gzip.Reader
		if len(magic) >= 2 && magic[0] == 0x1f && magic[1] == 0x8b {
			gz, err = gzip.NewReader(br)
			if err != nil {
				return err
			}
			reader = gz
		} else if len(magic) >= 4 && magic[0] == 0x28 && magic[1] == 0xb5 && magic[2] == 0x2f && magic[3] == 0xfd {
			return errors.New("Docker Archive 暂不支持 Zstandard 压缩层，请使用 OCI Archive")
		}
		n, err := io.Copy(io.Discard, io.LimitReader(contextReader{ctx, reader}, remaining+1))
		if gz != nil {
			gz.Close()
		}
		if err != nil {
			return err
		}
		if n > remaining {
			return fmt.Errorf("Docker Archive 解压层总大小超过限制（%d bytes）", limit)
		}
		remaining -= n
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(seen) != len(layers) {
		return errors.New("Docker Archive 镜像层预检不完整")
	}
	return nil
}
