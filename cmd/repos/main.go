// Command repos turns repos.yaml, the one list of repositories the dot works on,
// into the files the other tools read: awf-gh.yaml, tend.list and repos.map.
//
//	repos generate   write the generated files (only the ones that changed)
//	repos check      exit 1 when a generated file is out of date, write nothing
//	repos spend      what the runs of one UTC day cost, per repository (ADR 0036)
//	repos features   list the keys a repository accepts
//	repos db         the database side of repos.yaml: import, export, check, list (ADR 0024)
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"opencode-dots/internal/statedir"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"opencode-dots/internal/repos"
	"opencode-dots/internal/store"
	"opencode-dots/internal/workitem"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd, args := os.Args[1], os.Args[2:]
	if cmd == "evidence" {
		fail(evidenceCommand(context.Background(), os.Stdout, args))
		return
	}
	sub := ""
	if cmd == "db" || cmd == "events" {
		// `repos db import -workspace x`: the flags follow the subcommand.
		if len(args) == 0 {
			usage()
			os.Exit(2)
		}
		sub, args = args[0], args[1:]
		if cmd == "db" && sub == "worker" && len(args) > 0 {
			// `repos db worker register -name x`: the action, then its flags.
			sub, args = "worker-"+args[0], args[1:]
		}
		if cmd == "db" && sub == "link" && len(args) > 0 {
			// `repos db link propose -a X -b Y`: the action, then its flags.
			sub, args = "link-"+args[0], args[1:]
		}
	}
	fs := flag.NewFlagSet("repos "+cmd, flag.ExitOnError)
	dir := fs.String("dir", ".", "repository root: holds repos.yaml and receives the generated files")
	awfURL := fs.String("awf-url", "", "awf_url of the generated awf-gh.yaml (default: keep the current one)")
	statePath := fs.String("state-path", "", "state_path of the generated awf-gh.yaml (default: keep the current one)")
	dbPath := fs.String("db", "", "db: the database file (default: $STATE_DIR/dots.db, else <dir>/state/dots.db)")
	workspace := fs.String("workspace", "default", "db: the workspace of the projects")
	prune := fs.Bool("prune", false, "db import: delete the projects the file omits, unless work items name them")
	stateDir := fs.String("state", "", "spend: the state directory (default: $STATE_DIR, else <dir>/state)")
	day := fs.String("day", "", "spend: the UTC day, YYYY-MM-DD (default: today)")
	fromDB := fs.Bool("from-db", false, "generate, check: build the files from the database instead of repos.yaml (ADR 0024, step 2)")
	ev := workitem.GitHubEvent{}
	linked := fs.String("linked", "", "db observe: issue numbers GitHub links to the pull request, comma separated")
	fs.StringVar(&ev.Repo, "repo", "", "db observe, db work-items, db ingest: the repository")
	var ing dbIngest
	fs.StringVar(&ing.Source, "source", "", "db ingest: the source of the report on stdin (advisory, jira, sentry)")
	fs.StringVar(&ing.Project, "project", "", "db ingest -source jira, sentry: the Jira project key or the Sentry project slug")
	fs.StringVar(&ing.Org, "org", "", "db ingest -source sentry: the Sentry organization slug")
	fs.StringVar(&ing.Lock, "lock", "", "db ingest: the composer.lock whose installed versions classify the advisories")
	fs.StringVar(&ing.Floor, "floor", "", "db ingest: the sensitive vocabulary file (default <dir>/workflows/data/classify-floor.txt)")
	fs.BoolVar(&ing.JSON, "json", false, "db ingest, db work-items: JSON instead of a line (an advisory per object, the item with its payload)")
	fs.StringVar(&ev.Kind, "kind", "", "db observe: the event (pr-opened, issue-opened, ...)")
	fs.IntVar(&ev.Number, "number", 0, "db observe: the issue or pull request number")
	fs.StringVar(&ev.Branch, "branch", "", "db observe: the head branch of a pull request")
	fs.StringVar(&ev.Actor, "actor", "", "db observe: the GitHub login that caused the event")
	fs.StringVar(&ev.Title, "title", "", "db observe: the title, kept on a new work item")
	var cl dbClaim
	fs.StringVar(&cl.ID, "claim", "", "db heartbeat, db release: the claim id")
	fs.StringVar(&cl.WorkItem, "work-item", "", "db claim, db claims: the work item id")
	fs.StringVar(&cl.Ref, "ref", "", "db claim, db work-items: a reference of the work item, such as github:owner/repo#12 or advisory:GHSA-x@owner/repo")
	fs.StringVar(&cl.Machine, "machine", "", "db claim: the machine that holds the claim")
	fs.DurationVar(&cl.TTL, "ttl", 0, "db claim, db heartbeat, db worker: time to live (default 90s, at most 1h)")
	fs.StringVar(&cl.Name, "name", "", "db worker: the worker name")
	fs.StringVar(&cl.Capabilities, "capabilities", "", "db worker register: what the worker offers, a JSON object")
	var lk dbLink
	fs.StringVar(&lk.File, "file", "", "db link propose: a JSON file with a, b, confidence, reason, evidence")
	fs.StringVar(&lk.A, "a", "", "db link propose: the work item that keeps the references")
	fs.StringVar(&lk.B, "b", "", "db link propose: the work item whose references would move onto it")
	fs.Float64Var(&lk.Confidence, "confidence", 0, "db link propose: 0 to 1")
	fs.StringVar(&lk.Reason, "reason", "", "db link propose: why, one short paragraph")
	fs.StringVar(&lk.Evidence, "evidence", "", "db link propose: a small JSON object")
	fs.StringVar(&lk.ID, "id", "", "db link accept, decline, split: the proposal id (split also takes it as the argument)")
	fs.IntVar(&lk.Max, "max", 0, "db link candidates: at most this many pairs (default 5, at most 50)")
	fs.StringVar(&lk.Out, "out", "", "db link candidates: the directory that receives one pair-NNN.json per pair")
	fs.StringVar(&lk.By, "by", "", "db link: who proposes or decides (default dot, cli)")
	fs.Usage = func() { usage(); fs.PrintDefaults() }
	if err := fs.Parse(args); err != nil {
		os.Exit(2)
	}
	fs.Visit(func(f *flag.Flag) { lk.ConfidenceSet = lk.ConfidenceSet || f.Name == "confidence" })
	override := repos.Settings{AwfURL: *awfURL, StatePath: *statePath}

	switch cmd {
	case "features":
		fmt.Println(strings.Join(repos.FeatureDocs(), "\n"))
	case "generate", "check":
		fail(generate(*dir, override, cmd == "check", *fromDB, *dbPath, *workspace))
	case "spend":
		fail(spendCommand(os.Stdout, *dir, *stateDir, *day, fs.Arg(0)))
	case "events":
		fail(eventsCommand(sub, fs.Args()))
	case "db":
		nums, err := parseNumbers(*linked)
		if err != nil {
			fail(err)
		}
		ev.LinkedIssues = nums
		cl.Branch, cl.Actor, cl.Repo = ev.Branch, ev.Actor, ev.Repo
		ing.Repo = ev.Repo
		lk.Workspace = *workspace
		if lk.ID == "" && fs.NArg() > 0 {
			lk.ID = fs.Arg(0)
		}
		err = dbCommand(sub, *dir, *dbPath, *workspace, *prune, ev, cl, ing, lk)
		var held heldError
		if errors.As(err, &held) {
			fmt.Println(held.Error())
			os.Exit(exitClaimed)
		}
		fail(err)
	default:
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: repos generate|check|features [-dir DIR] [-awf-url URL] [-state-path PATH]")
	fmt.Fprintln(os.Stderr, "       repos spend [-state DIR] [-day YYYY-MM-DD] [OWNER/REPO]")
	fmt.Fprintln(os.Stderr, "       repos db import|export|check|list|work-items [-dir DIR] [-db FILE] [-workspace NAME] [-prune]")
	fmt.Fprintln(os.Stderr, "       repos db work-items [-repo R] [-ref REF] [-json]   the items, or one item with its payload")
	fmt.Fprintln(os.Stderr, "       repos db observe -repo R -kind K -number N -actor LOGIN [-branch B] [-linked 12,13] [-title T]")
	fmt.Fprintln(os.Stderr, "       repos db ingest -source advisory -repo R [-lock composer.lock] [-json] < composer-audit.json")
	fmt.Fprintln(os.Stderr, "       repos db ingest -source jira -repo R -project KEY [-json] < jira-search.json")
	fmt.Fprintln(os.Stderr, "       repos db ingest -source sentry -repo R -org O -project P [-json] < sentry-issues.json")
	fmt.Fprintln(os.Stderr, "       repos db claim -actor LOGIN -machine M (-work-item ID | -ref REF) [-branch B] [-ttl 90s]")
	fmt.Fprintln(os.Stderr, "       repos db heartbeat|release -claim ID    repos db claims -work-item ID")
	fmt.Fprintln(os.Stderr, "       repos db worker register -name N -machine M [-capabilities JSON] [-ttl 90s]   heartbeat|expire -name N   list")
	fmt.Fprintln(os.Stderr, "       repos db link propose -a ID -b ID -confidence 0.8 -reason T [-evidence JSON] [-by NAME] | -file F.json   list   accept|decline|split ID [-by NAME]   candidates -out DIR [-max N]")
	fmt.Fprintln(os.Stderr, "       repos db claimed -repo R -branch B      exit 0 when free, 10 when a human holds the branch")
	fmt.Fprintln(os.Stderr, "       repos evidence record -repo R -run ID -workflow W -step S -model M -provider P -file PROMPT   export -repo R [-since DATE]   prune -days N [-apply]")
	fmt.Fprintln(os.Stderr, "       repos events publish TOPIC DATA | subscribe TOPIC...   (DOTS_MERCURE_URL, DOTS_MERCURE_SECRET)")
	fmt.Fprintln(os.Stderr, "       repos generate|check -from-db   build the files from the database (ADR 0024, step 2)")
}

