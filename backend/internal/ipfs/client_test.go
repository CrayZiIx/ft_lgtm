package ipfs

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPublishDirectory(t *testing.T) {
	c := New("http://kubo:5001", "http://ipfs.lgtm.local")
	c.HTTP = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("wrap-with-directory") != "true" || r.URL.Query().Get("pin") != "true" {
			t.Fatal("missing IPFS options")
		}
		if err := r.ParseMultipartForm(1024); err != nil {
			t.Fatal(err)
		}
		files := r.MultipartForm.File["file"]
		if len(files) != 2 || files[0].Filename != "source.rs" || files[1].Filename != "output.txt" {
			t.Fatalf("unexpected files: %+v", files)
		}
		for i, want := range []string{"fn main() {}", "hello"} {
			f, _ := files[i].Open()
			got, _ := io.ReadAll(f)
			f.Close()
			if string(got) != want {
				t.Fatalf("file %d: %q", i, got)
			}
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{\"Name\":\"source.rs\",\"Hash\":\"file1\"}\n{\"Name\":\"output.txt\",\"Hash\":\"file2\"}\n{\"Name\":\"\",\"Hash\":\"directory\"}\n")), Header: make(http.Header)}, nil
	})}
	cid, url, err := c.Publish(context.Background(), "fn main() {}", "hello")
	if err != nil || cid != "directory" || url != "http://ipfs.lgtm.local/ipfs/directory/" {
		t.Fatalf("%q %q %v", cid, url, err)
	}
}

func TestPublishRequiresDirectory(t *testing.T) {
	c := New("http://kubo:5001", "http://gateway")
	c.HTTP = &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{\"Name\":\"source.rs\",\"Hash\":\"file\"}\n")), Header: make(http.Header)}, nil
	})}
	if _, _, err := c.Publish(context.Background(), "a", "b"); err == nil {
		t.Fatal("accepted file CID")
	}
}
