// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command vm-base exercises an arm64 guest on Virtualization.framework.
package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

const (
	shellFlags = "-ec"
)

func must[T any](v T, e error) T { //nolint:ireturn // Preserve constructor types.
	if e != nil {
		panic(e)
	}

	return v
}

func main() {
	if os.Args[1] == "image-disk" {
		imageDisk()

		return
	}

	started := must(strconv.ParseInt(os.Args[1], 10, 64))
	serve(os.Stdin, time.UnixMilli(started))
}

// imageDisk makes the disk that boot.swift attaches, from the layout in oci.
func imageDisk() {
	cache := must(imagedisk.Open("images"))
	image := must(cache.Image(context.Background(), "oci", "arm64", ""))
	check(os.Rename(image.Disk, "image"))
}

func check(err error) {
	if err != nil {
		panic(err)
	}
}

type worker struct {
	session  rpc.Session
	listener net.Listener
}

func (host worker) incoming(conn net.Conn, operation string, _ rpc.Request) error {
	switch operation {
	case "Relay":
		dest := must(
			new(net.Dialer).DialContext(context.Background(), "tcp", host.listener.Addr().String()),
		)
		rpc.Bridge(conn, dest)
	case "Fetch", "Push":
		service := "upload-pack"
		if operation == "Push" {
			service = "receive-pack"
		}

		cmd := exec.CommandContext(context.Background(), "git", service, "mirror")

		input := must(cmd.StdinPipe())
		go func() { _, _ = io.Copy(input, conn); _ = input.Close() }()

		cmd.Stdout = conn
		cmd.Stderr = os.Stderr
		check(cmd.Run())
	}

	return nil
}

func (host worker) call(operation string, req rpc.Request, input string) string {
	stream := must(host.session.Call(operation, req, time.Minute))
	defer func() { _ = stream.Close() }()

	if input != "" {
		check(rpc.Send(stream, rpc.Frame{Kind: "stdin", Data: []byte(input), Offset: 0}))
		check(rpc.Send(stream, rpc.Frame{Kind: "eof", Data: nil, Offset: 0}))
	}

	var (
		out     strings.Builder
		archive bytes.Buffer
	)

	for {
		frame := must(rpc.Read(stream))
		switch frame.Kind {
		case "done":
			if operation == "ExtractChanges" {
				verifyArchive(archive.Bytes())
			}

			fmt.Println(operation, out.String())

			return out.String()
		case "error":
			panic(operation + ": " + string(frame.Data))
		case "archive":
			if int64(archive.Len()+len(frame.Data)) > req.Limit {
				panic(workload.ErrArchiveTooLarge)
			}

			archive.Write(frame.Data)
		default:
			out.WriteString(frame.Kind + "=" + string(frame.Data))
		}
	}
}

func verifyArchive(data []byte) {
	reader := must(gzip.NewReader(bytes.NewReader(data)))
	defer func() { _ = reader.Close() }()

	const limit = 1 << 20
	if !bytes.Contains(must(io.ReadAll(io.LimitReader(reader, limit))), []byte("1000")) {
		panic("missing result")
	}

	fmt.Println("archive bytes", len(data))
}

func (host worker) relay() {
	conn := must(host.listener.Accept())
	defer func() { _ = conn.Close() }()

	req := must(http.ReadRequest(bufio.NewReader(conn)))
	defer func() { _ = req.Body.Close() }()

	must(
		io.WriteString(
			conn,
			"HTTP/1.1 200 OK\r\nContent-Length: 9\r\nConnection: close\r\n\r\nrelay-ok\n",
		),
	)
}

func (host worker) run(id, script, input string, wants ...string) {
	var req rpc.Request

	req.ID = id
	req.Root = id == "root"
	req.TTY = id == "tty"
	req.Command.Args = []string{"sh", shellFlags, script}

	out := host.call("Exec", req, input)
	for _, want := range wants {
		if !strings.Contains(out, want) {
			panic(out)
		}
	}
}

func serve(conn io.ReadWriteCloser, started time.Time) {
	host := worker{
		session:  must(rpc.New(conn, false)),
		listener: must(new(net.ListenConfig).Listen(context.Background(), "tcp4", "127.0.0.1:0")),
	}
	defer func() { _ = host.listener.Close() }()

	// The limits test runs in the guest and powers it off, which ends the session.
	if os.Getenv("LIMITS") == "1" {
		_ = host.session.Serve(func(net.Conn, string, rpc.Request) error { return nil })

		return
	}

	go func() { _ = host.session.Serve(host.incoming) }()

	var req rpc.Request
	host.call("Health", req, "")
	fmt.Println("Health", time.Since(started))

	req.Unix = time.Now().Unix()
	host.call("SyncClock", req, "")
	req.Ref = "main"
	host.call("PrepareWorkspace", req, "")
	host.call("EnsureImage", req, "")

	if os.Getenv("VERIFY_ROOT") == "1" {
		host.verifyRoot()
		check(host.session.Shutdown(rpc.SaveLimit))

		return
	}

	host.verifyUser()
	check(host.session.Shutdown(rpc.SaveLimit))
}

func (host worker) verifyRoot() {
	var req rpc.Request

	req.Root = true
	req.Command.Args = []string{
		"sh",
		shellFlags,
		`test "$(cat /result/user)" = 1000; id -u | tee /result/root`,
	}

	out := host.call("RunContainer", req, "")
	if !strings.Contains(out, "stdout=0\n") || !strings.Contains(out, "exit=0") {
		panic(out)
	}
}

func (host worker) verifyUser() {
	go host.relay()

	var req rpc.Request

	req.Relay = "127.0.0.1:29200"
	req.Command.Args = []string{"sh", shellFlags, "id -u; exec sleep 300"}

	job := must(host.session.Call("RunContainer", req, time.Minute))
	defer func() { _ = job.Close() }()

	ready := must(rpc.Read(job))
	if strings.TrimSpace(string(ready.Data)) != "1000" {
		panic(string(ready.Data))
	}

	host.run(
		"echo",
		"read x; echo $x; echo err >&2; id -u > /result/user; wget -qO- http://127.0.0.1:29200",
		"hello\n",
		"stdout=hello",
		"stderr=err",
		"relay-ok",
		"exit=0",
	)
	host.run("root", "id -u", "", "stdout=0")
	host.run("tty", "tty", "", "/dev/pts/")

	go func() {
		time.Sleep(time.Second)

		var signal rpc.Request

		signal.ID = "sleep"
		signal.Signal = workload.Terminate
		host.call("Signal", signal, "")
	}()

	host.run("sleep", "exec sleep 300", "", "exit=143")
	host.extract()
}

func (host worker) extract() {
	var req rpc.Request

	req.Ref = "checkpoint"
	req.Limit = 32768
	host.call("ExtractChanges", req, "")
	req.Ref = "capped"
	req.Limit = 1

	small := must(host.session.Call("ExtractChanges", req, time.Minute))
	defer func() { _ = small.Close() }()

	frame := must(rpc.Read(small))
	if frame.Kind != "error" || string(frame.Data) != workload.ErrArchiveTooLarge.Error() {
		panic("archive limit")
	}
}
