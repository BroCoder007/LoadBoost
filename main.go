package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"time"
)

func main() {
	port := flag.Int("port", 0, "loopback port (default: automatically selected)")
	launch := flag.Bool("open", true, "open the default web browser")
	flag.Parse()
	listener, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		log.Fatal(err)
	}
	host := listener.Addr().String()
	addr := "http://" + host
	app := &server{}
	srv := &http.Server{Handler: app.handler(host), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute}
	go app.expire()
	fmt.Printf("LoadBoost  %s\nKeep this window open while watching. Press Ctrl+C to quit.\n", addr)
	if *launch {
		var cmd *exec.Cmd
		switch runtime.GOOS {
		case "windows":
			cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", addr)
		case "darwin":
			cmd = exec.Command("open", addr)
		default:
			cmd = exec.Command("xdg-open", addr)
		}
		go cmd.Run()
	}
	log.Fatal(srv.Serve(listener))
}
