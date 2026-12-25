package tools

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type uploadTarget struct {
	FileID      string            `json:"fileId"`
	URL         string            `json:"url"`
	Path        string            `json:"path"`
	Method      string            `json:"method"`
	Form        *uploadForm       `json:"form"`
	Headers     map[string]string `json:"headers"`
	Credentials string            `json:"credentials"`
	ExpiresAt   string            `json:"expiresAt"`
}

type uploadForm struct {
	Fields    []uploadField `json:"fields"`
	FileField string        `json:"fileField"`
}

type uploadField struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func filesMeta(res *mcp.CallToolResult) map[string]any {
	if res == nil || res.Meta == nil {
		return nil
	}

	raw, ok := res.Meta[filesExtension]
	if !ok {
		return nil
	}

	switch v := raw.(type) {
	case map[string]any:
		return v
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return nil
		}

		var out map[string]any
		if err := json.Unmarshal(b, &out); err != nil {
			return nil
		}

		return out
	}
}

func uploadTargets(res *mcp.CallToolResult) ([]uploadTarget, error) {
	meta := filesMeta(res)
	if meta == nil {
		return nil, fmt.Errorf("upload request is missing file targets")
	}

	raw, ok := meta["uploads"]
	if !ok {
		return nil, fmt.Errorf("upload request is missing file targets")
	}

	b, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("upload targets: %w", err)
	}

	var targets []uploadTarget
	if err := json.Unmarshal(b, &targets); err != nil {
		return nil, fmt.Errorf("upload targets: %w", err)
	}

	return targets, nil
}

func matchUploadTargets(bindings []fileBinding, targets []uploadTarget) (map[string]uploadTarget, error) {
	need := map[string]fileBinding{}

	for _, b := range bindings {
		if b.input == nil {
			continue
		}

		size, _ := asInt64(b.input["size"])
		if size == 0 {
			continue
		}

		if _, hasData := b.input["data"]; hasData {
			continue
		}

		need[b.fileID] = b
	}

	if len(need) != len(targets) {
		return nil, fmt.Errorf("upload request does not match the files in this call")
	}

	out := make(map[string]uploadTarget, len(targets))
	for _, target := range targets {
		if _, ok := need[target.FileID]; !ok {
			return nil, fmt.Errorf("upload request does not match the files in this call")
		}

		if _, dup := out[target.FileID]; dup {
			return nil, fmt.Errorf("upload request does not match the files in this call")
		}

		out[target.FileID] = target
	}

	return out, nil
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	default:
		return 0, false
	}
}

func checkUploadTarget(target uploadTarget, mcpURL string) error {
	hasURL := strings.TrimSpace(target.URL) != ""
	hasPath := strings.TrimSpace(target.Path) != ""

	if hasURL == hasPath {
		return fmt.Errorf("upload target is invalid")
	}

	if target.Credentials != "omit" && target.Credentials != "include" {
		return fmt.Errorf("upload target is invalid")
	}

	method := target.Method
	if method == "" {
		method = http.MethodPut
	}

	if method != http.MethodPut && method != http.MethodPost {
		return fmt.Errorf("upload target is invalid")
	}

	if target.Form != nil && method != http.MethodPost {
		return fmt.Errorf("upload target is invalid")
	}

	if err := checkTargetHeaders(target); err != nil {
		return err
	}

	if hasPath {
		if err := checkTargetPath(target.Path); err != nil {
			return err
		}

		base, err := url.Parse(mcpURL)
		if err != nil {
			return fmt.Errorf("upload target is invalid")
		}

		if base.Scheme != "https" && !loopbackHost(base.Hostname()) {
			return fmt.Errorf("upload target is invalid")
		}

		return nil
	}

	parsed, err := url.Parse(target.URL)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.Fragment != "" {
		return fmt.Errorf("upload target is invalid")
	}

	if parsed.Scheme != "https" && (parsed.Scheme != "http" || !loopbackHost(parsed.Hostname())) {
		return fmt.Errorf("upload target is invalid")
	}

	if target.Credentials == "include" && !sameOrigin(parsed, mcpURL) {
		return fmt.Errorf("upload target is invalid")
	}

	if err := checkTargetAddress(parsed.Hostname(), mcpURL); err != nil {
		return err
	}

	return nil
}

func checkTargetPath(p string) error {
	if !strings.HasPrefix(p, "/") || strings.Contains(p, "//") {
		return fmt.Errorf("upload target is invalid")
	}

	for _, segment := range strings.Split(strings.TrimPrefix(p, "/"), "/") {
		if segment == "" || segment == "." || segment == ".." {
			return fmt.Errorf("upload target is invalid")
		}

		for _, r := range segment {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '~' || r == '.' {
				continue
			}

			return fmt.Errorf("upload target is invalid")
		}
	}

	return nil
}

