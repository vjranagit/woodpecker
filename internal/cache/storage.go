package cache

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Storage defines the interface for cache backends
type Storage interface {
	// Save stores the specified paths under the given key
	Save(ctx context.Context, key string, sourcePath string, paths []string) error
	
	// Restore retrieves cached data for the given key
	Restore(ctx context.Context, key string, destPath string) (bool, error)
	
	// Clear removes cached entries matching the pattern
	Clear(ctx context.Context, pattern string) error
	
	// Stats returns storage statistics
	Stats(ctx context.Context) (map[string]interface{}, error)
}

// LocalStorage implements file-system based cache storage
type LocalStorage struct {
	basePath string
	mu       sync.RWMutex
	stats    map[string]*CacheEntry
}

// NewLocalStorage creates a new local filesystem cache storage
func NewLocalStorage(basePath string) (*LocalStorage, error) {
	// Create base directory if it doesn't exist
	if err := os.MkdirAll(basePath, 0755); err != nil {
		return nil, fmt.Errorf("failed to create cache directory: %w", err)
	}

	return &LocalStorage{
		basePath: basePath,
		stats:    make(map[string]*CacheEntry),
	}, nil
}

// Save compresses and stores the specified paths
func (s *LocalStorage) Save(ctx context.Context, key string, sourcePath string, paths []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Create cache file path
	cacheFile := s.getCacheFilePath(key)
	cacheDir := filepath.Dir(cacheFile)

	// Ensure directory exists
	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return fmt.Errorf("failed to create cache directory: %w", err)
	}

	// Create temporary file
	tmpFile, err := os.CreateTemp(cacheDir, "cache-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer os.Remove(tmpPath)

	// Create gzip writer
	gzWriter := gzip.NewWriter(tmpFile)
	tarWriter := tar.NewWriter(gzWriter)

	// Add files to archive
	var totalSize int64
	for _, path := range paths {
		fullPath := filepath.Join(sourcePath, path)
		
		// Check if path exists
		if _, err := os.Stat(fullPath); err != nil {
			if os.IsNotExist(err) {
				continue // Skip missing paths
			}
			return fmt.Errorf("failed to stat %s: %w", fullPath, err)
		}

		// Add to tar
		size, err := s.addToTar(tarWriter, fullPath, path)
		if err != nil {
			tarWriter.Close()
			gzWriter.Close()
			tmpFile.Close()
			return fmt.Errorf("failed to add %s to archive: %w", path, err)
		}
		totalSize += size
	}

	// Close writers
	if err := tarWriter.Close(); err != nil {
		gzWriter.Close()
		tmpFile.Close()
		return fmt.Errorf("failed to close tar writer: %w", err)
	}
	if err := gzWriter.Close(); err != nil {
		tmpFile.Close()
		return fmt.Errorf("failed to close gzip writer: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("failed to close temp file: %w", err)
	}

	// Move temp file to final location
	if err := os.Rename(tmpPath, cacheFile); err != nil {
		return fmt.Errorf("failed to move cache file: %w", err)
	}

	// Update stats
	s.stats[key] = &CacheEntry{
		Key:        key,
		Paths:      paths,
		Size:       totalSize,
		CreatedAt:  time.Now(),
		AccessedAt: time.Now(),
		Hits:       0,
	}

	return nil
}

// addToTar adds a file or directory to the tar archive
func (s *LocalStorage) addToTar(tarWriter *tar.Writer, sourcePath string, archivePath string) (int64, error) {
	var totalSize int64

	err := filepath.Walk(sourcePath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Create tar header
		header, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return fmt.Errorf("failed to create header: %w", err)
		}

		// Set name relative to archive root
		relPath, err := filepath.Rel(sourcePath, path)
		if err != nil {
			return err
		}
		header.Name = filepath.Join(archivePath, relPath)

		// Write header
		if err := tarWriter.WriteHeader(header); err != nil {
			return fmt.Errorf("failed to write header: %w", err)
		}

		// If it's a file, write content
		if !info.IsDir() {
			file, err := os.Open(path)
			if err != nil {
				return fmt.Errorf("failed to open file: %w", err)
			}
			defer file.Close()

			written, err := io.Copy(tarWriter, file)
			if err != nil {
				return fmt.Errorf("failed to write file content: %w", err)
			}
			totalSize += written
		}

		return nil
	})

	return totalSize, err
}

