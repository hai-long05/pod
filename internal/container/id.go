package container

import (
	"crypto/rand"
	"encoding/hex"
)

func generateContainerID() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}
