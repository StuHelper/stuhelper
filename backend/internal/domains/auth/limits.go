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
}

type loginKey struct{ peer, username string }

type LoginLimits struct {
	mu       sync.Mutex
	active   int
	busy     map[string]int
	peers    *lru.Cache[string, bucket]
	accounts *lru.Cache[loginKey, bucket]
}

// Compute available tokens on a copy. Rejections must not change LRU order,
// create keys, or consume tokens from the other bucket.
func available[K comparable](cache *lru.Cache[K, bucket], key K, now time.Time, burst float64, interval time.Duration) float64 {
	b, ok := cache.Peek(key)
	if !ok {
		return burst
	}
	return min(burst, b.tokens+float64(now.Sub(b.last))/float64(interval))
}

func (l *LoginLimits) Acquire(ip, user string) (func(), bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	// The peer cap also bounds every (peer, username) pair. Keep live
	// counters outside both caches so that eviction cannot free a slot.
	if l.active >= cap(passwordSlots)-1 || l.busy[ip] >= 2 {
		return nil, false
	}
	if l.peers == nil {
		l.peers, _ = lru.New[string, bucket](16384)
		l.accounts, _ = lru.New[loginKey, bucket](16384)
		l.busy = make(map[string]int)
	}
	now := time.Now()
	key := loginKey{ip, strings.ToLower(strings.TrimSpace(user))}
	peer := available(l.peers, ip, now, 60, time.Second)
	account := available(l.accounts, key, now, 12, 5*time.Second)
	if peer < 1 || account < 1 {
		return nil, false
	}
	l.peers.Add(ip, bucket{peer - 1, now})
	l.accounts.Add(key, bucket{account - 1, now})
	l.active++
	l.busy[ip]++
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.active--
		l.busy[ip]--
		if l.busy[ip] == 0 {
			delete(l.busy, ip)
		}
	}, true
}
