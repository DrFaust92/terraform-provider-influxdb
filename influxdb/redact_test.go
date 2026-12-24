package influxdb

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-log/tflogtest"
	"github.com/influxdata/influxdb/client"
)

const testPassword = "s3cret pass"

// unreachableClient returns a client for a server that has been shut down,
// so every request fails in the transport.
func unreachableClient(t *testing.T) *client.Client {
	t.Helper()
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword("admin", testPassword)
	conn, err := client.NewClient(client.Config{URL: *u, Timeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestQueryResponse_transportErrorOmitsStatement(t *testing.T) {
	conn := unreachableClient(t)

	err := exec(context.Background(), conn, "CREATE USER \"u\" WITH PASSWORD "+quoteString(testPassword))
	if err == nil {
		t.Fatal("expected an error")
	}
	msg := err.Error()
	for _, leak := range []string{"s3cret", "PASSWORD", "q="} {
		if strings.Contains(msg, leak) {
			t.Errorf("error %q contains %q", msg, leak)
		}
	}
	if !strings.Contains(msg, "/query") {
		t.Errorf("error %q should still name the endpoint", msg)
	}
}

func TestQueryResponse_logMasksPassword(t *testing.T) {
	var out bytes.Buffer
	ctx := tflogtest.RootLogger(context.Background(), &out)

	_ = exec(maskPassword(ctx, testPassword), unreachableClient(t), "SET PASSWORD FOR \"u\" = "+quoteString(testPassword))

	logs := out.String()
	if !strings.Contains(logs, "SET PASSWORD FOR") {
		t.Fatalf("statement not logged: %s", logs)
	}
	if strings.Contains(logs, "s3cret") {
		t.Errorf("log contains the password: %s", logs)
	}
}

func TestClientConfig_urlParseErrorOmitsPassword(t *testing.T) {
	_, err := newClientConfig(providerModel{URL: types.StringValue("http://admin:" + testPassword + "@ho st:8086/")})
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Errorf("error %q contains the password", err)
	}
}

func TestResultSeries_emptyResponse(t *testing.T) {
	for _, resp := range []*client.Response{nil, {}} {
		if got := resultSeries(resp); got != nil {
			t.Errorf("resultSeries(%v) = %v, want nil", resp, got)
		}
	}
}
