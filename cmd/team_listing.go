package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	gh "github.com/nickhudkins/gh-stats/github"
	"github.com/nickhudkins/gh-stats/render"
)

// listingWindow is the time range an --prs/--commits invocation covers.
type listingWindow struct {
	Since string `json:"since"`
	Until string `json:"until"`
}

type prDayTotals struct {
	PRs        int `json:"prs"`
	Insertions int `json:"insertions"`
	Deletions  int `json:"deletions"`
	Net        int `json:"net"`
}

type prDay struct {
	Date   string         `json:"date"`
	Totals prDayTotals    `json:"totals"`
	PRs    []gh.MergedPR  `json:"prs"`
}

type prsEnvelope struct {
	Org    string        `json:"org"`
	Window listingWindow `json:"window"`
	Days   []prDay       `json:"days"`
}

type commitDayTotals struct {
	Commits    int `json:"commits"`
	Insertions int `json:"insertions"`
	Deletions  int `json:"deletions"`
	Net        int `json:"net"`
}

type commitDay struct {
	Date    string          `json:"date"`
	Totals  commitDayTotals `json:"totals"`
	Commits []gh.RepoCommit `json:"commits"`
}

type commitsEnvelope struct {
	Org    string        `json:"org"`
	Window listingWindow `json:"window"`
	Days   []commitDay   `json:"days"`
}

// listingTimeRange computes [from, to] inclusive UTC for the last N days.
func listingTimeRange(daysBack int) (time.Time, time.Time) {
	now := time.Now().UTC()
	to := now
	from := startOfDay(now).AddDate(0, 0, -(daysBack - 1))
	if daysBack <= 0 {
		from = startOfDay(now)
	}
	return from, to
}

func runTeamPRsList(org string, members []string) error {
	from, to := listingTimeRange(days)

	// fetch (cached when current-day window is fresh)
	stop := startSpinner(fmt.Sprintf("Searching merged PRs in %s...", org))
	prs, _, err := client.SearchMergedPRsCached(org, from, to, fetchOpts())
	stop()
	if err != nil {
		return err
	}

	memberSet := lowerSet(members)
	if memberFilter != "" {
		memberSet = map[string]bool{strings.ToLower(memberFilter): true}
	}
	// keep only PRs authored by an org member (case-insensitive match)
	filtered := make([]gh.MergedPR, 0, len(prs))
	for _, pr := range prs {
		if memberSet[strings.ToLower(pr.Author)] {
			filtered = append(filtered, pr)
		}
	}

	envelope := prsEnvelope{
		Org:    org,
		Window: listingWindow{Since: from.Format(time.RFC3339), Until: to.Format(time.RFC3339)},
		Days:   groupPRsByDay(filtered),
	}

	if jsonOutput {
		return writeJSON(envelope)
	}
	return writePRsText(envelope)
}

func runTeamCommitsList(org string, members []string) error {
	from, to := listingTimeRange(days)

	stop := startSpinner(fmt.Sprintf("Searching commits in %s...", org))
	commits, _, err := client.SearchCommitsCached(org, from, to, fetchOpts())
	stop()
	if err != nil {
		return err
	}

	memberSet := lowerSet(members)
	if memberFilter != "" {
		memberSet = map[string]bool{strings.ToLower(memberFilter): true}
	}
	// keep only commits whose author is an org member
	filtered := make([]gh.RepoCommit, 0, len(commits))
	for _, c := range commits {
		if memberSet[strings.ToLower(c.Author)] {
			filtered = append(filtered, c)
		}
	}

	envelope := commitsEnvelope{
		Org:    org,
		Window: listingWindow{Since: from.Format(time.RFC3339), Until: to.Format(time.RFC3339)},
		Days:   groupCommitsByDay(filtered),
	}

	if jsonOutput {
		return writeJSON(envelope)
	}
	return writeCommitsText(envelope)
}

func groupPRsByDay(prs []gh.MergedPR) []prDay {
	byDate := map[string][]gh.MergedPR{}
	for _, pr := range prs {
		key := dateKey(pr.MergedAt)
		if key == "" {
			continue
		}
		byDate[key] = append(byDate[key], pr)
	}
	dates := make([]string, 0, len(byDate))
	for d := range byDate {
		dates = append(dates, d)
	}
	// newest day first
	sort.Sort(sort.Reverse(sort.StringSlice(dates)))

	out := make([]prDay, 0, len(dates))
	for _, d := range dates {
		bucket := byDate[d]
		totals := prDayTotals{PRs: len(bucket)}
		for _, pr := range bucket {
			totals.Insertions += pr.Insertions
			totals.Deletions += pr.Deletions
		}
		totals.Net = totals.Insertions - totals.Deletions
		out = append(out, prDay{Date: d, Totals: totals, PRs: bucket})
	}
	return out
}

func groupCommitsByDay(commits []gh.RepoCommit) []commitDay {
	byDate := map[string][]gh.RepoCommit{}
	for _, c := range commits {
		key := dateKey(c.Date)
		if key == "" {
			continue
		}
		byDate[key] = append(byDate[key], c)
	}
	dates := make([]string, 0, len(byDate))
	for d := range byDate {
		dates = append(dates, d)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dates)))

	out := make([]commitDay, 0, len(dates))
	for _, d := range dates {
		bucket := byDate[d]
		totals := commitDayTotals{Commits: len(bucket)}
		for _, c := range bucket {
			totals.Insertions += c.Insertions
			totals.Deletions += c.Deletions
		}
		totals.Net = totals.Insertions - totals.Deletions
		out = append(out, commitDay{Date: d, Totals: totals, Commits: bucket})
	}
	return out
}

// dateKey extracts YYYY-MM-DD from an RFC3339 timestamp.
func dateKey(ts string) string {
	if len(ts) < 10 {
		return ""
	}
	return ts[:10]
}

func lowerSet(values []string) map[string]bool {
	s := make(map[string]bool, len(values))
	for _, v := range values {
		s[strings.ToLower(v)] = true
	}
	return s
}

func writeJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func writePRsText(env prsEnvelope) error {
	if len(env.Days) == 0 {
		render.Dim.Println("No merged PRs found in window.")
		return nil
	}
	w := os.Stdout
	for _, day := range env.Days {
		fmt.Fprintf(w, "%s  %d PRs  +%d -%d  net %d\n",
			day.Date, day.Totals.PRs, day.Totals.Insertions, day.Totals.Deletions, day.Totals.Net)
		for _, pr := range day.PRs {
			fmt.Fprintf(w, "  %-20s %-15s #%-5d %-12s +%-4d -%-4d %s\n",
				truncate(pr.Repo, 20), truncate(pr.Author, 15),
				pr.PRNumber, truncate(pr.Branch, 12),
				pr.Insertions, pr.Deletions, pr.Subject)
		}
	}
	return nil
}

func writeCommitsText(env commitsEnvelope) error {
	if len(env.Days) == 0 {
		render.Dim.Println("No commits found in window.")
		return nil
	}
	w := os.Stdout
	for _, day := range env.Days {
		fmt.Fprintf(w, "%s  %d commits  +%d -%d  net %d\n",
			day.Date, day.Totals.Commits, day.Totals.Insertions, day.Totals.Deletions, day.Totals.Net)
		for _, c := range day.Commits {
			short := c.SHA
			if len(short) > 7 {
				short = short[:7]
			}
			fmt.Fprintf(w, "  %-20s %-15s %s  %s\n",
				truncate(c.Repo, 20), truncate(c.Author, 15), short, c.Subject)
		}
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if n <= 1 {
		return s[:n]
	}
	return s[:n-1] + "…"
}
