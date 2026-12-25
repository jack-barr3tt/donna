package tools

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"path"
	"strings"
)

const (
	fileKeyword     = "x-mcp-file"
	filesExtension  = "io.modelcontextprotocol/files"
	handleSchemaDoc = "Attachment ID of a file on this capture."
)

// CaptureFile is one attachment the catalogue can send to a tool.
type CaptureFile struct {
	ID        string
	CaptureID string
	Name      string
	MIMEType  string
	Size      int64
	SHA256    string
	Purged    bool
	Uploaded  bool
}

// Files looks up capture attachments for MCP file arguments.
type Files interface {
	Lookup(ctx context.Context, id string) (CaptureFile, error)
	Open(ctx context.Context, id string) (io.ReadCloser, error)
}

type filesSettings struct {
	advertised     bool
	upload         bool
	maxInlineBytes int64
	revision       string
}

type fileDescriptor struct {
	Accept  []string
	MaxSize int64
}

type fileBinding struct {
	handle     string
	fileID     string
	descriptor fileDescriptor
	input      map[string]any
	bytes      []byte
}

type resolvedFiles struct {
	args     any
	bindings []fileBinding
	inline   bool
}

func parseFilesSettings(raw any) filesSettings {
	out := filesSettings{advertised: true}

	m, ok := raw.(map[string]any)
	if !ok {
		return out
	}

	if _, ok := m["upload"]; ok {
		out.upload = true
	}

	switch v := m["maxInlineBytes"].(type) {
	case float64:
		out.maxInlineBytes = int64(v)
	case int64:
		out.maxInlineBytes = v
	case int:
		out.maxInlineBytes = int64(v)
	case json.Number:
		n, _ := v.Int64()
		out.maxInlineBytes = n
	}

	if rev, ok := m["revision"].(string); ok {
		out.revision = rev
	}

	return out
}

func rewriteFileSchema(schema json.RawMessage) json.RawMessage {
	if len(schema) == 0 || !schemaHasFiles(schema) {
		return schema
	}

	var doc any
	if err := json.Unmarshal(schema, &doc); err != nil {
		return schema
	}

	rewritten := rewriteFileNode(doc)

	out, err := json.Marshal(rewritten)
	if err != nil {
		return schema
	}

	return out
}

func schemaHasFiles(schema json.RawMessage) bool {
	return strings.Contains(string(schema), `"`+fileKeyword+`"`)
}

func rewriteFileNode(node any) any {
	switch n := node.(type) {
	case map[string]any:
		if _, ok := n[fileKeyword]; ok {
			return map[string]any{
				"type":        "string",
				"minLength":   1,
				"description": handleSchemaDoc,
			}
		}

		out := make(map[string]any, len(n))
		for k, v := range n {
			out[k] = rewriteFileNode(v)
		}

		return out
	case []any:
		out := make([]any, len(n))
		for i, v := range n {
			out[i] = rewriteFileNode(v)
		}

		return out
	default:
		return node
	}
}

func collectFileBindings(schema json.RawMessage, args any) ([]fileBinding, error) {
	if !schemaHasFiles(schema) {
		return nil, nil
	}

	var doc any
	if err := json.Unmarshal(schema, &doc); err != nil {
		return nil, fmt.Errorf("tool schema: %w", err)
	}

	var out []fileBinding
	if err := collectFileNode(doc, args, &out); err != nil {
		return nil, err
	}

	return out, nil
}

func collectFileNode(schema, value any, out *[]fileBinding) error {
	obj, ok := schema.(map[string]any)
	if !ok {
		return nil
	}

	if raw, ok := obj[fileKeyword]; ok {
		handle, ok := value.(string)
		if !ok || strings.TrimSpace(handle) == "" {
			return fmt.Errorf("file argument must be an attachment ID")
		}

		*out = append(*out, fileBinding{
			handle:     handle,
			descriptor: parseFileDescriptor(raw),
		})

		return nil
	}

	if props, ok := obj["properties"].(map[string]any); ok {
		args, _ := value.(map[string]any)

		for name, prop := range props {
			var child any
			if args != nil {
				child = args[name]
			}

			if child == nil {
				continue
			}

			if err := collectFileNode(prop, child, out); err != nil {
				return err
			}
		}
	}

	if items, ok := obj["items"]; ok {
		list, _ := value.([]any)
		for _, item := range list {
			if err := collectFileNode(items, item, out); err != nil {
				return err
			}
		}
	}

	for _, key := range []string{"anyOf", "oneOf"} {
		branches, ok := obj[key].([]any)
		if !ok {
			continue
		}

		for _, branch := range branches {
			if branchMatchesFile(branch, value) {
				if err := collectFileNode(branch, value, out); err != nil {
					return err
				}

				break
			}
		}
	}

	return nil
}