// Restore extracts cached data
func (s *LocalStorage) Restore(ctx context.Context, key string, destPath string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cacheFile := s.getCacheFilePath(key)

	// Check if cache file exists
	if _, err := os.Stat(cacheFile); err != nil {
		if os.IsNotExist(err) {
			return false, nil // Cache miss
		}
		return false, fmt.Errorf("failed to stat cache file: %w", err)
	}

	// Open cache file
	file, err := os.Open(cacheFile)
	if err != nil {
		return false, fmt.Errorf("failed to open cache file: %w", err)
	}
	defer file.Close()

	// Create gzip reader
	gzReader, err := gzip.NewReader(file)
	if err != nil {
		return false, fmt.Errorf("failed to create gzip reader: %w", err)
	}
	defer gzReader.Close()

	// Create tar reader
	tarReader := tar.NewReader(gzReader)

	// Extract files
	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break // End of archive
		}
		if err != nil {
			return false, fmt.Errorf("failed to read tar header: %w", err)
		}

		// Construct target path
		targetPath := filepath.Join(destPath, header.Name)

		// Check for path traversal
		if !strings.HasPrefix(targetPath, filepath.Clean(destPath)+string(os.PathSeparator)) {
			return false, fmt.Errorf("invalid path in archive: %s", header.Name)
		}

		switch header.Typeflag {
		case tar.TypeDir:
			// Create directory
			if err := os.MkdirAll(targetPath, os.FileMode(header.Mode)); err != nil {
				return false, fmt.Errorf("failed to create directory: %w", err)
			}

		case tar.TypeReg:
			// Create parent directory
			if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
				return false, fmt.Errorf("failed to create parent directory: %w", err)
			}

			// Create file
			outFile, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(header.Mode))
			if err != nil {
				return false, fmt.Errorf("failed to create file: %w", err)
			}

			// Copy content
			if _, err := io.Copy(outFile, tarReader); err != nil {
				outFile.Close()
				return false, fmt.Errorf("failed to write file content: %w", err)
			}
			outFile.Close()
		}
	}

	// Update stats
	if entry, ok := s.stats[key]; ok {
		entry.AccessedAt = time.Now()
		entry.Hits++
	}

	return true, nil
}

// Clear removes cached entries matching the pattern
func (s *LocalStorage) Clear(ctx context.Context, pattern string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if pattern == "" || pattern == "*" {
		// Clear all
		if err := os.RemoveAll(s.basePath); err != nil {
			return fmt.Errorf("failed to remove cache directory: %w", err)
		}
		if err := os.MkdirAll(s.basePath, 0755); err != nil {
			return fmt.Errorf("failed to recreate cache directory: %w", err)
		}
		s.stats = make(map[string]*CacheEntry)
		return nil
	}

	// Clear matching keys
	for key := range s.stats {
		if strings.Contains(key, pattern) {
			cacheFile := s.getCacheFilePath(key)
			if err := os.Remove(cacheFile); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("failed to remove cache file: %w", err)
			}
			delete(s.stats, key)
		}
	}

	return nil
}

// Stats returns cache statistics
func (s *LocalStorage) Stats(ctx context.Context) (map[string]interface{}, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var totalSize int64
	var totalHits int64
	entryCount := len(s.stats)

	for _, entry := range s.stats {
		totalSize += entry.Size
		totalHits += entry.Hits
	}

	return map[string]interface{}{
		"entry_count": entryCount,
		"total_size":  totalSize,
		"total_hits":  totalHits,
		"base_path":   s.basePath,
	}, nil
}

// getCacheFilePath returns the filesystem path for a cache key
func (s *LocalStorage) getCacheFilePath(key string) string {
	// Create subdirectories based on key prefix for better filesystem performance
	prefix := ""
	if len(key) >= 2 {
		prefix = key[:2]
	}
	return filepath.Join(s.basePath, prefix, key+".tar.gz")
}
