package desktop

import (
	"log/slog"

	"golang.org/x/sys/windows"
)

// Drives returns the USB drives that are plugged in and can be read.
func Drives() ([]Drive, error) {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil, err
	}
	drives := []Drive{}
	for i := range 26 {
		if mask&(1<<i) == 0 {
			continue
		}
		path := string(rune('A'+i)) + `:\`
		root, err := windows.UTF16PtrFromString(path)
		if err != nil {
			return nil, err
		}
		if windows.GetDriveType(root) != windows.DRIVE_REMOVABLE {
			continue
		}
		d := Drive{Path: path}
		var label [windows.MAX_PATH + 1]uint16
		if err := windows.GetVolumeInformation(root, &label[0], uint32(len(label)), nil, nil, nil, nil, 0); err != nil {
			// A card reader without a card, or a drive that is not formatted.
			slog.Debug("skipping a drive", "path", path, "error", err)
			continue
		}
		d.Name = windows.UTF16ToString(label[:])
		if err := windows.GetDiskFreeSpaceEx(root, &d.Free, nil, nil); err != nil {
			continue // unplugged just now
		}
		drives = append(drives, d)
	}
	return drives, nil
}
