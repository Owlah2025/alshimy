package identity

import (
	"errors"
	"net/netip"
	"strings"

	"github.com/Owlah2025/alshimy/backend/internal/config"
)

var (
	ErrAdmissionUnavailable = errors.New("Student admission is unavailable")
	ErrDeliveryUnavailable  = errors.New("transactional delivery is unavailable")
)

// StudentRegistration is what the form of signing up asks for, and the network it
// came from.
type StudentRegistration struct {
	FullName  string
	Email     string
	Password  config.Secret
	Network   netip.Addr
	RequestID string
}

type AdmissionServiceOptions struct {
	Codes       *EmailCodes
	Compromised CompromisedRangeSource
	// Sessions: the code signs the student in, in the transaction that makes the
	// account.
	Sessions *SessionRepository
}

func validateRequestID(raw string) (string, error) {
	requestID := strings.TrimSpace(raw)
	if requestID == "" || len(requestID) > 200 {
		return "", errors.New("trusted request ID is invalid")
	}
	return requestID, nil
}
