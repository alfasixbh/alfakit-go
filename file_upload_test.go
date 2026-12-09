package alfakit

import "testing"

// uploadCases are the FileUpload fixture cases.
var uploadCases = map[string]fieldCase{
	"FileUpload/bare": {build: single(NewFileUpload("attachment"))},
	"FileUpload/image_all_options": {build: single(NewFileUpload("images").Image().Multiple().MaxFiles(5).MinFiles(1).MaxSize(2048).MinSize(10).
		AcceptedFileTypes("image/png", "image/jpeg").Downloadable().Openable().Reorderable().Previewable(false).
		Deletable(false).Pasteable(false).AppendFiles(false).PanelLayout("grid").PanelAspectRatio("16:9").
		ImagePreviewHeight(200).ImageCropAspectRatio("1:1").ImageResizeMode("cover").
		ImageResizeTargetWidth(800).ImageResizeTargetHeight(600).UploadingMessage("Uploading...").
		ImageEditor().ImageEditorAspectRatios("16:9", "4:3", "").ImageDimensions(100, 4000, 0, 0).
		MaxParallelUploads(2).RemoveUploadedFileButtonPosition("right").UploadProgressIndicatorPosition("left").UploadButtonPosition("center").
		Disk("public").Directory("posts").Visibility("public"))},
	"FileUpload/avatar": {build: single(NewFileUpload("avatar_url").Avatar())},
	"FileUpload/mime_type_map": {build: single(NewFileUpload("doc").AcceptedFileTypes("application/x-custom").
		MimeTypeMap(map[string]string{"cst": "application/x-custom"}))},
	"FileUpload/image_editor_options": {build: single(NewFileUpload("photo").Image().ImageEditor().ImageEditorMode(2).
		ImageEditorEmptyFillColor("#000000").ImageEditorViewportWidth(1920).ImageEditorViewportHeight(1080).CircleCropper().
		ImageEditorAspectRatioOptions("1:1"))},
	"FileUpload/temporary_upload_key": {build: single(NewFileUpload("attachment"))},
	"FileUpload/positions": {build: single(NewFileUpload("attachment").LoadingIndicatorPosition("right").
		RemoveUploadedFileButtonPosition("left").UploadButtonPosition("center"))},
	"FileUpload/stored_file_without_information": {build: single(NewFileUpload("attachment").Disk("local").Directory("docs").
		Visibility("private").FetchFileInformation(false))},
	"FileUpload/image_aspect_ratio": {build: single(NewFileUpload("photo").Image().ImageAspectRatio("16:9", "4:3"))},
	"FileUpload/automatic_resize": {build: single(NewFileUpload("photo").Image().AutomaticallyResizeImagesToWidth(1024).
		AutomaticallyResizeImagesToHeight(768).AutomaticallyResizeImagesMode("contain").AutomaticallyCropImagesToAspectRatio("4:3"))},
}

// TestFileUploadNameMap checks that a stored file shows the name kept in StoreFileNamesIn
// (one name, or a map of path to name for a multiple upload).
func TestFileUploadNameMap(t *testing.T) {
	scope := NewScope("admin", PanelUser{Key: int64(1)}).WithState(map[string]any{
		"attachment": []any{"docs/report.pdf"}, "attachment_name": "Quarterly report.pdf",
		"images": []any{"a/1.png", "a/2.png"}, "image_names": map[string]any{"a/2.png": "Second.png"},
	})
	single := NewFileUpload("attachment").StoreFileNamesIn("attachment_name").FetchFileInformation(false).ToSchema(&SchemaContext{Scope: scope})
	assertJSON(t, "single", single["files"], []any{map[string]any{"path": "docs/report.pdf", "name": "Quarterly report.pdf"}})
	multiple := NewFileUpload("images").Multiple().StoreFileNamesIn("image_names").ToSchema(&SchemaContext{Scope: scope})
	assertJSON(t, "multiple", multiple["files"], []any{
		map[string]any{"path": "a/1.png", "name": "1.png"},
		map[string]any{"path": "a/2.png", "name": "Second.png"},
	})
}

// TestFileUploadRules checks that only the record's files and temporary keys are accepted.
func TestFileUploadRules(t *testing.T) {
	record := NewRecord(int64(1), map[string]any{"attachment": "docs/a.pdf"})
	form := NewForm(NewFileUpload("attachment"))
	for _, c := range []struct {
		value any
		valid bool
	}{
		{[]any{"docs/a.pdf"}, true},
		{[]any{"tmp:01HZZZZZZZZZZZZZZZZZZZZZZZ.pdf"}, true},
		{[]any{"docs/other.pdf"}, false},
		{[]any{"tmp:../../etc/passwd"}, false},
		{[]any{"docs/a.pdf", "tmp:01HZZZZZZZZZZZZZZZZZZZZZZZ.pdf"}, false},
	} {
		scope := NewScope("admin", PanelUser{Key: int64(1)}).WithOperation(OperationEdit).WithRecord(record)
		data := map[string]any{"attachment": c.value}
		_, invalid, err := form.Validate(t.Context(), data, scope)
		if err != nil {
			t.Fatal(err)
		}
		if (len(invalid) == 0) != c.valid {
			t.Errorf("%v: valid %v, errors %v", c.value, c.valid, invalid)
		}
	}
}

// TestLaravelRuleMessages: a single upload with two files and a disabled day get the
// validator's `max.array` and `in` messages (PHP's `validation.*` keys), not texts of
// AlfaKit's own.
func TestLaravelRuleMessages(t *testing.T) {
	scope := NewScope("admin", PanelUser{Key: int64(1)}).WithOperation(OperationCreate)
	for _, c := range []struct {
		form *Form
		data map[string]any
		path string
		want string
	}{
		{NewForm(NewFileUpload("attachment")), map[string]any{"attachment": []any{"tmp:01HZZZZZZZZZZZZZZZZZZZZZZZ.pdf", "tmp:01HYYYYYYYYYYYYYYYYYYYYYYY.pdf"}},
			"attachment", "The attachment field must not have more than 1 items."},
		{NewForm(NewDatePicker("starts_on").DisabledDates("2026-01-05")), map[string]any{"starts_on": "2026-01-05"},
			"starts_on", "The selected starts on is invalid."},
	} {
		_, invalid, err := c.form.Validate(t.Context(), c.data, scope)
		if err != nil {
			t.Fatal(err)
		}
		if got := FirstMessages(invalid)[c.path]; got != c.want {
			t.Errorf("%s: %q, want %q", c.path, got, c.want)
		}
	}
}
