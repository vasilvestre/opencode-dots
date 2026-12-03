package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"opencode-dots/internal/store"
)

// evidenceCommand runs `repos evidence record|export|prune` (ADR 0065). It has its own flags:
// the shared set of `repos db` is already crowded.
func evidenceCommand(ctx context.Context, out io.Writer, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: repos evidence record|export|prune [flags]")
	}
	sub := args[0]
	fs := flag.NewFlagSet("repos evidence "+sub, flag.ContinueOnError)
	dir := fs.String("dir", ".", "repository root")
	dbPath := fs.String("db", "", "the database file (default: $STATE_DIR/dots.db)")
	repo := fs.String("repo", "", "OWNER/REPO")
	run := fs.String("run", "", "record: the run id")
	workflow := fs.String("workflow", "", "record: the workflow name")
	step := fs.String("step", "", "record: the agent step")
	model := fs.String("model", "", "record: the model")
	provider := fs.String("provider", "", "record: the provider")
	file := fs.String("file", "", "record: the prompt file whose size and hash are kept")
	since := fs.String("since", "", "export: only rows from this date, YYYY-MM-DD")
	days := fs.Int("days", 90, "prune: delete rows older than this many days")
	apply := fs.Bool("apply", false, "prune: delete, instead of counting")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	st, err := store.Open(resolveDB(*dir, *dbPath))
	if err != nil {
		return err
	}
	defer st.Close()
	switch sub {
	case "record":
		c := store.ModelCall{Repo: *repo, RunID: *run, Workflow: *workflow, Step: *step, Model: *model, Provider: *provider}
		if *file != "" {
			data, err := os.ReadFile(*file)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			c.Bytes, c.SHA256 = int64(len(data)), hex.EncodeToString(sum[:])
		}
		return st.RecordModelCall(ctx, c)
	case "export":
		if *repo == "" {
			return errors.New("repos evidence export: -repo is required")
		}
		var from time.Time
		if *since != "" {
			if from, err = time.Parse("2006-01-02", *since); err != nil {
				return fmt.Errorf("repos evidence export: -since wants YYYY-MM-DD: %w", err)
			}
		}
		rows, err := st.ModelCalls(ctx, *repo, from)
		if err != nil {
			return err
		}
		if err := st.RecordAudit(ctx, "evidence-export", *repo, "local", 200); err != nil {
			return err
		}
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)
	case "prune":
		if *days < 1 {
			return errors.New("repos evidence prune: -days must be 1 or more")
		}
		before := time.Now().AddDate(0, 0, -*days)
		if !*apply {
			fmt.Fprintf(out, "evidence: dry run, add -apply to delete the rows older than %d days\n", *days)
			return nil
		}
		n, err := st.PruneModelCalls(ctx, before)
		fmt.Fprintf(out, "evidence: deleted %d row(s) older than %d days\n", n, *days)
		return err
	}
	return fmt.Errorf("repos evidence: unknown subcommand %q", sub)
}
