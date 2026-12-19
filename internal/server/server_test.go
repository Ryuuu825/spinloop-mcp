package server

import (
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestServesCatalog(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>catalog</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := New(nil)
	s.SetRoot(dir)
	if err := s.Start(17432); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(s.URL() + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || string(body) != "<html>catalog</html>" {
		t.Fatalf("status %d body %q", resp.StatusCode, body)
	}
}

func TestStartFallsBackWhenPortBusy(t *testing.T) {
	holder, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	_, portStr, err := net.SplitHostPort(holder.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}

	s := New(nil)
	if err := s.Start(port); err != nil {
		t.Fatal(err)
	}
	if s.URL() == "" || strings.HasSuffix(s.URL(), ":"+portStr) {
		t.Fatalf("expected fallback port, got %s", s.URL())
	}
}
