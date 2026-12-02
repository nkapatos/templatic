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
	mod, size := info.ModTime().UnixNano(), info.Size()

	c.mu.Lock()
	if c.entries == nil {
		c.entries = map[string]entry{}
	}
	if e, ok := c.entries[path]; ok && e.modUnixNano == mod && e.size == size {
		c.mu.Unlock()
		return e.hash, nil
	}
	c.mu.Unlock()

	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])[:10]

	c.mu.Lock()
	defer c.mu.Unlock()
	// Re-check: another goroutine may have filled the entry while we hashed.
	if e, ok := c.entries[path]; ok && e.modUnixNano == mod && e.size == size {
		return e.hash, nil
	}
	c.entries[path] = entry{modUnixNano: mod, size: size, hash: hash}
	return hash, nil
}
