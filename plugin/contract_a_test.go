package module1_proxy_plugin

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestContractAClient(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		var payload ContractARequest
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if payload.SiteID != "site_google" {
			t.Fatalf("site_id=%q", payload.SiteID)
		}

		_ = json.NewEncoder(rw).Encode(ContractAReply{
			Status: "success",
			ModifiedResponse: ContractAModifiedResponse{
				StatusCode: 201,
				Headers: map[string]string{
					"Content-Type": "text/plain",
					"X-Proxied-By": "test-module2",
				},
				BodyBase64: base64.StdEncoding.EncodeToString([]byte("modified")),
			},
		})
	}))
	defer server.Close()

	client, err := NewContractAClient(server.URL, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	got, err := client.Process(context.Background(), ContractARequest{
		SiteID: "site_google",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.StatusCode != 201 || string(got.Body) != "modified" {
		t.Fatalf("got status=%d body=%q", got.StatusCode, got.Body)
	}
	if got.Headers.Get("X-Proxied-By") != "test-module2" {
		t.Fatal("modified header missing")
	}
}

func TestContractAClientTimeout(t *testing.T) {
    server := httptest.NewServer(http.HandlerFunc(
        func(rw http.ResponseWriter, req *http.Request) {
            time.Sleep(100 * time.Millisecond)

            _ = json.NewEncoder(rw).Encode(ContractAReply{
                Status: "success",
                ModifiedResponse: ContractAModifiedResponse{
                    StatusCode: http.StatusOK,
                    BodyBase64: base64.StdEncoding.EncodeToString(
                        []byte("late"),
                    ),
                },
            })
        },
    ))
    defer server.Close()

    client, err := NewContractAClient(
        server.URL,
        20*time.Millisecond,
    )
    if err != nil {
        t.Fatal(err)
    }

    _, err = client.Process(
        context.Background(),
        ContractARequest{SiteID: "site_google"},
    )
    if err == nil {
        t.Fatal("expected Contract A timeout error")
    }
}
