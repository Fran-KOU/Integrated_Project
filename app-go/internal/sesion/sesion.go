package sesion

import (
	"errors"
	"sync"
	"time"
)

var (
	ErrSinSesionActiva = errors.New("no hay una sesión activa; inicie sesión primero")
	ErrSesionExpirada  = errors.New("la sesión ha expirado (30 minutos); inicie sesión nuevamente")
)

// SesionUsuario almacena únicamente el token y metadatos de sesión en memoria RAM (RNF-04).
// Nunca guarda la contraseña del usuario.
type SesionUsuario struct {
	mu       sync.RWMutex
	usuario  string
	rol      string
	token    string
	expiraEn time.Time
}

func NuevaSesionUsuario() *SesionUsuario {
	return &SesionUsuario{}
}

// GuardarSesion registra el token emitido por FastAPI en memoria RAM.
func (s *SesionUsuario) GuardarSesion(usuario, rol, token string, duracionMin int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.usuario = usuario
	s.rol = rol
	s.token = token
	s.expiraEn = time.Now().Add(time.Duration(duracionMin) * time.Minute)
}

// SesionVigente verifica si existe un token no expirado en memoria.
func (s *SesionUsuario) SesionVigente() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.token != "" && time.Now().Before(s.expiraEn)
}

// ObtenerToken devuelve el Bearer Token si la sesión sigue vigente.
func (s *SesionUsuario) ObtenerToken() (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.token == "" {
		return "", ErrSinSesionActiva
	}
	if !time.Now().Before(s.expiraEn) {
		return "", ErrSesionExpirada
	}
	return s.token, nil
}

// ObtenerUsuario devuelve el correo/identificador del usuario autenticado.
func (s *SesionUsuario) ObtenerUsuario() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.usuario
}

// ObtenerRol devuelve el rol asignado (empleado, directivo, administrador).
func (s *SesionUsuario) ObtenerRol() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.rol
}

// CerrarSesion borra de la RAM todo rastro del token y usuario.
func (s *SesionUsuario) CerrarSesion() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.usuario = ""
	s.rol = ""
	s.token = ""
	s.expiraEn = time.Time{}
}