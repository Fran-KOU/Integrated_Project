package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/Fran-KOU/Integrated-Project/app-go/internal/cliente"
	"github.com/Fran-KOU/Integrated-Project/app-go/internal/config"
	"github.com/Fran-KOU/Integrated-Project/app-go/internal/gui"
	"github.com/Fran-KOU/Integrated-Project/app-go/internal/sesion"
	"github.com/Fran-KOU/Integrated-Project/app-go/internal/transporte"
)

func main() {
	cfg, err := config.Cargar(".env")
	if err != nil {
		log.Fatalf("[FATAL] Error cargando configuración: %v", err)
	}

	redAuth, err := transporte.NuevaConexionRed(cfg.URLServicioAuth, cfg)
	if err != nil {
		log.Fatalf("[FATAL] Error configurando red de autenticación: %v", err)
	}
	defer redAuth.Cerrar()

	redCorreo, err := transporte.NuevaConexionRed(cfg.URLServidorCorreo, cfg)
	if err != nil {
		log.Fatalf("[FATAL] Error configurando red de correo: %v", err)
	}
	defer redCorreo.Cerrar()

	sesionUsuario := sesion.NuevaSesionUsuario()
	clienteAuth := cliente.NuevoClienteAutenticacion(redAuth, sesionUsuario, cfg.DuracionSesionMin)
	clienteCorreo := cliente.NuevoClienteCorreo(redCorreo, sesionUsuario)

	appGUI, err := gui.NuevaInterfazWeb(sesionUsuario, clienteAuth, clienteCorreo, cfg)
	if err != nil {
		log.Fatalf("[FATAL] Error inicializando interfaz gráfica: %v", err)
	}

	puertoGUI := strings.TrimSpace(os.Getenv("GUI_PORT"))
	if puertoGUI == "" {
		puertoGUI = "8090"
	}

	direccion := fmt.Sprintf("127.0.0.1:%s", puertoGUI)
	log.Printf("[INFO] Interfaz Gráfica Web disponible en http://%s", direccion)
	log.Printf("[INFO] Conectada al Servidor Go (%s) y FastAPI (%s)", cfg.URLServidorCorreo, cfg.URLServicioAuth)

	if err := http.ListenAndServe(direccion, appGUI.Rutas()); err != nil {
		log.Fatalf("[FATAL] Error en el servidor de interfaz: %v", err)
	}
}