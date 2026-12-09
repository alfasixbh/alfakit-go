package alfakit

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/crypt"
	"go.laravel.com/storage"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

// FileUpload uploads files to a temporary place first (`POST _alfakit/uploads`, keys
// `tmp:<ulid>.<ext>`), then moves them to the field's disk and directory when the form is
// saved. The state is a list of paths; a single-file field stores one path.

// Where temporary uploads live on the default disk, and how their keys start.
const (
	temporaryPrefix    = "tmp:"
	temporaryDirectory = "alfakit-tmp"
	uploadPolicyTTL    = 12 * time.Hour
	defaultUploadMaxKB = 12288
)

// UI text of file uploads: translation keys, resolved with translatePhrase.
const (
	uploadImagesLabel = phraseMark + "forms.file_upload.types.images"
	uploadVideosLabel = phraseMark + "forms.file_upload.types.videos"
	uploadAudioLabel  = phraseMark + "forms.file_upload.types.audio"
	uploadTextLabel   = phraseMark + "forms.file_upload.types.text"
	uploadInvalidType = phraseMark + "forms.file_upload.invalid_type"
	uploadTooLarge    = phraseMark + "forms.file_upload.too_large"
	uploadTooSmall    = phraseMark + "forms.file_upload.too_small"
	// uploadUnavailable is also PHP's message for a stored path the field does not have.
	uploadUnavailable = phraseMark + "forms.file_upload.unavailable"
)

var fileTypeLabels = map[string]string{
	"image/png": "PNG", "image/jpeg": "JPG", "image/jpg": "JPG", "image/pjpeg": "JPG", "image/webp": "WebP",
	"image/gif": "GIF", "image/svg+xml": "SVG", "image/x-icon": "ICO", "image/vnd.microsoft.icon": "ICO",
	"image/avif": "AVIF", "image/heic": "HEIC", "image/bmp": "BMP", "image/tiff": "TIFF", "application/pdf": "PDF",
	"application/zip": "ZIP", "application/json": "JSON", "text/plain": "TXT", "text/csv": "CSV", "text/markdown": "Markdown",
	"application/msword": "DOC", "application/vnd.openxmlformats-officedocument.wordprocessingml.document": "DOCX",
	"application/vnd.ms-excel": "XLS", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet": "XLSX",
	"application/vnd.oasis.opendocument.text": "ODT", "application/vnd.oasis.opendocument.spreadsheet": "ODS",
	"application/vnd.oasis.opendocument.presentation": "ODP", "application/vnd.ms-powerpoint": "PPT",
	"application/vnd.openxmlformats-officedocument.presentationml.presentation": "PPTX", "audio/mpeg": "MP3",
	"video/mp4": "MP4", "video/quicktime": "MOV",
}

func fileTypeLabel(kind string, extensions map[string]string) string {
	if label, ok := fileTypeLabels[kind]; ok {
		return label
	}
	if extension, ok := extensions[kind]; ok {
		return strings.ToUpper(extension)
	}
	group, subtype, ok := strings.Cut(kind, "/")
	if !ok {
		return strings.ToUpper(strings.TrimLeft(kind, "."))
	}
	if subtype == "*" {
		switch group {
		case "image":
			return uploadImagesLabel
		case "video":
			return uploadVideosLabel
		case "audio":
			return uploadAudioLabel
		case "text":
			return uploadTextLabel
		}
		return strings.ToUpper(group)
	}
	subtype, _, _ = strings.Cut(subtype, "+")
	if i := strings.LastIndexByte(subtype, '.'); i >= 0 {
		subtype = subtype[i+1:]
	}
	return strings.ToUpper(strings.TrimPrefix(subtype, "x-"))
}

func filePosition(value string, center bool) string {
	value = strings.ToLower(value)
	switch {
	case value == "":
		return ""
	case strings.Contains(value, "left") || strings.Contains(value, "start"):
		return "start"
	case strings.Contains(value, "right") || strings.Contains(value, "end"):
		return "end"
	case center && strings.Contains(value, "center"):
		return "center"
	}
	return ""
}

