package github

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// MergedPR is one merged pull request returned by SearchMergedPRs.
// Field shape matches the JSON envelope consumed by the engprod-daily skill.
type MergedPR struct {
	Repo       string   `json:"repo"`
	Owner      string   `json:"owner"`
	Author     string   `json:"author"`
	PRNumber   int      `json:"prNumber"`
	Subject    string   `json:"subject"`
	MergedAt   string   `json:"mergedAt"`
	URL        string   `json:"url"`
	Branch     string   `json:"branch"`
	SHA        string   `json:"sha"`
	Insertions int      `json:"insertions"`
	Deletions  int      `json:"deletions"`
	Net        int      `json:"net"`
	Body       string   `json:"body,omitempty"`
	Labels     []string `json:"labels,omitempty"`
}

// RepoCommit is one commit returned by SearchCommits.
type RepoCommit struct {
	Repo       string `json:"repo"`
	Owner      string `json:"owner"`
	SHA        string `json:"sha"`
	Author     string `json:"author"`
	Date       string `json:"date"`
	Subject    string `json:"subject"`
	URL        string `json:"url"`
	Insertions int    `json:"insertions"`
	Deletions  int    `json:"deletions"`
}

const searchPRsQuery = `query($q: String!, $cursor: String) {
  search(query: $q, type: ISSUE, first: 100, after: $cursor) {
    pageInfo { hasNextPage endCursor }
    nodes {
      ... on PullRequest {
        number
        title
        url
        mergedAt
        baseRefName
        body
        author { login }
        repository { name nameWithOwner owner { login } }
        mergeCommit { oid }
        additions
        deletions
        labels(first: 20) { nodes { name } }
      }
    }
  }
}`

