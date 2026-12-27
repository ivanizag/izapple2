package izapple2

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"embed"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/ivanizag/izapple2/storage"
)

const (
	internalPrefix = "<internal>/"
	embedPrefix    = "resources/"
	httpPrefix     = "http://"
	httpsPrefix    = "https://"

	// maxResourceSize is well over the 32 MB of the biggest ProDOS disk
	maxResourceSize = 256 * 1024 * 1024
)

// httpClient gives up with the servers that do not answer
var httpClient = &http.Client{
	Timeout: 3 * time.Minute, // For the whole download
	Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		ForceAttemptHTTP2:     true,
	},
}

// readResource reads everything, up to the maximum size
func readResource(r io.Reader) ([]uint8, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxResourceSize+1))
	if err == nil && len(data) > maxResourceSize {
		return nil, errors.New("the file is too big")
	}
	return data, err
}

// isWritableFile returns whether the content of a file can be changed
func isWritableFile(filename string) bool {
	file, err := os.OpenFile(filename, os.O_RDWR, 0)
	if err != nil {
		return false
	}
	file.Close()
	return true
}

//go:embed resources
var internalFiles embed.FS

func isInternalResource(filename string) bool {
	return strings.HasPrefix(filename, internalPrefix)
}

func isHTTPResource(filename string) bool {
	return strings.HasPrefix(filename, httpPrefix) ||
		strings.HasPrefix(filename, httpsPrefix)
}

func normalizeFilename(filename string) string {
	// Remove quotes if surrounded by them
	if len(filename) >= 2 && strings.HasPrefix(filename, "\"") && strings.HasSuffix(filename, "\"") {
		filename = filename[1 : len(filename)-1]
	}

	// Expand the tilde if prefixed by it
	if strings.HasPrefix(filename, "~") {
		home, err := os.UserHomeDir()
		if err == nil {
			filename = home + filename[1:]
		}

	}
	return filename
}

// LoadResource loads in memory a file from the filesystem, http or embedded. It
// returns the content, uncompressed, and whether the file can be written.
func LoadResource(filename string) ([]uint8, bool, error) {
	r, err := loadResource(filename)
	if err != nil {
		return nil, false, err
	}
	return r.data, r.writeable, nil
}

// resource is the content of a file
type resource struct {
	data      []uint8
	writeable bool

	// name is the one of the content: the file inside of a compressed one, or
	// the one an URL is about. Its extension tells the order of the sectors.
	name string
}

func loadResource(filename string) (*resource, error) {
	filename = normalizeFilename(filename)
	name := filename

	var writeable bool
	var file io.Reader
	if isInternalResource(filename) {
		// load from embedded resource
		resource := embedPrefix + strings.TrimPrefix(filename, internalPrefix)
		resourceFile, err := internalFiles.Open(resource)
		if err != nil {
			return nil, err
		}
		defer resourceFile.Close()
		file = resourceFile
		writeable = false

	} else if isHTTPResource(filename) {
		response, err := httpClient.Get(filename)
		if err != nil {
			return nil, err
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("the server of %s answers %s", filename, response.Status)
		}
		file = response.Body
		if location, err := url.Parse(filename); err == nil && path.Ext(location.Path) != "" {
			name = location.Path // Without the parameters
		} else if redirected := response.Request.URL.Path; path.Ext(redirected) != "" {
			name = redirected
		}
		writeable = false

	} else {
		diskFile, err := os.Open(filename)
		if err != nil {
			return nil, err
		}
		defer diskFile.Close()
		file = diskFile
		writeable = isWritableFile(filename)
	}

	data, err := readResource(file)
	if err != nil {
		return nil, err
	}

	contentType := http.DetectContentType(data)
	if contentType == "application/x-gzip" {
		writeable = false
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		data, err = readResource(gz)
		if err != nil {
			return nil, err
		}
		if extension := filepath.Ext(name); strings.EqualFold(extension, ".gz") {
			name = strings.TrimSuffix(name, extension)
		}
		if filepath.Ext(name) == "" && gz.Name != "" {
			name = gz.Name
		}

	} else if contentType == "application/zip" {
		writeable = false
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, err
		}
		data, name, err = pickFromZip(z)
		if err != nil {
			return nil, err
		}
	}

	return &resource{data, writeable, name}, nil
}

