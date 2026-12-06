package modules

import (
	"crypto/tls"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/textproto"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"plain/pkg/value"
)

const (
	networkDefaultTimeout = 30 * time.Second
	networkMaxTimeout     = 10 * time.Minute
)

type networkOptions struct {
	headers         http.Header
	query           url.Values
	body            string
	hasBody         bool
	timeout         time.Duration
	followRedirects bool
	tlsVerify       bool
}

func GetNetworkModule() value.Value {
	return value.Value{
		Type: value.ValStruct,
		Obj: map[string]value.Value{
			"Delete":  {Type: value.ValBuiltin, Obj: value.BuiltinFunction(networkDelete)},
			"Get":     {Type: value.ValBuiltin, Obj: value.BuiltinFunction(networkGet)},
			"Post":    {Type: value.ValBuiltin, Obj: value.BuiltinFunction(networkPost)},
			"Put":     {Type: value.ValBuiltin, Obj: value.BuiltinFunction(networkPut)},
			"Request": {Type: value.ValBuiltin, Obj: value.BuiltinFunction(networkRequest)},
		},
	}
}

func networkGet(args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 {
		return value.NewNone(), fmt.Errorf("Network.Get() requires (String URL [, Map options])")
	}
	return networkDo("Network.Get()", http.MethodGet, args[0], args[1:], nil)
}

func networkDelete(args []value.Value) (value.Value, error) {
	if len(args) < 1 || len(args) > 2 {
		return value.NewNone(), fmt.Errorf("Network.Delete() requires (String URL [, Map options])")
	}
	return networkDo("Network.Delete()", http.MethodDelete, args[0], args[1:], nil)
}

func networkPost(args []value.Value) (value.Value, error) {
	return networkVerbWithBody("Network.Post()", http.MethodPost, args)
}

func networkPut(args []value.Value) (value.Value, error) {
	return networkVerbWithBody("Network.Put()", http.MethodPut, args)
}

func networkVerbWithBody(functionName, method string, args []value.Value) (value.Value, error) {
	if len(args) < 2 || len(args) > 3 || args[1].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("%s requires (String URL, String body [, Map options])", functionName)
	}
	body := args[1]
	return networkDo(functionName, method, args[0], args[2:], &body)
}

func networkRequest(args []value.Value) (value.Value, error) {
	if len(args) < 2 || len(args) > 3 || args[0].Type != value.ValString {
		return value.NewNone(), fmt.Errorf("Network.Request() requires (String method, String URL [, Map options])")
	}
	method := strings.ToUpper(args[0].Str)
	if method == "" {
		return value.NewNone(), fmt.Errorf("Network.Request() method must not be empty")
	}
	return networkDo("Network.Request()", method, args[1], args[2:], nil)
}

func networkDo(functionName, method string, urlValue value.Value, optionArgs []value.Value, bodyOverride *value.Value) (value.Value, error) {
	if urlValue.Type != value.ValString {
		return value.NewNone(), fmt.Errorf("%s URL must be String", functionName)
	}
	target, err := url.Parse(urlValue.Str)
	if err != nil {
		return value.NewNone(), fmt.Errorf("%s URL is invalid: %w", functionName, err)
	}
	if (target.Scheme != "http" && target.Scheme != "https") || target.Host == "" {
		return value.NewNone(), fmt.Errorf("%s URL must use http or https and include a host", functionName)
	}

	options, err := parseNetworkOptions(optionArgs, functionName)
	if err != nil {
		return value.NewNone(), err
	}
	if bodyOverride != nil {
		if options.hasBody {
			return value.NewNone(), fmt.Errorf("%s body must be supplied either positionally or with the Body option, not both", functionName)
		}
		options.body, options.hasBody = bodyOverride.Str, true
	}

	query, err := url.ParseQuery(target.RawQuery)
	if err != nil {
		return value.NewNone(), fmt.Errorf("%s URL has invalid query: %w", functionName, err)
	}
	for key, values := range options.query {
		for _, item := range values {
			query.Add(key, item)
		}
	}
	target.RawQuery = query.Encode()

	var requestBody io.Reader
	if options.hasBody {
		requestBody = strings.NewReader(options.body)
	}
	request, err := http.NewRequest(method, target.String(), requestBody)
	if err != nil {
		return value.NewNone(), fmt.Errorf("%s could not create request: %w", functionName, err)
	}
	request.Header = options.headers.Clone()

	defaultTransport, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		return value.NewNone(), fmt.Errorf("%s could not configure HTTP transport", functionName)
	}
	transport := defaultTransport.Clone()
	if !options.tlsVerify {
		tlsConfig := transport.TLSClientConfig
		if tlsConfig == nil {
			tlsConfig = &tls.Config{}
		} else {
			tlsConfig = tlsConfig.Clone()
		}
		// TLSVerify=false is an explicit request option that disables certificate checks.
		tlsConfig.InsecureSkipVerify = true
		transport.TLSClientConfig = tlsConfig
	}

	client := &http.Client{
		Transport: transport,
		Timeout:   options.timeout,
	}
	if !options.followRedirects {
		client.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}
	response, err := client.Do(request)
	if err != nil {
		transport.CloseIdleConnections()
		return value.NewNone(), fmt.Errorf("%s failed: %w", functionName, err)
	}
	defer func() {
		_ = response.Body.Close()
		transport.CloseIdleConnections()
	}()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return value.NewNone(), fmt.Errorf("%s could not read response body: %w", functionName, err)
	}

	responseURL := target.String()
	if response.Request != nil && response.Request.URL != nil {
		responseURL = response.Request.URL.String()
	}
	return value.Value{Type: value.ValStruct, Obj: map[string]value.Value{
		"Status":     value.NewNumeric(float64(response.StatusCode)),
		"StatusText": value.NewString(http.StatusText(response.StatusCode)),
		"Headers":    networkResponseHeaders(response.Header),
		"Body":       value.NewString(string(body)),
		"URL":        value.NewString(responseURL),
	}}, nil
}