func fail(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "repos:", err)
		os.Exit(1)
	}
}

func generate(dir string, override repos.Settings, checkOnly, fromDB bool, dbPath, workspace string) error {
	var files map[string][]byte
	if fromDB {
		st, err := store.Open(resolveDB(dir, dbPath))
		if err != nil {
			return err
		}
		defer st.Close()
		if files, err = repos.BuildFromStore(context.Background(), st, workspace, dir, override); err != nil {
			return err
		}
	} else {
		data, err := os.ReadFile(filepath.Join(dir, repos.SourceFile))
		if err != nil {
			return fmt.Errorf("%w (copy repos.example.yaml to repos.yaml)", err)
		}
		if files, err = repos.Build(data, dir, override); err != nil {
			return err
		}
	}
	warnStaleWatchers(dir, files)
	if checkOnly {
		if stale := repos.Diff(dir, files); len(stale) > 0 {
			return fmt.Errorf("out of date, run `make repos`: %s", strings.Join(stale, ", "))
		}
		fmt.Println("repos: generated files are up to date")
		return nil
	}
	changed, err := repos.Write(dir, files)
	if err != nil {
		return err
	}
	if len(changed) == 0 {
		fmt.Println("repos: nothing changed")
		return nil
	}
	fmt.Println("repos: wrote", strings.Join(changed, ", "))
	return nil
}

