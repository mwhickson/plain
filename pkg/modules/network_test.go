package modules

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"plain/pkg/value"
)

func TestNetworkPostQueryHeadersAndResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("X-Multi", "first")
		w.Header().Add("X-Multi", "second")
		if r.URL.Path != "/echo" {
			http.NotFound(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprintf(w, "%s|%s|%s|%s|%s",
			r.Method,
			strings.Join(r.URL.Query()["tag"], ","),
			r.URL.Query().Get("q"),
			r.Header.Get("X-Token"),
			string(body))
	}))
	defer server.Close()

	options := networkTestOptions(
		value.MapEntry{Key: value.NewString("Headers"), Value: networkTestOptions(
			value.MapEntry{Key: value.NewString("X-Token"), Value: value.NewString("secret-test-value")},
		)},
		value.MapEntry{Key: value.NewString("Query"), Value: networkTestOptions(
			value.MapEntry{Key: value.NewString("tag"), Value: value.Value{Type: value.ValList, Obj: []value.Value{
				value.NewString("one"), value.NewString("two"),
			}}},
			value.MapEntry{Key: value.NewString("q"), Value: value.NewString("a b")},
		)},
	)
	response := callNetwork(t, "Post", value.NewString(server.URL+"/echo?existing=yes"), value.NewString("payload"), options)
	fields := response.Obj.(map[string]value.Value)
	if fields["Status"].Num != http.StatusCreated || fields["StatusText"].Str != "Created" {
		t.Fatalf("response status = %v / %q", fields["Status"], fields["StatusText"].Str)
	}
	if fields["Body"].Str != "POST|one,two|a b|secret-test-value|payload" {
		t.Fatalf("response body = %q", fields["Body"].Str)
	}
	if !strings.Contains(fields["URL"].Str, "existing=yes") ||
		!strings.Contains(fields["URL"].Str, "q=a+b") ||
		!strings.Contains(fields["URL"].Str, "tag=one") ||
		!strings.Contains(fields["URL"].Str, "tag=two") {
		t.Fatalf("response URL = %q", fields["URL"].Str)
	}

	headers := callModule(t, GetMapModule(), "Get", fields["Headers"], value.NewString("X-Multi"))
	headerValues := headers.Obj.([]value.Value)
	if len(headerValues) != 2 || headerValues[0].Str != "first" || headerValues[1].Str != "second" {
		t.Fatalf("multi-value response header = %v", headers)
	}
}

func TestNetworkRequestBodyRedirectAndNonSuccessResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "/final", http.StatusFound)
		case "/final":
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, "bad request body")
		case "/echo":
			body, _ := io.ReadAll(r.Body)
			_, _ = fmt.Fprintf(w, "%s:%s", r.Method, body)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	requestOptions := networkTestOptions(
		value.MapEntry{Key: value.NewString("Body"), Value: value.NewString("request-body")},
	)
	request := callNetwork(t, "Request", value.NewString("patch"), value.NewString(server.URL+"/echo"), requestOptions)
	requestFields := request.Obj.(map[string]value.Value)
	if requestFields["Body"].Str != "PATCH:request-body" {
		t.Fatalf("Request() body = %q", requestFields["Body"].Str)
	}

	followed := callNetwork(t, "Get", value.NewString(server.URL+"/redirect"))
	followedFields := followed.Obj.(map[string]value.Value)
	if followedFields["Status"].Num != http.StatusBadRequest || followedFields["Body"].Str != "bad request body" ||
		!strings.HasSuffix(followedFields["URL"].Str, "/final") {
		t.Fatalf("followed response = %v", followedFields)
	}
	noRedirect := callNetwork(t, "Get", value.NewString(server.URL+"/redirect"), networkTestOptions(
		value.MapEntry{Key: value.NewString("FollowRedirects"), Value: value.NewBoolean(false)},
	))
	noRedirectFields := noRedirect.Obj.(map[string]value.Value)
	if noRedirectFields["Status"].Num != http.StatusFound || !strings.HasSuffix(noRedirectFields["URL"].Str, "/redirect") {
		t.Fatalf("non-followed response = %v", noRedirectFields)
	}
}

