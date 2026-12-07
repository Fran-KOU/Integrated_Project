package almacenamiento

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type contextKey string

const (
	CtxUsuarioKey contextKey = "usuario_autenticado"
	CtxRolKey     contextKey = "rol_autenticado"
)

type infoTokenFastAPI struct {
	Valido  bool   `json:"valido"`
	Usuario string `json:"usuario"`
	Sub     string `json:"sub"`
	Rol     string `json:"rol"`
	Detail  string `json:"detail"`
}

// MiddlewareAuth valida el Bearer Token ante FastAPI antes de ejecutar cualquier ruta protegida (C-01 / RF-SW-03).
type MiddlewareAuth struct {
	urlFastAPI  string
	clienteHTTP *http.Client
}

func NuevoMiddlewareAuth(urlFastAPI string, timeoutSegundos int) *MiddlewareAuth {
	if timeoutSegundos <= 0 {
		timeoutSegundos = 5
	}
	return &MiddlewareAuth{
		urlFastAPI: strings.TrimRight(urlFastAPI, "/"),
		clienteHTTP: &http.Client{
			Timeout: time.Duration(timeoutSegundos) * time.Second,
		},
	}
}

// ValidarSesion envuelve un http.HandlerFunc verificando la vigencia del token en FastAPI.
func (m *MiddlewareAuth) ValidarSesion(siguiente http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			escribirJSONError(w, http.StatusUnauthorized, "token requerido")
			return
		}

		token := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
		if token == "" {
			escribirJSONError(w, http.StatusUnauthorized, "token requerido")
			return
		}

		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, m.urlFastAPI+"/auth/verify", nil)
		if err != nil {
			escribirJSONError(w, http.StatusInternalServerError, "error interno validando sesión")
			return
		}
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := m.clienteHTTP.Do(req)
		if err != nil {
			escribirJSONError(w, http.StatusServiceUnavailable, "servicio de autenticación FastAPI no disponible")
			return
		}
		defer resp.Body.Close()

		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			escribirJSONError(w, http.StatusUnauthorized, "token invalido o expirado")
			return
		}
		if resp.StatusCode != http.StatusOK {
			escribirJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("error en servicio de autenticación (HTTP %d)", resp.StatusCode))
			return
		}

		var info infoTokenFastAPI
		if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
			escribirJSONError(w, http.StatusUnauthorized, "respuesta de verificación inválida")
			return
		}

		usuario := strings.TrimSpace(strings.ToLower(info.Usuario))
		if usuario == "" {
			usuario = strings.TrimSpace(strings.ToLower(info.Sub))
		}
		if usuario == "" {
			escribirJSONError(w, http.StatusUnauthorized, "token sin identidad de usuario")
			return
		}

		// Control C-06: el administrador no puede leer ni operar buzones de correo.
		if strings.EqualFold(info.Rol, "administrador") {
			escribirJSONError(w, http.StatusForbidden, "prohibido: el rol administrador no tiene acceso a buzones")
			return
		}

		ctx := context.WithValue(r.Context(), CtxUsuarioKey, usuario)
		ctx = context.WithValue(ctx, CtxRolKey, info.Rol)
		siguiente(w, r.WithContext(ctx))
	}
}

// VerificarDestinatarioExiste consulta a FastAPI si el destinatario está registrado antes de enviar.
func (m *MiddlewareAuth) VerificarDestinatarioExiste(ctx context.Context, destinatario string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.urlFastAPI+"/usuarios/existe/"+destinatario, nil)
	if err != nil {
		return false, err
	}

	resp, err := m.clienteHTTP.Do(req)
	if err != nil {
		return false, fmt.Errorf("no se pudo verificar el destinatario con FastAPI: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		return true, nil
	}
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	return false, fmt.Errorf("respuesta inesperada al verificar destinatario (HTTP %d)", resp.StatusCode)
}

func escribirJSONError(w http.ResponseWriter, status int, detalle string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"detail": detalle,
	})
}