func branchMatchesFile(schema, value any) bool {
	obj, ok := schema.(map[string]any)
	if !ok {
		return false
	}

	if _, ok := obj[fileKeyword]; ok {
		_, isString := value.(string)
		return isString
	}

	_, isObject := value.(map[string]any)
	_, isArray := value.([]any)

	if schemaHasFilesValue(schema) {
		return isObject || isArray || value != nil
	}

	return false
}

func schemaHasFilesValue(node any) bool {
	b, err := json.Marshal(node)
	if err != nil {
		return false
	}

	return schemaHasFiles(b)
}

func parseFileDescriptor(raw any) fileDescriptor {
	var d fileDescriptor

	m, ok := raw.(map[string]any)
	if !ok {
		return d
	}

	if accept, ok := m["accept"].([]any); ok {
		for _, item := range accept {
			if s, ok := item.(string); ok {
				d.Accept = append(d.Accept, s)
			}
		}
	}

	switch v := m["maxSize"].(type) {
	case float64:
		d.MaxSize = int64(v)
	case int64:
		d.MaxSize = v
	case json.Number:
		n, _ := v.Int64()
		d.MaxSize = n
	}

	return d
}

func replaceFileHandles(schema json.RawMessage, args any, inputs map[string]map[string]any) (any, error) {
	var doc any
	if err := json.Unmarshal(schema, &doc); err != nil {
		return nil, fmt.Errorf("tool schema: %w", err)
	}

	return replaceFileNode(doc, args, inputs)
}

func replaceFileNode(schema, value any, inputs map[string]map[string]any) (any, error) {
	obj, ok := schema.(map[string]any)
	if !ok {
		return value, nil
	}

	if _, ok := obj[fileKeyword]; ok {
		handle, _ := value.(string)

		input, ok := inputs[handle]
		if !ok {
			return nil, fmt.Errorf("file argument must be an attachment ID")
		}

		return input, nil
	}

	if props, ok := obj["properties"].(map[string]any); ok {
		args, ok := value.(map[string]any)
		if !ok {
			return value, nil
		}

		out := make(map[string]any, len(args))
		for k, v := range args {
			out[k] = v
		}

		for name, prop := range props {
			child, exists := args[name]
			if !exists {
				continue
			}

			replaced, err := replaceFileNode(prop, child, inputs)
			if err != nil {
				return nil, err
			}

			out[name] = replaced
		}

		return out, nil
	}

	if items, ok := obj["items"]; ok {
		list, ok := value.([]any)
		if !ok {
			return value, nil
		}

		out := make([]any, len(list))
		for i, item := range list {
			replaced, err := replaceFileNode(items, item, inputs)
			if err != nil {
				return nil, err
			}

			out[i] = replaced
		}

		return out, nil
	}

	for _, key := range []string{"anyOf", "oneOf"} {
		branches, ok := obj[key].([]any)
		if !ok {
			continue
		}

		for _, branch := range branches {
			if branchMatchesFile(branch, value) {
				return replaceFileNode(branch, value, inputs)
			}
		}
	}

	return value, nil
}

func fileInput(file CaptureFile, data []byte, inline bool) map[string]any {
	mimeType := file.MIMEType
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	name := file.Name
	if name == "" {
		name = file.ID
	}

	out := map[string]any{
		"id":       file.ID,
		"name":     name,
		"mimeType": mimeType,
		"size":     file.Size,
	}

	if digest := sha256Digest(file.SHA256); digest != "" {
		out["digest"] = map[string]any{
			"algorithm": "sha-256",
			"value":     digest,
		}
	}

	if inline && file.Size > 0 {
		out["data"] = base64.StdEncoding.EncodeToString(data)
	}

	return out
}

func sha256Digest(hexSum string) string {
	raw, err := hex.DecodeString(hexSum)
	if err != nil || len(raw) == 0 {
		return ""
	}

	return base64.RawURLEncoding.EncodeToString(raw)
}