func isAspectRatio(ratio string) bool {
	width, height, ok := strings.Cut(ratio, ":")
	w, err1 := strconv.ParseFloat(width, 64)
	h, err2 := strconv.ParseFloat(height, 64)
	return ok && err1 == nil && err2 == nil && w > 0 && h > 0
}

// uploadPolicy is what a field allows its uploads, sealed in the schema so the upload
// endpoint applies the field's limits without trusting the browser.
type uploadPolicy struct {
	Max   *int     `json:"max"`
	Types []string `json:"types"`
	Owner string   `json:"owner"`
	Exp   int64    `json:"exp"`
}

// uploadOwner names the user uploads belong to.
func uploadOwner(user PanelUser) string { return "user:" + user.KeyString() }

// openUploadPolicy reads a sealed policy; a missing, foreign or expired one gives the
// defaults (12 MB, any type).
func openUploadPolicy(ctx context.Context, token, owner string, now time.Time) uploadPolicy {
	maxKB := defaultUploadMaxKB
	defaults := uploadPolicy{Max: &maxKB, Owner: owner}
	if token == "" {
		return defaults
	}
	policy, err := crypt.Decrypt[uploadPolicy](ctx, token)
	if err != nil || policy.Owner != owner || policy.Exp < now.Unix() {
		return defaults
	}
	if policy.Max == nil {
		policy.Max = &maxKB
	}
	return policy
}

// accepts reports whether a file's detected type (or, for `.ext` entries, its name) is
// allowed.
func (p uploadPolicy) accepts(mime, name string) bool {
	if len(p.Types) == 0 {
		return true
	}
	mime = strings.ToLower(mime)
	extension := ""
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		extension = strings.ToLower(name[i+1:])
	}
	for _, kind := range p.Types {
		kind = strings.ToLower(strings.TrimSpace(kind))
		switch {
		case strings.HasPrefix(kind, "."):
			if kind[1:] == extension {
				return true
			}
		case strings.HasSuffix(kind, "/*"):
			if strings.HasPrefix(mime, strings.TrimSuffix(kind, "*")) {
				return true
			}
		case mime == kind:
			return true
		}
	}
	return false
}

// temporaryUpload is the metadata stored beside a temporary upload.
type temporaryUpload struct {
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	Mime       string `json:"mime"`
	Owner      string `json:"owner"`
	UploadedAt string `json:"uploaded_at"`
}

// temporaryName is a temporary key's file name, or "" when the key is not one.
func temporaryName(key string) string {
	name, ok := strings.CutPrefix(key, temporaryPrefix)
	if !ok || name == "" || len(name) > 40 || strings.HasPrefix(name, ".") {
		return ""
	}
	for _, c := range name {
		if (c < '0' || c > '9') && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && c != '.' {
			return ""
		}
	}
	return name
}

func findTemporary(ctx context.Context, key string) (temporaryUpload, bool) {
	name := temporaryName(key)
	if name == "" {
		return temporaryUpload{}, false
	}
	upload, err := storage.JSON[temporaryUpload](ctx, temporaryDirectory+"/"+name+".json")
	return upload, err == nil
}

// FileUpload uploads files, stored as paths on a disk. PHP: Forms\Components\FileUpload.
type FileUpload struct {
	fieldBase[*FileUpload]

	disk                 string
	directory            string
	multiple             bool
	image                bool
	avatar               bool
	acceptedTypes        []string
	maxSize              *int
	minSize              *int
	maxFiles             *int
	minFiles             *int
	downloadable         bool
	openable             bool
	previewable          bool
	reorderable          bool
	deletable            bool
	pasteable            bool
	appendFiles          bool
	panelLayout          string
	panelAspectRatio     string
	imagePreviewHeight   *int
	imageCropAspectRatio string
	imageAspectRatios    []string
	imageResizeMode      string
	imageResizeWidth     *int
	imageResizeHeight    *int
	uploadingMessage     string
	imageEditor          bool
	editorAspectRatios   []string
	editorRatiosSet      bool
	circleCropper        bool
	imageEditorMode      *int
	emptyFillColor       string
	viewportWidth        int
	viewportHeight       int
	imageDimensions      Map
	maxParallelUploads   *int
	mimeTypeMap          map[string]string
	removeButton         string
	progressIndicator    string
	uploadButton         string
	fetchFileInformation bool
	openableURL          func(path string) string
	downloadableURL      func(path string) string
	fileNamesPath        string
}

