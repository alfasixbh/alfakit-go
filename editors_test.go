package alfakit

import "testing"

// editorCases are the RichEditor and MarkdownEditor fixture cases.
var editorCases = map[string]fieldCase{
	"RichEditor/bare": {build: single(NewRichEditor("content"))},
	"RichEditor/all_options": {build: single(NewRichEditor("content").ToolbarButtons([]string{"bold", "italic"}, []string{"h2", "h3"}, []string{"textColor", "link", "grid"}).
		DisableToolbarButtons("italic").FileAttachmentsDisk("public").FileAttachmentsDirectory("attachments").
		FileAttachmentsAcceptedFileTypes("image/png").FileAttachmentsMaxSize(1024).TextColors(TextColor{"brand", "#ff6600"}).
		CustomTextColors().LinkProtocols("https", "mailto").MinHeight(200).MaxHeight(600).StickyToolbar().
		FloatingToolbar("paragraph", "bold", "italic").ResizableImages())},
	"RichEditor/toolbar_button_groups": {build: single(NewRichEditor("content").
		ToolbarButtons([]any{"bold", NewToolbarButtonGroup("Format", "h1", "h2", "strike").Icon("heading").TextualButtons()}, []any{"link"}).
		FloatingToolbar("paragraph", "bold", NewToolbarButtonGroup("Script", "subscript", "superscript")))},
	"RichEditor/disable_all_toolbar_buttons": {build: single(NewRichEditor("content").DisableAllToolbarButtons())},
	"RichEditor/merge_tags": {build: single(NewRichEditor("content").MergeTags("name", "email").
		MergeTagLabels(map[string]string{"name": "Full name"}).ActivePanel("mergeTags"))},
	"RichEditor/editor_layout": {build: single(NewRichEditor("content").CustomBlocksGrid().MinimalCustomBlockControls().
		SearchableCustomBlocks().StickyPanels().StickyOffset("4rem"))},
	"RichEditor/translatable": {build: single(NewRichEditor("content").Translatable("en", "ar"))},
	"RichEditor/with_record":  {build: single(NewRichEditor("content"))},

	"MarkdownEditor/bare":             {build: single(NewMarkdownEditor("content"))},
	"MarkdownEditor/with_record_html": {build: single(NewMarkdownEditor("content"))},
	"MarkdownEditor/disabled_buttons_colors_merge_tags": {build: single(NewMarkdownEditor("content").ToolbarButtons("bold", "italic", "textColor").
		DisableToolbarButtons("italic").TextColors(TextColor{"brand", "#ff6600"}).MergeTags("name").
		MergeTagLabels(map[string]string{"name": "Full name"}))},
	"MarkdownEditor/toolbar": {build: single(NewMarkdownEditor("content").ToolbarButtons("bold", "link", "codeBlock", "textColor").
		MinHeight(150).MaxHeight(500).LinkProtocols("https"))},
	"MarkdownEditor/translatable_with_state": {build: single(NewMarkdownEditor("content").Translatable("en", "fr"))},
}

// TestSanitizeHTML checks what the sanitiser keeps and removes (unknown elements are dropped
// with their content, as Symfony's HtmlSanitizer does), and that Markdown escapes raw HTML
// (the expected outputs are PHP's, checked with `php -r`).
func TestSanitizeHTML(t *testing.T) {
	for in, want := range map[string]string{
		`<p onclick="x()">Hi <script>alert(1)</script><b>there</b></p>`:       `<p>Hi <b>there</b></p>`,
		`<a href="javascript:alert(1)">x</a>`:                                 `<a rel="noopener noreferrer nofollow">x</a>`,
		`<a href="https://example.com" rel="me">x</a>`:                        `<a href="https://example.com" rel="noopener noreferrer nofollow">x</a>`,
		`<span style="color: #f00; position: fixed">red</span>`:               `<span style="color: #f00">red</span>`,
		`<img src="data:text/html;base64,xx"><img src="/a.png" width="20px">`: `<img /><img src="/a.png" width="20" />`,
		`<custom>dropped text</custom><p class="alfakit-x evil">a</p>`:        `<p class="alfakit-x">a</p>`,
		"<a href=\"&#1;javascript:alert(1)\">x</a>":                           `<a rel="noopener noreferrer nofollow">x</a>`,
		"<a href=\"\x1fjavascript:alert(1)\">x</a>":                           `<a rel="noopener noreferrer nofollow">x</a>`,
		"<a href=\"java\tscript:alert(1)\">x</a>":                             `<a rel="noopener noreferrer nofollow">x</a>`,
		`<a href="/docs?a=1">x</a>`:                                           `<a href="/docs?a&#61;1" rel="noopener noreferrer nofollow">x</a>`,
		`plain & simple`:                                                      `plain &amp; simple`,
		`plain text`:                                                          `plain text`,
	} {
		if got := SanitizeHTML(in); got != want {
			t.Errorf("SanitizeHTML(%q)\n got %q\nwant %q", in, got, want)
		}
	}
	// linkProtocols() drops the href of other schemes (PHP RichEditor::dropDisallowedLinks()).
	if got := sanitizeHTMLLinks(`<a href="mailto:a@b.c">m</a><a href="https://x.y">h</a>`, []string{"https"}); got != `<a rel="noopener noreferrer nofollow">m</a><a href="https://x.y" rel="noopener noreferrer nofollow">h</a>` {
		t.Errorf("sanitizeHTMLLinks: %q", got)
	}
	if got := MarkdownToHTML("<script>x</script>\n\n**b** ~~s~~ <i>hi</i>"); got != "&lt;script&gt;x&lt;/script&gt;\n<p><strong>b</strong> <del>s</del> &lt;i&gt;hi&lt;/i&gt;</p>\n" {
		t.Errorf("MarkdownToHTML: %q", got)
	}
}

