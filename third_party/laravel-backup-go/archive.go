package backup

import (
	stdzip "archive/zip"
	"compress/flate"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/yeka/zip"
)

type Encryption string

const (
	NoEncryption Encryption = "none"
	AES128       Encryption = "aes128"
	AES192       Encryption = "aes192"
	AES256       Encryption = "aes256"
)

// ZIP uses Store or Deflate. Encrypted Deflate uses the encryption library's
// default compression level. Plain Deflate honors CompressionLevel (0–9).
type ZIP struct {
	Store            bool
	CompressionLevel int
	Password         string
	Encryption       Encryption
}

func (z ZIP) validate() error {
	if z.CompressionLevel < 0 || z.CompressionLevel > 9 {
		return fmt.Errorf("%w: compression level must be 0 through 9", ErrInvalidConfig)
	}
	switch z.Encryption {
	case "", "default", NoEncryption, AES128, AES192, AES256:
		return nil
	}
	return fmt.Errorf("%w: unknown encryption algorithm", ErrInvalidConfig)
}

func (z ZIP) encrypted() bool { return z.Password != "" && z.Encryption != NoEncryption }

// Create streams a manifest into a ZIP without loading file contents in memory.
func (z ZIP) Create(ctx context.Context, filename string, manifest *Manifest, relativePath string) (err error) {
	if err := z.validate(); err != nil {
		return err
	}
	file, err := os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	output, err := file.Stat()
	if err != nil {
		return err
	}
	plain := stdzip.NewWriter(file)
	plain.RegisterCompressor(stdzip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, z.CompressionLevel) })
	var encrypted *zip.Writer
	if z.encrypted() {
		encrypted = zip.NewWriter(file)
	}
	defer func() {
		if encrypted != nil {
			err = errors.Join(err, encrypted.Close())
		} else {
			err = errors.Join(err, plain.Close())
		}
	}()
	names := map[string]bool{}
	for _, source := range manifest.Files {
		if err := ctx.Err(); err != nil {
			return err
		}
		info, err := os.Stat(source)
		if err != nil {
			return err
		}
		if os.SameFile(info, output) {
			return fmt.Errorf("%w: archive cannot contain itself", ErrInvalidConfig)
		}
		name := source
		if manifest.Root != "" && within(manifest.Root, source) {
			name, err = filepath.Rel(manifest.Root, source)
		} else if relativePath != "" && within(relativePath, source) {
			name, err = filepath.Rel(relativePath, source)
		}
		if err != nil {
			return err
		}
		name = strings.TrimLeft(filepath.ToSlash(name), "/")
		// Remove a Windows drive prefix rather than putting a colon in a ZIP name.
		if volume := filepath.VolumeName(name); volume != "" {
			name = strings.TrimLeft(strings.TrimPrefix(name, volume), "/")
		}
		if !logicalPath(name) || names[name] {
			return fmt.Errorf("%w: unsafe or duplicate archive entry %q", ErrInvalidConfig, name)
		}
		names[name] = true
		var writer io.Writer
		if encrypted != nil {
			header, err := zip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			header.Name = name
			if info.IsDir() {
				header.Name += "/"
			} else {
				header.Method = zip.Deflate
				if z.Store {
					header.Method = zip.Store
				}
				header.SetPassword(z.Password)
				algorithm := zip.AES256Encryption
				if z.Encryption == AES128 {
					algorithm = zip.AES128Encryption
				} else if z.Encryption == AES192 {
					algorithm = zip.AES192Encryption
				}
				header.SetEncryptionMethod(algorithm)
			}
			writer, err = encrypted.CreateHeader(header)
			if err != nil {
				return err
			}
		} else {
			header, err := stdzip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			header.Name = name
			if info.IsDir() {
				header.Name += "/"
			} else {
				header.Method = stdzip.Deflate
				if z.Store {
					header.Method = stdzip.Store
				}
			}
			writer, err = plain.CreateHeader(header)
			if err != nil {
				return err
			}
		}
		if !info.IsDir() {
			if !info.Mode().IsRegular() {
				return fmt.Errorf("backup: %q is not a regular file", source)
			}
			input, err := os.Open(source)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(writer, contextReader{ctx, input})
			if err := errors.Join(copyErr, input.Close()); err != nil {
				return err
			}
		}
	}
	return nil
}

// Verify opens and reads every file, checking CRCs or AES authentication.
// expected counts actual archive entries, including empty directories.
func (z ZIP) Verify(ctx context.Context, filename string, expected int) error {
	archive, err := zip.OpenReader(filename)
	if err != nil {
		return err
	}
	defer archive.Close()
	if len(archive.File) == 0 || len(archive.File) != expected {
		return fmt.Errorf("backup: archive contains %d entries, expected %d", len(archive.File), expected)
	}
	for _, file := range archive.File {
		if file.IsEncrypted() {
			file.SetPassword(z.Password)
		}
		input, err := file.Open()
		if err != nil {
			return err
		}
		_, readErr := io.Copy(io.Discard, contextReader{ctx, input})
		if err := errors.Join(readErr, input.Close()); err != nil {
			return err
		}
	}
	return nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}
