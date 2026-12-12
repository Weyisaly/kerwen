package utils

import (
	"mime/multipart"
	"reflect"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// BindAny binds the request body based on Content-Type:
// Supports both 'application/json' and 'multipart/form-data' or 'application/x-www-form-urlencoded'.
func BindAny(c *gin.Context, obj any) error {
	contentType := c.ContentType()
	if strings.Contains(contentType, "application/json") {
		return c.ShouldBindJSON(obj)
	}
	before := snapshotRelations(obj)
	if err := c.ShouldBind(obj); err != nil {
		return err
	}
	restoreRelations(obj, before)
	return nil
}

// Gin's form binder fills nested *Struct fields from un-prefixed keys, so a
// business "name" / "country_id" also populates City / State, which GORM then
// inserts as new rows. Form bodies cannot carry nested objects, so relation
// pointers (pointer-to-struct fields without a form tag) are reset to their
// pre-binding values.
func relationFields(obj any) []reflect.Value {
	v := reflect.ValueOf(obj)
	if v.Kind() != reflect.Pointer || v.Elem().Kind() != reflect.Struct {
		return nil
	}
	v = v.Elem()
	t := v.Type()
	var out []reflect.Value
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() || f.Type.Kind() != reflect.Pointer || f.Type.Elem().Kind() != reflect.Struct {
			continue
		}
		if f.Type.Elem() == reflect.TypeOf(time.Time{}) || f.Tag.Get("form") != "" {
			continue
		}
		out = append(out, v.Field(i))
	}
	return out
}

// relationSnapshot keeps the pointer and a shallow copy of its target, because
// the binder writes into an already-loaded relation in place.
type relationSnapshot struct {
	ptr  reflect.Value
	elem reflect.Value
}

func snapshotRelations(obj any) []relationSnapshot {
	fields := relationFields(obj)
	saved := make([]relationSnapshot, len(fields))
	for i, f := range fields {
		saved[i].ptr = reflect.New(f.Type()).Elem()
		saved[i].ptr.Set(f)
		if !f.IsNil() {
			saved[i].elem = reflect.New(f.Type().Elem()).Elem()
			saved[i].elem.Set(f.Elem())
		}
	}
	return saved
}

func restoreRelations(obj any, saved []relationSnapshot) {
	for i, f := range relationFields(obj) {
		if i >= len(saved) {
			break
		}
		f.Set(saved[i].ptr)
		if saved[i].elem.IsValid() {
			f.Elem().Set(saved[i].elem)
		}
	}
}

// UploadSingleImageFromForm checks if a file with the given form key is present.
// If present, it converts it to WebP format and returns the saved file URL.
// If not present, it returns an empty string without error.
func UploadSingleImageFromForm(c *gin.Context, formKey, subDir string) (string, error) {
	file, err := c.FormFile(formKey)
	if err != nil {
		return "", nil // No file uploaded for this key
	}
	return SaveImage(c, file, subDir)
}

// UploadMultipleImagesFromForm checks if files with the given form key are present.
// Converts each image to WebP format and returns a slice of file URLs.
func UploadMultipleImagesFromForm(c *gin.Context, formKey, subDir string) ([]string, error) {
	form, err := c.MultipartForm()
	if err != nil || form == nil || form.File == nil {
		return nil, nil
	}
	files := form.File[formKey]
	if len(files) == 0 {
		return nil, nil
	}
	return SaveImages(c, files, subDir)
}

// UploadVideoFromForm checks if a video file with the given form key is present.
// If present, converts it to HLS (.m3u8 adaptive stream) and extracts a .webp poster thumbnail.
func UploadVideoFromForm(c *gin.Context, formKey, subDir string) (*VideoConversionResult, error) {
	file, err := c.FormFile(formKey)
	if err != nil {
		return nil, nil // No video file uploaded for this key
	}
	return SaveVideo(c, file, subDir)
}

// DeleteFileSafely deletes any local uploaded file or directory.
func DeleteFileSafely(fileURL string) {
	if fileURL == "" {
		return
	}
	_ = DeleteImage(fileURL)
}

// MultiFileHeaderFromForm returns all file headers for a form key if present.
func MultiFileHeaderFromForm(c *gin.Context, formKey string) []*multipart.FileHeader {
	form, err := c.MultipartForm()
	if err != nil || form == nil || form.File == nil {
		return nil
	}
	return form.File[formKey]
}
