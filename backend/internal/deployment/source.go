package deployment

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
)

// GitCloner clones with go-git: no git binary and no shell are involved.
type GitCloner struct{}

// Clone fetches only the last commit of branch into dir.
func (GitCloner) Clone(ctx context.Context, repoURL, branch, dir string) (string, error) {
	repo, err := git.PlainCloneContext(ctx, dir, false, &git.CloneOptions{
		URL:           repoURL,
		ReferenceName: plumbing.NewBranchReferenceName(branch),
		SingleBranch:  true,
		Depth:         1,
		Tags:          git.NoTags,
		// Submodules could point anywhere: they are not fetched.
		RecurseSubmodules: git.NoRecurseSubmodules,
	})
	if err != nil {
		return "", err
	}
	head, err := repo.Head()
	if err != nil {
		return "", err
	}
	return head.Hash().String(), nil
}

// ErrContextTooLarge is returned when the repository is bigger than allowed.
var ErrContextTooLarge = errors.New("repository is too large to build")

// WriteContextTar writes dir as a tar build context. The .git directory is
// skipped, symlinks are kept as links (never followed) and special files are
// ignored. It stops with ErrContextTooLarge once maxBytes is exceeded.
func WriteContextTar(w io.Writer, dir string, maxBytes int64) error {
	tw := tar.NewWriter(w)
	var total int64
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil || rel == "." {
			return err
		}
		if d.IsDir() && rel == ".git" {
			return filepath.SkipDir
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		mode := info.Mode()
		if !mode.IsRegular() && !mode.IsDir() && mode&fs.ModeSymlink == 0 {
			return nil
		}
		link := ""
		if mode&fs.ModeSymlink != 0 {
			if link, err = os.Readlink(path); err != nil {
				return err
			}
		}
		hdr, err := tar.FileInfoHeader(info, link)
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(rel)
		if mode.IsDir() {
			hdr.Name += "/"
		}
		hdr.Uid, hdr.Gid, hdr.Uname, hdr.Gname = 0, 0, "", ""
		hdr.ModTime = time.Unix(0, 0)
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if !mode.IsRegular() {
			return nil
		}
		total += info.Size()
		if total > maxBytes {
			return fmt.Errorf("%w (limit %d MiB)", ErrContextTooLarge, maxBytes>>20)
		}
		f, err := os.Open(path) //nolint:gosec // path comes from walking our own clone directory
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		_, err = io.Copy(tw, f)
		return err
	})
	if err != nil {
		return err
	}
	return tw.Close()
}

// HTTPProber considers an app up as soon as it answers an HTTP request with
// a status below 500. It never follows redirects.
type HTTPProber struct{ Client *http.Client }

// NewHTTPProber returns a prober with short timeouts.
func NewHTTPProber() HTTPProber {
	return HTTPProber{Client: &http.Client{
		Timeout:       3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Probe sends one GET request.
func (p HTTPProber) Probe(ctx context.Context, url string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := p.Client.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	_ = resp.Body.Close()
	if resp.StatusCode >= 500 {
		return fmt.Errorf("app answered %s", strings.ToLower(resp.Status))
	}
	return nil
}
