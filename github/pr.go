package github

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// PRDetailMetadata mirrors the engprod-analyze-pr/-commit JSON contract.
type PRDetailMetadata struct {
	Repo       string `json:"repo"`
	Number     int    `json:"number,omitempty"`
	SHA        string `json:"sha"`
	Branch     string `json:"branch"`
	MergedAt   string `json:"merged_at,omitempty"`
	Author     string `json:"author"`
	Subject    string `json:"subject"`
	Insertions int    `json:"insertions"`
	Deletions  int    `json:"deletions"`
	PRURL      string `json:"pr_url,omitempty"`
}

// PRDetail is what `gh-stats pr` emits.
type PRDetail struct {
	Metadata  PRDetailMetadata `json:"metadata"`
	Diff      string           `json:"diff"`
	Truncated bool             `json:"truncated"`
}

// maxDiffBytes caps how much diff text we include before truncating.
const maxDiffBytes = 200 * 1024

// shaRE matches a git SHA prefix or full hash (≥7 hex chars).
var shaRE = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)

// FetchPRDetail returns metadata + combined diff for one PR (numeric) or commit (SHA).
// `spec` formats:
//   - "owner/repo/123"
//   - "owner/repo/<sha>"
func (c *Client) FetchPRDetail(spec string) (*PRDetail, error) {
	owner, repo, ident, err := parsePRSpec(spec)
	if err != nil {
		return nil, err
	}
	repoSlug := owner + "/" + repo

	// SHA wins over PR number for ≥7-char identifiers — long all-digit
	// strings are far more likely to be short SHAs than PR numbers.
	if shaRE.MatchString(ident) {
		return fetchBySHA(repoSlug, repo, ident)
	}
	if num, ok := asPRNumber(ident); ok {
		return fetchByPRNumber(repoSlug, repo, num)
	}
	return nil, fmt.Errorf("could not parse %q as PR number or SHA", ident)
}

func parsePRSpec(spec string) (owner, repo, ident string, err error) {
	parts := strings.Split(spec, "/")
	if len(parts) != 3 {
		return "", "", "", fmt.Errorf("expected <owner>/<repo>/<num-or-sha>, got %q", spec)
	}
	owner, repo, ident = parts[0], parts[1], parts[2]
	if owner == "" || repo == "" || ident == "" {
		return "", "", "", fmt.Errorf("empty segment in %q", spec)
	}
	return owner, repo, ident, nil
}

func asPRNumber(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

type ghPRView struct {
	Number      int    `json:"number"`
	Title       string `json:"title"`
	HeadRefName string `json:"headRefName"`
	BaseRefName string `json:"baseRefName"`
	MergedAt    string `json:"mergedAt"`
	Author      struct {
		Login string `json:"login"`
	} `json:"author"`
	Additions   int `json:"additions"`
	Deletions   int `json:"deletions"`
	MergeCommit struct {
		OID string `json:"oid"`
	} `json:"mergeCommit"`
	URL string `json:"url"`
}

func fetchByPRNumber(repoSlug, repoName string, num int) (*PRDetail, error) {
	// metadata via gh pr view
	metaJSON, err := runGh("pr", "view", strconv.Itoa(num), "-R", repoSlug,
		"--json", "number,title,headRefName,baseRefName,mergedAt,author,additions,deletions,mergeCommit,url")
	if err != nil {
		return nil, fmt.Errorf("gh pr view: %w", err)
	}
	var pr ghPRView
	if err := json.Unmarshal([]byte(metaJSON), &pr); err != nil {
		return nil, fmt.Errorf("parse gh pr view: %w", err)
	}
	// combined diff
	diff, err := runGh("pr", "diff", strconv.Itoa(num), "-R", repoSlug)
	if err != nil {
		return nil, fmt.Errorf("gh pr diff: %w", err)
	}
	diff, truncated := truncateDiff(diff)
	return &PRDetail{
		Metadata: PRDetailMetadata{
			Repo:       repoName,
			Number:     pr.Number,
			SHA:        pr.MergeCommit.OID,
			Branch:     pr.BaseRefName,
			MergedAt:   pr.MergedAt,
			Author:     pr.Author.Login,
			Subject:    pr.Title,
			Insertions: pr.Additions,
			Deletions:  pr.Deletions,
			PRURL:      pr.URL,
		},
		Diff:      diff,
		Truncated: truncated,
	}, nil
}

type ghCommitView struct {
	SHA    string `json:"sha"`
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
	Stats struct {
		Additions int `json:"additions"`
		Deletions int `json:"deletions"`
	} `json:"stats"`
	HTMLURL string `json:"html_url"`
}

func fetchBySHA(repoSlug, repoName, sha string) (*PRDetail, error) {
	// metadata via gh api
	metaJSON, err := runGh("api", fmt.Sprintf("repos/%s/commits/%s", repoSlug, sha))
	if err != nil {
		return nil, fmt.Errorf("gh api commits: %w", err)
	}
	var commit ghCommitView
	if err := json.Unmarshal([]byte(metaJSON), &commit); err != nil {
		return nil, fmt.Errorf("parse commit metadata: %w", err)
	}
	// diff with v3.diff Accept header
	diff, err := runGh("api", "-H", "Accept: application/vnd.github.v3.diff",
		fmt.Sprintf("repos/%s/commits/%s", repoSlug, sha))
	if err != nil {
		return nil, fmt.Errorf("gh api diff: %w", err)
	}
	diff, truncated := truncateDiff(diff)
	subject := strings.SplitN(commit.Commit.Message, "\n", 2)[0]
	author := commit.Author.Login
	if author == "" {
		author = commit.Commit.Author.Name
	}
	return &PRDetail{
		Metadata: PRDetailMetadata{
			Repo:       repoName,
			SHA:        commit.SHA,
			Branch:     "",
			MergedAt:   commit.Commit.Author.Date,
			Author:     author,
			Subject:    subject,
			Insertions: commit.Stats.Additions,
			Deletions:  commit.Stats.Deletions,
			PRURL:      commit.HTMLURL,
		},
		Diff:      diff,
		Truncated: truncated,
	}, nil
}

func truncateDiff(diff string) (string, bool) {
	if len(diff) <= maxDiffBytes {
		return diff, false
	}
	return diff[:maxDiffBytes], true
}

func runGh(args ...string) (string, error) {
	cmd := exec.Command("gh", args...)
	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return "", fmt.Errorf("%s: %s", err, strings.TrimSpace(string(exitErr.Stderr)))
		}
		return "", err
	}
	return string(out), nil
}
