package ipfs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Client struct {
	APIURL, GatewayURL string
	HTTP               *http.Client
}

func New(api, gateway string) *Client {
	return &Client{APIURL: strings.TrimRight(api, "/"), GatewayURL: strings.TrimRight(gateway, "/"), HTTP: &http.Client{Timeout: 10 * time.Second}}
}

func (c *Client) Publish(ctx context.Context, source, output string) (string, string, error) {
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for _, file := range []struct{ name, contents string }{{"source.rs", source}, {"output.txt", output}} {
		part, err := w.CreateFormFile("file", file.name)
		if err != nil {
			return "", "", err
		}
		if _, err = part.Write([]byte(file.contents)); err != nil {
			return "", "", err
		}
	}
	if err := w.Close(); err != nil {
		return "", "", err
	}
	u, err := url.Parse(c.APIURL + "/api/v0/add")
	if err != nil {
		return "", "", err
	}
	q := u.Query()
	q.Set("wrap-with-directory", "true")
	q.Set("pin", "true")
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), &body)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("IPFS returned HTTP %d", resp.StatusCode)
	}
	dec := json.NewDecoder(resp.Body)
	var cid string
	for dec.More() {
		var entry struct {
			Name string `json:"Name"`
			Hash string `json:"Hash"`
		}
		if err := dec.Decode(&entry); err != nil {
			return "", "", err
		}
		if entry.Name == "" && entry.Hash != "" {
			cid = entry.Hash
		}
	}
	if cid == "" {
		return "", "", errors.New("IPFS did not return a directory CID")
	}
	return cid, c.GatewayURL + "/ipfs/" + cid + "/", nil
}
