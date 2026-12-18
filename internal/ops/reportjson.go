package ops

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/CeyhunBoran/pixopher/internal/errs"
)

// ReportJSON is the --json form of an observation report: one line ending in
// a newline, with "ok": true before the report's own fields (D52). The
// command line and the web viewer's routes both print it, so they agree to
// the byte.
func ReportJSON(rep Report) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(rep); err != nil {
		return nil, &errs.Error{Code: errs.IO, Message: err.Error()}
	}
	body := bytes.TrimSpace(buf.Bytes())
	if len(body) < 2 || body[0] != '{' {
		return nil, &errs.Error{Code: errs.IO, Message: fmt.Sprintf("report %T is not a JSON object", rep)}
	}
	line := []byte(`{"ok":true`)
	if rest := body[1:]; string(rest) != "}" {
		line = append(line, ',')
		line = append(line, rest...)
	} else {
		line = append(line, '}')
	}
	return append(line, '\n'), nil
}
