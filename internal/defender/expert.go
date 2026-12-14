package defender

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"timeline-downloader/internal/timeline"
)

// Deliberately implement a small, positive grammar. No free-form expressions,
// arbitrary table references, comments, external resources or multiple statements.
var expertClause = regexp.MustCompile(`(?i)^(where +[a-z_][a-z0-9_]* +(==|!=|=~|!~|>=|<=|>|<|has|contains|startswith|endswith) +('[^'\\|\r\n]{0,256}'|"[^"\\|\r\n]{0,256}"|[0-9]+|true|false)|project +[a-z_][a-z0-9_]*( *, *[a-z_][a-z0-9_]*)*|summarize +count\(\)( +by +[a-z_][a-z0-9_]*( *, *[a-z_][a-z0-9_]*)*)?|(order|sort) +by +[a-z_][a-z0-9_]* +(asc|desc)|take +[1-9][0-9]{0,2})$`)

func ExpertPlan(s *timeline.Store, input string, from, to int64, now time.Time) (timeline.ExpertRun, error) {
	var scope Scope
	var run timeline.ExpertRun
	if s == nil || s.Info.Mode != "Microsoft Graph" || json.Unmarshal(s.Work.Request, &scope) != nil {
		return run, errors.New("open a saved Microsoft Graph collection to use its authorized targets")
	}
	if len(input) > 8192 || strings.TrimSpace(input) == "" {
		return run, errors.New("enter a single case table and up to 8 KiB of read-only KQL")
	}
	if from < s.Info.Start || to > s.Info.End || from >= to || to-from > int64(7*24*time.Hour/time.Millisecond) {
		return run, errors.New("choose up to seven days within the case in UTC")
	}
	scope.From, scope.To = from, to
	plan, err := scope.Validate(now)
	if err != nil {
		return run, err
	}
	parts := strings.Split(input, "|")
	table := strings.TrimSpace(parts[0])
	if !slices.Contains(plan.Tables, table) || scope.predicate(table) == "" {
		return run, errors.New("start with a selected table from this collection. See Coverage for table names")
	}
	start, end := scope.times()
	compiled := query(table, scope.predicate(table), "", start, end)
	for _, part := range parts[1:] {
		clause := strings.TrimSpace(part)
		if !expertClause.MatchString(clause) {
			return run, errors.New("use a simple where comparison, project fields, summarize count() by fields, order by field asc or desc, or take. Separate steps with |")
		}
		compiled += " | " + clause
	}
	run = timeline.ExpertRun{Input: input, Query: compiled + " | take 101", From: from, To: to}
	return run, nil
}

func (c *Client) RunExpert(ctx context.Context, s *timeline.Store, run timeline.ExpertRun, notify timeline.Progress) (timeline.ExpertRun, error) {
	if err := c.CheckCase(s); err != nil {
		return timeline.ExpertRun{}, err
	}
	h := huntingSession{client: c, notify: notify, schema: &run.Schema}
	h.progress("Running scoped Graph query", 0, 1, 0)
	rows, err := h.Query(ctx, run.Query, time.UnixMilli(run.From), time.UnixMilli(run.To))
	if err != nil {
		return timeline.ExpertRun{}, err
	}
	if len(rows) > 100 {
		rows = rows[:100]
		run.Limited = true
	}
	size := 0
	for _, row := range rows {
		size += len(row)
		if size > 2<<20 || len(row) == 0 || row[0] != '{' {
			return timeline.ExpertRun{}, errors.New("invalid or oversized response. Project fewer fields or reduce the time range")
		}
		run.Rows = append(run.Rows, string(row))
	}
	run.Completed = iso(time.Now())
	return run, ctx.Err()
}
