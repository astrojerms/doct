package revision

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"slices"
	"strings"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/markdown"
	"github.com/astrojerms/doct/internal/portable"
)

// Images and Originals have matching indexes in strict path order. Assets
// contains only the passive display snapshots, never the original files.
type media struct {
	Images    []Image
	Originals [][]byte
	Assets    asset.Set
}

// Only live, explicit grants can be checked against disk or used to capture
// a different source. Stored media never confers that authority.
type grants struct{ media }

func loadGrants(l *live, names []string) (grants, error) {
	if len(names) > portable.MaxImages {
		return grants{}, errors.New("too many image assets")
	}
	names = slices.Clone(names)
	slices.Sort(names)
	assets, originals, err := portable.SnapshotImages(l.root, l.Path, names)
	if err != nil {
		return grants{}, err
	}
	return grants{media{Images: imageEvidence(names, assets), Originals: originals, Assets: assets}}, nil
}

func imageEvidence(names []string, assets asset.Set) []Image {
	images := make([]Image, len(names))
	for i, name := range names {
		images[i] = Image{Path: name, SHA256: assets[name].SHA256()}
	}
	return images
}

// Reopen every explicit grant under the checked parent at publication, even
// one not used by either version. Identical bytes need no second decode.
func (g grants) check(l *live) error {
	for i, image := range g.Images {
		original := g.Originals[i]
		file, err := l.root.Read(image.Path, int64(len(original)))
		if err != nil || !bytes.Equal(file.Data, original) {
			return errors.New("image asset changed or unavailable; check grants and compare again")
		}
	}
	return nil
}

func (g grants) capture(source []byte) media {
	assets := markdown.ReferencedImages(source, g.Assets)
	m := media{Images: make([]Image, 0, len(assets)), Originals: make([][]byte, 0, len(assets)), Assets: assets}
	for i, image := range g.Images {
		if _, ok := assets[image.Path]; ok {
			m.Images = append(m.Images, image)
			m.Originals = append(m.Originals, g.Originals[i])
		}
	}
	return m
}

func imageNames(images []Image) ([]string, bool) {
	if len(images) > portable.MaxImages {
		return nil, false
	}
	names := make([]string, len(images))
	for i, img := range images {
		if i > 0 && names[i-1] >= img.Path || len(img.SHA256) != 2*sha256.Size || strings.Trim(img.SHA256, "0123456789abcdef") != "" {
			return nil, false
		}
		names[i] = img.Path
	}
	return names, true
}

func validImages(document string, images []Image) bool {
	names, ok := imageNames(images)
	return ok && portable.ValidCheckpointImageNames(document, names)
}

var errStoredImage = errors.New("invalid checkpoint image evidence")

func verifyMedia(document string, source []byte, images []Image, originals [][]byte) (media, error) {
	names, ok := imageNames(images)
	if !ok {
		return media{}, errStoredImage
	}
	assets, err := portable.DecodeImages(document, names, originals)
	if err != nil {
		return media{}, errStoredImage
	}
	for _, image := range images {
		if assets[image.Path].SHA256() != image.SHA256 {
			return media{}, errStoredImage
		}
	}
	if len(markdown.ReferencedImages(source, assets)) != len(images) {
		return media{}, errStoredImage
	}
	return media{Images: images, Originals: originals, Assets: assets}, nil
}
