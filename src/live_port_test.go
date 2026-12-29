package main

import (
	"io"
	"net"
	"testing"
)

func TestPortQuiet(t *testing.T) {
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(l.Addr().String())
	if portQuiet(port) {
		t.Error("a port in use is quiet")
	}
	c, err := net.Dial("tcp", "127.0.0.1:"+port)
	if err != nil {
		t.Fatal(err)
	}
	s, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	s.Close() // the side that closes first keeps the connection for a minute
	io.Copy(io.Discard, c)
	c.Close()
	l.Close()
	if !portFree(port) || portQuiet(port) {
		t.Errorf("after a connection: free %v, quiet %v", portFree(port), portQuiet(port))
	}
	l, _ = net.Listen("tcp", ":0")
	_, port, _ = net.SplitHostPort(l.Addr().String())
	l.Close()
	if !portQuiet(port) {
		t.Error("an unused port is not quiet")
	}
}
