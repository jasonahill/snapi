package launchd

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/authenticity-labs/snapi/internal/local"
	"github.com/authenticity-labs/snapi/internal/registration"
)

func Plist(spec registration.Spec, record registration.Record, _ string) ([]byte, error) {
	if spec.Executable == "" || spec.WorkingDirectory == "" || record.Provider.Label == "" {
		return nil, fmt.Errorf("launchd registration is incomplete")
	}
	logDirectory, err := local.LogDirectory(record.Reference)
	if err != nil {
		return nil, err
	}
	arguments := append([]string{spec.Executable}, spec.Arguments...)

	var output bytes.Buffer
	output.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>`)
	escape(&output, record.Provider.Label)
	output.WriteString(`</string>
  <key>ProgramArguments</key>
  <array>
`)
	for _, argument := range arguments {
		output.WriteString("    <string>")
		escape(&output, argument)
		output.WriteString("</string>\n")
	}
	output.WriteString(`  </array>
  <key>WorkingDirectory</key>
  <string>`)
	escape(&output, spec.WorkingDirectory)
	output.WriteString(`</string>
  <key>EnvironmentVariables</key>
  <dict>
`)
	environment := [][2]string{
		{"SNAPI_SERVER_NAME", record.Server.Server},
		{"SNAPI_SERVER_TYPE", record.Server.Type},
		{"SNAPI_ENVIRONMENT", record.Server.Environment},
		{"SNAPI_INSTANCE", strconv.Itoa(record.Server.Instance)},
	}
	for _, value := range environment {
		output.WriteString("    <key>")
		escape(&output, value[0])
		output.WriteString("</key>\n    <string>")
		escape(&output, value[1])
		output.WriteString("</string>\n")
	}
	output.WriteString(`  </dict>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>StandardOutPath</key>
  <string>`)
	escape(&output, filepath.Join(logDirectory, "stdout.log"))
	output.WriteString(`</string>
  <key>StandardErrorPath</key>
  <string>`)
	escape(&output, filepath.Join(logDirectory, "stderr.log"))
	output.WriteString(`</string>
  <key>ProcessType</key>
  <string>Background</string>
</dict>
</plist>
`)
	return output.Bytes(), nil
}

func escape(output *bytes.Buffer, value string) {
	_ = xml.EscapeText(output, []byte(value))
}
