package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// CacheKey represents a cache identifier
type CacheKey struct {
	// Key is the primary cache key
	Key string
	// Paths are the files/directories to cache
	Paths []string
	// Fingerprint is a hash of the cache dependencies
	Fingerprint string
	// Version allows cache invalidation
	Version string
}

// CacheEntry represents a cached artifact
type CacheEntry struct {
	Key        string
	Paths      []string
	Size       int64
	CreatedAt  time.Time
	AccessedAt time.Time
	Hits       int64
}

// Manager handles cache operations for pipeline steps
type Manager struct {
	storage Storage
	logger  *slog.Logger
}

// NewManager creates a new cache manager
func NewManager(storage Storage, logger *slog.Logger) *Manager {
	return &Manager{
		storage: storage,
		logger:  logger,
	}
}

// GenerateKey creates a cache key from files and dependencies
func (m *Manager) GenerateKey(ctx context.Context, baseKey string, paths []string, version string) (*CacheKey, error) {
	// Create fingerprint from file hashes
	fingerprint, err := m.createFingerprint(paths)
	if err != nil {
		return nil, fmt.Errorf("failed to create fingerprint: %w", err)
	}

	// Combine base key, fingerprint, and version
	finalKey := fmt.Sprintf("%s-%s-%s", baseKey, fingerprint, version)

	return &CacheKey{
		Key:         finalKey,
		Paths:       paths,
		Fingerprint: fingerprint,
		Version:     version,
	}, nil
}

// createFingerprint generates a hash from file contents
func (m *Manager) createFingerprint(paths []string) (string, error) {
	// Sort paths for consistent hashing
	sortedPaths := make([]string, len(paths))
	copy(sortedPaths, paths)
	sort.Strings(sortedPaths)

	hasher := sha256.New()

	for _, path := range sortedPaths {
		// Check if path exists
		info, err := os.Stat(path)
		if err != nil {
			if os.IsNotExist(err) {
				// Path doesn't exist, include it in hash as "missing"
				hasher.Write([]byte(fmt.Sprintf("missing:%s\n", path)))
				continue
			}
			return "", fmt.Errorf("failed to stat %s: %w", path, err)
		}

		if info.IsDir() {
			// Hash directory structure and file contents
			if err := m.hashDirectory(hasher, path); err != nil {
				return "", err
			}
		} else {
			// Hash file content
			if err := m.hashFile(hasher, path); err != nil {
				return "", err
			}
		}
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// hashFile adds a file's content to the hash
func (m *Manager) hashFile(hasher io.Writer, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("failed to open %s: %w", path, err)
	}
	defer file.Close()

	// Write path to hash
	hasher.Write([]byte(fmt.Sprintf("file:%s\n", path)))

	// Copy file content to hasher
	if _, err := io.Copy(hasher, file); err != nil {
		return fmt.Errorf("failed to hash %s: %w", path, err)
	}

	return nil
}

// hashDirectory adds a directory's structure and contents to the hash
func (m *Manager) hashDirectory(hasher io.Writer, dirPath string) error {
	return filepath.Walk(dirPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Get relative path
		relPath, err := filepath.Rel(dirPath, path)
		if err != nil {
			return err
		}

		if info.IsDir() {
			// Write directory entry
			hasher.Write([]byte(fmt.Sprintf("dir:%s\n", relPath)))
		} else {
			// Write file entry
			hasher.Write([]byte(fmt.Sprintf("file:%s:%d:%s\n", 
				relPath, 
				info.Size(), 
				info.ModTime().Format(time.RFC3339),
			)))
		}

		return nil
	})
}

// Restore retrieves cached files
func (m *Manager) Restore(ctx context.Context, key *CacheKey, destPath string) (bool, error) {
	m.logger.Info("restoring cache",
		"key", key.Key,
		"dest", destPath,
	)

	found, err := m.storage.Restore(ctx, key.Key, destPath)
	if err != nil {
		return false, fmt.Errorf("failed to restore cache: %w", err)
	}

	if found {
		m.logger.Info("cache hit",
			"key", key.Key,
			"paths", len(key.Paths),
		)
	} else {
		m.logger.Info("cache miss", "key", key.Key)
	}

	return found, nil
}

// Save stores files in cache
func (m *Manager) Save(ctx context.Context, key *CacheKey, sourcePath string) error {
	m.logger.Info("saving cache",
		"key", key.Key,
		"source", sourcePath,
		"paths", len(key.Paths),
	)

	if err := m.storage.Save(ctx, key.Key, sourcePath, key.Paths); err != nil {
		return fmt.Errorf("failed to save cache: %w", err)
	}

	m.logger.Info("cache saved", "key", key.Key)
	return nil
}

// Clear removes cached entries
func (m *Manager) Clear(ctx context.Context, pattern string) error {
	m.logger.Info("clearing cache", "pattern", pattern)
	return m.storage.Clear(ctx, pattern)
}

// Stats returns cache statistics
func (m *Manager) Stats(ctx context.Context) (map[string]interface{}, error) {
	return m.storage.Stats(ctx)
}

// ResolveDependencies detects dependency files for common languages
func ResolveDependencies(workspaceRoot string) []string {
	var deps []string

	// Common dependency files
	candidates := []string{
		// Go
		"go.mod",
		"go.sum",
		// Node.js
		"package.json",
		"package-lock.json",
		"yarn.lock",
		"pnpm-lock.yaml",
		// Python
		"requirements.txt",
		"Pipfile",
		"Pipfile.lock",
		"poetry.lock",
		"pyproject.toml",
		// Ruby
		"Gemfile",
		"Gemfile.lock",
		// Rust
		"Cargo.toml",
		"Cargo.lock",
		// Java/Kotlin
		"pom.xml",
		"build.gradle",
		"build.gradle.kts",
		"gradle.properties",
		// .NET
		"*.csproj",
		"*.fsproj",
		"packages.config",
		// PHP
		"composer.json",
		"composer.lock",
	}

	for _, candidate := range candidates {
		path := filepath.Join(workspaceRoot, candidate)
		if _, err := os.Stat(path); err == nil {
			deps = append(deps, path)
		}
	}

	return deps
}

// CreateCacheKeyForStep generates a cache key for a pipeline step
func CreateCacheKeyForStep(stepName string, dependencies []string, version string) string {
	// Normalize step name
	normalized := strings.ReplaceAll(strings.ToLower(stepName), " ", "-")
	
	// Create a base key
	return fmt.Sprintf("step-%s-v%s", normalized, version)
}