func acceptFile(d fileDescriptor, file CaptureFile) error {
	if d.MaxSize > 0 && file.Size > d.MaxSize {
		return fmt.Errorf("attachment %s is larger than this tool accepts", file.ID)
	}

	if len(d.Accept) == 0 {
		return nil
	}

	mimeType := strings.ToLower(file.MIMEType)
	name := strings.ToLower(file.Name)

	for _, item := range d.Accept {
		item = strings.ToLower(strings.TrimSpace(item))
		if item == "" {
			continue
		}

		if strings.HasPrefix(item, ".") {
			if strings.HasSuffix(name, item) {
				return nil
			}

			continue
		}

		if strings.HasSuffix(item, "/*") {
			prefix := strings.TrimSuffix(item, "/*")
			if strings.HasPrefix(mimeType, prefix+"/") {
				return nil
			}

			continue
		}

		if mimeType == item {
			return nil
		}

		if exts, err := mime.ExtensionsByType(item); err == nil {
			for _, ext := range exts {
				if strings.HasSuffix(name, strings.ToLower(ext)) {
					return nil
				}
			}
		}
	}

	return fmt.Errorf("attachment %s is not a type this tool accepts", file.ID)
}

func attachmentName(file CaptureFile) string {
	if file.Name != "" {
		return path.Base(file.Name)
	}

	return file.ID
}

func (c *Catalogue) resolveCallFiles(ctx context.Context, files filesSettings, schema json.RawMessage, args any, captureID string) (resolvedFiles, error) {
	bindings, err := collectFileBindings(schema, args)
	if err != nil {
		return resolvedFiles{}, err
	}

	if len(bindings) == 0 {
		return resolvedFiles{args: args}, nil
	}

	if !files.advertised {
		return resolvedFiles{}, fmt.Errorf("this tool server does not accept files")
	}

	if files.revision != "" {
		return resolvedFiles{}, fmt.Errorf("this tool server uses an unsupported files extension")
	}

	if strings.TrimSpace(captureID) == "" {
		return resolvedFiles{}, fmt.Errorf("file argument must be an attachment ID")
	}

	if c.opt.Files == nil {
		return resolvedFiles{}, fmt.Errorf("attachments are not available")
	}

	inputs := make(map[string]map[string]any, len(bindings))
	seen := map[string]struct{}{}
	loaded := make([]CaptureFile, len(bindings))

	var totalInline int64

	for i := range bindings {
		binding := &bindings[i]
		if _, dup := seen[binding.handle]; dup {
			return resolvedFiles{}, fmt.Errorf("each file argument needs its own attachment")
		}

		seen[binding.handle] = struct{}{}

		file, data, err := c.loadCaptureFile(ctx, captureID, binding.handle)
		if err != nil {
			return resolvedFiles{}, err
		}

		if err := acceptFile(binding.descriptor, file); err != nil {
			return resolvedFiles{}, err
		}

		binding.fileID = file.ID
		binding.bytes = data
		loaded[i] = file
		totalInline += file.Size
	}

	inline := files.maxInlineBytes > 0 && totalInline <= files.maxInlineBytes
	if !inline {
		for _, binding := range bindings {
			if len(binding.bytes) > 0 && !files.upload {
				return resolvedFiles{}, fmt.Errorf("this tool server cannot receive that file")
			}
		}
	}

	for i := range bindings {
		binding := &bindings[i]
		file := loaded[i]
		file.Name = attachmentName(file)
		binding.input = fileInput(file, binding.bytes, inline)
		inputs[binding.handle] = binding.input
	}

	replaced, err := replaceFileHandles(schema, args, inputs)
	if err != nil {
		return resolvedFiles{}, err
	}

	return resolvedFiles{args: replaced, bindings: bindings, inline: inline}, nil
}

func (c *Catalogue) loadCaptureFile(ctx context.Context, captureID, handle string) (CaptureFile, []byte, error) {
	file, err := c.opt.Files.Lookup(ctx, handle)
	if err != nil {
		return CaptureFile{}, nil, fmt.Errorf("attachment %s is not on this capture", handle)
	}

	if file.CaptureID != captureID {
		return CaptureFile{}, nil, fmt.Errorf("attachment %s is not on this capture", handle)
	}

	if file.Purged {
		return CaptureFile{}, nil, fmt.Errorf("attachment %s has been purged", handle)
	}

	if !file.Uploaded {
		return CaptureFile{}, nil, fmt.Errorf("attachment %s has not been uploaded", handle)
	}

	body, err := c.opt.Files.Open(ctx, handle)
	if err != nil {
		return CaptureFile{}, nil, fmt.Errorf("attachment %s has been purged", handle)
	}
	defer func() { _ = body.Close() }()

	data, err := io.ReadAll(body)
	if err != nil {
		return CaptureFile{}, nil, fmt.Errorf("read attachment %s: %w", handle, err)
	}

	if file.Size == 0 {
		file.Size = int64(len(data))
	}

	if int64(len(data)) != file.Size {
		file.Size = int64(len(data))
	}

	return file, data, nil
}