// NewFileUpload returns a file upload for a state path.
func NewFileUpload(name string) *FileUpload {
	f := &FileUpload{previewable: true, deletable: true, pasteable: true, appendFiles: true, panelLayout: "compact", fetchFileInformation: true}
	f.fieldBase = newChoiceBase(f, name)
	return f
}

// ComponentType is "FileUpload".
func (f *FileUpload) ComponentType() string { return "FileUpload" }

// Disk is the storage disk files are saved on (default: the default disk).
func (f *FileUpload) Disk(disk string) *FileUpload { f.disk = disk; return f }

// Directory is where on the disk files are saved.
func (f *FileUpload) Directory(directory string) *FileUpload {
	f.directory = strings.Trim(directory, "/")
	return f
}

// Visibility is accepted for compatibility; files take the disk's visibility.
func (f *FileUpload) Visibility(string) *FileUpload { return f }

// Multiple accepts several files; the state and the saved value are lists.
func (f *FileUpload) Multiple() *FileUpload { f.multiple = true; return f }

// Image accepts images only, with image previews.
func (f *FileUpload) Image() *FileUpload { f.image = true; return f }

// Avatar is a round image upload with a square crop.
func (f *FileUpload) Avatar() *FileUpload {
	f.image, f.avatar, f.panelLayout, f.imageCropAspectRatio = true, true, "circle", "1:1"
	return f
}

// AcceptedFileTypes are the MIME types (`image/png`, `image/*`) or extensions (`.csv`)
// accepted.
func (f *FileUpload) AcceptedFileTypes(types ...string) *FileUpload {
	f.acceptedTypes = types
	return f
}

// MaxSize is the largest file accepted, in kilobytes.
func (f *FileUpload) MaxSize(kilobytes int) *FileUpload { f.maxSize = &kilobytes; return f }

// MinSize is the smallest file accepted, in kilobytes.
func (f *FileUpload) MinSize(kilobytes int) *FileUpload { f.minSize = &kilobytes; return f }

// MaxFiles is the most files a multiple upload accepts.
func (f *FileUpload) MaxFiles(count int) *FileUpload { f.maxFiles = &count; return f }

// MinFiles is the fewest files a multiple upload accepts.
func (f *FileUpload) MinFiles(count int) *FileUpload { f.minFiles = &count; return f }

// Downloadable shows a download button on files.
func (f *FileUpload) Downloadable() *FileUpload { f.downloadable = true; return f }

// Openable shows an open-in-a-new-tab button on files.
func (f *FileUpload) Openable() *FileUpload { f.openable = true; return f }

// OpenableFileURLUsing sets the URL the open button uses.
func (f *FileUpload) OpenableFileURLUsing(url func(path string) string) *FileUpload {
	f.openableURL = url
	return f
}

// DownloadableFileURLUsing sets the URL the download button uses.
func (f *FileUpload) DownloadableFileURLUsing(url func(path string) string) *FileUpload {
	f.downloadableURL = url
	return f
}

// Previewable(false) hides file previews.
func (f *FileUpload) Previewable(previewable bool) *FileUpload { f.previewable = previewable; return f }

// Reorderable lets the user reorder files.
func (f *FileUpload) Reorderable() *FileUpload { f.reorderable = true; return f }

// Deletable(false) hides the remove buttons.
func (f *FileUpload) Deletable(deletable bool) *FileUpload { f.deletable = deletable; return f }

// Pasteable(false) stops pasting files.
func (f *FileUpload) Pasteable(pasteable bool) *FileUpload { f.pasteable = pasteable; return f }

// AppendFiles(false) puts new files first.
func (f *FileUpload) AppendFiles(append bool) *FileUpload { f.appendFiles = append; return f }

// PanelLayout is `compact` (default), `integrated`, `grid` or `circle`.
func (f *FileUpload) PanelLayout(layout string) *FileUpload { f.panelLayout = layout; return f }

// PanelAspectRatio is the drop area's aspect ratio (`16:9`).
func (f *FileUpload) PanelAspectRatio(ratio string) *FileUpload { f.panelAspectRatio = ratio; return f }

