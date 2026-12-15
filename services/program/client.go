package program

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

var (
	ErrNotFound    = errors.New("version not found")
	ErrNotApproved = errors.New("version is not approved")
)

type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		http: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (c *Client) GetCode(ctx context.Context, id int64) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/programs/%d", c.baseURL, id), nil)
	if err != nil {
		return "", err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var p struct {
		Code string `json:"code"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&p) != nil || !ValidCode(p.Code) {
		return "", fmt.Errorf("get code for program %d: invalid response (HTTP %d)", id, resp.StatusCode)
	}
	return p.Code, nil
}

func (c *Client) GetVersionContent(ctx context.Context, programID int64, versionNo int32) ([]byte, error) {
	url := fmt.Sprintf("%s/internal/programs/%d/versions/%d/content", c.baseURL, programID, versionNo)
	req, err := http.NewRequestWithContext(
		ctx, http.MethodGet, url, nil,
	)
	if err != nil {
		return nil, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		const maxSize = 1 << 20

		data, err := io.ReadAll(io.LimitReader(resp.Body, maxSize+1))
		if err != nil {
			return nil, err
		}
		if len(data) > maxSize {
			return nil, errors.New("program exceeds size limit")
		}

		return data, nil

	case http.StatusNotFound:
		return nil, ErrNotFound

	case http.StatusConflict:
		return nil, ErrNotApproved

	default:
		return nil, fmt.Errorf("program service: HTTP %d", resp.StatusCode)
	}
}

func (c *Client) ImportChange(ctx context.Context, programID int64, baseVersion int32, machineID int64, data []byte) error {
	url := fmt.Sprintf("%s/internal/programs/%d/versions/%d/changes/%d", c.baseURL, programID, baseVersion, machineID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("program service: HTTP %d", resp.StatusCode)
	}
	return nil
}
