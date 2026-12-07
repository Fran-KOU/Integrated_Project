package dominio

import (
	"errors"
	"regexp"
	"strings"
	"time"
)

var regexCorreo = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

// Mensaje representa un correo electrónico interno entre usuarios.
type Mensaje struct {
	ID           string    `json:"id"`
	Remitente    string    `json:"de"`
	Destinatario string    `json:"para"`
	Asunto       string    `json:"asunto"`
	Cuerpo       string    `json:"cuerpo"`
	FechaEnvio   time.Time `json:"fecha_envio"`
	Leido        bool      `json:"leido"`
}

// ValidarCampos verifica que los datos del mensaje cumplan las reglas de negocio antes de enviar.
func (m *Mensaje) ValidarCampos() error {
	m.Destinatario = strings.TrimSpace(strings.ToLower(m.Destinatario))
	m.Asunto = strings.TrimSpace(m.Asunto)
	m.Cuerpo = strings.TrimSpace(m.Cuerpo)

	if m.Destinatario == "" {
		return errors.New("el destinatario es obligatorio")
	}
	if !ValidarFormatoCorreo(m.Destinatario) {
		return errors.New("el formato del correo destinatario no es válido")
	}
	if m.Asunto == "" {
		return errors.New("el asunto no puede estar vacío")
	}
	if len(m.Asunto) > 150 {
		return errors.New("el asunto excede el máximo de 150 caracteres")
	}
	if m.Cuerpo == "" {
		return errors.New("el cuerpo del mensaje no puede estar vacío")
	}
	if len(m.Cuerpo) > 10000 {
		return errors.New("el cuerpo del mensaje excede el límite permitido")
	}
	return nil
}

// ValidarFormatoCorreo valida una dirección de correo electrónico.
func ValidarFormatoCorreo(correo string) bool {
	return regexCorreo.MatchString(strings.TrimSpace(correo))
}