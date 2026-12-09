package alfakit

import "strings"

// ImageColumn shows images: a path on the public disk or a URL, or a list of them. PHP:
// Tables\Columns\ImageColumn.
type ImageColumn struct {
	columnBase[*ImageColumn]

	diskURL                  string
	circular                 bool
	square                   bool
	size                     any
	height                   any
	imageWidth               any
	stacked                  bool
	limit                    int
	limitedRemainingText     bool
	limitedRemainingTextSize string
	wrap                     bool
	ring                     int
	overlap                  int
	defaultImageURL          string
	alt                      func(c *Cell) string
	extraImgAttributes       Map
}

// NewImageColumn returns an image column for an attribute.
func NewImageColumn(name string) *ImageColumn {
	c := &ImageColumn{diskURL: "/storage"}
	c.columnBase = newColumnBase(c, name)
	return c
}

// ColumnType is "ImageColumn".
func (c *ImageColumn) ColumnType() string { return "ImageColumn" }

// DiskURL is the URL relative paths are served under (the public disk's, `/storage`).
func (c *ImageColumn) DiskURL(url string) *ImageColumn {
	c.diskURL = strings.TrimRight(url, "/")
	return c
}

// Circular shows round images.
func (c *ImageColumn) Circular() *ImageColumn { c.circular = true; return c }

// Square shows square images.
func (c *ImageColumn) Square() *ImageColumn { c.square = true; return c }

// Size is pixels (40) or a CSS length ("2rem").
func (c *ImageColumn) Size(size any) *ImageColumn { c.size = size; return c }

// ImageHeight is the images' height.
func (c *ImageColumn) ImageHeight(height any) *ImageColumn { c.height = height; return c }

// ImageWidth is the images' width.
func (c *ImageColumn) ImageWidth(width any) *ImageColumn { c.imageWidth = width; return c }

// Stacked overlaps the images.
func (c *ImageColumn) Stacked() *ImageColumn { c.stacked = true; return c }

// Limit shows at most this many images.
func (c *ImageColumn) Limit(limit int) *ImageColumn { c.limit = limit; return c }

// LimitedRemainingText shows "+N" after the limited images, in a text size ("" for the
// default).
func (c *ImageColumn) LimitedRemainingText(size string) *ImageColumn {
	c.limitedRemainingText, c.limitedRemainingTextSize = true, size
	return c
}

// Ring is the width of the ring around stacked images.
func (c *ImageColumn) Ring(width int) *ImageColumn { c.ring = width; return c }

// Overlap is how much stacked images overlap.
func (c *ImageColumn) Overlap(overlap int) *ImageColumn { c.overlap = overlap; return c }

// Wrap wraps the images.
func (c *ImageColumn) Wrap() *ImageColumn { c.wrap = true; return c }

// DefaultImageURL is shown when the record has no image.
func (c *ImageColumn) DefaultImageURL(url string) *ImageColumn { c.defaultImageURL = url; return c }

// AltUsing is the images' alt text per record.
func (c *ImageColumn) AltUsing(alt func(c *Cell) string) *ImageColumn { c.alt = alt; return c }

// ExtraImgAttributes are attributes of every image.
func (c *ImageColumn) ExtraImgAttributes(attributes Map) *ImageColumn {
	if c.extraImgAttributes == nil {
		c.extraImgAttributes = Map{}
	}
	for key, value := range attributes {
		c.extraImgAttributes[key] = value
	}
	return c
}

func (c *ImageColumn) urlOf(path string) string {
	for _, prefix := range []string{"http://", "https://", "/", "data:image/"} {
		if strings.HasPrefix(path, prefix) {
			return path
		}
	}
	return c.diskURL + "/" + strings.TrimLeft(path, "/")
}

func (c *ImageColumn) schemaProps(*columnContext) Map {
	m := Map{}
	putBool(m, "circular", c.circular)
	putBool(m, "square", c.square)
	m["size"] = 40
	putValue(m, "size", c.size)
	putValue(m, "height", c.height)
	putValue(m, "imageWidth", c.imageWidth)
	putBool(m, "stacked", c.stacked)
	if c.limit > 0 {
		m["limit"] = c.limit
	}
	putBool(m, "limitedRemainingText", c.limitedRemainingText)
	putString(m, "limitedRemainingTextSize", c.limitedRemainingTextSize)
	putBool(m, "wrap", c.wrap)
	if c.ring > 0 {
		m["ring"] = c.ring
	}
	if c.overlap > 0 {
		m["overlap"] = c.overlap
	}
	return m
}

func (c *ImageColumn) format(cell *Cell) any {
	urls := []any{}
	for _, path := range listItems(cell.State) {
		if text, ok := path.(string); ok && strings.TrimSpace(text) != "" {
			urls = append(urls, c.urlOf(strings.TrimSpace(text)))
		}
	}
	if len(urls) == 0 && c.defaultImageURL != "" {
		urls = append(urls, c.defaultImageURL)
	}
	return urls
}

func (c *ImageColumn) cellProps(cell *Cell, _ *columnContext) Map {
	m := Map{}
	if c.alt != nil {
		putString(m, "alt", c.alt(cell))
	}
	if len(c.extraImgAttributes) > 0 {
		m["extraImgAttributes"] = c.extraImgAttributes
	}
	return m
}
