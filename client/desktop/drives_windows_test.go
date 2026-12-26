package desktop

import "testing"

func TestDrivesLeavesOutTheSystemDrive(t *testing.T) {
	drives, err := Drives()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range drives {
		if d.Path == `C:\` {
			t.Fatalf("got %v", drives)
		}
	}
}
