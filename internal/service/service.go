package service

type APIService struct {
	echo    *EchoService
	comment *CommentService
	user    *UserService
	files   *FileService
	setting *SettingService
	auth    *AuthService
	passkey *PasskeyService
	device  *DeviceService
	webhook *WebhookService
}

func NewAPIService(setting *SettingService, user *UserService) *APIService {
	return &APIService{
		user:    user,
		setting: setting,
	}
}

// SetEcho attaches the echo service after construction; tests that only
// exercise other handlers can leave it nil.
func (s *APIService) SetEcho(echo *EchoService) { s.echo = echo }

// Echo returns the echo service, or nil when the API service was built for a
// narrow test.
func (s *APIService) Echo() *EchoService {
	if s == nil {
		return nil
	}
	return s.echo
}

// SetComment attaches the comment service after construction; tests that only
// exercise other handlers can leave it nil.
func (s *APIService) SetComment(comment *CommentService) { s.comment = comment }

// Comment returns the comment service, or nil when the API service was built
// for a narrow test.
func (s *APIService) Comment() *CommentService {
	if s == nil {
		return nil
	}
	return s.comment
}

// SetFiles attaches the file service after construction; tests that only
// exercise other handlers can leave it nil.
func (s *APIService) SetFiles(files *FileService) { s.files = files }

// SetWebhook attaches the webhook service after construction; tests that only
// exercise other handlers can leave it nil.
func (s *APIService) SetWebhook(webhooks *WebhookService) { s.webhook = webhooks }

// Webhook returns the webhook service, or nil when the API service was built
// for a narrow test.
func (s *APIService) Webhook() *WebhookService {
	if s == nil {
		return nil
	}
	return s.webhook
}

// Files returns the file service, or nil when the API service was built for a
// narrow test.
func (s *APIService) Files() *FileService {
	if s == nil {
		return nil
	}
	return s.files
}

// User returns the user service. It may be nil in tests that only exercise
// other handlers.
func (s *APIService) User() *UserService {
	if s == nil {
		return nil
	}
	return s.user
}

// SetAuth attaches the auth services after construction; tests that only
// exercise settings can leave them nil.
func (s *APIService) SetAuth(auth *AuthService, passkey *PasskeyService, device *DeviceService) {
	s.auth = auth
	s.passkey = passkey
	s.device = device
}

func (s *APIService) Auth() *AuthService {
	if s == nil {
		return nil
	}
	return s.auth
}

func (s *APIService) Passkey() *PasskeyService {
	if s == nil {
		return nil
	}
	return s.passkey
}

func (s *APIService) Device() *DeviceService {
	if s == nil {
		return nil
	}
	return s.device
}

// Setting returns the settings service owned by this API service. It may be
// nil in tests that only exercise other handlers.
func (s *APIService) Setting() *SettingService {
	if s == nil {
		return nil
	}
	return s.setting
}
