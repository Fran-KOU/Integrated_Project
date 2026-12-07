package cliente

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Fran-KOU/Integrated-Project/app-go/internal/sesion"
	"github.com/Fran-KOU/Integrated-Project/app-go/internal/transporte"
)

type loginPayload struct {
	Username string `json:"username"`
	Correo   string `json:"correo,omitempty"`
	Password string `json:"password"`
}

type loginRespuesta struct {
	AccessToken      string `json:"access_token"`
	TokenType        string `json:"token_type"`
	ExpiraEnSegundos int    `json:"expira_en_segundos"`
	Rol              string `json:"rol"`
	Detail           string `json:"detail"`
}

// ClienteAutenticacion gestiona el login y el desbloqueo administrativo contra FastAPI.
type ClienteAutenticacion struct {
	transporte        transporte.Transporte
	sesion            *sesion.SesionUsuario
	duracionSesionMin int
}

func NuevoClienteAutenticacion(t transporte.Transporte, s *sesion.SesionUsuario, duracionMin int) *ClienteAutenticacion {
	if duracionMin <= 0 {
		duracionMin = 30
	}
	return &ClienteAutenticacion{
		transporte:        t,
		sesion:            s,
		duracionSesionMin: duracionMin,
	}
}

// IniciarSesion ejecuta los casos 1, 2 y 3 del diagrama de secuencia sin guardar la contraseña.
func (ca *ClienteAutenticacion) IniciarSesion(correo, contrasena string) error {
	correo = strings.TrimSpace(strings.ToLower(correo))
	if correo == "" || strings.TrimSpace(contrasena) == "" {
		return errors.New("debe ingresar correo y contraseña")
	}

	payload, err := json.Marshal(loginPayload{
		Username: correo,
		Correo:   correo,
		Password: contrasena,
	})
	if err != nil {
		return fmt.Errorf("error interno serializando credenciales: %w", err)
	}

	// Caso 3: si FastAPI no responde en 5s, transporte.Escribir devuelve error de timeout.
	respBytes, status, err := ca.transporte.Escribir("/login", "", payload)
	if err != nil {
		return fmt.Errorf("no se pudo conectar con el servicio de autenticación FastAPI: %w", err)
	}

	var parsed loginRespuesta
	_ = json.Unmarshal(respBytes, &parsed)

	switch status {
	case http.StatusOK:
		// Caso 1: Inicio de sesión correcto -> guarda token en memoria temporal.
		if parsed.AccessToken == "" {
			return errors.New("FastAPI respondió 200 pero no entregó un token válido")
		}
		rol := parsed.Rol
		if rol == "" {
			if strings.HasPrefix(correo, "admin") {
				rol = "administrador"
			} else {
				rol = "empleado"
			}
		}
		duracion := ca.duracionSesionMin
		if parsed.ExpiraEnSegundos > 0 {
			duracion = parsed.ExpiraEnSegundos / 60
		}
		ca.sesion.GuardarSesion(correo, rol, parsed.AccessToken, duracion)
		return nil

	case http.StatusUnauthorized:
		// Caso 2: Contraseña incorrecta o usuario inexistente.
		return errors.New("usuario o contraseña incorrectos")

	case http.StatusLocked:
		// Control C-04: Cuenta bloqueada por intentos fallidos (HTTP 423).
		if parsed.Detail != "" {
			return errors.New(parsed.Detail)
		}
		return errors.New("cuenta bloqueada temporalmente por múltiples intentos fallidos")

	default:
		if parsed.Detail != "" {
			return fmt.Errorf("error de autenticación (%d): %s", status, parsed.Detail)
		}
		return fmt.Errorf("error inesperado del servicio de autenticación (HTTP %d)", status)
	}
}

// ListarCuentasBloqueadas consulta las cuentas bloqueadas (solo administrador).
func (ca *ClienteAutenticacion) ListarCuentasBloqueadas() ([]string, error) {
	token, err := ca.sesion.ObtenerToken()
	if err != nil {
		return nil, err
	}

	respBytes, status, err := ca.transporte.Leer("/admin/usuarios/bloqueados", token)
	if err != nil {
		return nil, fmt.Errorf("error consultando cuentas bloqueadas: %w", err)
	}
	if status == http.StatusUnauthorized {
		ca.sesion.CerrarSesion()
		return nil, sesion.ErrSesionExpirada
	}
	if status == http.StatusForbidden {
		return nil, errors.New("acceso denegado: se requiere rol administrador")
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("error del servicio FastAPI (HTTP %d)", status)
	}

	var bloqueadas []string
	if err := json.Unmarshal(respBytes, &bloqueadas); err != nil {
		return nil, fmt.Errorf("respuesta inválida al listar cuentas bloqueadas: %w", err)
	}
	return bloqueadas, nil
}

// DesbloquearCuenta corresponde a RF-SW-02.4 (solo rol administrador).
func (ca *ClienteAutenticacion) DesbloquearCuenta(cuentaCorreo string) error {
	cuentaCorreo = strings.TrimSpace(strings.ToLower(cuentaCorreo))
	if cuentaCorreo == "" {
		return errors.New("debe indicar el correo de la cuenta a desbloquear")
	}

	token, err := ca.sesion.ObtenerToken()
	if err != nil {
		return err
	}

	ruta := fmt.Sprintf("/admin/usuarios/%s/desbloquear", cuentaCorreo)
	respBytes, status, err := ca.transporte.Escribir(ruta, token, nil)
	if err != nil {
		return fmt.Errorf("error comunicando desbloqueo a FastAPI: %w", err)
	}

	var parsed struct {
		Detail  string `json:"detail"`
		Mensaje string `json:"mensaje"`
	}
	_ = json.Unmarshal(respBytes, &parsed)

	switch status {
	case http.StatusOK:
		return nil
	case http.StatusUnauthorized:
		ca.sesion.CerrarSesion()
		return sesion.ErrSesionExpirada
	case http.StatusForbidden:
		return errors.New("acceso denegado: solo un administrador puede desbloquear cuentas")
	case http.StatusNotFound:
		return fmt.Errorf("la cuenta %s no existe", cuentaCorreo)
	default:
		if parsed.Detail != "" {
			return errors.New(parsed.Detail)
		}
		return fmt.Errorf("no se pudo desbloquear la cuenta (HTTP %d)", status)
	}
}