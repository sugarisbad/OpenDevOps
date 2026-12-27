// od-vault is an offline custodian tool. It never outputs plaintext.
package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"database/sql"
	"encoding/hex"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	_ "github.com/lib/pq"
	"golang.org/x/term"
)

func privateFile(path string) []byte {
	st, e := os.Lstat(path)
	if e != nil || !filepath.IsAbs(path) || !st.Mode().IsRegular() || st.Size() > 4096 || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return nil
	}
	f, e := os.Open(path)
	if e != nil {
		return nil
	}
	defer f.Close()
	if x, e := f.Stat(); e != nil || !os.SameFile(x, st) {
		return nil
	}
	b, e := io.ReadAll(io.LimitReader(f, 4097))
	if e != nil || len(b) > 4096 {
		return nil
	}
	return b
}
func aead(path string) cipher.AEAD {
	data := privateFile(path)
	defer clear(data)
	key, e := hex.DecodeString(strings.TrimSpace(string(data)))
	defer clear(key)
	if e != nil || len(key) != 32 {
		return nil
	}
	block, e := aes.NewCipher(key)
	if e != nil {
		return nil
	}
	c, _ := cipher.NewGCMWithRandomNonce(block)
	return c
}
func run(args []string, in io.Reader) bool {
	if len(args) != 7 && len(args) != 8 {
		return false
	}
	op, scope, name := args[0], args[1:4], args[4]
	if (op == "rotate") != (len(args) == 8) {
		return false
	}
	id := regexp.MustCompile("^[a-z][a-z0-9-]{0,31}$")
	for _, v := range args[1:5] {
		if !id.MatchString(v) {
			return false
		}
	}
	key := aead(args[6])
	if key == nil {
		return false
	}
	uri := strings.TrimSpace(string(privateFile(args[5])))
	u, e := url.Parse(uri)
	if e != nil || u.Scheme != "postgres" || u.Hostname() == "" || u.RawQuery != "sslmode=verify-full" || u.User == nil || len(u.Path) < 2 {
		return false
	}
	db, e := sql.Open("postgres", uri)
	if e != nil {
		return false
	}
	defer db.Close()
	if op == "lease" || op == "dispatch" {
		return strings.Join(args[1:5], "/") == "local/demo/test/lab-runner" && worker(db, key, []byte("od-v1/local/demo/test/lab-runner"), in, op == "dispatch")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return false
	}
	defer tx.Rollback()
	var ok bool
	if tx.QueryRowContext(ctx, "SELECT version=5 AND tenant=$1 AND project=$2 AND environment=$3 AND NOT has_table_privilege('od.users','SELECT') FROM od.scope", scope[0], scope[1], scope[2]).Scan(&ok) != nil || !ok {
		return false
	}
	aad := []byte("od-v1/" + strings.Join(args[1:5], "/"))
	if name == "lab-runner" {
		cfg, cert := runnerPin()
		if cfg == nil {
			return false
		}
		aad = runnerAAD(aad, cfg[0], cert)
	}
	switch op {
	case "put":
		plain, e := io.ReadAll(io.LimitReader(in, 32769))
		defer clear(plain)
		if e != nil || len(plain) == 0 || len(plain) > 32768 {
			return false
		}
		_, e = tx.ExecContext(ctx, "INSERT INTO od.secrets(name,envelope) VALUES($1,$2)", name, key.Seal(nil, nil, plain, aad))
		if e != nil {
			return false
		}
	case "check", "revoke", "rotate":
		var blob []byte
		if tx.QueryRowContext(ctx, "SELECT envelope FROM od.secrets WHERE name=$1 FOR UPDATE", name).Scan(&blob) != nil {
			return false
		}
		plain, e := key.Open(nil, nil, blob, aad)
		defer clear(plain)
		if e != nil || len(plain) == 0 {
			return false
		}
		if op == "revoke" {
			if _, e = tx.ExecContext(ctx, "DELETE FROM od.secrets WHERE name=$1", name); e != nil {
				return false
			}
		}
		if op == "rotate" {
			next := aead(args[7])
			if next == nil {
				return false
			}
			if _, e = tx.ExecContext(ctx, "UPDATE od.secrets SET envelope=$1 WHERE name=$2", next.Seal(nil, nil, plain, aad), name); e != nil {
				return false
			}
		}
	default:
		return false
	}
	return tx.Commit() == nil
}
func main() {
	if len(os.Args) < 2 || os.Args[1] == "put" && term.IsTerminal(int(os.Stdin.Fd())) || !run(os.Args[1:], os.Stdin) {
		os.Stderr.WriteString("Access refused. Usage: od-vault put|check|rotate|revoke|lease|dispatch tenant project environment name absolute-dsn-file absolute-key-file [new-key-file]\n")
		os.Exit(1)
	}
}