/*
pickFromZip returns the disk image of a zip file, and its name.

A diskette is taken as soon as it is recognised by its contents, which is what
tells a disk image from the readme or the box scan that often travels with it.
Nothing recognises a hard disk by its contents, they are plain blocks, so with
no diskette inside the biggest file is taken: on the zips of a hard disk image
that is the image.
*/
func pickFromZip(z *zip.Reader) ([]uint8, string, error) {
	var biggest []uint8
	var biggestName string
	for _, zf := range z.File {
		if zf.FileInfo().IsDir() {
			continue
		}

		f, err := zf.Open()
		if err != nil {
			return nil, "", err
		}
		content, err := readResource(f)
		f.Close()
		if err != nil {
			return nil, "", err
		}

		if storage.IsDiskette(content) {
			return content, zf.Name, nil
		}
		if len(content) > len(biggest) {
			biggest = content
			biggestName = zf.Name
		}
	}

	if biggest == nil {
		return nil, "", errors.New("the zip file is empty")
	}
	return biggest, biggestName, nil
}

/*
overlayFilename returns where to keep the changes a disk gets, or an empty
string when they go back to the image.

With a save directory, the changes the software writes go to an overlay file
there instead of to the image, which is then never modified. It also makes
writable the disks that could not be written at all, the ones loaded from a
compressed file, an URL or the embedded resources. The directory is created if
it does not exist, as finding out when the software writes would be too late.
*/
func overlayFilename(filename string, saveDirectory string) (string, error) {
	if saveDirectory == "" {
		return "", nil
	}
	saveDirectory = normalizeFilename(saveDirectory)
	if err := os.MkdirAll(saveDirectory, 0o755); err != nil {
		return "", fmt.Errorf("the save directory can't be used: %w", err)
	}
	return filepath.Join(saveDirectory, filepath.Base(filename)+".ovl"), nil
}

// LoadDiskette returns a Diskette by detecting the format. An empty
// saveDirectory writes the changes back to the image.
func LoadDiskette(filename string, saveDirectory string) (storage.Diskette, error) {
	r, err := loadResource(filename)
	if err != nil {
		return nil, err
	}

	return makeDiskette(r, filename, saveDirectory)
}

func makeDiskette(r *resource, filename string, saveDirectory string) (storage.Diskette, error) {
	overlay, err := overlayFilename(filename, saveDirectory)
	if err != nil {
		return nil, err
	}
	return storage.MakeDiskette(r.data, r.name, r.writeable, overlay)
}

// LoadDisketteFromBytes returns a Diskette from byte array (useful for WASM/browser file loading)
func LoadDisketteFromBytes(data []byte, filename string, writeable bool) (storage.Diskette, error) {
	return storage.MakeDiskette(data, filename, writeable, "")
}

// isCompressed returns whether a file is a zip or a gzip
func isCompressed(file *os.File) bool {
	header := make([]uint8, 4)
	n, _ := file.ReadAt(header, 0)
	header = header[:n]
	return bytes.HasPrefix(header, []uint8{0x1f, 0x8b, 0x08}) || bytes.Equal(header, []uint8("PK\x03\x04"))
}

// LoadBlockDisk returns a BlockDisk. An empty saveDirectory writes the changes
// back to the image.
func LoadBlockDisk(filename string, saveDirectory string) (storage.BlockDisk, error) {
	filename = normalizeFilename(filename)
	overlay, err := overlayFilename(filename, saveDirectory)
	if err != nil {
		return nil, err
	}

	// Try to open as a file
	readOnly := false
	file, err := os.OpenFile(filename, os.O_RDWR, 0)
	if os.IsPermission(err) {
		// Retry in read-only mode
		readOnly = true
		file, _ = os.OpenFile(filename, os.O_RDONLY, 0)
	}

	if file != nil && isCompressed(file) {
		// It has to be loaded in memory
		file.Close()
		file = nil
	}

	var blockDisk storage.BlockDisk
	if file != nil {
		blockDisk, err = storage.NewBlockDiskFile(file, readOnly)
	} else {
		// Load as a resource
		var data []uint8
		data, _, err = LoadResource(filename)
		if err != nil {
			return nil, err
		}
		blockDisk, err = storage.NewBlockDiskMemory(data)
	}
	if err == nil {
		// With a save directory, the changes go to an overlay and the image is
		// left as it is, even the ones opened read only
		blockDisk, err = storage.NewBlockDiskOverlay(blockDisk, overlay)
	}
	if err != nil {
		if file != nil {
			file.Close()
		}
		return nil, err
	}
	return blockDisk, nil
}
