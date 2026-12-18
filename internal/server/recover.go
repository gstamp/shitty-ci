package server

import (
	"context"
	"fmt"
	"strings"
	"time"

	"shitty-ci/internal/db"
	gh "shitty-ci/internal/github"
	"shitty-ci/internal/types"
)

func (a *App) recoverStaleBuilds(ctx context.Context) {
	builds, err := db.ListUnfinishedBuilds(ctx, a.db)
	if err != nil {
		daemonLog.Printf("recovery: could not list unfinished builds: %v", err)
		return
	}
	if len(builds) == 0 {
		return
	}

	now := time.Now().Unix()
	daemonLog.Printf("recovery: reconciling %d unfinished build(s) from a prior daemon run", len(builds))

	for _, b := range builds {
		desc := "daemon restarted while this build was in progress"
		if s := strings.TrimSpace(b.Step); s != "" {
			desc = fmt.Sprintf("daemon restarted during step %q", s)
		}
		if err := db.MarkBuildInterrupted(ctx, a.db, b.ID, desc, now); err != nil {
			daemonLog.Printf("recovery: could not mark build %s: %v", shortBuildID(b.ID), err)
			continue
		}
		daemonLog.Printf("recovery: build %s %s/%s@%s — marked interrupted", shortBuildID(b.ID), b.Owner, b.Name, shortSHA(b.SHA))

		token := a.store.Get().GitHubToken
		if token == "" {
			continue
		}
		_, ghDesc := gh.MapBuildState(string(types.BuildInterrupted))
		a.postStatus(b.Owner, b.Name, b.SHA, "error", gh.StatusDescriptionWithLogsHint(ghDesc, b.ID))
	}
}

func (a *App) recoverStaleWorkspaces(ctx context.Context) error {
	count, err := db.ResetBusyWorkspaces(ctx, a.db)
	if err != nil {
		return fmt.Errorf("reset busy workspace states: %w", err)
	}
	if count > 0 {
		daemonLog.Printf("recovery: released %d busy workspace(s) left by a previous daemon run", count)
	}
	return nil
}
