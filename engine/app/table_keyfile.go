package app

import (
	"encoding/hex"
	"errors"
	"io"
	"os"
	"regexp"

	"golang.org/x/crypto/nacl/box"
)

type tableKeys struct {
	public, private [32]byte
}

func (keys *tableKeys) clear() {
	clear(keys.public[:])
	clear(keys.private[:])
}

var publicKeyField = regexp.MustCompile(`(?m)\bPK\b[^\n]*?\b([0-9a-fA-F]{64})\b`)
var privateKeyField = regexp.MustCompile(`(?m)\bSK\b[^\n]*?\b([0-9a-fA-F]{64})\b`)

func loadTableKeys(path string) (*tableKeys, error) {
	if path == "" {
		return nil, nil
	}
	const limit = 1 << 20
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("could not open the supplied key file")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	defer clear(data)
	if err != nil || len(data) > limit {
		return nil, errors.New("could not read the supplied key file")
	}
	public, private := publicKeyField.FindSubmatch(data), privateKeyField.FindSubmatch(data)
	if len(public) != 2 || len(private) != 2 {
		return nil, errors.New("supplied key file does not contain two valid key fields")
	}
	keys := new(tableKeys)
	// The expressions accept exactly 64 hexadecimal digits per field.
	hex.Decode(keys.public[:], public[1])
	hex.Decode(keys.private[:], private[1])
	return keys, nil
}

func (keys *tableKeys) open(data []byte) ([]byte, error) {
	if keys != nil {
		if opened, ok := box.OpenAnonymous(nil, data, &keys.public, &keys.private); ok {
			return opened, nil
		}
	}
	return nil, errSealedCustomizationTable
}
