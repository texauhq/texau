package services

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
)

// inMemS3 records Upload calls for webhook payload S3 spill assertions.
type inMemS3 struct {
	mu      sync.Mutex
	objects map[string][]byte
}

func newInMemS3() *inMemS3 {
	return &inMemS3{objects: make(map[string][]byte)}
}

func (s *inMemS3) Upload(_ context.Context, key string, data []byte, _ string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := make([]byte, len(data))
	copy(cp, data)
	s.objects[key] = cp
	return nil
}

func (s *inMemS3) UploadStream(_ context.Context, key string, r io.Reader, _ string) error {
	b, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	return s.Upload(context.Background(), key, b, "")
}

func (s *inMemS3) Download(_ context.Context, key string) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.objects[key]
	if !ok {
		return nil, fmt.Errorf("missing key %s", key)
	}
	return b, nil
}

func (s *inMemS3) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.objects, key)
	return nil
}

func (s *inMemS3) Exists(_ context.Context, key string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.objects[key]
	return ok, nil
}

func (s *inMemS3) GetPresignedURL(_ context.Context, key string, _ int64) (string, error) {
	return "https://s3.local/" + key, nil
}

func (s *inMemS3) SumPrefixBytes(_ context.Context, prefix string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var total int64
	for k, b := range s.objects {
		if strings.HasPrefix(k, prefix) {
			total += int64(len(b))
		}
	}
	return total, nil
}
