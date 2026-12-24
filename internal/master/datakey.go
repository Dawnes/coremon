package master

// Encryption at rest. The files with secrets (state, agents, jobs and check
// results, the private keys and the backups kept here) are encrypted with a
// key outside the data directory: DataKeyPath, one line of base64 (32 random
// bytes), made by the installer or by root. Without that file nothing is
// encrypted. The master never makes a key itself, and does not start when the
// data is encrypted and the key is missing or another one.
//
// Downloaded backups do not depend on this key: they hold the plain files,
// encrypted with the password the user chose.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

const (
	DataKeyPath = "/etc/coremon-master/data.key"
	dataKeySize = 32
)

var (
	atRestMagic = []byte("COREMON-ENC-1\n")
	errNoKey    = errors.New("the data is encrypted, but its key (" + DataKeyPath + ") is missing")
	errWrongKey = errors.New("the data cannot be decrypted: the key (" + DataKeyPath + ") is not the right one, or the file is damaged")

	// One master per process: set once, before any file is read.
	dataKey atomic.Pointer[cipher.AEAD]
)

var atRestFiles = []string{stateFile, agentsFileName, jobsFileName, checksFileName,
	"payload.key", "payload-next.key", "tls.key", "tls-next.key", caKeyFile}

func isAtRest(name string) bool {
	for _, n := range atRestFiles {
		if n == name {
			return true
		}
	}
	return false
}

// UseDataKey reads the key; no file means encryption is off.
func UseDataKey(path string) error {
	dataKey.Store(nil)
	b, err := readLimited(path, 1024)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("data key: %w", err)
	}
	k, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(k) != dataKeySize {
		return fmt.Errorf("data key: %s must hold one line of base64, %d bytes", path, dataKeySize)
	}
	blk, err := aes.NewCipher(k)
	if err != nil {
		return err
	}
	g, err := cipher.NewGCM(blk)
	if err != nil {
		return err
	}
	dataKey.Store(&g)
	return nil
}

func encryptedAtRest() bool { return dataKey.Load() != nil }

func isSealed(b []byte) bool { return bytes.HasPrefix(b, atRestMagic) }

func sealAtRest(b []byte) []byte {
	g := dataKey.Load()
	if g == nil {
		return b
	}
	nonce := make([]byte, (*g).NonceSize())
	rand.Read(nonce)
	out := make([]byte, 0, len(atRestMagic)+len(nonce)+len(b)+(*g).Overhead())
	out = append(append(out, atRestMagic...), nonce...)
	return (*g).Seal(out, nonce, b, atRestMagic)
}

func openAtRest(b []byte) ([]byte, error) {
	if !isSealed(b) {
		return b, nil
	}
	g := dataKey.Load()
	if g == nil {
		return nil, errNoKey
	}
	rest := b[len(atRestMagic):]
	n := (*g).NonceSize()
	if len(rest) < n {
		return nil, errors.New("the file is damaged")
	}
	plain, err := (*g).Open(nil, rest[:n], rest[n:], atRestMagic)
	if err != nil {
		return nil, errWrongKey
	}
	return plain, nil
}

func readAtRest(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return openAtRest(b)
}

func writeAtRest(path string, b []byte) error { return writeAtomic(path, sealAtRest(b)) }

// checkDataKey refuses to go on without the right key, before anything is
// loaded or a missing file is made anew.
func checkDataKey(dir string) error {
	for _, n := range atRestFiles {
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil || !isSealed(b) {
			continue
		}
		if !encryptedAtRest() {
			return errNoKey
		}
		if n == stateFile || n == "payload.key" {
			if _, err := openAtRest(b); err != nil {
				return err
			}
		}
	}
	return nil
}