func checkTargetHeaders(target uploadTarget) error {
	for name, value := range target.Headers {
		lower := strings.ToLower(name)
		if lower == "authorization" || lower == "cookie" || forbiddenHeader(lower) {
			return fmt.Errorf("upload target is invalid")
		}

		if strings.ContainsAny(name, " \t\r\n") || strings.ContainsAny(value, "\r\n") {
			return fmt.Errorf("upload target is invalid")
		}

		if target.Credentials == "include" || target.Path != "" {
			if lower == "forwarded" || strings.HasPrefix(lower, "x-forwarded-") ||
				lower == "x-original-url" || lower == "x-rewrite-url" ||
				lower == "x-http-method-override" || lower == "x-http-method" ||
				lower == "x-method-override" {
				return fmt.Errorf("upload target is invalid")
			}
		}
	}

	if target.Form != nil {
		for _, name := range []string{"content-type", "content-encoding", "content-range", "content-digest", "repr-digest"} {
			if _, ok := headerValue(target.Headers, name); ok {
				return fmt.Errorf("upload target is invalid")
			}
		}

		if target.Form.FileField == "" || strings.ContainsAny(target.Form.FileField, "\"\\\r\n") {
			return fmt.Errorf("upload target is invalid")
		}

		for _, field := range target.Form.Fields {
			if field.Name == "" || field.Name == target.Form.FileField || strings.ContainsAny(field.Name, "\"\\\r\n") {
				return fmt.Errorf("upload target is invalid")
			}

			if strings.ContainsAny(field.Value, "\r\n\x00") {
				return fmt.Errorf("upload target is invalid")
			}
		}
	}

	return nil
}

func forbiddenHeader(name string) bool {
	switch name {
	case "accept-charset", "accept-encoding", "access-control-request-headers",
		"access-control-request-method", "connection", "content-length",
		"cookie2", "date", "dnt", "expect", "host", "keep-alive", "origin",
		"referer", "te", "trailer", "transfer-encoding", "upgrade", "via":
		return true
	default:
		return strings.HasPrefix(name, "proxy-") || strings.HasPrefix(name, "sec-")
	}
}

func headerValue(headers map[string]string, name string) (string, bool) {
	for k, v := range headers {
		if strings.EqualFold(k, name) {
			return v, true
		}
	}

	return "", false
}

func sameOrigin(target *url.URL, mcpURL string) bool {
	base, err := url.Parse(mcpURL)
	if err != nil {
		return false
	}

	return strings.EqualFold(target.Scheme, base.Scheme) &&
		strings.EqualFold(target.Hostname(), base.Hostname()) &&
		portOf(target) == portOf(base)
}

func portOf(u *url.URL) string {
	if u.Port() != "" {
		return u.Port()
	}

	if u.Scheme == "https" {
		return "443"
	}

	if u.Scheme == "http" {
		return "80"
	}

	return ""
}

func loopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}

	ip := net.ParseIP(host)

	return ip != nil && ip.IsLoopback()
}

func checkTargetAddress(host, mcpURL string) error {
	if loopbackHost(host) {
		return nil
	}

	if base, err := url.Parse(mcpURL); err == nil && strings.EqualFold(base.Hostname(), host) {
		return nil
	}

	ips, err := net.LookupIP(host)
	if err != nil {
		return fmt.Errorf("upload target is invalid")
	}

	for _, ip := range ips {
		if !globallyReachable(ip) {
			return fmt.Errorf("upload target is invalid")
		}
	}

	return nil
}

func globallyReachable(ip net.IP) bool {
	if ip == nil {
		return false
	}

	if ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsMulticast() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return false
	}

	return true
}

func resolveTargetURL(target uploadTarget, mcpURL string) (string, error) {
	if target.URL != "" {
		return target.URL, nil
	}

	base, err := url.Parse(mcpURL)
	if err != nil {
		return "", fmt.Errorf("upload target is invalid")
	}

	joined := strings.TrimSuffix(base.Path, "/") + target.Path
	base.Path = joined
	base.RawPath = ""

	return base.String(), nil
}

func (c *Catalogue) sendUploads(ctx context.Context, s *server, bindings []fileBinding, targets map[string]uploadTarget) error {
	httpClient := &http.Client{
		Timeout: c.opt.CallTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	for _, binding := range bindings {
		target, ok := targets[binding.fileID]
		if !ok {
			continue
		}

		if err := checkUploadTarget(target, s.url); err != nil {
			return err
		}

		if err := c.sendOneUpload(ctx, httpClient, s, binding, target); err != nil {
			return err
		}
	}

	return nil
}

func (c *Catalogue) sendOneUpload(ctx context.Context, httpClient *http.Client, s *server, binding fileBinding, target uploadTarget) error {
	dest, err := resolveTargetURL(target, s.url)
	if err != nil {
		return err
	}

	method := target.Method
	if method == "" {
		method = http.MethodPut
	}

	var body io.Reader

	contentType := ""
	size := int64(len(binding.bytes))

	if target.Form != nil {
		encoded, ct, n, err := multipartBody(binding, target.Form)
		if err != nil {
			return err
		}

		body = bytes.NewReader(encoded)
		contentType = ct
		size = n
	} else {
		body = bytes.NewReader(binding.bytes)
	}

	req, err := http.NewRequestWithContext(ctx, method, dest, body)
	if err != nil {
		return fmt.Errorf("upload file: %w", err)
	}

	req.ContentLength = size
	req.Header.Set("Content-Length", fmt.Sprintf("%d", size))

	for name, value := range target.Headers {
		req.Header.Set(name, value)
	}

	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}

	if target.Credentials == "include" {
		if err := c.attachMCPCredential(ctx, s, req); err != nil {
			return err
		}
	}

	res, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("upload file: %w", err)
	}
	defer func() { _ = res.Body.Close() }()

	_, _ = io.Copy(io.Discard, res.Body)

	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("upload file: server returned %s", res.Status)
	}

	return nil
}

