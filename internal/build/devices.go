package build

import (
	"encoding/json"
	"strings"
)

// Device 是 `flutter devices` 的解析結果。
//
// 解析失敗時介面應退回「手動輸入裝置字串 + 顯示原始輸出」；Raw 保留原始行
// 供「顯示原始輸出」使用。
type Device struct {
	ID       string
	Name     string
	Platform string
	Vendor   string
	Raw      string
}

// FlutterDevicesArgs 回傳列出 Flutter 裝置的 argv（不含可執行檔本身）。
//
// 使用人類可讀輸出（`flutter devices`），由 ParseFlutterDevices 解析其
// 「•」分隔欄位；需要穩定的機器格式時改用 FlutterDevicesMachineArgs。
func FlutterDevicesArgs() []string {
	return []string{"--no-version-check", "devices"}
}

// FlutterDevicesMachineArgs 回傳以 JSON 列出裝置的 argv。
//
// `flutter devices --machine` 輸出 JSON 陣列（含 id/name/targetPlatform），
// 比人類可讀格式穩定；ParseFlutterDevices 會優先嘗試解析此格式。
func FlutterDevicesMachineArgs() []string {
	return []string{"--no-version-check", "devices", "--machine"}
}

// flutterDeviceJSON 對應 `flutter devices --machine` 的單筆裝置資料。
type flutterDeviceJSON struct {
	Name           string `json:"name"`
	ID             string `json:"id"`
	TargetPlatform string `json:"targetPlatform"`
	Sdk            string `json:"sdk"`
}

// ParseFlutterDevices 解析 `flutter devices` 的輸出。
//
// 優先解析 `flutter devices --machine` 的 JSON 陣列；失敗時退回人類可讀
// 格式（每行以「•」或「|」分隔，欄位順序為 id、name、platform、vendor）。
// 沒有可解析的內容時回傳空切片（非 nil），呼叫端可據此顯示「無裝置」。
func ParseFlutterDevices(output string) []Device {
	if devices, ok := parseFlutterDevicesJSON(output); ok {
		return devices
	}
	return parseFlutterDevicesText(output)
}

// parseFlutterDevicesJSON 嘗試解析 JSON 格式的裝置清單。
//
// 輸出可能夾帶非 JSON 的警告訊息，因此只取第一個 "[" 到最後一個 "]" 之間
// 的內容；第二個回傳值表示是否成功辨識為 JSON。
func parseFlutterDevicesJSON(output string) ([]Device, bool) {
	start := strings.Index(output, "[")
	end := strings.LastIndex(output, "]")
	if start < 0 || end <= start {
		return nil, false
	}
	var raw []flutterDeviceJSON
	if err := json.Unmarshal([]byte(output[start:end+1]), &raw); err != nil {
		return nil, false
	}
	devices := make([]Device, 0, len(raw))
	for _, item := range raw {
		device := Device{
			ID:       strings.TrimSpace(item.ID),
			Name:     strings.TrimSpace(item.Name),
			Platform: strings.TrimSpace(item.TargetPlatform),
			Vendor:   strings.TrimSpace(item.Sdk),
		}
		device.Raw = strings.TrimSpace(strings.Join([]string{
			device.ID, device.Name, device.Platform, device.Vendor,
		}, " • "))
		devices = append(devices, device)
	}
	return devices, true
}

// parseFlutterDevicesText 解析人類可讀的裝置清單。
//
// 每行形如 "windows • Windows (desktop) • windows-x64 • Microsoft Corporation"
// （以「•」或「|」分隔）；標題行（如 "2 connected devices:"）與空行會被忽略。
func parseFlutterDevicesText(output string) []Device {
	devices := make([]Device, 0)
	for _, line := range strings.Split(output, "\n") {
		raw := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if raw == "" {
			continue
		}
		fields := splitDeviceLine(raw)
		if len(fields) < 2 {
			continue
		}
		device := Device{
			ID:   fields[0],
			Name: fields[1],
			Raw:  raw,
		}
		if len(fields) > 2 {
			device.Platform = fields[2]
		}
		if len(fields) > 3 {
			device.Vendor = fields[3]
		}
		if device.ID == "" && device.Name == "" {
			continue
		}
		devices = append(devices, device)
	}
	return devices
}

// splitDeviceLine 依「•」或「|」切分裝置行並去除各欄位空白。
func splitDeviceLine(line string) []string {
	separator := "•"
	parts := strings.Split(line, separator)
	if len(parts) < 2 {
		separator = "|"
		parts = strings.Split(line, separator)
	}
	if len(parts) < 2 {
		return nil
	}
	fields := make([]string, 0, len(parts))
	for _, part := range parts {
		fields = append(fields, strings.TrimSpace(part))
	}
	return fields
}
