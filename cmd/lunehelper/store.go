package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"
)

// Store is the bot's database: a single bbolt file (lunehelper.db) next to the bot. bbolt is an
// embedded, transactional key/value store: every write is atomic and survives a crash or a
// power cut, and readers and writers never block each other's view of the data.
//
// Layout: a top-level bucket per kind of record ("config", "cases", "suggestions"...), with a
// sub-bucket per Discord server, so every server's data is kept apart.
type Store struct {
	db   *bolt.DB
	path string
}

// SchemaVersion is the current layout. migrations[n] upgrades n -> n+1.
const SchemaVersion = 1

var migrations = map[int]func(tx *bolt.Tx) error{
	// 0 -> 1: the first layout; nothing to move.
	0: func(tx *bolt.Tx) error { return nil },
}

var ErrNotFound = errors.New("not found")

func OpenStore(path string) (*Store, error) {
	db, err := bolt.Open(path, 0o600, &bolt.Options{Timeout: 5 * time.Second})
	if err != nil {
		return nil, fmt.Errorf("couldn't open the database %s: %w (is another copy of the bot running?)", path, err)
	}
	s := &Store{db: db, path: path}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	return s.db.Update(func(tx *bolt.Tx) error {
		meta, err := tx.CreateBucketIfNotExists([]byte("meta"))
		if err != nil {
			return err
		}
		v := 0
		if b := meta.Get([]byte("schema")); b != nil {
			fmt.Sscan(string(b), &v)
		}
		if v > SchemaVersion {
			return fmt.Errorf("the database was made by a newer version of the bot (schema %d, this one knows %d)", v, SchemaVersion)
		}
		for ; v < SchemaVersion; v++ {
			if err := migrations[v](tx); err != nil {
				return fmt.Errorf("upgrading the database from schema %d: %w", v, err)
			}
		}
		return meta.Put([]byte("schema"), []byte(fmt.Sprint(SchemaVersion)))
	})
}

// bucket walks (creating when write is true) to the nested bucket at path.
func bucket(tx *bolt.Tx, path []string, write bool) (*bolt.Bucket, error) {
	var b *bolt.Bucket
	for i, name := range path {
		var next *bolt.Bucket
		if i == 0 {
			next = tx.Bucket([]byte(name))
			if next == nil && write {
				var err error
				if next, err = tx.CreateBucketIfNotExists([]byte(name)); err != nil {
					return nil, err
				}
			}
		} else {
			next = b.Bucket([]byte(name))
			if next == nil && write {
				var err error
				if next, err = b.CreateBucketIfNotExists([]byte(name)); err != nil {
					return nil, err
				}
			}
		}
		if next == nil {
			return nil, ErrNotFound
		}
		b = next
	}
	return b, nil
}

// Get reads the JSON record at path/key into v.
func (s *Store) Get(path []string, key string, v any) error {
	return s.db.View(func(tx *bolt.Tx) error {
		b, err := bucket(tx, path, false)
		if err != nil {
			return err
		}
		raw := b.Get([]byte(key))
		if raw == nil {
			return ErrNotFound
		}
		return json.Unmarshal(raw, v)
	})
}

// Put writes v as JSON at path/key.
func (s *Store) Put(path []string, key string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.db.Update(func(tx *bolt.Tx) error {
		b, err := bucket(tx, path, true)
		if err != nil {
			return err
		}
		return b.Put([]byte(key), raw)
	})
}

// Delete removes path/key (no error if it's already gone).
func (s *Store) Delete(path []string, key string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b, err := bucket(tx, path, false)
		if err == ErrNotFound {
			return nil
		} else if err != nil {
			return err
		}
		return b.Delete([]byte(key))
	})
}

// Update reads path/key into v (left as is if missing), calls fn, and writes v back, all in one
// transaction, so two updates of the same record can't overwrite each other.
func (s *Store) Update(path []string, key string, v any, fn func() error) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b, err := bucket(tx, path, true)
		if err != nil {
			return err
		}
		if raw := b.Get([]byte(key)); raw != nil {
			if err := json.Unmarshal(raw, v); err != nil {
				return err
			}
		}
		if err := fn(); err != nil {
			return err
		}
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		return b.Put([]byte(key), raw)
	})
}

// Each calls fn for every record in path, in key order. Return false to stop.
func (s *Store) Each(path []string, fn func(key string, raw []byte) bool) error {
	return s.db.View(func(tx *bolt.Tx) error {
		b, err := bucket(tx, path, false)
		if err == ErrNotFound {
			return nil
		} else if err != nil {
			return err
		}
		c := b.Cursor()
		for k, v := c.First(); k != nil; k, v = c.Next() {
			if v == nil {
				continue // a nested bucket
			}
			if !fn(string(k), v) {
				break
			}
		}
		return nil
	})
}

// EachPrefix is Each limited to keys starting with prefix (an index scan).
func (s *Store) EachPrefix(path []string, prefix string, fn func(key string, raw []byte) bool) error {
	return s.db.View(func(tx *bolt.Tx) error {
		b, err := bucket(tx, path, false)
		if err == ErrNotFound {
			return nil
		} else if err != nil {
			return err
		}
		c := b.Cursor()
		p := []byte(prefix)
		for k, v := c.Seek(p); k != nil && strings.HasPrefix(string(k), prefix); k, v = c.Next() {
			if v != nil && !fn(string(k), v) {
				break
			}
		}
		return nil
	})
}

// NextID hands out the next number in a sequence (case numbers, suggestion numbers...).
func (s *Store) NextID(path []string) (int, error) {
	var id uint64
	err := s.db.Update(func(tx *bolt.Tx) error {
		b, err := bucket(tx, path, true)
		if err != nil {
			return err
		}
		id, err = b.NextSequence()
		return err
	})
	return int(id), err
}

// Key formats a number as a fixed-width key so keys sort in number order.
func Key(n int) string { return fmt.Sprintf("%010d", n) }

// Backup copies the database to dir (a consistent snapshot, taken while the bot keeps running)
// and keeps the newest keep copies.
func (s *Store) Backup(dir string, keep int) (string, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	p := filepath.Join(dir, "lunehelper-"+time.Now().Format("2006-01-02-150405")+".db")
	err := s.db.View(func(tx *bolt.Tx) error { return tx.CopyFile(p, 0o600) })
	if err != nil {
		return "", err
	}
	files, _ := filepath.Glob(filepath.Join(dir, "lunehelper-*.db"))
	sort.Strings(files)
	for len(files) > keep {
		os.Remove(files[0])
		files = files[1:]
	}
	return p, nil
}

// LastBackup is when the newest backup in dir was made.
func LastBackup(dir string) time.Time {
	files, _ := filepath.Glob(filepath.Join(dir, "lunehelper-*.db"))
	var t time.Time
	for _, f := range files {
		if st, err := os.Stat(f); err == nil && st.ModTime().After(t) {
			t = st.ModTime()
		}
	}
	return t
}