// warnStaleWatchers names a watcher file that this run does not generate any
// more: it stays on disk and keeps driving awf-gh until it is removed.
func warnStaleWatchers(dir string, files map[string][]byte) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if _, generated := files[name]; generated || !repos.IsWatcherFile(name) {
			continue
		}
		fmt.Fprintf(os.Stderr, "repos: %s is no longer generated; it is left as it is and still drives awf-gh: remove it to stop that watcher\n", name)
	}
}

// dbCommand is the database side of repos.yaml (ADR 0024, step 1). repos.yaml stays the
// source: `import` loads it, `check` compares what the database would generate with what
// the file generates, `export` and `list` read the database back.
func dbCommand(sub, dir, dbPath, workspace string, prune bool, ev workitem.GitHubEvent, cl dbClaim, ing dbIngest, lk dbLink) error {
	dbPath = resolveDB(dir, dbPath)
	st, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()
	switch sub {
	case "import":
		data, err := os.ReadFile(filepath.Join(dir, repos.SourceFile))
		if err != nil {
			return err
		}
		res, err := repos.ImportToStore(ctx, st, workspace, data, prune)
		if err != nil {
			return err
		}
		fmt.Printf("repos: %d added, %d updated, %d unchanged in workspace %q (%s)\n", res.Added, res.Updated, res.Unchanged, workspace, dbPath)
		if len(res.Pruned) > 0 {
			fmt.Println("repos: pruned", strings.Join(res.Pruned, ", "))
		}
		if len(res.Kept) > 0 {
			fmt.Println("repos: kept, work items name them:", strings.Join(res.Kept, ", "))
		}
		return nil
	case "export":
		out, err := repos.ExportYAML(ctx, st, workspace)
		if err != nil {
			return err
		}
		_, err = os.Stdout.Write(out)
		return err
	case "check":
		data, err := os.ReadFile(filepath.Join(dir, repos.SourceFile))
		if err != nil {
			return err
		}
		differ, err := repos.DiffStoreAndFile(ctx, st, workspace, data, dir)
		if err != nil {
			return err
		}
		if len(differ) > 0 {
			return fmt.Errorf("the database and repos.yaml generate different files: %s (run `repos db import`)", strings.Join(differ, ", "))
		}
		fmt.Println("repos: the database and repos.yaml generate the same files")
		return nil
	case "observe":
		res, err := workitem.Observe(ctx, st, workspace, ev)
		if err != nil {
			return err
		}
		state := "existing"
		if res.Created {
			state = "created"
		}
		fmt.Printf("work_item=%s %s refs=%s\n", res.WorkItem.ID, state, strings.Join(refList(res.WorkItem), ","))
		return nil
	case "ingest":
		return ingestCommand(ctx, st, os.Stdin, os.Stdout, os.Stderr, dir, workspace, ing)
	case "work-items":
		if cl.Ref != "" {
			w, err := st.WorkItemByRef(ctx, cl.Ref)
			if err != nil {
				return err
			}
			repo := ""
			if projects, err := st.Projects(ctx, workspace); err == nil {
				for _, p := range projects {
					if p.ID == w.ProjectID {
						repo = p.Repo
					}
				}
			}
			return printWorkItem(os.Stdout, repo, w, ing.JSON)
		}
		projects, err := st.Projects(ctx, workspace)
		if err != nil {
			return err
		}
		for _, p := range projects {
			if ev.Repo != "" && p.Repo != ev.Repo {
				continue
			}
			items, err := st.WorkItemsByProject(ctx, p.ID)
			if err != nil {
				return err
			}
			for _, w := range items {
				if err := printWorkItem(os.Stdout, p.Repo, w, ing.JSON); err != nil {
					return err
				}
			}
		}
		return nil
	case "claim", "heartbeat", "release", "claims", "claimed":
		return claimCommand(ctx, st, sub, workspace, cl)
	case "worker-register", "worker-heartbeat", "worker-list", "worker-expire":
		return workerCommand(ctx, st, os.Stdout, strings.TrimPrefix(sub, "worker-"),
			dbWorker{Name: cl.Name, Machine: cl.Machine, Capabilities: cl.Capabilities, TTL: cl.TTL})
	case "link-propose", "link-list", "link-accept", "link-decline", "link-split", "link-candidates":
		return linkCommand(ctx, st, os.Stdout, strings.TrimPrefix(sub, "link-"), lk)
	case "list":
		projects, err := st.Projects(ctx, workspace)
		if err != nil {
			return err
		}
		for _, p := range projects {
			keys := slices.Sorted(maps.Keys(p.Features))
			fmt.Printf("%s\t%s\n", p.Repo, strings.Join(keys, ","))
		}
		return nil
	default:
		return fmt.Errorf("repos db: unknown subcommand %q (import, export, check, list, observe, ingest, work-items)", sub)
	}
}

