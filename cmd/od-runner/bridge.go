package main

import (
	"bufio"
	"context"
	"fmt"
	"github.com/sugarisbad/OpenDevOps/v3/internal/agentwire"
	"os"
	"runtime"
	"strings"
	"time"
)

func bridge(ctx context.Context, c *agentwire.Client) error {
	if runtime.GOOS != "linux" || os.Geteuid() == 0 {
		return agentwire.ErrRefused
	}
	tty, e := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if e != nil {
		return e
	}
	defer tty.Close()
	lines := bufio.NewScanner(os.Stdin)
	lines.Buffer(make([]byte, 2048), 2048)
	if !lines.Scan() || !strings.HasPrefix(lines.Text(), "OD_REQUEST ") {
		return agentwire.ErrRefused
	}
	h, e := agentwire.LocalPlan([]byte(strings.TrimPrefix(lines.Text(), "OD_REQUEST ")))
	if e != nil {
		return e
	}
	fmt.Fprintln(tty, "Disposable terraform_data.probe /input only. Project", c.Project, "device", c.Device(), "operation", h.Kind, "manifest", h.Hash)
	fmt.Fprintln(tty, "After independent console approval type the full manifest SHA-256 and approver UUID separated by a space. Otherwise abort.")
	var allow, reviewer string
	if _, e = fmt.Fscanln(tty, &allow, &reviewer); e != nil || allow != h.Hash || ctx.Err() != nil {
		return agentwire.ErrRefused
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	err := c.Gate(ctx, h, reviewer, func(ctx context.Context) (string, error) {
		if ctx.Err() != nil {
			return "", agentwire.ErrRefused
		}
		fmt.Println("authorized")
		ch := make(chan string, 1)
		go func() {
			if lines.Scan() && strings.HasPrefix(lines.Text(), "OD_RESULT ") {
				ch <- strings.TrimPrefix(lines.Text(), "OD_RESULT ")
			} else {
				ch <- ""
			}
		}()
		select {
		case <-ctx.Done():
			return "", agentwire.ErrRefused
		case s := <-ch:
			return s, nil
		}
	})
	if err == nil {
		fmt.Println("recorded")
	}
	return err
}
