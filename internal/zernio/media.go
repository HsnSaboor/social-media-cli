package zernio

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// MediaUpload is the result of uploading one file.
type MediaUpload struct {
	UploadID string          `json:"uploadId"`
	URL      string          `json:"url"`
	Raw      json.RawMessage `json:"-"`
}

// UploadMedia runs Zernio's presigned upload flow:
//
//	POST /media/uploads            -> {uploadId, uploadUrl, url}
//	PUT  <uploadUrl>               (bytes, same Content-Type, no Authorization)
//	POST /media/uploads/{id}/complete
func (c *Client) UploadMedia(ctx context.Context, filePath string) (*MediaUpload, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}

	contentType := guessContentType(filepath.Ext(filePath))
	req := map[string]any{
		"filename":    filepath.Base(filePath),
		"contentType": contentType,
		"size":        info.Size(),
	}
	resp, err := c.Do(ctx, http.MethodPost, "/media/uploads", nil, req, nil)
	if err != nil {
		return nil, err
	}
	var created struct {
		UploadID  string `json:"uploadId"`
		ID        string `json:"id"`
		UploadURL string `json:"uploadUrl"`
		URL       string `json:"url"`
	}
	if err := json.Unmarshal(resp.Body, &created); err != nil {
		return nil, fmt.Errorf("media uploads: %w", err)
	}
	// v2 names the upload `id`; older responses used `uploadId`.
	uploadID := created.UploadID
	if uploadID == "" {
		uploadID = created.ID
	}
	if created.UploadURL == "" || uploadID == "" {
		return nil, fmt.Errorf("media uploads: response missing uploadUrl/uploadId")
	}

	put, err := http.NewRequestWithContext(ctx, http.MethodPut, created.UploadURL, io.LimitReader(f, info.Size()))
	if err != nil {
		return nil, err
	}
	// The presigned URL is already authorised: no bearer token here.
	put.Header.Set("Content-Type", contentType)
	put.ContentLength = info.Size()
	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	res, err := httpClient.Do(put)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return nil, fmt.Errorf("media upload PUT: %s: %s", res.Status, bytes.TrimSpace(body))
	}

	if _, err := c.Do(ctx, http.MethodPost, "/media/uploads/"+uploadID+"/complete", nil, nil, nil); err != nil {
		return nil, err
	}
	return &MediaUpload{UploadID: uploadID, URL: created.URL, Raw: resp.Body}, nil
}

func guessContentType(ext string) string {
	switch ext {
	case ".mp4":
		return "video/mp4"
	case ".mov":
		return "video/quicktime"
	case ".webm":
		return "video/webm"
	case ".mp3":
		return "audio/mpeg"
	case ".opus":
		return "audio/ogg"
	case ".wav":
		return "audio/wav"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".pdf":
		return "application/pdf"
	default:
		return "application/octet-stream"
	}
}
