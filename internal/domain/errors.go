package domain

import "errors"

var (
	ErrInvalidCredentials            = errors.New("invalid credentials")
	ErrUnauthorized                  = errors.New("unauthorized")
	ErrSessionExpired                = errors.New("session expired")
	ErrSessionRevoked                = errors.New("session revoked")
	ErrInvitationInvalid             = errors.New("invitation invalid")
	ErrInvalidPosition               = errors.New("invalid position")
	ErrInvalidModule                 = errors.New("invalid module")
	ErrModuleNotEmpty                = errors.New("module is not empty")
	ErrInvalidLesson                 = errors.New("invalid lesson")
	ErrInvalidQuiz                   = errors.New("invalid quiz")
	ErrUnsupportedFileType           = errors.New("unsupported file type")
	ErrFileTooLarge                  = errors.New("file too large")
	ErrModuleLocked                  = errors.New("module locked")
	ErrLessonRequiresAcknowledgement = errors.New("lesson requires acknowledgement")
	ErrDocumentNotAccepted           = errors.New("document not accepted")
	ErrDocumentVersionChanged        = errors.New("document version changed")
	ErrAccessGateFailed              = errors.New("access gate failed")
	ErrAccountAlreadyIssued          = errors.New("account already issued")
	ErrEmailTaken                    = errors.New("email taken")
	ErrForbidden                     = errors.New("forbidden")
	ErrNotFound                      = errors.New("not found")
)
