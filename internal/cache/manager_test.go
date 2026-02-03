package cache

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateKey(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create test file
	testFile := filepath.Join(tmpDir, "test.txt")
	if err := os.WriteFile(testFile, []byte("content"), 0644); err != nil {
		t.Fatal(err)
	}
	
	storage, err := NewLocalStorage(filepath.Join(tmpDir, "cache"))
	if err != nil {
		t.Fatal(err)
	}
	
	manager := NewManager(storage, slog.Default())
	
	key, err := manager.GenerateKey(context.Background(), "test", []string{testFile}, "v1")
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}
	
	if key.Key == "" {
		t.Error("generated key is empty")
	}
	
	if key.Version != "v1" {
		t.Errorf("expected version v1, got %s", key.Version)
	}
}

func TestSaveAndRestore(t *testing.T) {
	tmpDir := t.TempDir()
	cacheDir := filepath.Join(tmpDir, "cache")
	sourceDir := filepath.Join(tmpDir, "source")
	destDir := filepath.Join(tmpDir, "dest")
	
	// Create source directory with files
	if err := os.MkdirAll(sourceDir, 0755); err != nil {
		t.Fatal(err)
	}
	testFile := filepath.Join(sourceDir, "test.txt")
	testContent := []byte("hello world")
	if err := os.WriteFile(testFile, testContent, 0644); err != nil {
		t.Fatal(err)
	}
	
	storage, err := NewLocalStorage(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	
	manager := NewManager(storage, slog.Default())
	ctx := context.Background()
	
	// Generate cache key
	key := &CacheKey{
		Key:   "test-key-123",
		Paths: []string{"test.txt"},
	}
	
	// Save cache
	if err := manager.Save(ctx, key, sourceDir); err != nil {
		t.Fatalf("failed to save cache: %v", err)
	}
	
	// Restore cache
	if err := os.MkdirAll(destDir, 0755); err != nil {
		t.Fatal(err)
	}
	
	found, err := manager.Restore(ctx, key, destDir)
	if err != nil {
		t.Fatalf("failed to restore cache: %v", err)
	}
	
	if !found {
		t.Error("cache not found")
	}
	
	// Verify restored file
	restoredFile := filepath.Join(destDir, "test.txt")
	restoredContent, err := os.ReadFile(restoredFile)
	if err != nil {
		t.Fatalf("failed to read restored file: %v", err)
	}
	
	if string(restoredContent) != string(testContent) {
		t.Errorf("content mismatch: expected %q, got %q", testContent, restoredContent)
	}
}

func TestCacheMiss(t *testing.T) {
	tmpDir := t.TempDir()
	cacheDir := filepath.Join(tmpDir, "cache")
	destDir := filepath.Join(tmpDir, "dest")
	
	storage, err := NewLocalStorage(cacheDir)
	if err != nil {
		t.Fatal(err)
	}
	
	manager := NewManager(storage, slog.Default())
	ctx := context.Background()
	
	key := &CacheKey{
		Key:   "nonexistent-key",
		Paths: []string{"test.txt"},
	}
	
	found, err := manager.Restore(ctx, key, destDir)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	
	if found {
		t.Error("expected cache miss, but got cache hit")
	}
}

func TestResolveDependencies(t *testing.T) {
	tmpDir := t.TempDir()
	
	// Create some dependency files
	files := []string{"go.mod", "package.json", "Cargo.toml"}
	for _, file := range files {
		path := filepath.Join(tmpDir, file)
		if err := os.WriteFile(path, []byte("test"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	
	deps := ResolveDependencies(tmpDir)
	
	if len(deps) != 3 {
		t.Errorf("expected 3 dependencies, got %d", len(deps))
	}
}

func TestCreateCacheKeyForStep(t *testing.T) {
	key := CreateCacheKeyForStep("My Build Step", []string{"go.mod"}, "1.0")
	
	if key == "" {
		t.Error("cache key is empty")
	}
	
	if key != "step-my-build-step-v1.0" {
		t.Errorf("unexpected key: %s", key)
	}
}
