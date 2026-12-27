package models

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"

	"chatgpt-codex-proxy/internal/accounts"
)

type Catalog struct {
	mu           sync.RWMutex
	bootstrap    []Entry
	visible      []Entry
	bootstrapIDs map[string]struct{}
	visibleIDs   map[string]struct{}
	entriesByID  map[string]Entry
	support      map[string]map[string]struct{}
	knownRoutes  map[string]struct{}
}

func NewCatalog(bootstrap []Entry) *Catalog {
	c := &Catalog{
		bootstrap:    cloneEntries(bootstrap),
		bootstrapIDs: make(map[string]struct{}),
		visibleIDs:   make(map[string]struct{}),
		entriesByID:  make(map[string]Entry),
		support:      make(map[string]map[string]struct{}),
		knownRoutes:  make(map[string]struct{}),
	}
	for _, entry := range c.bootstrap {
		c.bootstrapIDs[entry.ID] = struct{}{}
		c.entriesByID[entry.ID] = entry
	}
	c.rebuildVisibleLocked()
	return c
}

func (c *Catalog) Has(modelID string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	modelID = strings.TrimSpace(modelID)
	_, ok := c.entriesByID[modelID]
	return ok && c.visibleContainsLocked(modelID)
}

func (c *Catalog) Get(modelID string) (Entry, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	modelID = strings.TrimSpace(modelID)
	if !c.visibleContainsLocked(modelID) {
		return Entry{}, false
	}
	entry, ok := c.entriesByID[modelID]
	if !ok {
		return Entry{}, false
	}
	return cloneEntry(entry), true
}

func (c *Catalog) List() []Entry {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return cloneEntries(c.visible)
}

func (c *Catalog) ResolveDefaultForRecord(record accounts.Record, configured string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.resolveDefaultLocked(record, strings.TrimSpace(configured))
}

func (c *Catalog) SupportsRecord(record accounts.Record, modelID string) bool {
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return false
	}

	c.mu.RLock()
	defer c.mu.RUnlock()

	if !c.visibleContainsLocked(modelID) {
		return false
	}
	return c.supportsRecordLocked(record, modelID)
}

func (c *Catalog) LoadCache(snapshot CacheSnapshot) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, entry := range snapshot.Models {
		if strings.TrimSpace(entry.ID) == "" {
			continue
		}
		c.entriesByID[entry.ID] = cloneEntry(entry)
	}
	c.support = make(map[string]map[string]struct{}, len(snapshot.Support))
	c.knownRoutes = make(map[string]struct{}, len(snapshot.Support))
	for key, ids := range snapshot.Support {
		c.knownRoutes[key] = struct{}{}
		c.support[key] = makeSet(ids)
	}
	c.rebuildVisibleLocked()
}

func (c *Catalog) RegisterRoute(routeKey string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	routeKey = strings.TrimSpace(routeKey)
	if routeKey == "" {
		return
	}
	c.knownRoutes[routeKey] = struct{}{}
	c.rebuildVisibleLocked()
}

func (c *Catalog) ApplyRouteModels(routeKey string, entries []Entry) {
	c.mu.Lock()
	defer c.mu.Unlock()

	routeKey = strings.TrimSpace(routeKey)
	if routeKey == "" {
		return
	}
	c.knownRoutes[routeKey] = struct{}{}

	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		if strings.TrimSpace(entry.ID) == "" {
			continue
		}
		c.entriesByID[entry.ID] = cloneEntry(entry)
		ids = append(ids, entry.ID)
	}
	c.support[routeKey] = makeSet(ids)
	c.rebuildVisibleLocked()
}

func (c *Catalog) Snapshot() CacheSnapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()

	support := make(map[string][]string, len(c.support))
	for key, set := range c.support {
		support[key] = slices.Sorted(maps.Keys(set))
	}
	return CacheSnapshot{
		Models:  cloneEntries(c.visible),
		Support: support,
	}
}

