package alfakit

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/storage"
	"go.laravel.com/str"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
)

// The upload endpoints (PHP: UploadController's store and destroy; chunked uploads are not
// ported):
//
//   - `POST _alfakit/uploads` (multipart `file`, `policy`): stores a temporary upload under
//     `alfakit-tmp/` on the default disk, with its metadata beside it, and answers
//     `{key, name, size, mime}`. The policy token (from the field's schema) sets the size
//     limit and the accepted types; without one the defaults apply (12 MB, any type).
//   - `DELETE _alfakit/uploads` `{key}`: deletes one of the user's temporary uploads.
//
// The form moves temporary uploads to the field's disk when it is saved (FileUpload.save).

// blockedUploadTypes are never stored, whatever a policy accepts: they run in a browser or
// on a server (PHP `alfakit.uploads.blocked_mime_types`).
var blockedUploadTypes = []string{"text/html", "image/svg+xml", "application/javascript", "text/javascript", "application/x-php", "application/xhtml+xml"}

// uploadRequest is the body of `POST _alfakit/uploads`.
type uploadRequest struct {
	File   *web.Upload `json:"file"`
	Policy string      `json:"policy"`
}

// Rules require the file.
func (f *uploadRequest) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.File, rule.Required))
}

// storeUpload is `POST _alfakit/uploads`.
func (p *Panel) storeUpload(r *web.Request) *web.Response {
	user := p.users.current(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}
	body, err := r.Validate[uploadRequest]()
	if err != nil {
		return web.Fail(err)
	}
	owner := uploadOwner(*user)
	now := date.Now(r)
	policy := openUploadPolicy(r, body.Policy, owner, now)
	file := body.File
	mime := file.ContentType()

	scope := p.Scope(p.visit(r))
	if slices.Contains(blockedUploadTypes, strings.ToLower(mime)) || !policy.accepts(mime, file.Name) {
		return web.Invalid("file", translatePhrase(scope, uploadInvalidType))
	}
	if policy.Max != nil && file.Size > int64(*policy.Max)*1024 {
		return web.Invalid("file", translatePhrase(scope, uploadTooLarge))
	}

	name := strings.ToUpper(str.ULID())
	if extension := uploadExtension(file); extension != "" {
		name += "." + extension
	}
	disk := storage.From(r)
	if _, err := file.StoreAs(r, disk, temporaryDirectory, name); err != nil {
		return web.Fail(err)
	}
	meta, err := json.Marshal(temporaryUpload{Name: file.Name, Size: file.Size, Mime: mime, Owner: owner, UploadedAt: now.UTC().Format("2006-01-02T15:04:05-07:00")})
	if err != nil {
		return web.Fail(err)
	}
	if err := disk.Put(r, temporaryDirectory+"/"+name+".json", meta); err != nil {
		return web.Fail(err)
	}
	return web.JSON(Map{"key": temporaryPrefix + name, "name": file.Name, "size": file.Size, "mime": mime})
}

// uploadExtension is the extension of the detected type, or of the client's name (lower
// case, letters and digits only).
func uploadExtension(file *web.Upload) string {
	extension := file.Extension()
	if extension == "" {
		if i := strings.LastIndexByte(file.Name, '.'); i >= 0 {
			extension = file.Name[i+1:]
		}
	}
	extension = strings.ToLower(extension)
	for _, c := range extension {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return ""
		}
	}
	if len(extension) > 10 {
		return ""
	}
	return extension
}

// destroyUpload is `DELETE _alfakit/uploads`: a malformed key is a 400, someone else's
// upload a 403, a missing one is already gone.
func (p *Panel) destroyUpload(r *web.Request) *web.Response {
	user := p.users.current(r)
	if user == nil {
		return web.Abort(http.StatusUnauthorized)
	}
	body, err := r.JSON[struct {
		Key string `json:"key"`
	}]()
	if err != nil {
		return web.Abort(http.StatusBadRequest)
	}
	name := temporaryName(body.Key)
	if name == "" {
		return web.Abort(http.StatusBadRequest)
	}
	if upload, found := findTemporary(r, body.Key); found {
		if upload.Owner != uploadOwner(*user) {
			return web.Abort(http.StatusForbidden)
		}
		disk := storage.From(r)
		if err := disk.Delete(r, temporaryDirectory+"/"+name); err != nil {
			return web.Fail(err)
		}
		if err := disk.Delete(r, temporaryDirectory+"/"+name+".json"); err != nil {
			return web.Fail(err)
		}
	}
	return web.JSON(Map{"ok": true})
}
