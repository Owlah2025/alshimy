// Package mediatest is the storage of the site in memory, for tests that follow
// a file from the browser to the public folder and out of it again. It keeps the
// private and the public storage apart and can list what each one holds, which
// is what a test of deletion has to ask.
package mediatest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Owlah2025/alshimy/backend/internal/storage"
)

// Storage answers as the real one does: a part is accepted only at the address
// that was signed for it, an upload that was ended takes nothing more, and an
// object is read by its version.
type Storage struct {
	mu      sync.Mutex
	private map[string]object
	public  map[string]object
	uploads map[string]*upload

	// Before runs ahead of every operation, without the lock. An error makes the
	// operation fail; a function that waits makes it slow.
	Before func(ctx context.Context, operation, key string) error
}

type object struct {
	version string
	body    []byte
}

type part struct {
	etag string
	body []byte
}

type upload struct {
	key   string
	parts map[int32]part
}

func New() *Storage {
	return &Storage{private: map[string]object{}, public: map[string]object{}, uploads: map[string]*upload{}}
}

func (s *Storage) before(ctx context.Context, operation, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.Before == nil {
		return nil
	}
	return s.Before(ctx, operation, key)
}

// PrivateFiles are the names in the private storage.
func (s *Storage) PrivateFiles() []string { return s.names(s.private) }

// PublicFiles are the names in the public storage.
func (s *Storage) PublicFiles() []string { return s.names(s.public) }

func (s *Storage) names(of map[string]object) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	names := make([]string, 0, len(of))
	for name := range of {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// PublicFile is what a visitor gets at a public name.
func (s *Storage) PublicFile(key string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	file, ok := s.public[key]
	return bytes.Clone(file.body), ok
}

// PrivateFile is what stands in the private storage under a name.
func (s *Storage) PrivateFile(key string) ([]byte, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	file, ok := s.private[key]
	return bytes.Clone(file.body), ok
}

// OpenObject reads a prepared file of the private storage.
func (s *Storage) OpenObject(ctx context.Context, key string) (io.ReadCloser, int64, error) {
	if err := s.before(ctx, "open private", key); err != nil {
		return nil, 0, err
	}
	file, ok := s.PrivateFile(key)
	if !ok {
		return nil, 0, storage.ErrObjectGone
	}
	return io.NopCloser(bytes.NewReader(file)), int64(len(file)), nil
}

// PutObject writes a prepared file into the private storage.
func (s *Storage) PutObject(ctx context.Context, key string, body []byte, _ string) error {
	if err := s.before(ctx, "put private", key); err != nil {
		return err
	}
	s.PutPrivate(key, body)
	return nil
}

// DeletePrefix empties a folder of the private storage.
func (s *Storage) DeletePrefix(ctx context.Context, prefix string) error {
	if err := s.before(ctx, "delete private folder", prefix); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for key := range s.private {
		if strings.HasPrefix(key, prefix) {
			delete(s.private, key)
		}
	}
	return nil
}

// PutPrivate stores an original without an upload and returns its version.
func (s *Storage) PutPrivate(key string, body []byte) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	version := "etag:" + digest(body)
	s.private[key] = object{version: version, body: bytes.Clone(body)}
	return version
}

// OpenUploads is how many uploads hold parts that cost money.
func (s *Storage) OpenUploads() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.uploads)
}

