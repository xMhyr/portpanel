// Package auth handles the single admin account and stateless sessions.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"portpanel/internal/db"
)

const (
	KeyUser   = "admin_user"
	KeyHash   = "admin_pass_hash"
	KeySecret = "session_secret"

	SessionTTL = 7 * 24 * time.Hour
	bcryptCost = 11
)

var (
	ErrBadCredentials = errors.New("invalid username or password")
	ErrLocked         = errors.New("too many failed attempts, try again later")
)

// Auth verifies the admin and issues session tokens.
//
// Tokens are HMAC-signed and self-contained, so no session storage is needed
// and sessions survive restarts. The HMAC also covers the password hash, so
// changing the password logs out every session.
type Auth struct {
	mu     sync.RWMutex
	db     *db.DB
	user   string
	hash   string
	secret []byte
	lim    *limiter
}

// New loads credentials from the database, creating a session secret if needed.
func New(ctx context.Context, d *db.DB) (*Auth, error) {
	a := &Auth{db: d, lim: newLimiter()}
	return a, a.Reload(ctx)
}

// Reload re-reads credentials (after a CLI change).
func (a *Auth) Reload(ctx context.Context) error {
	sec := a.db.Get(ctx, KeySecret, "")
	if sec == "" {
		sec = RandomHex(32)
		if err := a.db.Set(ctx, map[string]string{KeySecret: sec}); err != nil {
			return err
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.user = a.db.Get(ctx, KeyUser, "")
	a.hash = a.db.Get(ctx, KeyHash, "")
	a.secret = []byte(sec)
	return nil
}

// User returns the admin username.
func (a *Auth) User() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.user
}

// Login checks credentials and returns a session token.
func (a *Auth) Login(user, pass, ip string) (string, time.Time, error) {
	if !a.lim.allow(ip) {
		return "", time.Time{}, ErrLocked
	}
	a.mu.RLock()
	u, h := a.user, a.hash
	a.mu.RUnlock()
	userOK := subtle.ConstantTimeCompare([]byte(user), []byte(u)) == 1
	// always run bcrypt so timing does not reveal the username
	passOK := h != "" && bcrypt.CompareHashAndPassword([]byte(h), []byte(pass)) == nil
	if !userOK || !passOK {
		a.lim.fail(ip)
		return "", time.Time{}, ErrBadCredentials
	}
	a.lim.reset(ip)
	exp := time.Now().Add(SessionTTL)
	return a.sign(exp), exp, nil
}

func (a *Auth) mac(payload []byte) []byte {
	a.mu.RLock()
	m := hmac.New(sha256.New, a.secret)
	m.Write([]byte(a.hash))
	a.mu.RUnlock()
	m.Write(payload)
	return m.Sum(nil)
}

func (a *Auth) sign(exp time.Time) string {
	var p [8]byte
	binary.BigEndian.PutUint64(p[:], uint64(exp.Unix()))
	enc := base64.RawURLEncoding
	return enc.EncodeToString(p[:]) + "." + enc.EncodeToString(a.mac(p[:]))
}

// Verify checks a session token.
func (a *Auth) Verify(tok string) bool {
	ps, ms, ok := strings.Cut(tok, ".")
	if !ok {
		return false
	}
	enc := base64.RawURLEncoding
	p, err1 := enc.DecodeString(ps)
	m, err2 := enc.DecodeString(ms)
	if err1 != nil || err2 != nil || len(p) != 8 {
		return false
	}
	if !hmac.Equal(m, a.mac(p)) {
		return false
	}
	return time.Now().Unix() < int64(binary.BigEndian.Uint64(p))
}

// CheckPassword verifies the current password (for account changes).
func (a *Auth) CheckPassword(pass string) bool {
	a.mu.RLock()
	h := a.hash
	a.mu.RUnlock()
	return h != "" && bcrypt.CompareHashAndPassword([]byte(h), []byte(pass)) == nil
}

// SetCredentials stores a new username and/or password.
func SetCredentials(ctx context.Context, d *db.DB, user, pass string) error {
	kv := map[string]string{}
	if user != "" {
		kv[KeyUser] = user
	}
	if pass != "" {
		h, err := bcrypt.GenerateFromPassword([]byte(pass), bcryptCost)
		if err != nil {
			return err
		}
		kv[KeyHash] = string(h)
	}
	return d.Set(ctx, kv)
}

// RandomHex returns n random bytes hex-encoded.
func RandomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// RandomString returns a random string from a readable alphabet.
func RandomString(n int) string {
	const alpha = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, n)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = alpha[int(b[i])%len(alpha)]
	}
	return string(b)
}

// ---- brute-force limiter ----

const (
	maxFails = 5
	lockFor  = 15 * time.Minute
)

type entry struct {
	fails int
	until time.Time
	seen  time.Time
}

type limiter struct {
	mu sync.Mutex
	m  map[string]*entry
}

func newLimiter() *limiter { return &limiter{m: map[string]*entry{}} }

func (l *limiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	e := l.m[ip]
	return e == nil || time.Now().After(e.until)
}

func (l *limiter) fail(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if len(l.m) > 10000 { // bound memory
		for k, e := range l.m {
			if now.Sub(e.seen) > lockFor {
				delete(l.m, k)
			}
		}
	}
	e := l.m[ip]
	if e == nil || now.Sub(e.seen) > lockFor {
		e = &entry{}
		l.m[ip] = e
	}
	e.fails++
	e.seen = now
	if e.fails >= maxFails {
		e.until = now.Add(lockFor)
		e.fails = 0
	}
}

func (l *limiter) reset(ip string) {
	l.mu.Lock()
	delete(l.m, ip)
	l.mu.Unlock()
}
