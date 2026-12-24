package build

import (
	"reflect"
	"testing"
)

func TestFlutterDevicesArgs(t *testing.T) {
	if got := FlutterDevicesArgs(); !reflect.DeepEqual(got, []string{"--no-version-check", "devices"}) {
		t.Errorf("FlutterDevicesArgs = %#v", got)
	}
	if got := FlutterDevicesMachineArgs(); !reflect.DeepEqual(got, []string{"--no-version-check", "devices", "--machine"}) {
		t.Errorf("FlutterDevicesMachineArgs = %#v", got)
	}
}

func TestParseFlutterDevicesJSON(t *testing.T) {
	output := `[
		{"name":"Windows (desktop)","id":"windows","isSupported":true,"targetPlatform":"windows-x64","emulator":false,"sdk":"Microsoft"},
		{"name":"Chrome","id":"chrome","isSupported":true,"targetPlatform":"web-javascript","emulator":false,"sdk":"Google"}
	]`
	devices := ParseFlutterDevices(output)
	if len(devices) != 2 {
		t.Fatalf("裝置數 = %d，期待 2：%#v", len(devices), devices)
	}
	if devices[0].ID != "windows" || devices[0].Name != "Windows (desktop)" ||
		devices[0].Platform != "windows-x64" {
		t.Errorf("第一台裝置解析錯誤：%+v", devices[0])
	}
	if devices[1].ID != "chrome" || devices[1].Platform != "web-javascript" {
		t.Errorf("第二台裝置解析錯誤：%+v", devices[1])
	}
}

func TestParseFlutterDevicesText(t *testing.T) {
	output := "2 connected devices:\n" +
		"windows • Windows (desktop) • windows-x64 • Microsoft Corporation\n" +
		"chrome  • Chrome (web)      • web-javascript • Google Chrome 137.0\n"
	devices := ParseFlutterDevices(output)
	if len(devices) != 2 {
		t.Fatalf("裝置數 = %d，期待 2：%#v", len(devices), devices)
	}
	if devices[0].ID != "windows" || devices[0].Name != "Windows (desktop)" ||
		devices[0].Platform != "windows-x64" || devices[0].Vendor != "Microsoft Corporation" {
		t.Errorf("第一台裝置解析錯誤：%+v", devices[0])
	}

	// 以「|」分隔的格式也支援。
	piped := ParseFlutterDevices("emulator-5554 | Pixel 7 | android-arm64 | Google\n")
	if len(piped) != 1 || piped[0].ID != "emulator-5554" || piped[0].Platform != "android-arm64" {
		t.Errorf("管線分隔解析錯誤：%#v", piped)
	}
}

func TestParseFlutterDevicesEmpty(t *testing.T) {
	for _, output := range []string{"", "No devices found.", "2 connected devices:\n"} {
		devices := ParseFlutterDevices(output)
		if len(devices) != 0 {
			t.Errorf("ParseFlutterDevices(%q) 應為空，得到 %#v", output, devices)
		}
	}
}

func TestParseFlutterDevicesJSONWithNoise(t *testing.T) {
	output := "Warning: something happened\n" +
		`[{"name":"Edge","id":"edge","targetPlatform":"web-javascript"}]` + "\n"
	devices := ParseFlutterDevices(output)
	if len(devices) != 1 || devices[0].ID != "edge" {
		t.Errorf("夾帶警告的 JSON 應可解析，得到 %#v", devices)
	}
}
