// Package azuredevops provides a narrow Azure DevOps REST client
// for the endpoints git-spice uses.
package azuredevops

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const (
	_userAgent = "git-spice"

	// DefaultAPIVersion is the Azure DevOps REST API version
	// used for requests that do not specify one explicitly.
	DefaultAPIVersion = "7.1"
)

// ErrNotFound reports an Azure DevOps 404 response.
//
// Callers use this sentinel to translate Azure DevOps's "not found"
// response into forge-level not-found handling
// without inspecting raw HTTP state.
var ErrNotFound = errors.New("404 Not Found")

// Client is an Azure DevOps REST client
// specialized to the endpoints that git-spice actually uses.
//
// It is intentionally not a general-purpose Azure DevOps client.
// The package only needs a narrow slice of the API surface,
// so the client stays purpose-built around those endpoints.
type Client struct {
	httpClient *http.Client

	// baseURL is the organization (or collection) root,
	// e.g. "https://dev.azure.com/myorg/" or
	// "https://myorg.visualstudio.com/".
	// It always ends with a trailing slash.
	baseURL string

	// vsspsBaseURL is the root for identity and profile services,
	// which live on a separate host from the main API,
	// e.g. "https://vssps.dev.azure.com/myorg/".
	// It always ends with a trailing slash.
	vsspsBaseURL string

	// apiVersion is the default api-version query parameter
	// attached to requests that do not specify one.
	apiVersion string

	// authHeader supplies the per-request authentication header.
	authHeader authHeaderFunc
}

// ClientOptions configures an Azure DevOps REST client.
type ClientOptions struct {
	// BaseURL is the organization or collection root URL.
	//
	// Examples:
	//   - https://dev.azure.com/myorg
	//   - https://myorg.visualstudio.com
	//   - https://azuredevops.example.com/mycollection (on-prem Server)
	//
	// A trailing slash is optional and will be normalized.
	BaseURL string

	// VSSPSBaseURL is the root for identity/profile services.
	//
	// If empty, it is derived from BaseURL by inserting the "vssps"
	// subdomain for known Azure DevOps cloud hosts. For on-prem
	// instances that do not use a separate host, it falls back to BaseURL.
	VSSPSBaseURL string

	// APIVersion overrides the default Azure DevOps REST API version.
	//
	// If empty, [DefaultAPIVersion] is used.
	APIVersion string

	// HTTPClient is the HTTP client used to send requests.
	//
	// If nil, the client uses [http.DefaultClient].
	HTTPClient *http.Client
}

// TokenType identifies how a token should be attached to a request.
type TokenType int

const (
	// TokenTypeBasic sends the token as HTTP Basic authentication
	// with an empty username, which is how Azure DevOps accepts
	// Personal Access Tokens.
	TokenTypeBasic TokenType = iota

	// TokenTypeBearer sends the token as an `Authorization: Bearer`
	// header, which is how Azure DevOps accepts OAuth/Entra access
	// tokens such as those minted by the Azure CLI.
	TokenTypeBearer
)

// Token describes an Azure DevOps credential.
type Token struct {
	Type  TokenType
	Value string
}

// TokenSource provides tokens for Azure DevOps API requests.
type TokenSource interface {
	Token(context.Context) (Token, error)
}

// StaticTokenSource returns the same token on every request.
type StaticTokenSource Token

// Token implements [TokenSource].
func (s StaticTokenSource) Token(context.Context) (Token, error) {
	return Token(s), nil
}

// NewClient builds an Azure DevOps REST client.
func NewClient(tokenSource TokenSource, opts *ClientOptions) (*Client, error) {
	if tokenSource == nil {
		return nil, errors.New("nil token source")
	}

	opts = cmp.Or(opts, &ClientOptions{})

	baseURL, err := normalizeBaseURL(opts.BaseURL)
	if err != nil {
		return nil, err
	}

	vsspsBaseURL := opts.VSSPSBaseURL
	if vsspsBaseURL == "" {
		vsspsBaseURL = deriveVSSPSURL(baseURL)
	} else {
		vsspsBaseURL, err = normalizeBaseURL(vsspsBaseURL)
		if err != nil {
			return nil, err
		}
	}

	authHeader, err := buildAuthHeader(tokenSource)
	if err != nil {
		return nil, err
	}

	return &Client{
		httpClient:   cmp.Or(opts.HTTPClient, http.DefaultClient),
		baseURL:      baseURL,
		vsspsBaseURL: vsspsBaseURL,
		apiVersion:   cmp.Or(opts.APIVersion, DefaultAPIVersion),
		authHeader:   authHeader,
	}, nil
}

