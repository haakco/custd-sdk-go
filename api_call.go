package custd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// apiSurface is what differs between Custd's services when a generated method calls them.
type apiSurface struct {
	// name is how errors name the service.
	name string
	// needsAnswer refuses an empty answer where the call returns one.
	needsAnswer bool
	// retryable reports a call that got no answer as a retryable *RequestError.
	retryable bool
	// public sends neither the client's credential nor its labels.
	public bool
	// needsToken takes an application user's access token, and sends it only to an HTTPS origin.
	needsToken bool
}

var (
	adminSurface            = apiSurface{name: "admin"}
	plainSurface            = apiSurface{name: "non-admin"}
	provisioningSurface     = apiSurface{name: "provisioning"}
	measurementSurface      = apiSurface{name: "measurement"}
	analyticsSurface        = apiSurface{name: "analytics", retryable: true}
	reportingSurface        = apiSurface{name: "reporting", retryable: true}
	parserSurface           = apiSurface{name: "parser", retryable: true}
	billingSurface          = apiSurface{name: "billing", retryable: true, needsAnswer: true}
	appHostingSurface       = apiSurface{name: "app hosting", needsAnswer: true}
	filesSurface            = apiSurface{name: "files", needsAnswer: true}
	appNotificationsSurface = apiSurface{name: "app notifications", needsAnswer: true}
	accountingSurface       = apiSurface{name: "accounting", needsAnswer: true}
	alertsSurface           = apiSurface{name: "alerts", needsAnswer: true}
	dashboardsSurface       = apiSurface{name: "dashboards", needsAnswer: true}
	projectSecretsSurface   = apiSurface{name: "project secrets", needsAnswer: true}
	workflowsSurface        = apiSurface{name: "workflows", needsAnswer: true}
	reviewsSurface          = apiSurface{name: "reviews", needsAnswer: true}
	publicSurface           = apiSurface{name: "public", needsAnswer: true, public: true}
	profileSurface          = apiSurface{name: "application profile", needsAnswer: true, public: true, needsToken: true}
)

const (
	idempotencyKeyHeader = "Idempotency-Key"
	// supportContextHeader asks the server to act for another company. Most calls name the company in the query
	// instead, so only a call with companyHeader, or a caller that gives the header itself, sends it.
	supportContextHeader = "X-Custd-Effective-Company"
	// hiddenSecret stands for a secret wherever a value that holds one is printed or logged.
	hiddenSecret = "[REDACTED]"
)

// apiCall is one call as a generated method describes it.
type apiCall struct {
	surface apiSurface
	method  string
	// path is the route with its {name} placeholders, and values fills them in order.
	path   string
	values []string
	// query leaves out a parameter without a value, unless needs names it: then the call is refused.
	query url.Values
	needs []string
	// actingCompany sends the client's acting company when the query names no company. companyHeader sends it as the
	// header that some routes read it from.
	actingCompany bool
	companyHeader bool
	// headers leaves out a blank value. needsKey refuses a call without an idempotency key.
	headers  map[string]string
	needsKey bool
	// token is an application user's access token, sent in place of the client's credential.
	token string
	// complete refuses an answer that lacks a required field, so a partial one never reads as zeros.
	complete bool
	// body is sent as JSON, or as it is when it is a rawBody.
	body any
}

// rawBody is a request body that is not JSON.
type rawBody struct {
	contentType string
	data        []byte
}

// callFor sends the call and decodes its answer.
func callFor[T any](ctx context.Context, client *CustdClient, call apiCall) (*T, error) {
	answer, _, err := callWithMetadata[T](ctx, client, call)
	return answer, err
}

// callWithMetadata is callFor with the request identifier, which a refused call has too.
func callWithMetadata[T any](ctx context.Context, client *CustdClient, call apiCall) (*T, ResponseMetadata, error) {
	var answer T
	metadata, err := client.call(ctx, &call, &answer)
	if err != nil {
		return nil, metadata, err
	}
	return &answer, metadata, nil
}

// callValue sends a call that answers a bare list or map.
func callValue[T any](ctx context.Context, client *CustdClient, call apiCall) (T, error) {
	answer, err := callFor[T](ctx, client, call)
	if err != nil {
		var none T
		return none, err
	}
	return *answer, nil
}

// callList sends a call that answers a bare list. An answer of null is an empty list.
func callList[T any](ctx context.Context, client *CustdClient, call apiCall) ([]T, error) {
	answer, err := callValue[[]T](ctx, client, call)
	if err == nil && answer == nil {
		answer = []T{}
	}
	return answer, err
}

