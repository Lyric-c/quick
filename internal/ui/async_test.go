package ui

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"

	"quick/internal/config"
	"quick/internal/launcher"
	"quick/internal/provider/service"
)

func TestPendingSearchInvalidatesOldResults(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &App{results: []launcher.Result{{Kind: launcher.KindFile, Title: "original"}}}
		var updates []func()
		post := func(fn func()) { updates = append(updates, fn) }
		start := func(title string) {
			a.startSearch(0, post, func(context.Context) ([]launcher.Result, error) {
				return []launcher.Result{{Title: title}}, nil
			})
			synctest.Wait()
		}
		start("old")
		if !a.searchLoading || len(a.results) != 0 {
			t.Fatal("old item still selectable")
		}
		a.cancelSearch()
		start("new")
		if len(updates) != 2 {
			t.Fatalf("got %d callbacks", len(updates))
		}
		updates[0]()
		if !a.searchLoading || len(a.results) != 0 {
			t.Fatal("stale callback updated pending search")
		}
		updates[1]()
		if a.searchLoading || len(a.results) != 1 || a.results[0].Title != "new" {
			t.Fatalf("latest results: %v", a.results)
		}
		start("hidden")
		a.hide()
		updates[2]()
		if a.searchLoading || len(a.results) != 0 {
			t.Fatal("hidden panel accepted results")
		}
	})
}

func TestIconQueueDropsObsoleteRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newIconCache(maxIconCache)
		started := make(chan string, maxResults+maxConcurrentIcons+2)
		add := func(key string) { c.enqueue(iconJob{key: key, run: func() { started <- key }}) }
		for i := range maxResults + maxConcurrentIcons + 1 {
			add(fmt.Sprint(i))
		}
		synctest.Wait()
		if len(started) != maxConcurrentIcons || len(c.pending) != maxResults || len(c.inFlight) != maxResults+maxConcurrentIcons {
			t.Fatal("queue exceeded bounds")
		}
		c.discardPending()
		add("0")
		add("current")
		add("current")
		if len(c.pending) != 1 || len(c.inFlight) != maxConcurrentIcons+1 {
			t.Fatal("stale or duplicate job retained")
		}
		for range maxConcurrentIcons {
			c.finish(<-started, nil)
		}
		synctest.Wait()
		if len(started) != 1 || <-started != "current" {
			t.Fatal("current result was not prioritized")
		}
		c.finish("current", nil)
		if c.active != 0 || len(c.inFlight) != 0 {
			t.Fatal("jobs not released")
		}
	})
}

func TestRememberedServiceBeyondLimit(t *testing.T) {
	a := NewApp(config.Config{})
	items := make([]service.Info, maxResults+1)
	for i := range items {
		items[i] = service.Info{Name: fmt.Sprintf("svc%03d", i), State: "running"}
	}
	a.services.SetServices(items)
	a.lastServiceName = items[maxResults].Name
	a.query = "/s "
	a.filter()
	if len(a.results) != maxResults || a.results[a.chosen].ServiceName != a.lastServiceName {
		t.Fatal("remembered service lost at cutoff")
	}
	a.query = "/s status:running"
	a.filter()
	if len(a.results) != maxResults || a.results[0].ServiceName != items[0].Name {
		t.Fatal("filtered ranking changed")
	}
}