// SendPart is the browser's PUT to an address of PresignUploadPartURL. It
// returns the ETag, as the storage does.
func (s *Storage) SendPart(address string, body []byte) (string, error) {
	parsed, err := url.Parse(address)
	if err != nil {
		return "", err
	}
	query := parsed.Query()
	number, err := strconv.ParseInt(query.Get("part"), 10, 32)
	if err != nil {
		return "", err
	}
	if query.Get("size") != strconv.Itoa(len(body)) {
		return "", fmt.Errorf("the address is signed for %s bytes, not %d", query.Get("size"), len(body))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	open, ok := s.uploads[query.Get("upload")]
	if !ok {
		return "", errors.New("the upload has ended")
	}
	etag := `"` + digest(body)[:32] + `"`
	open.parts[int32(number)] = part{etag: etag, body: bytes.Clone(body)}
	return etag, nil
}

func digest(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func (s *Storage) PresignPutURL(ctx context.Context, key, _ string, _ time.Duration) (string, error) {
	return "https://storage.example.test/" + key, s.before(ctx, "sign", key)
}

func (s *Storage) CreateMultipartUpload(ctx context.Context, key, _ string) (string, error) {
	if err := s.before(ctx, "create upload", key); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := uuid.NewString()
	s.uploads[id] = &upload{key: key, parts: map[int32]part{}}
	return id, nil
}

func (s *Storage) FindMultipartUpload(ctx context.Context, key string) (string, error) {
	if err := s.before(ctx, "find upload", key); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, open := range s.uploads {
		if open.key == key {
			return id, nil
		}
	}
	return "", nil
}

func (s *Storage) PresignUploadPartURL(ctx context.Context, wanted storage.MultipartPartUpload) (string, error) {
	if err := s.before(ctx, "sign part", wanted.Key); err != nil {
		return "", err
	}
	query := url.Values{
		"upload": {wanted.UploadID}, "part": {strconv.Itoa(int(wanted.PartNumber))}, "size": {strconv.FormatInt(wanted.SizeBytes, 10)},
	}
	return "https://storage.example.test/" + wanted.Key + "?" + query.Encode(), nil
}

func (s *Storage) ListMultipartParts(ctx context.Context, key, uploadID string) ([]storage.MultipartPart, error) {
	if err := s.before(ctx, "list parts", key); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	parts := []storage.MultipartPart{}
	if open, ok := s.uploads[uploadID]; ok {
		for number, sent := range open.parts {
			parts = append(parts, storage.MultipartPart{PartNumber: number, ETag: sent.etag, SizeBytes: int64(len(sent.body))})
		}
	}
	slices.SortFunc(parts, func(a, b storage.MultipartPart) int { return int(a.PartNumber - b.PartNumber) })
	return parts, nil
}

func (s *Storage) CompleteMultipartUpload(ctx context.Context, key, uploadID string, numbers []int32, _ []string) (string, error) {
	if err := s.before(ctx, "complete upload", key); err != nil {
		return "", err
	}
	s.mu.Lock()
	open, ok := s.uploads[uploadID]
	if !ok {
		s.mu.Unlock()
		return "", errors.New("the upload has ended")
	}
	var whole []byte
	for _, number := range numbers {
		whole = append(whole, open.parts[number].body...)
	}
	delete(s.uploads, uploadID)
	s.mu.Unlock()
	return s.PutPrivate(key, whole), nil
}

func (s *Storage) AbortMultipartUpload(ctx context.Context, key, uploadID string) error {
	if err := s.before(ctx, "abort upload", key); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.uploads, uploadID)
	return nil
}

func (s *Storage) AbortMultipartKey(ctx context.Context, key string) error {
	id, err := s.FindMultipartUpload(ctx, key)
	if err != nil || id == "" {
		return err
	}
	return s.AbortMultipartUpload(ctx, key, id)
}

func (s *Storage) MultipartObjectIdentity(ctx context.Context, key string) (string, error) {
	if err := s.before(ctx, "identity", key); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.private[key].version, nil
}

// DeleteMultipartObject refuses a version that never was one, as the real
// storage refuses the name that stands for "not finished".
func (s *Storage) DeleteMultipartObject(ctx context.Context, key, version string) error {
	if err := s.before(ctx, "delete original", key); err != nil {
		return err
	}
	if strings.HasPrefix(version, "pending:") {
		return fmt.Errorf("%q is no version of an object", version)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.private[key].version == version {
		delete(s.private, key)
	}
	return nil
}

func (s *Storage) read(ctx context.Context, operation, key, version string) ([]byte, bool, error) {
	if err := s.before(ctx, operation, key); err != nil {
		return nil, false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	found, ok := s.private[key]
	if !ok || (version != "" && found.version != version) {
		return nil, false, nil
	}
	return bytes.Clone(found.body), true, nil
}

var errNoObject = errors.New("there is no such object")

func (s *Storage) HeadObjectVersion(ctx context.Context, key, version string) (int64, bool, error) {
	body, ok, err := s.read(ctx, "head", key, version)
	return int64(len(body)), ok, err
}

func (s *Storage) DownloadPrefixVersion(ctx context.Context, key, version string, limit int64) ([]byte, error) {
	body, ok, err := s.read(ctx, "read start", key, version)
	if err == nil && !ok {
		err = errNoObject
	}
	return body[:min(int64(len(body)), limit)], err
}

func (s *Storage) HashObjectVersion(ctx context.Context, key, version string) (string, error) {
	body, ok, err := s.read(ctx, "hash", key, version)
	if err == nil && !ok {
		err = errNoObject
	}
	return digest(body), err
}

// OpenObjectVersion reads an original from the byte at offset on.
func (s *Storage) OpenObjectVersion(ctx context.Context, key, version string, offset int64) (io.ReadCloser, error) {
	body, ok, err := s.read(ctx, "open", key, version)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: %q", storage.ErrObjectGone, key)
	}
	return io.NopCloser(bytes.NewReader(body[min(offset, int64(len(body))):])), nil
}

func (s *Storage) DownloadToFileVersion(ctx context.Context, key, version string) (string, func(), error) {
	body, ok, err := s.read(ctx, "download", key, version)
	if err == nil && !ok {
		err = errNoObject
	}
	if err != nil {
		return "", nil, err
	}
	file, err := os.CreateTemp("", "alshimy-mediatest-*")
	if err != nil {
		return "", nil, err
	}
	remove := func() { _ = os.Remove(file.Name()) }
	if _, err := file.Write(body); err != nil {
		_ = file.Close()
		remove()
		return "", nil, err
	}
	return file.Name(), remove, file.Close()
}

func (s *Storage) CopyToPublic(ctx context.Context, sourceKey, sourceVersion, publicKey, _ string, _ int64, _ string) error {
	if err := s.before(ctx, "publish", publicKey); err != nil {
		return err
	}
	body, ok, err := s.read(ctx, "copy", sourceKey, sourceVersion)
	if err != nil {
		return err
	}
	if !ok {
		return errNoObject
	}
	return s.putPublic(publicKey, body)
}

func (s *Storage) PutPublicFile(ctx context.Context, publicKey, localPath, _ string) error {
	if err := s.before(ctx, "publish", publicKey); err != nil {
		return err
	}
	body, err := os.ReadFile(localPath)
	if err != nil {
		return err
	}
	return s.putPublic(publicKey, body)
}

// CopyAnswerToPublic puts a prepared recording under its public name.
func (s *Storage) CopyAnswerToPublic(ctx context.Context, privateKey, publicKey string) error {
	if err := s.before(ctx, "copy answer", publicKey); err != nil {
		return err
	}
	file, ok := s.PrivateFile(privateKey)
	if !ok {
		return storage.ErrObjectGone
	}
	return s.putPublic(publicKey, file)
}

func (s *Storage) putPublic(key string, body []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.public[key] = object{version: digest(body), body: bytes.Clone(body)}
	return nil
}

func (s *Storage) DeletePublicObject(ctx context.Context, publicKey string) error {
	if err := s.before(ctx, "delete public", publicKey); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.public, publicKey)
	return nil
}

// DeletePublicFolders returns the folders that are gone whole, as the real one
// does: one that cannot be deleted does not stop the others.
func (s *Storage) DeletePublicFolders(ctx context.Context, folders ...string) ([]string, error) {
	var gone []string
	var failures []error
	for _, folder := range folders {
		if err := s.before(ctx, "delete folder", folder); err != nil {
			failures = append(failures, err)
			continue
		}
		s.mu.Lock()
		for name := range s.public {
			if strings.HasPrefix(name, folder) {
				delete(s.public, name)
			}
		}
		s.mu.Unlock()
		gone = append(gone, folder)
	}
	return gone, errors.Join(failures...)
}

// PublicURL is the address of a public name.
func (s *Storage) PublicURL(key string) string {
	if key == "" {
		return ""
	}
	return "https://media.example.test/" + key
}
