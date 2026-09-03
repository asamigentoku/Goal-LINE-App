package storage

import (
	"context"
	"errors"
)

var ErrNotFound = errors.New("image not found")

type Image struct {
	Data        []byte
	ContentType string
}

type ImageStore interface {
	Put(ctx context.Context, key string, image Image) error
	Get(ctx context.Context, key string) (Image, error)
}
