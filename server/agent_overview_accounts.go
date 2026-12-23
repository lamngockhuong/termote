package main

import (
	"slices"
	"sync"
	"time"
)

// The overview's ?only=accounts: the rate limits alone, for a client that
// shows the plan limits while its overview is closed. The accounts need the
// panes only for what Codex transcripts record and for the directories the
// agents run with (planLimits.seen), so the panes are read again for it at
// most every overviewAccountsEvery; any newer read of every pane (an
// overview open somewhere) is used instead.

const (
	// overviewAccountsEvery: the panes are read again for ?only=accounts
	// after this.
	overviewAccountsEvery = time.Minute
	// overviewAccountsTries: until one read got through every pane, one
	// that did not is made again at the next request, this many in all, so
	// a slow start does not hide a Codex account for a minute and a pane
	// that never reads does not cost a read per poll.
	overviewAccountsTries = 3
)

// keptAccounts is the accounts the last read of every pane gave.
type keptAccounts struct {
	now func() time.Time

	mu       sync.Mutex
	accounts []overviewAccount
	byPane   map[string]string // the account key each pane gave, by pane key
	at       time.Time         // zero: the panes are read at the next request
	whole    bool              // a read got through every pane
	tries    int               // reads that did not, before one did
}

func newKeptAccounts() *keptAccounts { return &keptAccounts{now: time.Now} }

// keep takes a read of every pane. A pane whose transcript it left unread
// keeps the account it gave before; a pane gone keeps nothing, so the
// accounts are never more than the panes.
func (k *keptAccounts) keep(read overviewRead) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(read.panes) == 0 {
		// No snapshot yet, or no agent: such a read costs nothing.
		k.accounts, k.byPane, k.at = nil, nil, time.Time{}
		return
	}
	accounts := slices.Clone(read.accounts)
	byPane := map[string]string{}
	unread := false
	for _, p := range read.panes {
		key := p.AccountKey
		if slices.Contains(p.Unavailable, "transcript") {
			unread = true
			key = k.byPane[p.Key]
			is := func(a overviewAccount) bool { return a.Key == key }
			if i := slices.IndexFunc(k.accounts, is); i >= 0 && !slices.ContainsFunc(accounts, is) {
				accounts = append(accounts, k.accounts[i])
			}
		}
		if key != "" {
			byPane[p.Key] = key
		}
	}
	k.at = k.now()
	switch {
	case !unread:
		k.whole = true
	case !k.whole:
		if k.tries++; k.tries < overviewAccountsTries {
			k.at = time.Time{}
		}
	}
	k.accounts, k.byPane = accounts, byPane
}

// get is the kept accounts, and whether they are recent enough.
func (k *keptAccounts) get() ([]overviewAccount, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.accounts, !k.at.IsZero() && k.now().Sub(k.at) < overviewAccountsEvery
}

// overviewAll reads every pane, shared by the clients asking within
// overviewTTL, and keeps its accounts for ?only=accounts.
func (a *agentAPI) overviewAll() overviewRead {
	read, _ := a.overview.do("", func() (overviewRead, error) {
		read := a.readOverview("")
		a.accounts.keep(read)
		return read, nil
	})
	return read
}

// overviewAccounts is a read with no panes: the accounts kept, once the
// panes were read again if that is due.
func (a *agentAPI) overviewAccounts() overviewRead {
	accounts, ok := a.accounts.get()
	if !ok {
		a.overviewAll()
		accounts, _ = a.accounts.get()
	}
	return overviewRead{accounts: accounts}
}
