// Package feed is a remote-feed client: the calibration corpus's example of
// code whose unit tests are forced onto the real network.
package feed

import (
	"fmt"
	"io"
	"net/http"
	"strings"
)

type Client struct {
	base string
}

func New(base string) *Client { return &Client{base: base} }

func (c *Client) get(path string) (string, error) {
	resp, err := http.Get(c.base + path)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("feed: status %d", resp.StatusCode)
	}
	b, err := io.ReadAll(resp.Body)
	return string(b), err
}

// Latest returns the newest entry ids.
func (c *Client) Latest() ([]string, error) {
	body, err := c.get("/latest")
	if err != nil {
		return nil, err
	}
	if body == "" {
		return nil, nil
	}
	return strings.Split(body, "\n"), nil
}

// Item fetches one entry by id.
func (c *Client) Item(id string) (string, error) {
	return c.get("/item/" + id)
}

// Ping verifies the feed endpoint answers.
func (c *Client) Ping() error {
	_, err := c.get("/ping")
	return err
}