// callNothing sends a call that answers nothing.
func callNothing(ctx context.Context, client *CustdClient, call apiCall) error {
	_, err := client.call(ctx, &call, nil)
	return err
}

// callWithoutAnswer is callNothing with the request identifier.
func callWithoutAnswer(ctx context.Context, client *CustdClient, call apiCall) (ResponseMetadata, error) {
	return client.call(ctx, &call, nil)
}

func (c *CustdClient) call(ctx context.Context, call *apiCall, answer any) (ResponseMetadata, error) {
	request, err := c.callRequest(call)
	if err != nil {
		return ResponseMetadata{}, err
	}
	send := c.exchange
	if call.surface.public {
		send = c.requestApplication
	}
	response, err := send(ctx, request)
	if err != nil {
		return ResponseMetadata{}, call.unanswered(err)
	}
	metadata := ResponseMetadata{RequestID: response.Header.Get(requestIDHeader)}
	recordMetadata(ctx, metadata.RequestID)
	if err := c.checkStatus(response.StatusCode, response.Body); err != nil {
		return metadata, err
	}
	if answer == nil || (len(response.Body) == 0 && !call.surface.needsAnswer && !call.complete) {
		return metadata, nil
	}
	if err := unmarshalResponse(response.Body, answer); err != nil {
		return metadata, validationWrap("custd: decode "+call.surface.name+" response", err)
	}
	if call.complete {
		if err := checkComplete(response.Body, reflect.TypeOf(answer)); err != nil {
			return metadata, validationWrap("custd: decode "+call.surface.name+" response", err)
		}
	}
	return metadata, nil
}

func (call *apiCall) unanswered(err error) error {
	message := "custd: " + call.surface.name + " request failed"
	if call.surface.retryable {
		return &RequestError{Message: message + ": " + err.Error(), Retryable: true, Cause: err}
	}
	if call.surface.public {
		return err
	}
	return fmt.Errorf("%s: %w", message, err)
}

func (c *CustdClient) callRequest(call *apiCall) (*bufferedRequest, error) {
	path, err := call.route()
	if err != nil {
		return nil, err
	}
	query, err := call.parameters(c.config.ActingCompanySlug)
	if err != nil {
		return nil, err
	}
	if len(query) > 0 {
		path += "?" + query.Encode()
	}
	headers, err := c.callHeaders(call)
	if err != nil {
		return nil, err
	}
	raw, isRaw := call.body.(rawBody)
	if isRaw {
		headers["Content-Type"] = raw.contentType
	} else if raw.data, err = encodeRequestBody(call.body, call.surface.name); err != nil {
		return nil, err
	}
	return &bufferedRequest{
		Method: call.method, URL: strings.TrimRight(c.config.BaseURL, "/") + path, Headers: headers, Body: raw.data,
	}, nil
}

// route fills the placeholders. A blank, "." or ".." value would reach another route, so it is refused.
func (call *apiCall) route() (string, error) {
	var route strings.Builder
	rest := call.path
	for _, value := range call.values {
		before, after, _ := strings.Cut(rest, "{")
		name, tail, _ := strings.Cut(after, "}")
		if trimmed := strings.TrimSpace(value); trimmed == "" || trimmed == "." || trimmed == ".." {
			return "", validationErrorf("custd: %s is required and cannot be %q", name, value)
		}
		route.WriteString(before + url.PathEscape(value))
		rest = tail
	}
	return route.String() + rest, nil
}

func (call *apiCall) parameters(actingCompany string) (url.Values, error) {
	query := make(url.Values, len(call.query)+1)
	for name, value := range call.query {
		if len(value) > 0 {
			query[name] = value
		}
	}
	if actingCompany != "" && call.actingCompany && !query.Has(companySlugQueryParameter) {
		query.Set(companySlugQueryParameter, actingCompany)
	}
	for _, name := range call.needs {
		if !query.Has(name) {
			return nil, validationErrorf("custd: %s is required", name)
		}
	}
	return query, nil
}

