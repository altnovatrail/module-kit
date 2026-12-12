package modulepackage

import (
	"io/fs"
	"strings"

	"github.com/altnovatrail/module-kit/internal/canonical"
)

// The files of a module that go into its device part, the folder that stays out of its package,
// and the members of the listing of the device part.
const (
	licenseFile   = "LICENSE"
	noticeFile    = "NOTICE"
	mediaFolder   = "media/"
	evalFolder    = "eval"
	licenseMember = "license"
	noticeMember  = "notice"
	mediaMember   = "media"
	widgetsFolder = "widgets/"
	widgetsMember = "widgets"
)

// The members of the files of a widget kind in the listing, by the ends of their names after the
// kind's, longest first, so that <kind>.bundle.json is not read as a kind's bundle.
var widgetMembers = []struct{ end, member string }{
	{".bundle.json", "bundle_file"}, {".handles.json", "handles"}, {".html", "bundle"},
}

// deviceListing gives the listing of the device part of a module: LICENSE, NOTICE when the module
// has one, each file of media/ by its path from media/, when it has any, and the bundle, the bundle's
// file and the handles file of each widget kind in widgets/, by the kind's name, when it stands on
// any, each by its digest and size; and the files of the device part, by their paths in the folder of
// a package as files. The check of the module held widgets/ to whole kinds.
func deviceListing(fsys fs.FS, files []string) (map[string]any, map[string][]byte, error) {
	listing := map[string]any{}
	device := map[string][]byte{}
	media := map[string]any{}
	widgets := map[string]any{}
	for _, file := range files {
		inMedia, isMedia := strings.CutPrefix(file, mediaFolder)
		inWidgets, isWidget := strings.CutPrefix(file, widgetsFolder)
		if file != licenseFile && file != noticeFile && !isMedia && !isWidget {
			continue
		}
		data, err := fs.ReadFile(fsys, file)
		if err != nil {
			return nil, nil, err
		}
		device[DeviceFolder+file] = data
		d := descriptorValue(canonical.Descriptor(data))
		switch {
		case isMedia:
			media[inMedia] = d
		case isWidget:
			kind, member := widgetMember(inWidgets)
			files, _ := widgets[kind].(map[string]any)
			if files == nil {
				files = map[string]any{}
				widgets[kind] = files
			}
			files[member] = d
		case file == licenseFile:
			listing[licenseMember] = d
		default:
			listing[noticeMember] = d
		}
	}
	if len(media) > 0 {
		listing[mediaMember] = media
	}
	if len(widgets) > 0 {
		listing[widgetsMember] = widgets
	}
	return listing, device, nil
}

// widgetMember gives the kind of a file of widgets/, by its name there, and its member in the
// kind's files of the listing.
func widgetMember(name string) (kind, member string) {
	for _, m := range widgetMembers {
		if kind, ok := strings.CutSuffix(name, m.end); ok {
			return kind, m.member
		}
	}
	panic("modulepackage: " + widgetsFolder + name + " is no file of a widget kind, which the check refuses")
}