func RoutingKeyForRecord(record accounts.Record) string {
	return "acct:" + strings.TrimSpace(record.ID)
}

func (c *Catalog) visibleContainsLocked(modelID string) bool {
	_, ok := c.visibleIDs[modelID]
	return ok
}

func (c *Catalog) rebuildVisibleLocked() {
	visibleIDs := make(map[string]struct{})
	for _, set := range c.support {
		maps.Copy(visibleIDs, set)
	}

	if c.hasUnrefreshedRoutesLocked() {
		for _, entry := range c.bootstrap {
			visibleIDs[entry.ID] = struct{}{}
			if _, exists := c.entriesByID[entry.ID]; !exists {
				c.entriesByID[entry.ID] = entry
			}
		}
	}

	if len(visibleIDs) == 0 {
		c.visible = cloneEntries(c.bootstrap)
		c.visibleIDs = maps.Clone(c.bootstrapIDs)
		for _, entry := range c.bootstrap {
			c.entriesByID[entry.ID] = entry
		}
		return
	}

	ids := slices.Collect(maps.Keys(visibleIDs))
	slices.SortFunc(ids, func(a, b string) int {
		return cmp.Or(cmp.Compare(priorityRank(c.entriesByID[a]), priorityRank(c.entriesByID[b])), strings.Compare(a, b))
	})

	visible := make([]Entry, 0, len(ids))
	for _, id := range ids {
		entry, ok := c.entriesByID[id]
		if !ok {
			continue
		}
		visible = append(visible, cloneEntry(entry))
	}
	c.visible = visible
	c.visibleIDs = visibleIDs
}

func priorityRank(entry Entry) int {
	if entry.Priority <= 0 {
		return math.MaxInt
	}
	return entry.Priority
}

func (c *Catalog) hasUnrefreshedRoutesLocked() bool {
	for key := range c.knownRoutes {
		if _, ok := c.support[key]; !ok {
			return true
		}
	}
	return false
}

func (c *Catalog) bootstrapContainsLocked(modelID string) bool {
	_, ok := c.bootstrapIDs[modelID]
	return ok
}

func (c *Catalog) supportsRecordLocked(record accounts.Record, modelID string) bool {
	if len(c.support) == 0 {
		return c.bootstrapContainsLocked(modelID)
	}
	key := RoutingKeyForRecord(record)
	if set, ok := c.support[key]; ok {
		_, ok = set[modelID]
		return ok
	}
	if _, ok := c.knownRoutes[key]; ok {
		return c.bootstrapContainsLocked(modelID)
	}
	return false
}

func (c *Catalog) resolveDefaultLocked(record accounts.Record, configured string) string {
	if configured != "" && c.supportsRecordLocked(record, configured) {
		return configured
	}
	for _, entry := range c.visible {
		if !entry.IsDefault || entry.Hidden {
			continue
		}
		if c.supportsRecordLocked(record, entry.ID) {
			return entry.ID
		}
	}
	for _, entry := range c.visible {
		if !entry.Hidden && c.supportsRecordLocked(record, entry.ID) {
			return entry.ID
		}
	}
	for _, entry := range c.bootstrap {
		if c.supportsRecordLocked(record, entry.ID) {
			return entry.ID
		}
	}
	return configured
}

func makeSet(ids []string) map[string]struct{} {
	out := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		out[id] = struct{}{}
	}
	return out
}

func cloneEntries(entries []Entry) []Entry {
	out := make([]Entry, 0, len(entries))
	for _, entry := range entries {
		out = append(out, cloneEntry(entry))
	}
	return out
}

func cloneEntry(entry Entry) Entry {
	cloned := entry
	cloned.SupportedReasoningEfforts = slices.Clone(entry.SupportedReasoningEfforts)
	cloned.InputModalities = slices.Clone(entry.InputModalities)
	return cloned
}