func (c *CustdClient) callHeaders(call *apiCall) (map[string]string, error) {
	headers := c.headers(false)
	if call.surface.public {
		headers = map[string]string{"Content-Type": "application/json", "X-Custd-Sdk": sdkIdentity}
	}
	if call.surface.needsToken {
		if err := checkApplicationToken(call.token, c.config.BaseURL); err != nil {
			return nil, err
		}
		headers["Authorization"] = "Bearer " + call.token
	}
	if company := c.config.ActingCompanySlug; call.companyHeader && company != "" {
		headers[supportContextHeader] = company
	}
	for name, value := range call.headers {
		if strings.TrimSpace(value) != "" {
			headers[name] = value
		}
	}
	if call.needsKey && headers[idempotencyKeyHeader] == "" {
		return nil, validationErrorf("custd: an idempotency key is required")
	}
	return headers, nil
}

// download is an accepted answer whose body is a file, still unread.
type download struct {
	body     io.ReadCloser
	header   http.Header
	metadata ResponseMetadata
}

// openDownload sends the call and leaves an accepted body unread, so the caller streams it instead of holding the
// file in memory. It has no deadline for the whole file, and fails when it stalls (see sendStream). A refusal is read
// for its problem. label names the download in errors.
func (c *CustdClient) openDownload(ctx context.Context, call apiCall, label string) (*download, error) {
	request, err := c.callRequest(&call)
	if err != nil {
		return nil, err
	}
	response, err := c.sendStream(ctx, request)
	if err != nil {
		return nil, fmt.Errorf("custd: %s failed: %w", label, err)
	}
	metadata := ResponseMetadata{RequestID: response.Header.Get(requestIDHeader)}
	recordMetadata(ctx, metadata.RequestID)
	if response.StatusCode < 200 || response.StatusCode > 299 {
		body, err := readResponseBody(response.Body)
		if err != nil {
			return nil, fmt.Errorf("custd: read %s response: %w", label, err)
		}
		return nil, c.checkStatus(response.StatusCode, body)
	}
	return &download{body: response.Body, header: response.Header, metadata: metadata}, nil
}

// checkComplete refuses JSON that lacks a field its type always has. A list may be null.
func checkComplete(data []byte, kind reflect.Type) error {
	for kind.Kind() == reflect.Pointer {
		kind = kind.Elem()
	}
	if kind.Kind() == reflect.Slice && kind != reflect.TypeFor[json.RawMessage]() {
		var items []json.RawMessage
		if err := json.Unmarshal(data, &items); err != nil {
			return err
		}
		for _, item := range items {
			if err := checkComplete(item, kind.Elem()); err != nil {
				return err
			}
		}
		return nil
	}
	if kind.Kind() != reflect.Struct || kind == reflect.TypeFor[time.Time]() {
		return nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	return checkFields(fields, kind)
}

func checkFields(fields map[string]json.RawMessage, kind reflect.Type) error {
	for field := range kind.Fields() {
		name, options, _ := strings.Cut(field.Tag.Get("json"), ",")
		value, found := fields[name]
		absent := !found || string(value) == "null"
		if absent && options == "" && (!found || !nullable(field.Type)) {
			return fmt.Errorf("%s has no %s", kind.Name(), name)
		}
		if absent {
			continue
		}
		if err := checkComplete(value, field.Type); err != nil {
			return err
		}
	}
	return nil
}

func nullable(kind reflect.Type) bool {
	return kind.Kind() == reflect.Pointer || kind.Kind() == reflect.Slice || kind.Kind() == reflect.Map
}

// optionalBody leaves out a body that says nothing, on a call that accepts none.
func optionalBody[T any](body T) any {
	if reflect.ValueOf(body).IsZero() {
		return nil
	}
	return body
}

// requireText refuses a blank value that the server needs and the route does not carry.
func requireText(name, value string) error {
	if strings.TrimSpace(value) == "" {
		return validationErrorf("custd: %s is required", name)
	}
	return nil
}

// optional is the one value of a variadic argument, or its zero value.
func optional[T any](values []T) T {
	if len(values) > 0 {
		return values[0]
	}
	var none T
	return none
}

func queryText[T ~string](value T) []string {
	if value == "" {
		return nil
	}
	return []string{string(value)}
}

func queryInteger(value int64) []string {
	if value == 0 {
		return nil
	}
	return []string{strconv.FormatInt(value, 10)}
}

func queryFlag(value bool) []string {
	if !value {
		return nil
	}
	return []string{"true"}
}

func queryTime(value time.Time) []string {
	if value.IsZero() {
		return nil
	}
	return []string{value.UTC().Format(time.RFC3339Nano)}
}

func queryList[T ~string](values []T) []string {
	if len(values) == 0 {
		return nil
	}
	text := make([]string, len(values))
	for i, value := range values {
		text[i] = string(value)
	}
	return []string{strings.Join(text, ",")}
}