func parseNetworkOptions(args []value.Value, functionName string) (networkOptions, error) {
	options := networkOptions{
		headers:         make(http.Header),
		query:           make(url.Values),
		timeout:         networkDefaultTimeout,
		followRedirects: true,
		tlsVerify:       true,
	}
	if len(args) == 0 {
		return options, nil
	}
	if len(args) != 1 || args[0].Type != value.ValMap {
		return options, fmt.Errorf("%s options must be a Map", functionName)
	}
	m, ok := args[0].Obj.(*value.MapObject)
	if !ok || m == nil {
		return options, fmt.Errorf("%s options must be a well-formed Map", functionName)
	}

	seen := make(map[string]bool, len(m.Entries))
	for _, entry := range m.Entries {
		if entry.Key.Type != value.ValString {
			return options, fmt.Errorf("%s option keys must be Strings", functionName)
		}
		name := entry.Key.Str
		if seen[name] {
			return options, fmt.Errorf("%s option %q is duplicated", functionName, name)
		}
		seen[name] = true
		switch name {
		case "Body":
			if entry.Value.Type != value.ValString {
				return options, fmt.Errorf("%s option %q must be String", functionName, name)
			}
			options.body, options.hasBody = entry.Value.Str, true
		case "FollowRedirects":
			if entry.Value.Type != value.ValBoolean {
				return options, fmt.Errorf("%s option %q must be Boolean", functionName, name)
			}
			options.followRedirects = entry.Value.Bool
		case "Headers":
			headers, err := networkRequestHeaders(entry.Value, functionName)
			if err != nil {
				return options, err
			}
			options.headers = headers
		case "Query":
			query, err := networkQueryValues(entry.Value, functionName)
			if err != nil {
				return options, err
			}
			options.query = query
		case "Timeout":
			timeout, err := networkTimeout(entry.Value)
			if err != nil {
				return options, fmt.Errorf("%s option %q: %w", functionName, name, err)
			}
			options.timeout = timeout
		case "TLSVerify":
			if entry.Value.Type != value.ValBoolean {
				return options, fmt.Errorf("%s option %q must be Boolean", functionName, name)
			}
			options.tlsVerify = entry.Value.Bool
		default:
			return options, fmt.Errorf("%s does not support option %q", functionName, name)
		}
	}
	return options, nil
}

