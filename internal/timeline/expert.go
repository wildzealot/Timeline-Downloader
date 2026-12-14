package timeline

// The expert notebook is a separate read-only Graph result. It must never
// enter event counts, recovery checkpoints or evidence coverage.
type ExpertColumn struct{ Name, Type string }
type ExpertRun struct {
	Input, Query, Completed string
	From, To                int64
	Schema                  []ExpertColumn
	Rows                    []string
	Limited                 bool
}
