package backup_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	backup "github.com/spatie/laravel-backup-go"
	"github.com/yeka/zip"
)

func TestZIPEncryptionCanBeRestoredAndRejectsWrongPassword(t *testing.T) {
	for _, algorithm := range []backup.Encryption{backup.NoEncryption, backup.AES128, backup.AES192, backup.AES256} {
		t.Run(string(algorithm), func(t *testing.T) {
			root := t.TempDir()
			source := filepath.Join(root, "source", "data.txt")
			payload := strings.Repeat("a backup worth restoring\n", 123)
			write(t, source, payload)
			archive := filepath.Join(root, "backup.zip")
			settings := backup.ZIP{CompressionLevel: 9, Password: "test-password", Encryption: algorithm}
			if err := settings.Create(t.Context(), archive, &backup.Manifest{Files: []string{source}}, filepath.Dir(source)); err != nil {
				t.Fatal(err)
			}
			if err := settings.Verify(t.Context(), archive, 1); err != nil {
				t.Fatal(err)
			}
			if algorithm != backup.NoEncryption {
				wrong := settings
				wrong.Password = "wrong"
				if err := wrong.Verify(t.Context(), archive, 1); err == nil {
					t.Fatal("wrong password accepted")
				}
			}
			if binary, err := exec.LookPath("7z"); err == nil {
				data, err := exec.CommandContext(t.Context(), binary, "x", "-so", "-ptest-password", archive, "data.txt").Output()
				if err != nil || string(data) != payload {
					t.Fatalf("independent 7z restore = %q, %v", data, err)
				}
			}
			reader, err := zip.OpenReader(archive)
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			if reader.File[0].IsEncrypted() != (algorithm != backup.NoEncryption) {
				t.Fatal("encryption flag does not match settings")
			}
		})
	}
}

func TestZIPRejectsCollisionsAndCanceledWork(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "source", "file")
	write(t, file, "test")
	settings := backup.ZIP{CompressionLevel: 9}
	err := settings.Create(t.Context(), filepath.Join(root, "duplicate.zip"), &backup.Manifest{Files: []string{file, file}}, filepath.Dir(file))
	if !errors.Is(err, backup.ErrInvalidConfig) {
		t.Fatalf("duplicate = %v", err)
	}
	self := filepath.Join(root, "self.zip")
	if err := settings.Create(t.Context(), self, &backup.Manifest{Files: []string{self}}, root); !errors.Is(err, backup.ErrInvalidConfig) {
		t.Fatalf("self-containing archive = %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := settings.Create(ctx, filepath.Join(root, "canceled.zip"), &backup.Manifest{Files: []string{file}}, filepath.Dir(file)); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled = %v", err)
	}
	if err := settings.Create(t.Context(), filepath.Join(root, "valid.zip"), &backup.Manifest{Files: []string{file}}, filepath.Dir(file)); err != nil {
		t.Fatal(err)
	}
	if err := settings.Verify(t.Context(), filepath.Join(root, "valid.zip"), 2); err == nil {
		t.Fatal("wrong entry count accepted")
	}
	write(t, filepath.Join(root, "corrupted.zip"), "not an archive")
	if err := settings.Verify(t.Context(), filepath.Join(root, "corrupted.zip"), 1); err == nil {
		t.Fatal("corrupt archive accepted")
	}
	if info, err := os.Stat(filepath.Join(root, "valid.zip")); err != nil || info.Size() == 0 {
		t.Fatalf("archive = %v %v", info, err)
	}
}