// ImagePreviewHeight is the image preview's height in pixels.
func (f *FileUpload) ImagePreviewHeight(pixels int) *FileUpload {
	f.imagePreviewHeight = &pixels
	return f
}

// ImageCropAspectRatio crops images to a ratio (`1:1`) in the browser.
func (f *FileUpload) ImageCropAspectRatio(ratio string) *FileUpload {
	f.imageCropAspectRatio = ratio
	return f
}

// ImageAspectRatio accepts images of these ratios (and offers them in the image editor).
func (f *FileUpload) ImageAspectRatio(ratios ...string) *FileUpload {
	f.imageAspectRatios = nil
	for _, ratio := range ratios {
		if isAspectRatio(ratio) {
			f.imageAspectRatios = append(f.imageAspectRatios, ratio)
		}
	}
	return f
}

// ImageResizeMode is `force`, `cover` or `contain`.
func (f *FileUpload) ImageResizeMode(mode string) *FileUpload { f.imageResizeMode = mode; return f }

// ImageResizeTargetWidth resizes images to a width in the browser.
func (f *FileUpload) ImageResizeTargetWidth(pixels int) *FileUpload {
	f.imageResizeWidth = &pixels
	return f
}

// ImageResizeTargetHeight resizes images to a height in the browser.
func (f *FileUpload) ImageResizeTargetHeight(pixels int) *FileUpload {
	f.imageResizeHeight = &pixels
	return f
}

// AutomaticallyResizeImagesMode is ImageResizeMode.
func (f *FileUpload) AutomaticallyResizeImagesMode(mode string) *FileUpload {
	return f.ImageResizeMode(mode)
}

// AutomaticallyResizeImagesToWidth is ImageResizeTargetWidth.
func (f *FileUpload) AutomaticallyResizeImagesToWidth(pixels int) *FileUpload {
	return f.ImageResizeTargetWidth(pixels)
}

// AutomaticallyResizeImagesToHeight is ImageResizeTargetHeight.
func (f *FileUpload) AutomaticallyResizeImagesToHeight(pixels int) *FileUpload {
	return f.ImageResizeTargetHeight(pixels)
}

// AutomaticallyCropImagesToAspectRatio is ImageCropAspectRatio.
func (f *FileUpload) AutomaticallyCropImagesToAspectRatio(ratio string) *FileUpload {
	return f.ImageCropAspectRatio(ratio)
}

// UploadingMessage is shown while uploading.
func (f *FileUpload) UploadingMessage(message string) *FileUpload {
	f.uploadingMessage = message
	return f
}

// ImageEditor lets the user crop and rotate images before uploading.
func (f *FileUpload) ImageEditor() *FileUpload { f.imageEditor = true; return f }

// ImageEditorAspectRatios are the editor's crop ratios ("" for free).
func (f *FileUpload) ImageEditorAspectRatios(ratios ...string) *FileUpload {
	f.editorAspectRatios, f.editorRatiosSet = ratios, true
	return f
}

// CircleCropper crops to a circle.
func (f *FileUpload) CircleCropper() *FileUpload { f.circleCropper = true; return f }

// ImageEditorMode is the editor's viewport mode (1 to 3).
func (f *FileUpload) ImageEditorMode(mode int) *FileUpload { f.imageEditorMode = &mode; return f }

// ImageEditorEmptyFillColor fills the empty area of a crop.
func (f *FileUpload) ImageEditorEmptyFillColor(color string) *FileUpload {
	f.emptyFillColor = color
	return f
}

// ImageEditorViewport is the editor's viewport size in pixels.
func (f *FileUpload) ImageEditorViewport(width, height int) *FileUpload {
	f.viewportWidth, f.viewportHeight = width, height
	return f
}

// ImageDimensions limits image sizes in pixels (0 for no limit).
func (f *FileUpload) ImageDimensions(minWidth, maxWidth, minHeight, maxHeight int) *FileUpload {
	f.imageDimensions = Map{}
	for key, value := range map[string]int{"minWidth": minWidth, "maxWidth": maxWidth, "minHeight": minHeight, "maxHeight": maxHeight} {
		if value > 0 {
			f.imageDimensions[key] = value
		}
	}
	return f
}