func networkRequestHeaders(v value.Value, functionName string) (http.Header, error) {
	if v.Type != value.ValMap {
		return nil, fmt.Errorf("%s option %q must be a Map", functionName, "Headers")
	}
	m, ok := v.Obj.(*value.MapObject)
	if !ok || m == nil {
		return nil, fmt.Errorf("%s option %q must be a well-formed Map", functionName, "Headers")
	}
	headers := make(http.Header)
	seen := make(map[string]bool, len(m.Entries))
	for _, entry := range m.Entries {
		if entry.Key.Type != value.ValString {
			return nil, fmt.Errorf("%s header names must be Strings", functionName)
		}
		if entry.Value.Type != value.ValString {
			return nil, fmt.Errorf("%s header %q value must be String", functionName, entry.Key.Str)
		}
		key := entry.Key.Str
		canonical := textproto.CanonicalMIMEHeaderKey(key)
		if canonical == "" || !validNetworkHeaderName(key) {
			return nil, fmt.Errorf("%s header name %q is invalid", functionName, key)
		}
		if seen[key] {
			return nil, fmt.Errorf("%s header %q is duplicated", functionName, key)
		}
		seen[key] = true
		if !validNetworkHeaderValue(entry.Value.Str) {
			return nil, fmt.Errorf("%s header %q value contains an invalid control character", functionName, key)
		}
		headers.Add(canonical, entry.Value.Str)
	}
	return headers, nil
}

func validNetworkHeaderValue(v string) bool {
	for i := 0; i < len(v); i++ {
		if v[i] == '\t' || (v[i] >= 0x20 && v[i] != 0x7f) {
			continue
		}
		return false
	}
	return true
}

func validNetworkHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		ch := name[i]
		if (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') || strings.ContainsRune("!#$%&'*+-.^_`|~", rune(ch)) {
			continue
		}
		return false
	}
	return true
}

func networkQueryValues(v value.Value, functionName string) (url.Values, error) {
	if v.Type != value.ValMap {
		return nil, fmt.Errorf("%s option %q must be a Map", functionName, "Query")
	}
	m, ok := v.Obj.(*value.MapObject)
	if !ok || m == nil {
		return nil, fmt.Errorf("%s option %q must be a well-formed Map", functionName, "Query")
	}
	query := make(url.Values, len(m.Entries))
	seen := make(map[string]bool, len(m.Entries))
	for _, entry := range m.Entries {
		if entry.Key.Type != value.ValString {
			return nil, fmt.Errorf("%s query keys must be Strings", functionName)
		}
		key := entry.Key.Str
		if seen[key] {
			return nil, fmt.Errorf("%s query key %q is duplicated", functionName, key)
		}
		seen[key] = true
		values := []value.Value{entry.Value}
		if entry.Value.Type == value.ValList {
			var valid bool
			values, valid = entry.Value.Obj.([]value.Value)
			if !valid {
				return nil, fmt.Errorf("%s query key %q has a malformed List", functionName, key)
			}
		}
		for _, item := range values {
			encoded, err := networkQueryValue(item)
			if err != nil {
				return nil, fmt.Errorf("%s query key %q: %w", functionName, key, err)
			}
			query.Add(key, encoded)
		}
	}
	return query, nil
}

func networkQueryValue(v value.Value) (string, error) {
	switch v.Type {
	case value.ValNone:
		return "", nil
	case value.ValBoolean:
		return strconv.FormatBool(v.Bool), nil
	case value.ValNumeric:
		if math.IsNaN(v.Num) || math.IsInf(v.Num, 0) {
			return "", fmt.Errorf("must be a finite Numeric, String, Boolean, or None")
		}
		return strconv.FormatFloat(v.Num, 'g', -1, 64), nil
	case value.ValString:
		return v.Str, nil
	default:
		return "", fmt.Errorf("must be a scalar String, Numeric, Boolean, or None")
	}
}

func networkTimeout(v value.Value) (time.Duration, error) {
	if v.Type != value.ValNumeric || math.IsNaN(v.Num) || math.IsInf(v.Num, 0) ||
		math.Trunc(v.Num) != v.Num || v.Num < 1 || v.Num > float64(networkMaxTimeout/time.Millisecond) {
		return 0, fmt.Errorf("must be a whole number of milliseconds from 1 to %d", networkMaxTimeout/time.Millisecond)
	}
	return time.Duration(v.Num) * time.Millisecond, nil
}

func networkResponseHeaders(headers http.Header) value.Value {
	names := make([]string, 0, len(headers))
	for name := range headers {
		names = append(names, name)
	}
	sort.Strings(names)

	result := value.NewMap()
	m := result.Obj.(*value.MapObject)
	for _, name := range names {
		values := headers.Values(name)
		items := make([]value.Value, len(values))
		for i, item := range values {
			items[i] = value.NewString(item)
		}
		key := value.NewString(name)
		mapKey, _ := value.MapKey(key)
		m.Index[mapKey] = len(m.Entries)
		m.Entries = append(m.Entries, value.MapEntry{
			Key:   key,
			Value: value.Value{Type: value.ValList, Obj: items},
		})
	}
	return result
}
