package main

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v3/internal/agentwire"
	"github.com/zalando/go-keyring"
	"golang.org/x/term"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"
)

const service = "OpenDevOps.console.runner.v1"

func stop(reason string) { fmt.Fprintln(os.Stderr, reason); os.Exit(1) }
func main() {
	if len(os.Args) == 3 && os.Args[1] == "collect" {
		snap, e := collect(context.Background(), os.Args[2])
		if e != nil {
			stop("Local collection refused or failed")
		}
		fmt.Println(os.Args[2], snap.Fingerprint(), snap.Summary())
		return
	}
	isRank := (len(os.Args) == 4 || len(os.Args) == 5 && os.Args[4] == "--share-ids") && os.Args[1] == "rank"
	isWatch := len(os.Args) >= 5 && len(os.Args) <= 12 && os.Args[1] == "watch"
	isLocal := len(os.Args) >= 4 && len(os.Args) <= 6 && os.Args[1] == "local"
	if !isLocal && !isWatch && !isRank && (len(os.Args) < 2 || len(os.Args) > 3 || len(os.Args) == 3 && (os.Args[1] != "run" || (os.Args[2] != "--memory" && !strings.HasPrefix(os.Args[2], "--stdin=") && !strings.HasPrefix(os.Args[2], "--collect=")))) {
		stop("od-runner enroll | watch CONTEXT HTTPS_IP ALIAS=NAMESPACE/DEPLOYMENT ... | collect KIND | run [--memory | --stdin=KIND | --collect=KIND] | rank PROVIDER SHA256 [--share-ids] | bridge | forget")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	c := agentwire.Client{HTTP: &http.Client{Timeout: 12 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, Origin: "https://app.opsmith.ru"}
	const item = "device"
	switch os.Args[1] {
	case "enroll":
		if _, e := keyring.Get(service, item); e != keyring.ErrNotFound {
			stop("Keyring unavailable or device exists. Disconnect in console and forget first.")
		}
		if !term.IsTerminal(0) {
			stop("Interactive terminal required")
		}
		fmt.Print("Single-use code: ")
		code, e := term.ReadPassword(0)
		fmt.Println()
		if e != nil || len(code) != 64 {
			stop("Invalid code")
		}
		_, c.Key, e = ed25519.GenerateKey(nil)
		if e != nil || c.Enroll(ctx, string(code)) != nil {
			stop("Enrollment refused. Check clock, code and connection.")
		}
		if keyring.Set(service, item, c.Project+":"+hex.EncodeToString(c.Key.Seed())) != nil {
			stop("Storage unavailable. Disconnect in console.")
		}
		fmt.Println("Verify project and public key with approver:", c.Project, c.Device())
	case "forget":
		if keyring.Delete(service, item) != nil {
			stop("Cannot remove local credential")
		}
		fmt.Println("Local key removed. Revoke the device in the console too.")
	case "local", "watch", "run", "bridge", "rank":
		raw, e := keyring.Get(service, item)
		project, key, found := strings.Cut(raw, ":")
		seed, err := hex.DecodeString(key)
		if !found || e != nil || err != nil || len(seed) != 32 || len(project) != 36 {
			stop("Enroll using the operating system keyring first.")
		}
		c.Project = project
		c.Key = ed25519.NewKeyFromSeed(seed)
		if isLocal {
			if localTarget(&c, os.Args[2:], os.Stdin) != nil {
				stop("local KIND ALIAS [TARGET] [--allow-local-docker] or stdin report; check scope and input")
			}
			fmt.Println(c.Targets[0].Alias, c.Targets[0].ID)
		}
		if isWatch {
			if setupWatch(ctx, &c, os.Args[2:], os.Stdin) != nil {
				stop("Check current context, HTTPS IP, inline mTLS, names, access and observed generation")
			}
			for _, target := range c.Targets {
				fmt.Println(target.Alias, target.ID)
			}
		}
		if isRank {
			if c.Rank(ctx, "ai-"+os.Args[2], os.Args[3], len(os.Args) == 5) != nil {
				stop("Model request refused: check project, consent, approved digest and expiry")
			}
			fmt.Println("Provider status recorded. Review in Agents.")
			return
		}
		if os.Args[1] == "bridge" {
			if bridge(ctx, &c) != nil {
				stop("Handoff refused or result uncertain. Inspect local broker before retry.")
			}
			return
		}
		memory := len(os.Args) == 3 && os.Args[2] == "--memory"
		fmt.Println("Project", project, "public key", c.Device(), "memory permission", memory)
		if len(os.Args) == 3 && !memory {
			if k, ok := strings.CutPrefix(os.Args[2], "--collect="); ok {
				c.Input, err = collect(ctx, k)
			} else {
				b, errRead := io.ReadAll(io.LimitReader(os.Stdin, (1<<20)+1))
				if errRead != nil {
					stop("Input failed")
				}
				c.Input, err = agentwire.ParseSnapshot(strings.TrimPrefix(os.Args[2], "--stdin="), b)
			}
			if err != nil {
				stop("Invalid or stale snapshot, unsupported kind or size above 1 MiB")
			}
			fmt.Println("Input SHA-256", c.Input.Fingerprint())
		}
		for {
			done, e := c.Once(ctx, memory)
			if ctx.Err() != nil {
				return
			}
			if e != nil {
				stop("Request failed. Verify approval, clock, device and local permissions before restarting.")
			}
			if done {
				fmt.Println("Report acknowledged")
				if c.Input != nil {
					return
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(20 * time.Second):
			}
		}
	default:
		stop("od-runner enroll | collect KIND | run [--memory | --stdin=KIND | --collect=KIND] | rank PROVIDER SHA256 [--share-ids] | bridge | forget")
	}
}
