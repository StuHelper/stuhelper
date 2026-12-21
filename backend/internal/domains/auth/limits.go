package auth

import (
	"strings"
	"sync"
	"time"

	lru "github.com/hashicorp/golang-lru/v2"
)

type bucket struct {
	tokens float64
	last   time.Time
	busy   int
}

// Bound memory even when callers vary usernames. Limit concurrent work from
// one peer or for one account to half of the password hashing slots.
type LoginLimits struct {
	mu              sync.Mutex
	active          int
	peers, accounts *lru.Cache[string, *bucket]
}

func (l *LoginLimits) Acquire(ip, user string) (func(), bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	// Leave a password slot available even if clients rotate both keys.
	if l.active >= cap(passwordSlots)-1 {
		return nil, false
	}
	if l.peers == nil {
		l.peers, _ = lru.New[string, *bucket](16384)
		l.accounts, _ = lru.New[string, *bucket](16384)
	}
	now := time.Now()
	get := func(cache *lru.Cache[string, *bucket], key string, burst float64, interval time.Duration) *bucket {
		b, ok := cache.Get(key)
		if !ok {
			b = &bucket{tokens: burst, last: now}
			cache.Add(key, b)
		}
		b.tokens = min(burst, b.tokens+float64(now.Sub(b.last))/float64(interval))
		b.last = now
		return b
	}
	peer := get(l.peers, ip, 60, time.Second)
	account := get(l.accounts, strings.ToLower(strings.TrimSpace(user)), 12, 5*time.Second)
	if peer.tokens < 1 || account.tokens < 1 || peer.busy >= 2 || account.busy >= 2 {
		return nil, false
	}
	peer.tokens--
	account.tokens--
	l.active++
	peer.busy++
	account.busy++
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.active--
		peer.busy--
		account.busy--
	}, true
}
