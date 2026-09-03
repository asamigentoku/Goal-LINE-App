package storage

import (
	"context"
	"fmt"
	"io"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore/to"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/bloberror"
)

type AzureBlobImageStore struct {
	client    *azblob.Client
	container string
}

func NewAzureBlobImageStore(ctx context.Context, connectionString, container string) (*AzureBlobImageStore, error) {
	client, err := azblob.NewClientFromConnectionString(connectionString, nil)
	if err != nil {
		return nil, fmt.Errorf("azure Blobクライアントの初期化に失敗: %w", err)
	}
	if _, err := client.CreateContainer(ctx, container, nil); err != nil &&
		!bloberror.HasCode(err, bloberror.ContainerAlreadyExists) {
		return nil, fmt.Errorf("blobコンテナ %q の準備に失敗: %w", container, err)
	}
	return &AzureBlobImageStore{client: client, container: container}, nil
}

func (s *AzureBlobImageStore) Put(ctx context.Context, key string, image Image) error {
	_, err := s.client.UploadBuffer(ctx, s.container, key, image.Data, &azblob.UploadBufferOptions{
		HTTPHeaders: &blob.HTTPHeaders{BlobContentType: to.Ptr(image.ContentType)},
	})
	if err != nil {
		return fmt.Errorf("azure Blobへの画像保存に失敗: %w", err)
	}
	return nil
}

func (s *AzureBlobImageStore) Get(ctx context.Context, key string) (Image, error) {
	response, err := s.client.DownloadStream(ctx, s.container, key, nil)
	if err != nil {
		if bloberror.HasCode(err, bloberror.BlobNotFound, bloberror.ContainerNotFound) {
			return Image{}, ErrNotFound
		}
		return Image{}, fmt.Errorf("azure Blobからの画像取得に失敗: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return Image{}, fmt.Errorf("blob画像の読み込みに失敗: %w", err)
	}
	return Image{Data: data, ContentType: toValue(response.ContentType)}, nil
}

func toValue(value *string) string {
	if value == nil {
		return "application/octet-stream"
	}
	return *value
}
