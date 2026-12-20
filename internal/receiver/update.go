package receiver

// Self-update: the master names the newest Receiver from its signed version
// index; the app downloads it from GitHub, checks the release signature with
// the key built into it and swaps its own file.

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"coremon/internal/release"
	"coremon/internal/sign"
)

const maxDownload = 64 << 20

type Offer struct {
	Version   string `json:"version"`
	URL       string `json:"url"`
	Size      int64  `json:"size"`
	SHA256    string `json:"sha256"`
	Signature string `json:"signature"`
}

// Newer reports whether version v is newer than the running cur.
func Newer(v, cur string) bool {
	return release.VersionRe.MatchString(v) && release.VersionLess(strings.SplitN(cur, "-", 2)[0], v)
}

// CheckUpdate asks the master for the newest Receiver; nil when it knows none.
func CheckUpdate(ctx context.Context, hc *http.Client, p *Pairing, host, version string) (*Offer, error) {
	resp, err := hc.Do(authed(ctx, p, http.MethodGet, "/api/receiver/update", host, version))
	if err != nil {
		return nil, netErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, ErrUnpaired
	}
	if resp.StatusCode != http.StatusOK {
		return nil, answerErr(resp)
	}
	var o Offer
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&o); err != nil {
		return nil, errors.New("the master gave an unexpected answer")
	}
	if o.Version == "" {
		return nil, nil
	}
	return &o, nil
}

func verifyBinary(pub ed25519.PublicKey, o *Offer, body []byte) error {
	sum := sha256.Sum256(body)
	if hex.EncodeToString(sum[:]) != strings.ToLower(o.SHA256) {
		return errors.New("the download is damaged (checksum mismatch)")
	}
	if !sign.Verify(pub, sign.Message("receiver", "coremon-receiver.exe", o.Version, "windows", "amd64", strings.ToLower(o.SHA256)), o.Signature) {
		return errors.New("the download is not signed by the Coremon release key")
	}
	return nil
}

// Download fetches and verifies the offered version.
func Download(ctx context.Context, o *Offer, pub ed25519.PublicKey) ([]byte, error) {
	if len(pub) != ed25519.PublicKeySize {
		return nil, errors.New("this Receiver has no release key to check updates with")
	}
	if !strings.HasPrefix(o.URL, "https://") || o.Size <= 0 || o.Size > maxDownload {
		return nil, errors.New("the master offers an unusable download")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "coremon-receiver")
	resp, err := (&http.Client{Timeout: 10 * time.Minute}).Do(req)
	if err != nil {
		return nil, netErr(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download: %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDownload+1))
	if err != nil {
		return nil, netErr(err)
	}
	if int64(len(body)) != o.Size {
		return nil, errors.New("the download has the wrong size")
	}
	if err := verifyBinary(pub, o, body); err != nil {
		return nil, err
	}
	return body, nil
}

// Replace puts body in place of the running program exe. Windows lets a
// running program be renamed, not overwritten: the old file becomes .old and
// is removed by the next start.
func Replace(exe string, body []byte) error {
	dir := filepath.Dir(exe)
	tmp := exe + ".new"
	if err := os.WriteFile(tmp, body, 0o755); err != nil {
		return fmt.Errorf("cannot write in %s: move the Receiver to a folder of your own, or replace the file by hand", dir)
	}
	old := exe + ".old"
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("cannot replace %s: %v", filepath.Base(exe), err)
	}
	if err := os.Rename(tmp, exe); err != nil {
		os.Rename(old, exe)
		os.Remove(tmp)
		return fmt.Errorf("cannot replace %s: %v", filepath.Base(exe), err)
	}
	return nil
}