func TestNetworkTLSVerificationAndTimeout(t *testing.T) {
	tlsServer := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "tls")
	}))
	defer tlsServer.Close()

	if _, err := invokeNetwork("Get", value.NewString(tlsServer.URL)); err == nil ||
		!strings.Contains(strings.ToLower(err.Error()), "certificate") {
		t.Fatalf("untrusted TLS error = %v", err)
	}
	verifiedOff := callNetwork(t, "Get", value.NewString(tlsServer.URL), networkTestOptions(
		value.MapEntry{Key: value.NewString("TLSVerify"), Value: value.NewBoolean(false)},
	))
	if got := verifiedOff.Obj.(map[string]value.Value)["Body"].Str; got != "tls" {
		t.Fatalf("TLSVerify=false body = %q", got)
	}

	slowServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(100 * time.Millisecond)
		_, _ = io.WriteString(w, "late")
	}))
	defer slowServer.Close()
	_, err := invokeNetwork("Get", value.NewString(slowServer.URL), networkTestOptions(
		value.MapEntry{Key: value.NewString("Timeout"), Value: value.NewNumeric(10)},
	))
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "timeout") {
		t.Fatalf("request timeout error = %v", err)
	}
}

func TestNetworkRejectsInvalidURLsAndOptions(t *testing.T) {
	tests := []struct {
		name string
		args []value.Value
		want string
	}{
		{"unsupported scheme", []value.Value{value.NewString("file:///etc/passwd")}, "must use http or https"},
		{"empty method", []value.Value{value.NewString(""), value.NewString("http://example.test")}, "method must not be empty"},
		{"wrong options type", []value.Value{value.NewString("http://example.test"), value.NewString("Headers")}, "options must be a Map"},
		{"unknown option", []value.Value{value.NewString("http://example.test"), networkTestOptions(
			value.MapEntry{Key: value.NewString("Unknown"), Value: value.NewBoolean(true)},
		)}, "does not support option"},
		{"fractional timeout", []value.Value{value.NewString("http://example.test"), networkTestOptions(
			value.MapEntry{Key: value.NewString("Timeout"), Value: value.NewNumeric(1.5)},
		)}, "whole number of milliseconds"},
		{"header injection", []value.Value{value.NewString("http://example.test"), networkTestOptions(
			value.MapEntry{Key: value.NewString("Headers"), Value: networkTestOptions(
				value.MapEntry{Key: value.NewString("X-Test"), Value: value.NewString("a\r\nInjected: true")},
			)},
		)}, "invalid control character"},
		{"post body conflict", []value.Value{value.NewString("http://example.test"), value.NewString("body"), networkTestOptions(
			value.MapEntry{Key: value.NewString("Body"), Value: value.NewString("other")},
		)}, "either positionally or with the Body option"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			name := "Get"
			if test.name == "empty method" {
				name = "Request"
			} else if test.name == "post body conflict" {
				name = "Post"
			}
			_, err := invokeNetwork(name, test.args...)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("Network.%s() error = %v, want %q", name, err, test.want)
			}
		})
	}
}

func callNetwork(t *testing.T, name string, args ...value.Value) value.Value {
	t.Helper()
	got, err := invokeNetwork(name, args...)
	if err != nil {
		t.Fatalf("Network.%s() error: %v", name, err)
	}
	return got
}

func invokeNetwork(name string, args ...value.Value) (value.Value, error) {
	exports := GetNetworkModule().Obj.(map[string]value.Value)
	builtin := exports[name].Obj.(value.BuiltinFunction)
	return builtin(args)
}

func networkTestOptions(entries ...value.MapEntry) value.Value {
	m := value.NewMap()
	object := m.Obj.(*value.MapObject)
	for _, entry := range entries {
		key, err := value.MapKey(entry.Key)
		if err != nil {
			panic(err)
		}
		object.Index[key] = len(object.Entries)
		object.Entries = append(object.Entries, entry)
	}
	return m
}
