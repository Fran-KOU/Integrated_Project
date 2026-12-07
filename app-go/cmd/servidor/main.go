package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/Fran-KOU/Integrated-Project/app-go/internal/almacenamiento"
	"github.com/Fran-KOU/Integrated-Project/app-go/internal/config"
	"github.com/Fran-KOU/Integrated-Project/app-go/internal/dominio"
)

// ServidorHTTP expone los endpoints REST protegidos del sistema de correo interno.
type ServidorHTTP struct {
	repo *almacenamiento.RepositorioBuzon
	auth *almacenamiento.MiddlewareAuth
}

func main() {
	cfg, err := config.Cargar(".env")
	if err != nil {
		log.Fatalf("[FATAL] Error cargando configuración: %v", err)
	}

	repo, err := almacenamiento.NuevoRepositorioBuzon(cfg.DBCorreoPath)
	if err != nil {
		log.Fatalf("[FATAL] Error inicializando almacenamiento SQLite: %v", err)
	}
	defer repo.Cerrar()

	authMiddleware := almacenamiento.NuevoMiddlewareAuth(cfg.URLServicioAuth, cfg.TimeoutSegundos)
	srv := &ServidorHTTP{
		repo: repo,
		auth: authMiddleware,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", srv.handleHealth)
	mux.HandleFunc("POST /enviar", authMiddleware.ValidarSesion(srv.handleEnviar))
	mux.HandleFunc("GET /bandeja", authMiddleware.ValidarSesion(srv.handleBandeja))
	mux.HandleFunc("GET /enviados", authMiddleware.ValidarSesion(srv.handleEnviados))
	mux.HandleFunc("GET /mensaje/{id}", authMiddleware.ValidarSesion(srv.handleLeerMensaje))
	mux.HandleFunc("DELETE /mensaje/{id}", authMiddleware.ValidarSesion(srv.handleEliminarMensaje))

	direccion := fmt.Sprintf("%s:%s", cfg.ServerHost, cfg.ServerPort)
	log.Printf("[INFO] Servidor de Correos Go escuchando en http://%s", direccion)
	log.Printf("[INFO] Validando sesiones contra FastAPI en %s", cfg.URLServicioAuth)

	if err := http.ListenAndServe(direccion, mux); err != nil {
		log.Fatalf("[FATAL] Error en el servidor HTTP: %v", err)
	}
}

func (s *ServidorHTTP) handleHealth(w http.ResponseWriter, r *http.Request) {
	responderJSON(w, http.StatusOK, map[string]string{"estado": "activo"})
}

func (s *ServidorHTTP) handleEnviar(w http.ResponseWriter, r *http.Request) {
	usuario := r.Context().Value(almacenamiento.CtxUsuarioKey).(string)

	var msg dominio.Mensaje
	if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
		responderError(w, http.StatusBadRequest, "formato JSON inválido")
		return
	}

	// Control PS-09: El remitente se toma siempre del token verificado, ignorando lo que envíe el cliente.
	msg.Remitente = usuario

	if err := msg.ValidarCampos(); err != nil {
		responderError(w, http.StatusBadRequest, err.Error())
		return
	}

	existe, err := s.auth.VerificarDestinatarioExiste(r.Context(), msg.Destinatario)
	if err != nil {
		responderError(w, http.StatusServiceUnavailable, "no se pudo verificar la existencia del destinatario")
		return
	}
	if !existe {
		responderError(w, http.StatusBadRequest, fmt.Sprintf("el destinatario %q no existe", msg.Destinatario))
		return
	}

	if err := s.repo.GuardarMensaje(&msg); err != nil {
		responderError(w, http.StatusInternalServerError, "no se pudo guardar el mensaje")
		return
	}

	responderJSON(w, http.StatusCreated, map[string]string{
		"mensaje": "enviado",
		"id":      msg.ID,
	})
}

func (s *ServidorHTTP) handleBandeja(w http.ResponseWriter, r *http.Request) {
	usuario := r.Context().Value(almacenamiento.CtxUsuarioKey).(string)

	mensajes, err := s.repo.ObtenerBandejaEntrada(usuario)
	if err != nil {
		responderError(w, http.StatusInternalServerError, "error consultando bandeja de entrada")
		return
	}
	responderJSON(w, http.StatusOK, mensajes)
}

func (s *ServidorHTTP) handleEnviados(w http.ResponseWriter, r *http.Request) {
	usuario := r.Context().Value(almacenamiento.CtxUsuarioKey).(string)

	mensajes, err := s.repo.ObtenerBandejaEnviados(usuario)
	if err != nil {
		responderError(w, http.StatusInternalServerError, "error consultando mensajes enviados")
		return
	}
	responderJSON(w, http.StatusOK, mensajes)
}

func (s *ServidorHTTP) handleLeerMensaje(w http.ResponseWriter, r *http.Request) {
	usuario := r.Context().Value(almacenamiento.CtxUsuarioKey).(string)
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		responderError(w, http.StatusBadRequest, "identificador de mensaje requerido")
		return
	}

	msg, err := s.repo.ObtenerMensajePorID(id, usuario)
	if err != nil {
		switch {
		case errors.Is(err, almacenamiento.ErrMensajeNoEncontrado):
			responderError(w, http.StatusNotFound, "mensaje no encontrado")
		case errors.Is(err, almacenamiento.ErrAccesoProhibido):
			responderError(w, http.StatusForbidden, "prohibido")
		default:
			responderError(w, http.StatusInternalServerError, "error al recuperar el mensaje")
		}
		return
	}

	responderJSON(w, http.StatusOK, msg)
}

func (s *ServidorHTTP) handleEliminarMensaje(w http.ResponseWriter, r *http.Request) {
	usuario := r.Context().Value(almacenamiento.CtxUsuarioKey).(string)
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		responderError(w, http.StatusBadRequest, "identificador de mensaje requerido")
		return
	}

	err := s.repo.EliminarCorreo(id, usuario)
	if err != nil {
		switch {
		case errors.Is(err, almacenamiento.ErrMensajeNoEncontrado):
			responderError(w, http.StatusNotFound, "mensaje no encontrado")
		case errors.Is(err, almacenamiento.ErrAccesoProhibido):
			responderError(w, http.StatusForbidden, "prohibido")
		default:
			responderError(w, http.StatusInternalServerError, "error al eliminar el mensaje")
		}
		return
	}

	responderJSON(w, http.StatusOK, map[string]string{"mensaje": "eliminado"})
}

func responderJSON(w http.ResponseWriter, status int, datos any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(datos)
}

func responderError(w http.ResponseWriter, status int, detalle string) {
	responderJSON(w, status, map[string]string{"detail": detalle})
}