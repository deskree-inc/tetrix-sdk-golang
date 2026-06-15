package tetrixaidb

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
)

const (
	frameHeaderSize   = 4
	defaultMaxMsgSize = 16 << 20 // 16 MiB
)

func writeFrame(w io.Writer, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal frame: %w", err)
	}

	header := make([]byte, frameHeaderSize)
	binary.BigEndian.PutUint32(header, uint32(len(data)))

	if _, err := w.Write(header); err != nil {
		return fmt.Errorf("write frame header: %w", err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("write frame body: %w", err)
	}
	return nil
}

func readFrame(r io.Reader, maxSize uint32) (json.RawMessage, error) {
	if maxSize == 0 {
		maxSize = defaultMaxMsgSize
	}

	header := make([]byte, frameHeaderSize)
	if _, err := io.ReadFull(r, header); err != nil {
		return nil, fmt.Errorf("read frame header: %w", err)
	}

	length := binary.BigEndian.Uint32(header)
	if length > maxSize {
		return nil, fmt.Errorf("frame size %d exceeds max %d", length, maxSize)
	}

	body := make([]byte, length)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, fmt.Errorf("read frame body: %w", err)
	}
	return json.RawMessage(body), nil
}