func multipartBody(binding fileBinding, form *uploadForm) ([]byte, string, int64, error) {
	var buf bytes.Buffer

	boundaryBytes := make([]byte, 16)
	if _, err := rand.Read(boundaryBytes); err != nil {
		return nil, "", 0, fmt.Errorf("upload file: %w", err)
	}

	boundary := hex.EncodeToString(boundaryBytes)

	w := multipart.NewWriter(&buf)
	if err := w.SetBoundary(boundary); err != nil {
		return nil, "", 0, fmt.Errorf("upload file: %w", err)
	}

	for _, field := range form.Fields {
		part, err := w.CreateFormField(field.Name)
		if err != nil {
			return nil, "", 0, fmt.Errorf("upload file: %w", err)
		}

		if _, err := io.WriteString(part, field.Value); err != nil {
			return nil, "", 0, fmt.Errorf("upload file: %w", err)
		}
	}

	filename := formFilename(binding)
	mimeType := "application/octet-stream"

	if binding.input != nil {
		if mt, ok := binding.input["mimeType"].(string); ok && validMediaType(mt) {
			mimeType = mt
		}
	}

	header := make(map[string][]string)
	header["Content-Disposition"] = []string{
		fmt.Sprintf(`form-data; name="%s"; filename="%s"`, quoteForm(form.FileField), quoteForm(filename)),
	}
	header["Content-Type"] = []string{mimeType}

	part, err := w.CreatePart(header)
	if err != nil {
		return nil, "", 0, fmt.Errorf("upload file: %w", err)
	}

	if _, err := part.Write(binding.bytes); err != nil {
		return nil, "", 0, fmt.Errorf("upload file: %w", err)
	}

	if err := w.Close(); err != nil {
		return nil, "", 0, fmt.Errorf("upload file: %w", err)
	}

	return buf.Bytes(), w.FormDataContentType(), int64(buf.Len()), nil
}

func formFilename(binding fileBinding) string {
	name := ""
	if binding.input != nil {
		name, _ = binding.input["name"].(string)
	}

	name = strings.ReplaceAll(name, "\\", "/")

	base := path.Base(name)
	if base == "" || base == "." || base == ".." || base == "/" {
		return "file"
	}

	return base
}

func quoteForm(s string) string {
	s = strings.ReplaceAll(s, `"`, "%22")
	s = strings.ReplaceAll(s, "\r", "%0D")
	s = strings.ReplaceAll(s, "\n", "%0A")

	return s
}

func validMediaType(s string) bool {
	_, _, err := mime.ParseMediaType(s)
	return err == nil && !strings.Contains(s, "*")
}

func (c *Catalogue) attachMCPCredential(ctx context.Context, s *server, req *http.Request) error {
	switch s.authType {
	case "oauth":
		token, err := c.oauthAccessToken(ctx, s.name)
		if err != nil {
			return err
		}

		req.Header.Set("Authorization", "Bearer "+token)
	case "bearer":
		if c.opt.Store == nil {
			return fmt.Errorf("bearer token is not stored")
		}

		token, ok, err := c.opt.Store.BearerToken(ctx, s.name)
		if err != nil {
			return err
		}

		if !ok || strings.TrimSpace(token) == "" {
			return fmt.Errorf("bearer token is not stored")
		}

		req.Header.Set("Authorization", "Bearer "+token)
	}

	return nil
}

func redactFileResult(text string, secrets []string) string {
	for _, secret := range secrets {
		if secret == "" {
			continue
		}

		text = strings.ReplaceAll(text, secret, "[file]")
	}

	return text
}

func fileSecrets(bindings []fileBinding, targets map[string]uploadTarget) []string {
	var out []string

	for _, b := range bindings {
		if b.input != nil {
			if data, ok := b.input["data"].(string); ok && data != "" {
				out = append(out, data)
			}
		}
	}

	for _, target := range targets {
		if target.URL != "" {
			out = append(out, target.URL)
		}

		if target.Path != "" {
			out = append(out, target.Path)
		}

		for _, value := range target.Headers {
			if value != "" {
				out = append(out, value)
			}
		}

		if target.Form != nil {
			for _, field := range target.Form.Fields {
				if field.Value != "" {
					out = append(out, field.Value)
				}
			}
		}
	}

	return out
}

func expiredTarget(target uploadTarget, now time.Time) bool {
	if strings.TrimSpace(target.ExpiresAt) == "" {
		return false
	}

	when, err := time.Parse(time.RFC3339, target.ExpiresAt)
	if err != nil {
		return false
	}

	return now.After(when)
}