// modalTableSelectCases are the ModalTableSelect fixture cases.
var modalTableSelectCases = map[string]fieldCase{
	"ModalTableSelect/bare_relationship": {build: single(NewModalTableSelect("author_id").Relationship("author", "name"))},
	"ModalTableSelect/multiple_all_options": {build: single(NewModalTableSelect("post_ids").Multiple().MinItems(1).MaxItems(2).
		RecordTitleAttribute("title").ModalHeading("Pick posts").SelectActionLabel("Choose posts"))},
	"ModalTableSelect/multiple_with_selection": {build: single(NewModalTableSelect("post_ids").Multiple().RecordTitleAttribute("title").
		OptionLabelsUsing(func(values []any, _ *Scope) map[string]string {
			labels := map[string]string{}
			for _, value := range values {
				labels[keyString(value)] = "Post #" + keyString(value)
			}
			return labels
		}))},
	"ModalTableSelect/custom_select_action": {build: single(NewModalTableSelect("author_id").Relationship("author", "name").
		SelectActionLabel("Browse").SelectActionIcon("heroicon-o-magnifying-glass"))},
}

// TestFormTextsAreTranslated checks that the fields' default texts follow the scope's language.
func TestFormTextsAreTranslated(t *testing.T) {
	fr := NewTranslator("fr")
	s := NewScope("admin", PanelUser{}).WithTranslator(fr)
	schemas := Schemas([]Component{
		NewKeyValue("meta"),
		NewRadio("active").Boolean(),
		NewRepeater("items"),
		NewModalTableSelect("author_id").Label("Author"),
		NewFileUpload("cover").Image(),
		NewRichEditor("body").ToolbarButtons([]string{"textColor"}),
	}, s, "")
	keyValue, radio, repeater, modal, upload, editor := schemas[0], schemas[1], schemas[2], schemas[3], schemas[4], schemas[5]
	if keyValue["keyLabel"] != fr.T("forms.key_value.key") || keyValue["addActionLabel"] != fr.T("forms.key_value.add") {
		t.Errorf("key-value labels %v, %v", keyValue["keyLabel"], keyValue["addActionLabel"])
	}
	if options := radio["options"].([]Map); options[0]["label"] != fr.T("forms.select.boolean.true") {
		t.Errorf("boolean options %v", options)
	}
	if repeater["addActionLabel"] != fr.T("forms.repeater.add", "label", "items") {
		t.Errorf("repeater add label %v", repeater["addActionLabel"])
	}
	if modal["selectActionLabel"] != fr.T("forms.modal_table_select.select") || modal["modalHeading"] != fr.T("forms.modal_table_select.heading", "label", "author") {
		t.Errorf("modal table select %v, %v", modal["selectActionLabel"], modal["modalHeading"])
	}
	if upload["acceptedFileTypesLabel"] != fr.T("forms.file_upload.types.images") {
		t.Errorf("upload types %v", upload["acceptedFileTypesLabel"])
	}
	if colors := editor["textColors"].([]Map); colors[0]["label"] != fr.T("forms.rich_editor.text_colors.red") {
		t.Errorf("text colours %v", colors[0])
	}
	if fr.T("forms.key_value.key") == "Key" {
		t.Error("the French pack is missing")
	}
	// Outside a scope, English.
	if label := translatePhrase(nil, textYes); label != "Yes" {
		t.Errorf("English boolean label %q", label)
	}
}
