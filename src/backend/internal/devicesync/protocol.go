package devicesync

import (
	"encoding/binary"
	"encoding/json"
	"errors"

	"ohara/src/internal/db"
)

const maxPageImageBytes = 32 << 20 // 32 MiB

type ControlMessage struct {
	Type        string                  `json:"type"`
	ReqID       string                  `json:"reqId,omitempty"`
	Fingerprint string                  `json:"fingerprint,omitempty"`
	FolderID    *int64                  `json:"folderId,omitempty"`
	Page        int                     `json:"page,omitempty"`
	Status      int                     `json:"status,omitempty"`
	Error       string                  `json:"error,omitempty"`
	Chapters    []db.DeviceCatalogEntry `json:"chapters,omitempty"`
	Count       int                     `json:"count,omitempty"`
}

type BinaryPageHeader struct {
	ReqID       string `json:"reqId"`
	ContentType string `json:"contentType"`
	Size        int    `json:"size"`
}

func encodeBinaryPage(reqID, contentType string, data []byte) ([]byte, error) {
	headerBytes, err := json.Marshal(BinaryPageHeader{
		ReqID:       reqID,
		ContentType: contentType,
		Size:        len(data),
	})
	if err != nil {
		return nil, err
	}
	frame := make([]byte, 4+len(headerBytes)+len(data))
	binary.BigEndian.PutUint32(frame[:4], uint32(len(headerBytes)))
	copy(frame[4:4+len(headerBytes)], headerBytes)
	copy(frame[4+len(headerBytes):], data)
	return frame, nil
}

func decodeBinaryPage(frame []byte) (BinaryPageHeader, []byte, error) {
	var header BinaryPageHeader
	if len(frame) < 4 {
		return header, nil, errors.New("binary page frame too short")
	}
	headerLen := binary.BigEndian.Uint32(frame[:4])
	if headerLen == 0 || uint64(4+headerLen) > uint64(len(frame)) {
		return header, nil, errors.New("invalid binary page header length")
	}
	if err := json.Unmarshal(frame[4:4+headerLen], &header); err != nil {
		return header, nil, err
	}
	return header, frame[4+headerLen:], nil
}