// MaxParallelUploads is how many files upload at once.
func (f *FileUpload) MaxParallelUploads(count int) *FileUpload {
	count = max(count, 1)
	f.maxParallelUploads = &count
	return f
}

// MimeTypeMap names the MIME types of extensions the browser does not know.
func (f *FileUpload) MimeTypeMap(types map[string]string) *FileUpload {
	f.mimeTypeMap = types
	return f
}

// RemoveUploadedFileButtonPosition is `left`/`start` or `right`/`end`.
func (f *FileUpload) RemoveUploadedFileButtonPosition(position string) *FileUpload {
	f.removeButton = position
	return f
}

// UploadProgressIndicatorPosition is `left`/`start` or `right`/`end`.
func (f *FileUpload) UploadProgressIndicatorPosition(position string) *FileUpload {
	f.progressIndicator = position
	return f
}

// LoadingIndicatorPosition is UploadProgressIndicatorPosition.
func (f *FileUpload) LoadingIndicatorPosition(position string) *FileUpload {
	return f.UploadProgressIndicatorPosition(position)
}

// UploadButtonPosition is `left`/`start`, `center` or `right`/`end`.
func (f *FileUpload) UploadButtonPosition(position string) *FileUpload {
	f.uploadButton = position
	return f
}

// StoreFileNamesIn names the state path (a sibling field) holding the files' original
// names: one name, or a map of path to name for a multiple upload.
func (f *FileUpload) StoreFileNamesIn(path string) *FileUpload { f.fileNamesPath = path; return f }

// ImageEditorViewportWidth is the editor's viewport width in pixels.
func (f *FileUpload) ImageEditorViewportWidth(pixels int) *FileUpload {
	f.viewportWidth = pixels
	return f
}

// ImageEditorViewportHeight is the editor's viewport height in pixels.
func (f *FileUpload) ImageEditorViewportHeight(pixels int) *FileUpload {
	f.viewportHeight = pixels
	return f
}

// ImageEditorAspectRatioOptions is ImageEditorAspectRatios.
func (f *FileUpload) ImageEditorAspectRatioOptions(ratios ...string) *FileUpload {
	return f.ImageEditorAspectRatios(ratios...)
}

// GetOpenableFileURLUsing is OpenableFileURLUsing.
func (f *FileUpload) GetOpenableFileURLUsing(url func(path string) string) *FileUpload {
	return f.OpenableFileURLUsing(url)
}

// GetDownloadableFileURLUsing is DownloadableFileURLUsing.
func (f *FileUpload) GetDownloadableFileURLUsing(url func(path string) string) *FileUpload {
	return f.DownloadableFileURLUsing(url)
}

// FetchFileInformation(false) does not read stored files' sizes and URLs.
func (f *FileUpload) FetchFileInformation(fetch bool) *FileUpload {
	f.fetchFileInformation = fetch
	return f
}

func (f *FileUpload) accepted() []string {
	if f.acceptedTypes != nil {
		return f.acceptedTypes
	}
	if f.image {
		return []string{"image/*"}
	}
	return nil
}

func (f *FileUpload) acceptedLabel(s *Scope) string {
	types := f.accepted()
	if types == nil {
		return ""
	}
	extensions := map[string]string{}
	for extension, mime := range f.mimeTypeMap {
		extensions[strings.ToLower(mime)] = extension
	}
	var labels []string
	for _, kind := range types {
		kind = strings.ToLower(strings.TrimSpace(kind))
		if kind == "" {
			continue
		}
		if label := translatePhrase(s, fileTypeLabel(kind, extensions)); !slices.Contains(labels, label) {
			labels = append(labels, label)
		}
	}
	return strings.Join(labels, ", ")
}