type searchPRsResponse struct {
	Data struct {
		Search struct {
			PageInfo struct {
				HasNextPage bool   `json:"hasNextPage"`
				EndCursor   string `json:"endCursor"`
			} `json:"pageInfo"`
			Nodes []struct {
				Number      int    `json:"number"`
				Title       string `json:"title"`
				URL         string `json:"url"`
				MergedAt    string `json:"mergedAt"`
				BaseRefName string `json:"baseRefName"`
				Body        string `json:"body"`
				Author      struct {
					Login string `json:"login"`
				} `json:"author"`
				Repository struct {
					Name          string `json:"name"`
					NameWithOwner string `json:"nameWithOwner"`
					Owner         struct {
						Login string `json:"login"`
					} `json:"owner"`
				} `json:"repository"`
				MergeCommit struct {
					OID string `json:"oid"`
				} `json:"mergeCommit"`
				Additions int `json:"additions"`
				Deletions int `json:"deletions"`
				Labels    struct {
					Nodes []struct {
						Name string `json:"name"`
					} `json:"nodes"`
				} `json:"labels"`
			} `json:"nodes"`
		} `json:"search"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

// SearchMergedPRs returns every merged PR in `org` whose merged-at falls in [from, to].
func (c *Client) SearchMergedPRs(org string, from, to time.Time) ([]MergedPR, error) {
	q := fmt.Sprintf("org:%s is:pr is:merged merged:%s..%s",
		org, from.Format("2006-01-02"), to.Format("2006-01-02"))

	var prs []MergedPR
	cursor := ""
	for page := 0; page < 10; page++ {
		// stop pagination once GitHub says no more pages
		body, err := c.graphqlSearch(q, cursor)
		if err != nil {
			return nil, err
		}
		var resp searchPRsResponse
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, err
		}
		if len(resp.Errors) > 0 {
			return nil, fmt.Errorf("GraphQL search error: %s", resp.Errors[0].Message)
		}
		// flatten + skip nodes from non-PR types (defensive)
		for _, n := range resp.Data.Search.Nodes {
			if n.Number == 0 {
				continue
			}
			labels := make([]string, 0, len(n.Labels.Nodes))
			for _, l := range n.Labels.Nodes {
				labels = append(labels, l.Name)
			}
			prs = append(prs, MergedPR{
				Repo:       n.Repository.Name,
				Owner:      n.Repository.Owner.Login,
				Author:     n.Author.Login,
				PRNumber:   n.Number,
				Subject:    n.Title,
				MergedAt:   n.MergedAt,
				URL:        n.URL,
				Branch:     n.BaseRefName,
				SHA:        n.MergeCommit.OID,
				Insertions: n.Additions,
				Deletions:  n.Deletions,
				Net:        n.Additions - n.Deletions,
				Body:       n.Body,
				Labels:     labels,
			})
		}
		if !resp.Data.Search.PageInfo.HasNextPage {
			break
		}
		cursor = resp.Data.Search.PageInfo.EndCursor
	}
	// stable order — newest merged first
	sort.SliceStable(prs, func(i, j int) bool {
		return prs[i].MergedAt > prs[j].MergedAt
	})
	return prs, nil
}

func (c *Client) graphqlSearch(q, cursor string) ([]byte, error) {
	vars := map[string]any{"q": q}
	if cursor != "" {
		vars["cursor"] = cursor
	}
	reqBody := graphqlRequest{Query: searchPRsQuery, Variables: vars}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest("POST", graphqlEndpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	httpClient := &http.Client{Timeout: 30 * time.Second}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub GraphQL returned %d: %s", resp.StatusCode, string(respBody))
	}
	return respBody, nil
}

type searchCommitsResponse struct {
	Items []struct {
		SHA    string `json:"sha"`
		HTMLURL string `json:"html_url"`
		Commit struct {
			Author struct {
				Date string `json:"date"`
				Name string `json:"name"`
			} `json:"author"`
			Message string `json:"message"`
		} `json:"commit"`
		Author struct {
			Login string `json:"login"`
		} `json:"author"`
		Repository struct {
			Name  string `json:"name"`
			Owner struct {
				Login string `json:"login"`
			} `json:"owner"`
		} `json:"repository"`
	} `json:"items"`
	IncompleteResults bool `json:"incomplete_results"`
}

// SearchCommits returns every commit in `org` whose author-date falls in [from, to].
// Uses the REST /search/commits endpoint with the cloak-preview Accept header.
func (c *Client) SearchCommits(org string, from, to time.Time) ([]RepoCommit, error) {
	q := fmt.Sprintf("org:%s author-date:%s..%s",
		org, from.Format("2006-01-02"), to.Format("2006-01-02"))

	var commits []RepoCommit
	for page := 1; page <= 10; page++ {
		// REST search caps at 1000 results — 10 pages × 100 per page
		path := fmt.Sprintf("/search/commits?q=%s&per_page=100&page=%d&sort=author-date&order=desc",
			urlEncode(q), page)
		body, err := c.restGetWithAccept(path, "application/vnd.github.cloak-preview+json")
		if err != nil {
			return nil, err
		}
		var resp searchCommitsResponse
		if err := json.Unmarshal(body, &resp); err != nil {
			return nil, err
		}
		if len(resp.Items) == 0 {
			break
		}
		for _, item := range resp.Items {
			subject := strings.SplitN(item.Commit.Message, "\n", 2)[0]
			author := item.Author.Login
			if author == "" {
				author = item.Commit.Author.Name
			}
			commits = append(commits, RepoCommit{
				Repo:    item.Repository.Name,
				Owner:   item.Repository.Owner.Login,
				SHA:     item.SHA,
				Author:  author,
				Date:    item.Commit.Author.Date,
				Subject: subject,
				URL:     item.HTMLURL,
			})
		}
		if len(resp.Items) < 100 {
			break
		}
	}
	return commits, nil
}

// restGetWithAccept is a sibling to restGet that lets the caller supply a non-default Accept.
func (c *Client) restGetWithAccept(path, accept string) ([]byte, error) {
	url := "https://api.github.com" + path
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", accept)
	httpClient := &http.Client{Timeout: 30 * time.Second}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub API %s returned %d: %s", path, resp.StatusCode, string(body))
	}
	return body, nil
}

func urlEncode(s string) string {
	// minimal encoder for the q= query — only needs space and a few special chars
	r := strings.NewReplacer(
		" ", "+",
		":", "%3A",
		"/", "%2F",
	)
	return r.Replace(s)
}
