package github

import (
	"backend/env"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

type Client struct {
	token      string
	owner      string
	baseURL    string
	httpClient *http.Client
}

func newClient() *Client {
	return &Client{
		token:   env.Get("GITHUB_TOKEN", ""),
		owner:   env.Get("GITHUB_OWNER", ""),
		baseURL: "https://api.github.com",
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

type IssueRequest struct {
	Title  string   `json:"title"`
	Body   string   `json:"body"`
	Labels []string `json:"labels"`
}

type IssueResponse struct {
	HTMLURL string `json:"html_url"`
	Number  int    `json:"number"`
}

func (c *Client) PostIssue(ctx context.Context, repoName string, reqBody IssueRequest) (*IssueResponse, error) {
	if c.token == "" || c.owner == "" {
		return nil, errors.New("GITHUB_TOKEN e GITHUB_OWNER precisam estar configurados")
	}

	endpoint := fmt.Sprintf("%s/repos/%s/%s/issues", c.baseURL, url.PathEscape(c.owner), url.PathEscape(repoName))

	jsonPayload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed Marshal Payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewBuffer(jsonPayload))
	if err != nil {
		return nil, fmt.Errorf("failed Http Request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "NitelogBot")

	res, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed Github Request: %w", err)
	}
	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("github Unexpected Error: %d", res.StatusCode)
	}

	var issueRes IssueResponse
	if err := json.NewDecoder(res.Body).Decode(&issueRes); err != nil {
		return nil, fmt.Errorf("failed to decode Github Response: %w", err)
	}

	return &issueRes, nil
}