func (f *FileUpload) editor() any {
	if !f.imageEditor {
		return nil
	}
	var ratios []any
	switch {
	case f.circleCropper:
		ratios = []any{"1:1"}
	case f.editorRatiosSet:
		for _, ratio := range f.editorAspectRatios {
			if isAspectRatio(ratio) {
				ratios = append(ratios, ratio)
			} else {
				ratios = append(ratios, nil)
			}
		}
	case len(f.imageAspectRatios) > 0:
		for _, ratio := range f.imageAspectRatios {
			ratios = append(ratios, ratio)
		}
	default:
		ratios = []any{nil}
	}
	m := Map{"aspectRatios": ratios, "circle": f.circleCropper}
	if f.imageEditorMode != nil && *f.imageEditorMode >= 0 && *f.imageEditorMode <= 3 {
		m["mode"] = *f.imageEditorMode
	}
	putString(m, "emptyFillColor", f.emptyFillColor)
	if f.viewportWidth > 0 && f.viewportHeight > 0 {
		m["viewportWidth"], m["viewportHeight"] = f.viewportWidth, f.viewportHeight
	}
	return m
}

// filePaths reads the stored paths: a list, its JSON, or one path.
func filePaths(value any) []string {
	var paths []string
	for _, item := range toList(value) {
		if path, ok := item.(string); ok && path != "" {
			paths = append(paths, path)
		}
	}
	return paths
}

func (f *FileUpload) targetDisk(ctx context.Context) *storage.Disk {
	if f.disk != "" {
		return storage.Use(f.disk)
	}
	return storage.From(ctx)
}

// fileSchema describes a file for the browser: its name, size and URL (read from the disk
// in a request).
func (f *FileUpload) fileSchema(path string, s *Scope) Map {
	name := path
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		name = path[i+1:]
	}
	if f.fileNamesPath != "" {
		switch names := s.Get(f.fileNamesPath).(type) {
		case string:
			if names != "" {
				name = names
			}
		case map[string]any:
			if stored, ok := names[path].(string); ok && stored != "" {
				name = stored
			}
		}
	}
	m := Map{"path": path, "name": name}
	if strings.HasPrefix(path, temporaryPrefix) {
		if s.Request != nil {
			if upload, ok := findTemporary(s.Request, path); ok {
				m["name"], m["size"] = upload.Name, upload.Size
			} else {
				m["missing"] = true
			}
		} else {
			m["missing"] = true
		}
		m["temporary"] = true
		return m
	}
	if s.Request != nil && f.fetchFileInformation {
		disk := f.targetDisk(s.Request)
		if size, err := disk.Size(s.Request, path); err == nil {
			m["size"] = size
		} else {
			m["missing"] = true
		}
		if url, err := disk.URL(s.Request, path); err == nil {
			m["url"] = url
		}
	}
	if f.openable && f.openableURL != nil {
		m["openUrl"] = f.openableURL(path)
	}
	if f.downloadable && f.downloadableURL != nil {
		m["downloadUrl"] = f.downloadableURL(path)
	}
	return m
}

// policyToken seals the field's limits for the upload endpoint (in a request only: sealing
// needs the application's key).
func (f *FileUpload) policyToken(s *Scope) string {
	policy, ok := f.policy(s)
	if !ok || s.Request == nil {
		return ""
	}
	token, err := crypt.Encrypt(s.Request, policy)
	if err != nil {
		return ""
	}
	return token
}

// policy is what the field allows its uploads; there is none to seal without a size limit
// or types (or when a MIME type map names types the browser does not know).
func (f *FileUpload) policy(s *Scope) (uploadPolicy, bool) {
	var types []string
	if len(f.mimeTypeMap) == 0 {
		types = f.accepted()
	}
	if (f.maxSize == nil || *f.maxSize <= 0) && len(types) == 0 {
		return uploadPolicy{}, false
	}
	policy := uploadPolicy{Types: types, Owner: uploadOwner(s.User), Exp: s.Now().Add(uploadPolicyTTL).Unix()}
	if f.maxSize != nil && *f.maxSize > 0 {
		policy.Max = f.maxSize
	}
	return policy, true
}

