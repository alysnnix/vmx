package watch

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

func (w *watcher) setPresence(ctx context.Context, online bool) {
	if err := updateOnlinePresence(ctx, w.token, w.gh, w.fullRepo, w.login, online); err != nil {
		fmt.Fprintf(w.log, "[vmx-watch] warning: could not update VMX_ONLINE: %v\n", err)
		return
	}
	action := "removed"
	if online {
		action = "added"
	}
	fmt.Fprintf(w.log, "[vmx-watch] %s %s in vars.VMX_ONLINE on %s\n", action, w.login, w.fullRepo)
}

func (w *watcher) clearPresence() {
	cleanCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	w.setPresence(cleanCtx, false)
}

func mergeOnline(current []string, login string, present bool) []string {
	set := make(map[string]bool, len(current)+1)
	for _, u := range current {
		if u = strings.ToLower(strings.TrimSpace(u)); u != "" {
			set[u] = true
		}
	}
	login = strings.ToLower(strings.TrimSpace(login))
	if present {
		set[login] = true
	} else {
		delete(set, login)
	}
	out := make([]string, 0, len(set))
	for u := range set {
		out = append(out, u)
	}
	sort.Strings(out)
	return out
}

func updateOnlinePresence(ctx context.Context, token string, gh interface {
	SetOnlineVar(context.Context, string, []string) error
}, fullRepo, login string, present bool) error {
	var cur []string
	var resp struct {
		Value string `json:"value"`
	}
	url := fmt.Sprintf("https://api.github.com/repos/%s/actions/variables/VMX_ONLINE", fullRepo)
	if raw, err := ghGetBytes(ctx, url, token); err == nil && json.Unmarshal(raw, &resp) == nil && resp.Value != "" {
		_ = json.Unmarshal([]byte(resp.Value), &cur)
	}
	if err := gh.SetOnlineVar(ctx, fullRepo, mergeOnline(cur, login, present)); err != nil {
		return err
	}
	if actorSyncer, ok := gh.(interface {
		SetActorVar(context.Context, string, string, bool) error
	}); ok {
		return actorSyncer.SetActorVar(ctx, fullRepo, login, present)
	}
	return nil
}