// authHeaderFunc returns the authentication header for a request.
type authHeaderFunc func(context.Context) (http.Header, error)

// buildAuthHeader selects the Azure DevOps authentication scheme
// that matches the configured token source.
//
// The returned closure hides the difference between Personal Access
// Tokens (HTTP Basic) and OAuth bearer tokens, so the request helpers
// only need to ask for "the auth header" at send time.
func buildAuthHeader(tokenSource TokenSource) (authHeaderFunc, error) {
	return func(ctx context.Context) (http.Header, error) {
		token, err := tokenSource.Token(ctx)
		if err != nil {
			return nil, err
		}

		header := make(http.Header, 1)
		switch token.Type {
		case TokenTypeBasic:
			// Azure DevOps expects the PAT as the password
			// with an empty username.
			creds := base64.StdEncoding.EncodeToString([]byte(":" + token.Value))
			header.Set("Authorization", "Basic "+creds)
		case TokenTypeBearer:
			header.Set("Authorization", "Bearer "+token.Value)
		default:
			return nil, fmt.Errorf(
				"no source for authentication type: %v",
				token.Type,
			)
		}

		return header, nil
	}, nil
}

// normalizeBaseURL validates a base URL and ensures it ends with a
// single trailing slash so request helpers can append paths directly.
func normalizeBaseURL(baseURL string) (string, error) {
	if baseURL == "" {
		return "", errors.New("empty base URL")
	}

	u, err := url.Parse(baseURL)
	if err != nil {
		return "", fmt.Errorf("parse base URL: %w", err)
	}

	if u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("invalid base URL %q", baseURL)
	}

	u.Path = "/" + strings.Trim(u.Path, "/")
	if u.Path != "/" {
		u.Path += "/"
	}
	u.RawPath = ""
	u.RawQuery = ""
	u.Fragment = ""
	return u.String(), nil
}

// deriveVSSPSURL inserts the "vssps" subdomain into known Azure DevOps
// cloud hosts so identity and profile requests reach the right service.
//
// For dev.azure.com it becomes vssps.dev.azure.com; for the legacy
// {org}.visualstudio.com host it becomes {org}.vssps.visualstudio.com.
// Unknown hosts (such as on-prem Azure DevOps Server) are returned
// unchanged, since those serve identity APIs from the same host.
func deriveVSSPSURL(baseURL string) string {
	u, err := url.Parse(baseURL)
	if err != nil {
		return baseURL
	}

	host := u.Hostname()
	switch {
	case host == "dev.azure.com":
		u.Host = "vssps.dev.azure.com"
	case strings.HasSuffix(host, ".visualstudio.com"):
		// {org}.visualstudio.com -> {org}.vssps.visualstudio.com
		org := strings.TrimSuffix(host, ".visualstudio.com")
		u.Host = org + ".vssps.visualstudio.com"
	default:
		return baseURL
	}
	return u.String()
}

// get sends an Azure DevOps GET request.
func (c *Client) get(ctx context.Context, path string, query url.Values, dst any) (*Response, error) {
	return c.do(ctx, request{Method: http.MethodGet, Path: path, Query: query, Dst: dst})
}

// post sends an Azure DevOps POST request.
func (c *Client) post(ctx context.Context, path string, query url.Values, body, dst any) (*Response, error) {
	return c.do(ctx, request{Method: http.MethodPost, Path: path, Query: query, Body: body, Dst: dst})
}

// patch sends an Azure DevOps PATCH request.
func (c *Client) patch(ctx context.Context, path string, query url.Values, body, dst any) (*Response, error) {
	return c.do(ctx, request{Method: http.MethodPatch, Path: path, Query: query, Body: body, Dst: dst})
}