// ToSchema is the upload in the schema contract.
func (f *FileUpload) ToSchema(c *SchemaContext) Map {
	s := c.Scope
	m := f.baseSchema("FileUpload", s)
	putBool(m, "multiple", f.multiple)
	putBool(m, "image", f.image)
	putBool(m, "avatar", f.avatar)
	if types := f.accepted(); types != nil {
		m["acceptedFileTypes"] = types
		putString(m, "acceptedFileTypesLabel", f.acceptedLabel(c.Scope))
	}
	putInt(m, "maxSize", f.maxSize)
	putInt(m, "minSize", f.minSize)
	if f.multiple {
		putInt(m, "maxFiles", f.maxFiles)
	} else {
		m["maxFiles"] = 1
	}
	putInt(m, "minFiles", f.minFiles)
	putBool(m, "downloadable", f.downloadable)
	putBool(m, "openable", f.openable)
	m["previewable"] = f.previewable
	putBool(m, "reorderable", f.reorderable)
	m["deletable"] = f.deletable
	putString(m, "panelLayout", f.panelLayout)
	if isAspectRatio(f.panelAspectRatio) {
		m["panelAspectRatio"] = f.panelAspectRatio
	}
	putInt(m, "imagePreviewHeight", f.imagePreviewHeight)
	putString(m, "imageCropAspectRatio", f.imageCropAspectRatio)
	putString(m, "imageResizeMode", f.imageResizeMode)
	putInt(m, "imageResizeTargetWidth", f.imageResizeWidth)
	putInt(m, "imageResizeTargetHeight", f.imageResizeHeight)
	putString(m, "uploadingMessage", f.uploadingMessage)
	putValue(m, "imageEditor", f.editor())
	if len(f.imageAspectRatios) > 0 {
		m["imageAspectRatio"] = f.imageAspectRatios
	}
	putMap(m, "imageDimensions", f.imageDimensions)
	m["pasteable"] = f.pasteable
	putInt(m, "maxParallelUploads", f.maxParallelUploads)
	putString(m, "uploadPolicy", f.policyToken(s))
	if !f.appendFiles {
		m["appendFiles"] = false
	}
	if len(f.mimeTypeMap) > 0 {
		m["mimeTypeMap"] = f.mimeTypeMap
	}
	positions := Map{}
	putString(positions, "removeButton", filePosition(f.removeButton, false))
	putString(positions, "progressIndicator", filePosition(f.progressIndicator, false))
	putString(positions, "uploadButton", filePosition(f.uploadButton, true))
	putMap(m, "positions", positions)
	files := []Map{}
	for _, path := range filePaths(s.Get(f.StatePath())) {
		files = append(files, f.fileSchema(path, s))
	}
	m["files"] = files
	return m
}

// DefaultState is the default paths, or none.
func (f *FileUpload) DefaultState(*Scope) any {
	return pathList(filePaths(f.baseDefault(nil)))
}

// Hydrate reads the stored path (or paths, or their JSON) as a list.
func (f *FileUpload) Hydrate(r *Record, _ *Scope) any {
	return pathList(filePaths(r.Get(f.StatePath())))
}

// pathList is paths as the state holds them: a list of any (as JSON decodes it).
func pathList(paths []string) []any {
	out := make([]any, len(paths))
	for i, path := range paths {
		out[i] = path
	}
	return out
}

// Dehydrate saves a list of paths, or one path (null when none) for a single file.
// Temporary uploads become stored paths when the form is saved.
func (f *FileUpload) Dehydrate(value any, s *Scope) (any, bool) {
	paths := []string{}
	for _, path := range filePaths(value) {
		if strings.HasPrefix(path, temporaryPrefix) {
			// An upload that is gone (or unreadable outside a request) is dropped.
			if s.Request == nil {
				continue
			}
			if _, ok := findTemporary(s.Request, path); !ok {
				continue
			}
		}
		paths = append(paths, path)
	}
	if f.multiple {
		return pathList(paths), f.keep(s)
	}
	if len(paths) == 0 {
		return nil, f.keep(s)
	}
	return paths[0], f.keep(s)
}

func (f *FileUpload) stored(s *Scope) []string {
	if s.Record == nil {
		return nil
	}
	return filePaths(s.Record.Get(f.StatePath()))
}