// resolveDB is the database file: the flag, else $STATE_DIR/dots.db, else <dir>/state/dots.db.
func resolveDB(dir, dbPath string) string {
	if dbPath != "" {
		return dbPath
	}
	return filepath.Join(statedir.Default(dir), "dots.db")
}

func parseNumbers(list string) ([]int, error) {
	var out []int
	for part := range strings.SplitSeq(list, ",") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("-linked: %q is not an issue number", part)
		}
		out = append(out, n)
	}
	return out, nil
}

// printWorkItem writes one work item: a tab line, or JSON with the payload and its
// references when asJSON. A workflow reads the payload to work on one advisory.
func printWorkItem(w io.Writer, repo string, item store.WorkItem, asJSON bool) error {
	if !asJSON {
		_, err := fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", item.ID, repo, item.State, strings.Join(refList(item), ","), item.Title)
		return err
	}
	payload := item.Payload
	if !json.Valid(payload) {
		payload = json.RawMessage(`{}`)
	}
	return json.NewEncoder(w).Encode(struct {
		ID      string          `json:"id"`
		Repo    string          `json:"repo"`
		State   string          `json:"state"`
		Title   string          `json:"title"`
		Payload json.RawMessage `json:"payload"`
		Refs    []string        `json:"refs"`
	}{item.ID, repo, item.State, item.Title, payload, refList(item)})
}

func refList(w store.WorkItem) []string {
	out := make([]string, 0, len(w.Refs))
	for _, r := range w.Refs {
		out = append(out, r.Ref)
	}
	return out
}
