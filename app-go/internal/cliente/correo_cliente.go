package cliente

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Fran-KOU/Integrated-Project/app-go/internal/dominio"
	"github.com/Fran-KOU/Integrated-Project/app-go/internal/sesion"
	"github.com/Fran-KOU/Integrated-Project/app-go/internal/transporte"
)

// ClienteCorreo orquesta las operaciones RF-SW-02 del cliente hacia el Servidor Go.
type ClienteCorreo struct {
	transporte transporte.Transporte
	sesion     *sesion.SesionUsuario
}

func NuevoClienteCorreo(t transporte.Transporte, s *sesion.SesionUsuario) *ClienteCorreo {
	return &ClienteCorreo{
		transporte: t,
		sesion:     s,
	}
}

// EnviarMensaje (RF-SW-02.1) envía un correo tras validar campos y sesión.
func (cc *ClienteCorreo) EnviarMensaje(destinatario, asunto, cuerpo string) error {
	token, err := cc.sesion.ObtenerToken()
	if err != nil {
		return err
	}

	msg := dominio.Mensaje{
		Destinatario: destinatario,
		Asunto:       asunto,
		Cuerpo:       cuerpo,
	}
	if err := msg.ValidarCampos(); err != nil {
		return err
	}

	payload, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("error serializando mensaje: %w", err)
	}

	respBytes, status, err := cc.transporte.Escribir("/enviar", token, payload)
	if err != nil {
		return fmt.Errorf("error de conexión con el servidor de correos: %w", err)
	}

	return cc.manejarRespuestaSinCuerpo(respBytes, status, http.StatusCreated)
}

// ConsultarBandeja (RF-SW-02.2) obtiene la bandeja de entrada del usuario autenticado.
func (cc *ClienteCorreo) ConsultarBandeja() ([]dominio.Mensaje, error) {
	return cc.obtenerListaMensajes("/bandeja")
}

// ConsultarEnviados (RF-SW-02.5) obtiene los mensajes enviados por el usuario autenticado.
func (cc *ClienteCorreo) ConsultarEnviados() ([]dominio.Mensaje, error) {
	return cc.obtenerListaMensajes("/enviados")
}

// LeerMensaje (RF-SW-02.3) recupera el detalle de un mensaje propio por ID.
func (cc *ClienteCorreo) LeerMensaje(idMensaje string) (*dominio.Mensaje, error) {
	idMensaje = strings.TrimSpace(idMensaje)
	if idMensaje == "" {
		return nil, errors.New("el ID del mensaje es obligatorio")
	}

	token, err := cc.sesion.ObtenerToken()
	if err != nil {
		return nil, err
	}

	respBytes, status, err := cc.transporte.Leer("/mensaje/"+idMensaje, token)
	if err != nil {
		return nil, fmt.Errorf("error de conexión con el servidor de correos: %w", err)
	}

	if err := cc.verificarEstadoHTTP(respBytes, status, http.StatusOK); err != nil {
		return nil, err
	}

	var msg dominio.Mensaje
	if err := json.Unmarshal(respBytes, &msg); err != nil {
		return nil, fmt.Errorf("respuesta malformada del servidor: %w", err)
	}
	return &msg, nil
}

// EliminarMensaje (RF-SW-02.6) elimina un mensaje perteneciente al usuario autenticado.
func (cc *ClienteCorreo) EliminarMensaje(idMensaje string) error {
	idMensaje = strings.TrimSpace(idMensaje)
	if idMensaje == "" {
		return errors.New("el ID del mensaje es obligatorio")
	}

	token, err := cc.sesion.ObtenerToken()
	if err != nil {
		return err
	}

	respBytes, status, err := cc.transporte.Eliminar("/mensaje/"+idMensaje, token)
	if err != nil {
		return fmt.Errorf("error de conexión con el servidor de correos: %w", err)
	}

	return cc.manejarRespuestaSinCuerpo(respBytes, status, http.StatusOK)
}

func (cc *ClienteCorreo) obtenerListaMensajes(ruta string) ([]dominio.Mensaje, error) {
	token, err := cc.sesion.ObtenerToken()
	if err != nil {
		return nil, err
	}

	respBytes, status, err := cc.transporte.Leer(ruta, token)
	if err != nil {
		return nil, fmt.Errorf("error de conexión con el servidor de correos: %w", err)
	}

	if err := cc.verificarEstadoHTTP(respBytes, status, http.StatusOK); err != nil {
		return nil, err
	}

	var mensajes []dominio.Mensaje
	if err := json.Unmarshal(respBytes, &mensajes); err != nil {
		return nil, fmt.Errorf("error interpretando lista de mensajes: %w", err)
	}
	return mensajes, nil
}

func (cc *ClienteCorreo) manejarRespuestaSinCuerpo(respBytes []byte, status, esperado int) error {
	return cc.verificarEstadoHTTP(respBytes, status, esperado)
}

func (cc *ClienteCorreo) verificarEstadoHTTP(respBytes []byte, status, esperado int) error {
	if status == esperado {
		return nil
	}

	var errResp struct {
		Detail string `json:"detail"`
		Error  string `json:"error"`
	}
	_ = json.Unmarshal(respBytes, &errResp)
	detalle := errResp.Detail
	if detalle == "" {
		detalle = errResp.Error
	}

	switch status {
	case http.StatusUnauthorized:
		// Caso 5 de diagrama de secuencia: sesión vencida -> elimina token en RAM.
		cc.sesion.CerrarSesion()
		return sesion.ErrSesionExpirada
	case http.StatusForbidden:
		if detalle != "" {
			return fmt.Errorf("acceso prohibido (403): %s", detalle)
		}
		return errors.New("acceso prohibido (403): no tiene permiso sobre este recurso")
	case http.StatusNotFound:
		if detalle != "" {
			return errors.New(detalle)
		}
		return errors.New("el mensaje solicitado no existe")
	case http.StatusBadRequest:
		if detalle != "" {
			return errors.New(detalle)
		}
		return errors.New("solicitud inválida: verifique los datos ingresados")
	case http.StatusServiceUnavailable:
		return errors.New("el servidor no pudo validar su sesión con FastAPI (503); intente más tarde")
	default:
		if detalle != "" {
			return fmt.Errorf("error del servidor (%d): %s", status, detalle)
		}
		return fmt.Errorf("error inesperado del servidor (HTTP %d)", status)
	}
}