// Rules are the paths' shape and count, and each path must be one of the record's files or
// a temporary upload.
func (f *FileUpload) Rules(s *Scope) FieldRules {
	own := []Rule{NewRule("array", rule.Func(func(_ context.Context, field validation.Field) error {
		switch field.Value.(type) {
		case nil, string, []any, []string:
			return nil
		}
		return &validation.Failure{Rule: "array"}
	}))}
	if f.multiple {
		if f.minFiles != nil {
			own = append(own, NewRule("min:"+strconv.Itoa(*f.minFiles), rule.Min(*f.minFiles)))
		}
		if f.maxFiles != nil {
			own = append(own, NewRule("max:"+strconv.Itoa(*f.maxFiles), rule.Max(*f.maxFiles)))
		}
	} else {
		own = append(own, NewRule("max:1", rule.Func(func(_ context.Context, field validation.Field) error {
			if items, ok := field.Value.([]any); ok && len(items) > 1 {
				// The validator's `max.array` message, PHP's `validation.max.array`.
				return &validation.Failure{Rule: "max", Replace: map[string]string{"max": "1"}}
			}
			return nil
		})))
	}
	stored := f.stored(s)
	own = append(own, Rule{Check: rule.Func(func(_ context.Context, field validation.Field) error {
		for _, path := range filePaths(field.Value) {
			known := slices.Contains(stored, path)
			if strings.HasPrefix(path, temporaryPrefix) {
				known = temporaryName(path) != ""
			}
			if !known {
				return &validation.Failure{Rule: "file", Message: translatePhrase(s, uploadUnavailable)}
			}
			if strings.HasPrefix(path, temporaryPrefix) && s.Request != nil {
				// The upload endpoint applied the policy the browser sent (or none): check
				// the file against this field's own limits.
				upload, found := findTemporary(s.Request, path)
				if !found || upload.Owner != uploadOwner(s.User) {
					return &validation.Failure{Rule: "file", Message: translatePhrase(s, uploadUnavailable)}
				}
				if message := f.temporaryUploadError(upload); message != "" {
					return &validation.Failure{Rule: "file", Message: translatePhrase(s, message)}
				}
			}
		}
		return nil
	})})
	rules := f.baseRules(s, own...)
	for i := range filePaths(s.Get(f.StatePath())) {
		item := FieldRules{OmitPresence: true}
		item.Add(NewRule("string", rule.String))
		rules.Nest(strconv.Itoa(i), item)
	}
	return rules
}

// temporaryUploadError is why an uploaded file can't be used by this field, or "": its
// size against MaxSize and MinSize (kilobytes, rounded up), its detected type against
// Image and AcceptedFileTypes (PHP getTemporaryUploadError; image dimensions are not checked).
func (f *FileUpload) temporaryUploadError(upload temporaryUpload) string {
	size := int((upload.Size + 1023) / 1024)
	if f.maxSize != nil && size > *f.maxSize {
		return uploadTooLarge
	}
	if f.minSize != nil && size < *f.minSize {
		return uploadTooSmall
	}
	mime := strings.ToLower(upload.Mime)
	if f.image && !strings.HasPrefix(mime, "image/") {
		return uploadInvalidType
	}
	if types := f.accepted(); len(types) > 0 && !(uploadPolicy{Types: types}).accepts(mime, upload.Name) {
		return uploadInvalidType
	}
	return ""
}

// save gives the user's temporary uploads their paths on the field's disk and directory,
// and queues their moves, and the deletion of the record's files the form no longer lists,
// on files: nothing changes on a disk until the record is written and files committed.
func (f *FileUpload) save(ctx context.Context, value any, s *Scope, files *FileChanges) (any, bool, error) {
	if s.Request == nil {
		// Disks are the application's: outside a request nothing is moved.
		return value, true, nil
	}
	disk := f.targetDisk(ctx)
	temporary := storage.From(ctx)
	owner := uploadOwner(s.User)
	saved := []string{}
	for _, path := range filePaths(value) {
		name := temporaryName(path)
		if name == "" {
			saved = append(saved, path)
			continue
		}
		// Someone else's or expired uploads are dropped, as PHP drops missing ones.
		upload, ok := findTemporary(ctx, path)
		if !ok || upload.Owner != owner {
			continue
		}
		destination := name
		if f.directory != "" {
			destination = f.directory + "/" + name
		}
		files.move(temporary, name, disk, destination)
		saved = append(saved, destination)
	}
	for _, old := range f.stored(s) {
		if !slices.Contains(saved, old) {
			files.delete(disk, old)
		}
	}
	if f.multiple {
		return saved, true, nil
	}
	if len(saved) == 0 {
		return nil, true, nil
	}
	return saved[0], true, nil
}
