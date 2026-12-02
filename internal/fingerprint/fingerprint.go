// Package fingerprint hashes asset files into the short content digests used as cache-busting versions.
// The root templatic package uses it for AssetFingerprint and for checking versioned asset URLs.
package fingerprint

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Of returns the first 10 hex chars of the SHA-256 of root/rel.
func Of(root, rel string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return "", fmt.Errorf("templatic: fingerprinting %s: %w", rel, err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])[:10], nil
}

// Cache memoises file hashes by path, mtime and size.
type Cache struct {
	mu      sync.Mutex
	entries map[string]entry
}

type entry struct {
	modUnixNano int64
	size        int64
	hash        string
}

// Get returns the hash of the file at path, rehashing only when its mtime or size changed.
func (c *Cache) Get(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]entry{}
	}
	if e, ok := c.entries[path]; ok && e.modUnixNano == info.ModTime().UnixNano() && e.size == info.Size() {
		return e.hash, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])[:10]
	c.entries[path] = entry{modUnixNano: info.ModTime().UnixNano(), size: info.Size(), hash: hash}
	return hash, nil
}
