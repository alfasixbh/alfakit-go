package alfakit

import (
	"context"
	"html"
	"regexp"
	"strings"

	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// Images inserted in a RichEditor or MarkdownEditor are uploaded to `_alfakit/uploads` while
// editing and referenced by their temporary key (`<img src="tmp:…">`, `![alt](tmp:…)`). The
// field's rules check them against its attachment types and size (PHP
// findFileAttachmentError); saving the form moves them to the attachments disk and directory
// and points them at the stored file's URL (PHP storeFileAttachments). Keys that are
// malformed, expired, someone else's or not accepted are removed with their image, so the
// saved content never references a temporary file.

var (
	attachmentKeys           = regexp.MustCompile(`tmp:[0-9A-Za-z.]+`)
	attachmentImageTags      = regexp.MustCompile(`(?i)<img\b[^>]*>`)
	attachmentImageSrc       = regexp.MustCompile(`(?i)\bsrc\s*=\s*(?:"(tmp:[^"]*)"|'(tmp:[^']*)')`)
	attachmentMarkdownImages = regexp.MustCompile(`!\[([^\]]*)\]\((tmp:[^)\s]*)\)`)
)

// attachmentError is why an upload can't be inserted as an image, or "": only raster images
// (SVG can carry script) of the accepted types, up to the maximum size.
func (e *editorOptions[T]) attachmentError(upload temporaryUpload) string {
	mime := strings.ToLower(upload.Mime)
	if !strings.HasPrefix(mime, "image/") || strings.HasPrefix(mime, "image/svg") {
		return uploadInvalidType
	}
	accepted := false
	for _, kind := range e.acceptedTypes {
		kind = strings.ToLower(strings.TrimSpace(kind))
		if kind == mime || kind == "*/*" || (strings.HasSuffix(kind, "/*") && strings.HasPrefix(mime, strings.TrimSuffix(kind, "*"))) {
			accepted = true
			break
		}
	}
	if !accepted {
		return uploadInvalidType
	}
	if int((upload.Size+1023)/1024) > e.maxSize {
		return uploadTooLarge
	}
	return ""
}

// editorTexts are the texts of an editor's value: the content, or each locale's.
func editorTexts(value any) []string {
	switch v := value.(type) {
	case string:
		return []string{v}
	case map[string]any:
		var texts []string
		for _, item := range v {
			if text, ok := item.(string); ok {
				texts = append(texts, text)
			}
		}
		return texts
	}
	return nil
}

// attachmentRule fails when an image inserted while editing can't be stored (wrong type or
// too large). Unknown, expired and other users' keys are not errors: saving drops them.
func (e *editorOptions[T]) attachmentRule(s *Scope) Rule {
	return Rule{Check: rule.Func(func(ctx context.Context, field validation.Field) error {
		if s.Request == nil {
			return nil
		}
		for _, text := range editorTexts(field.Value) {
			if !strings.Contains(text, temporaryPrefix) {
				continue
			}
			for _, key := range attachmentKeys.FindAllString(text, -1) {
				upload, found := findTemporary(ctx, key)
				if !found || upload.Owner != uploadOwner(s.User) {
					continue
				}
				if message := e.attachmentError(upload); message != "" {
					return &validation.Failure{Rule: "file", Message: translatePhrase(s, message)}
				}
			}
		}
		return nil
	})}
}

// storeAttachments returns the content with its images' temporary keys replaced by their
// stored URLs, and queues the moves on files; images that can't be stored are removed.
func (e *editorOptions[T]) storeAttachments(ctx context.Context, content any, s *Scope, files *FileChanges) any {
	stored := map[string]string{}
	resolve := func(key string) string {
		if url, done := stored[key]; done {
			return url
		}
		url := e.storeAttachment(ctx, key, s, files)
		stored[key] = url
		return url
	}
	store := func(text string) string {
		if !strings.Contains(text, temporaryPrefix) {
			return text
		}
		text = attachmentImageTags.ReplaceAllStringFunc(text, func(tag string) string {
			at := attachmentImageSrc.FindStringSubmatchIndex(tag)
			if at == nil {
				return tag
			}
			start, end := at[2], at[3]
			if start < 0 {
				start, end = at[4], at[5]
			}
			url := resolve(html.UnescapeString(tag[start:end]))
			if url == "" {
				return ""
			}
			return tag[:start] + html.EscapeString(url) + tag[end:]
		})
		return attachmentMarkdownImages.ReplaceAllStringFunc(text, func(image string) string {
			match := attachmentMarkdownImages.FindStringSubmatch(image)
			url := resolve(match[2])
			if url == "" {
				return ""
			}
			return "![" + match[1] + "](" + url + ")"
		})
	}
	switch v := content.(type) {
	case string:
		return store(v)
	case map[string]any:
		out := make(map[string]any, len(v))
		for locale, item := range v {
			if text, ok := item.(string); ok {
				out[locale] = store(text)
			} else {
				out[locale] = item
			}
		}
		return out
	}
	return content
}

// storeAttachment is the URL an upload will have on the attachments disk, with its move
// queued, or "" when it can't be stored.
func (e *editorOptions[T]) storeAttachment(ctx context.Context, key string, s *Scope, files *FileChanges) string {
	name := temporaryName(key)
	if name == "" || s.Request == nil {
		return ""
	}
	upload, found := findTemporary(ctx, key)
	if !found || upload.Owner != uploadOwner(s.User) || e.attachmentError(upload) != "" {
		return ""
	}
	destination := name
	if e.directory != "" {
		destination = strings.Trim(e.directory, "/") + "/" + name
	}
	disk := storage.Use(e.disk)
	url, err := disk.URL(ctx, destination)
	if err != nil {
		return ""
	}
	files.move(storage.From(ctx), name, disk, destination)
	return url
}
