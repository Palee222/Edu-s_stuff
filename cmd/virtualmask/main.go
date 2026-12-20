// Command virtualmask runs a software "Shining Mask" with a web display, so the
// mask-go client can be tested without the physical mask.
//
//	go run ./cmd/virtualmask          # then, in another terminal:  go run . -virtual
package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"github.com/GoneUp/mask-go/virtualmask"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8765", "address to listen on (keep it on 127.0.0.1)")
	open := flag.Bool("open", true, "open the display in your default browser")
	latency := flag.Int("latency", 15, "simulated delay in ms between a write and the mask's reply")
	allowLAN := flag.Bool("allow-lan", false, "UNSAFE: also answer requests addressed to non-localhost hostnames (no authentication!)")
	flag.Parse()

	host, _, err := net.SplitHostPort(*addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "bad -addr %q: %v\n", *addr, err)
		os.Exit(2)
	}
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		fmt.Fprintf(os.Stderr, "WARNING: listening on %s exposes an unauthenticated simulator to your network.\n", *addr)
		if !*allowLAN {
			fmt.Fprintln(os.Stderr, "         Requests with a non-localhost Host header will still be refused; add -allow-lan to change that.")
		}
	}

	srv := virtualmask.New(virtualmask.Options{AllowLAN: *allowLAN, LatencyMs: *latency})

	url := "http://" + *addr
	fmt.Println("Virtual mask is running.")
	fmt.Println("  Display : " + url)
	fmt.Println("  Connect : go run . -virtual            (add -virtual-addr " + *addr + " if you changed -addr)")
	fmt.Println("Press Ctrl+C to stop.")

	if *open {
		go func() { time.Sleep(300 * time.Millisecond); openBrowser(url) }()
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := srv.ListenAndServe(ctx, *addr); err != nil {
		fmt.Fprintln(os.Stderr, "server error:", err)
		os.Exit(1)
	}
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	if err := cmd.Start(); err != nil {
		fmt.Println("(could not open a browser automatically; open the Display URL yourself)")
	}
}
