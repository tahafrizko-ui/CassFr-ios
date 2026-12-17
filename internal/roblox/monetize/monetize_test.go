package monetize

import (
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/kartFr/Asset-Reuploader/internal/roblox"
)

func newTestClient() *roblox.Client {
	c, _ := roblox.NewClient("")
	c.Cookie = "cookie"
	return c
}

func TestFetchInfoParsesPriceAndOwner(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"Name":"VIP","Description":"d","PriceInRobux":250,"IsForSale":true,"IconImageAssetId":99,"Creator":{"CreatorType":"Group","CreatorTargetId":7}}`)
	}))
	defer srv.Close()

	info, err := fetchInfo(newTestClient(), srv.URL, 5)
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "VIP" || info.Price != 250 || !info.HasPrice || !info.IsForSale || info.CreatorType != "Group" || info.CreatorID != 7 || info.IconAssetID != 99 {
		t.Fatalf("bad info %+v", info)
	}
}

func TestFetchInfoOffSaleHasNoPrice(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"Name":"x","PriceInRobux":null,"IsForSale":false}`)
	}))
	defer srv.Close()

	info, err := fetchInfo(newTestClient(), srv.URL, 5)
	if err != nil || info.HasPrice || info.IsForSale {
		t.Fatalf("bad info %+v %v", info, err)
	}
}

func TestFetchInfoStatusMapping(t *testing.T) {
	cases := map[int]error{http.StatusNotFound: ErrNotFound, http.StatusBadRequest: ErrNotFound, http.StatusTooManyRequests: ErrRateLimited, http.StatusUnauthorized: ErrNotAuthorized}
	for status, want := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
		}))
		_, err := fetchInfo(newTestClient(), srv.URL, 5)
		srv.Close()
		if err != want {
			t.Fatalf("status %d: want %v got %v", status, want, err)
		}
	}
}

func TestModeratedMessageIsDetected(t *testing.T) {
	if err := classify(400, []byte(`{"errors":[{"message":"Name or description is inappropriate."}]}`), "400"); err != ErrModerated {
		t.Fatalf("got %v", err)
	}
	if err := classify(400, []byte(`{"message":"Price too low"}`), "400"); err == nil || err.Error() != "Price too low" {
		t.Fatalf("got %v", err)
	}
}

func TestPostFormRetriesCsrfAndSendsFile(t *testing.T) {
	var calls atomic.Int32
	var gotName, gotUniverse string
	var gotFile int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("x-csrf-token") != "fresh" {
			w.Header().Set("x-csrf-token", "fresh")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		reader := multipart.NewReader(r.Body, params["boundary"])
		for {
			part, err := reader.NextPart()
			if err != nil {
				break
			}
			data, _ := io.ReadAll(part)
			switch part.FormName() {
			case "Name":
				gotName = string(data)
			case "UniverseId":
				gotUniverse = string(data)
			case "File":
				gotFile = len(data)
			}
		}
		io.WriteString(w, `{"gamePassId":4242}`)
	}))
	defer srv.Close()

	body, err := postForm(newTestClient(), srv.URL, map[string]string{"Name": "Pass", "UniverseId": "9"}, "File", []byte("png-bytes"))
	if err != nil {
		t.Fatal(err)
	}
	id, err := findID(body, "gamePassId")
	if err != nil || id != 4242 {
		t.Fatalf("id %d err %v", id, err)
	}
	if calls.Load() != 2 || gotName != "Pass" || gotUniverse != "9" || gotFile != len("png-bytes") {
		t.Fatalf("calls=%d name=%q universe=%q file=%d", calls.Load(), gotName, gotUniverse, gotFile)
	}
}

func TestFindIDVariants(t *testing.T) {
	for _, body := range []string{`{"id":5}`, `{"id":"5"}`, `{"Id":5}`} {
		if id, err := findID([]byte(body), "id", "Id"); err != nil || id != 5 {
			t.Fatalf("%s: %d %v", body, id, err)
		}
	}
	if _, err := findID([]byte(`{"name":"x"}`), "id"); err == nil || !strings.Contains(err.Error(), "no id") {
		t.Fatalf("expected no id error, got %v", err)
	}
}
