package github

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	baseURL    = "https://api.github.com"
	apiTimeout = 30 * time.Second
)

// PullRequest represents a GitHub pull request
type PullRequest struct {
	Number    int    `json:"number"`
	Title     string `json:"title"`
	State     string `json:"state"`
	HTMLURL   string `json:"html_url"`
	Head      Branch `json:"head"`
	Base      Branch `json:"base"`
	Merged    bool   `json:"merged"`
	Mergeable *bool  `json:"mergeable"`
}

// Branch represents a Git branch reference
type Branch struct {
	Ref string `json:"ref"`
	SHA string `json:"sha"`
}

// MergeResult represents the result of a merge operation
type MergeResult struct {
	SHA     string `json:"sha"`
	Merged  bool   `json:"merged"`
	Message string `json:"message"`
}

// Client is a client for the GitHub API
type Client struct {
	token      string
	httpClient *http.Client
}

// NewClient creates a new GitHub API client
func NewClient(token string) *Client {
	return &Client{
		token: token,
		httpClient: &http.Client{
			Timeout: apiTimeout,
		},
	}
}

// SetToken updates the access token
func (c *Client) SetToken(token string) {
	c.token = token
}

func (c *Client) doRequest(method, endpoint string, body interface{}) ([]byte, error) {
	var reqBody io.Reader
	if body != nil {
		jsonBody, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("failed to marshal request body: %w", err)
		}
		reqBody = bytes.NewReader(jsonBody)
	}

	reqURL := fmt.Sprintf("%s%s", baseURL, endpoint)
	req, err := http.NewRequest(method, reqURL, reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(respBody))
	}

	return respBody, nil
}

// GetPullRequest retrieves a pull request by number
func (c *Client) GetPullRequest(owner, repo string, number int) (*PullRequest, error) {
	endpoint := fmt.Sprintf("/repos/%s/%s/pulls/%d", owner, repo, number)
	respBody, err := c.doRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}

	var pr PullRequest
	if err := json.Unmarshal(respBody, &pr); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &pr, nil
}

// GetPullRequestByURL extracts owner, repo, and PR number from a GitHub PR URL and fetches it
func (c *Client) GetPullRequestByURL(prURL string) (*PullRequest, error) {
	owner, repo, number, err := ParsePRURL(prURL)
	if err != nil {
		return nil, err
	}

	return c.GetPullRequest(owner, repo, number)
}

// MergePullRequest merges a pull request
func (c *Client) MergePullRequest(owner, repo string, number int, commitTitle, commitMessage string) (*MergeResult, error) {
	endpoint := fmt.Sprintf("/repos/%s/%s/pulls/%d/merge", owner, repo, number)
	body := map[string]string{
		"merge_method": "squash",
	}
	if commitTitle != "" {
		body["commit_title"] = commitTitle
	}
	if commitMessage != "" {
		body["commit_message"] = commitMessage
	}

	respBody, err := c.doRequest(http.MethodPut, endpoint, body)
	if err != nil {
		return nil, err
	}

	var result MergeResult
	if err := json.Unmarshal(respBody, &result); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return &result, nil
}

// DeleteBranch deletes a branch from a repository
func (c *Client) DeleteBranch(owner, repo, branch string) error {
	endpoint := fmt.Sprintf("/repos/%s/%s/git/refs/heads/%s", owner, repo, branch)
	_, err := c.doRequest(http.MethodDelete, endpoint, nil)
	return err
}

// ListOpenPullRequests lists open pull requests for a repository
func (c *Client) ListOpenPullRequests(owner, repo string) ([]PullRequest, error) {
	endpoint := fmt.Sprintf("/repos/%s/%s/pulls?state=open", owner, repo)
	respBody, err := c.doRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}

	var prs []PullRequest
	if err := json.Unmarshal(respBody, &prs); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	return prs, nil
}

// MergeableStatus represents the merge status of a pull request
type MergeableStatus struct {
	Mergeable      bool   // true if PR can be merged cleanly
	MergeableState string // clean, dirty, blocked, unknown, unstable
	Reason         string // Human-readable explanation
}

// GetPullRequestMergeable checks if a PR can be merged without conflicts
func (c *Client) GetPullRequestMergeable(owner, repo string, number int) (*MergeableStatus, error) {
	pr, err := c.GetPullRequest(owner, repo, number)
	if err != nil {
		return nil, err
	}

	status := &MergeableStatus{
		Mergeable: pr.Mergeable != nil && *pr.Mergeable,
	}

	// GitHub returns null for mergeable while computing; treat as unknown
	if pr.Mergeable == nil {
		status.MergeableState = "unknown"
		status.Reason = "GitHub is still computing mergeability"
	} else if *pr.Mergeable {
		status.MergeableState = "clean"
		status.Reason = "No merge conflicts"
	} else {
		status.MergeableState = "dirty"
		status.Reason = "Merge conflicts detected"
	}

	return status, nil
}

// ParsePRURL extracts owner, repo, and PR number from a GitHub PR URL
func ParsePRURL(prURL string) (owner, repo string, number int, err error) {
	if !strings.HasPrefix(prURL, "https://github.com/") {
		return "", "", 0, fmt.Errorf("invalid GitHub URL prefix: %s", prURL)
	}

	path := strings.TrimPrefix(prURL, "https://github.com/")
	parts := strings.Split(path, "/")

	if len(parts) < 4 || parts[2] != "pull" {
		return "", "", 0, fmt.Errorf("invalid GitHub PR URL format: %s", prURL)
	}

	owner = parts[0]
	repo = parts[1]
	numberStr := parts[3]

	// Handle potential query params or fragments if any (though usually not present in simple copy-paste)
	// We only care about the number, so parsing strictly first
	number, err = strconv.Atoi(numberStr)
	if err != nil {
		return "", "", 0, fmt.Errorf("invalid PR number: %s", numberStr)
	}

	return owner, repo, number, nil
}