// put sends an Azure DevOps PUT request.
func (c *Client) put(ctx context.Context, path string, query url.Values, body, dst any) (*Response, error) {
	return c.do(ctx, request{Method: http.MethodPut, Path: path, Query: query, Body: body, Dst: dst})
}

// delete sends an Azure DevOps DELETE request.
func (c *Client) delete(ctx context.Context, path string, query url.Values) (*Response, error) {
	return c.do(ctx, request{Method: http.MethodDelete, Path: path, Query: query})
}

// request describes a single Azure DevOps API request.
type request struct {
	Method string
	Path   string // relative to the organization root
	Query  url.Values
	Body   any
	Dst    any

	// VSSPS routes the request to the identity/profile host
	// instead of the main organization root.
	VSSPS bool
}

// do sends an Azure DevOps API request and decodes the response.
func (c *Client) do(ctx context.Context, r request) (*Response, error) {
	root := c.baseURL
	if r.VSSPS {
		root = c.vsspsBaseURL
	}

	query := r.Query
	if query == nil {
		query = make(url.Values, 1)
	}
	// Azure DevOps requires an api-version on every request.
	if query.Get("api-version") == "" {
		query.Set("api-version", c.apiVersion)
	}

	reqURL := root + strings.TrimPrefix(r.Path, "/") + "?" + query.Encode()

	var reqBody io.Reader
	if r.Body != nil {
		data, err := json.Marshal(r.Body)
		if err != nil {
			return nil, fmt.Errorf("marshal request body: %w", err)
		}
		reqBody = bytes.NewReader(data)
	}

	req, err := http.NewRequestWithContext(ctx, r.Method, reqURL, reqBody)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", _userAgent)
	if r.Body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	if c.authHeader != nil {
		header, err := c.authHeader(ctx)
		if err != nil {
			return nil, err
		}
		for key, values := range header {
			for _, value := range values {
				req.Header.Add(key, value)
			}
		}
	}

	httpResp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() {
		_, _ = io.Copy(io.Discard, httpResp.Body)
		_ = httpResp.Body.Close()
	}()

	resp := &Response{Header: httpResp.Header.Clone(), StatusCode: httpResp.StatusCode}
	if err := checkResponse(httpResp); err != nil {
		return resp, err
	}

	if r.Dst == nil || httpResp.StatusCode == http.StatusNoContent {
		return resp, nil
	}

	if err := json.NewDecoder(httpResp.Body).Decode(r.Dst); err != nil {
		return resp, fmt.Errorf("decode response: %w", err)
	}
	return resp, nil
}

// Response wraps the raw HTTP response metadata git-spice needs.
type Response struct {
	Header     http.Header
	StatusCode int
}

// APIError captures a non-success Azure DevOps response.
type APIError struct {
	StatusCode int
	Message    string
	Body       []byte

	method string
	url    string
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("%s %s: %d", e.method, e.url, e.StatusCode)
	}
	return fmt.Sprintf("%s %s: %d %s", e.method, e.url, e.StatusCode, e.Message)
}

// checkResponse converts Azure DevOps HTTP failures into package errors.
//
// 404 is reported as the [ErrNotFound] sentinel so callers can treat
// missing resources specially. Note that Azure DevOps sometimes returns
// HTML (a sign-in page) for unauthenticated requests with a 203 or 302;
// those are surfaced as generic API errors.
func checkResponse(resp *http.Response) error {
	switch resp.StatusCode {
	case http.StatusOK,
		http.StatusCreated,
		http.StatusAccepted,
		http.StatusNoContent,
		http.StatusNotModified:
		return nil
	case http.StatusNotFound:
		return ErrNotFound
	}

	errResp := &APIError{
		StatusCode: resp.StatusCode,
		method:     resp.Request.Method,
		url: fmt.Sprintf("%s://%s%s",
			resp.Request.URL.Scheme,
			resp.Request.URL.Host,
			resp.Request.URL.EscapedPath(),
		),
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil || len(bytes.TrimSpace(body)) == 0 {
		return errResp
	}
	errResp.Body = body

	// Azure DevOps error payloads typically carry a top-level "message".
	var parsed struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(body, &parsed); err == nil && parsed.Message != "" {
		errResp.Message = parsed.Message
	}
	return errResp
}
