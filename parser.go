package custd

import (
	"fmt"
)

var parserFramingTypes = map[ParserFramingType]struct{}{
	ParserFramingNone:         {},
	ParserFramingDockerJSON:   {},
	ParserFramingK8sCRI:       {},
	ParserFramingPHPMultiline: {},
}

// Parser framing bounds. A caller may request a lower cap; these ceilings are
// hard engine limits a request cannot raise. Zero bounds select the defaults.
// They mirror libs/go/logpresets, the single declaration-and-validation
// authority the parser engine, Preview, the catalog and the SDK share.
const (
	// DefaultParserFramingMaxRecordBytes is the per-record cap when a caller requests none.
	DefaultParserFramingMaxRecordBytes = 64 << 10
	// DefaultParserFramingMaxLines is the per-record line cap when a caller requests none.
	DefaultParserFramingMaxLines = 32
	// MaxParserFramingRecordBytes is the hard ceiling on one assembled record.
	MaxParserFramingRecordBytes = 1 << 20
	// MaxParserFramingLines is the hard ceiling on lines joined into one record.
	MaxParserFramingLines = 256
)

// Validate refuses a framing the server would refuse. A nil framing is valid; the server applies its own default.
func (r ParserSaveRequest) Validate() error {
	if r.Framing == nil {
		return nil
	}
	return validateParserFraming(r.Framing.Type, r.Framing.MaxRecordBytes, r.Framing.MaxLines)
}

// Validate refuses a framing the server would refuse, as on a save.
func (r ParserPreviewRequest) Validate() error {
	framing := r.Parser.Framing
	if framing == nil {
		return nil
	}
	return validateParserFraming(framing.Type, framing.MaxRecordBytes, framing.MaxLines)
}

func validateParserFraming(kind ParserFramingType, maxRecordBytes, maxLines *int64) error {
	if _, ok := parserFramingTypes[kind]; !ok && kind != "" {
		return fmt.Errorf("custd: parser framing type %q is not supported", kind)
	}
	if maxRecordBytes != nil && (*maxRecordBytes < 0 || *maxRecordBytes > MaxParserFramingRecordBytes) {
		return fmt.Errorf("custd: parser framing maxRecordBytes must be 0..%d", MaxParserFramingRecordBytes)
	}
	if maxLines != nil && (*maxLines < 0 || *maxLines > MaxParserFramingLines) {
		return fmt.Errorf("custd: parser framing maxLines must be 0..%d", MaxParserFramingLines)
	}
	return nil
}

func newParserClient(client *CustdClient) *ParserClient {
	return &ParserClient{client: client}
}
