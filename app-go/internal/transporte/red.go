package transporte

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Fran-KOU/Integrated-Project/app-go/internal/config"
)

// Transporte abstrae el envío y recepción de peticiones de red.
type Transporte interface {
	Escribir(ruta string, token string, payload []byte) ([]byte, int, error)
	Leer(ruta string, token string) ([]byte, int, error)
	Eliminar(ruta string, token string) ([]byte, int, error)
	Cerrar() error
}

// ConexionRed implementa Transporte sobre HTTP con timeout configurable (5s por defecto, RNF-05).
type ConexionRed struct {
	uriBase         string
	timeoutSegundos int
	clienteHTTP     *http.Client
}

func NuevaConexionRed(uriBase string, cfg *config.ConfiguracionServidor) (*ConexionRed, error) {
	if strings.TrimSpace(uriBase) == "" {
		return nil, fmt.Errorf("la URI base no puede estar vacía")
	}
	timeout := 5
	if cfg != nil && cfg.TimeoutSegundos > 0 {
		timeout = cfg.TimeoutSegundos
	}

	return &ConexionRed{
		uriBase:         strings.TrimRight(uriBase, "/"),
		timeoutSegundos: timeout,
		clienteHTTP: &http.Client{
			Timeout: time.Duration(timeout) * time.Second,
		},
	}, nil
}

func (c *ConexionRed) Conectar() error {
	req, err := http.NewRequest(http.MethodGet, c.uriBase+"/health", nil)
	if err != nil {
		return err
	}
	resp, err := c.clienteHTTP.Do(req)
	if err != nil {
		return fmt.Errorf("no se pudo conectar con %s: %w", c.uriBase, err)
	}
	defer resp.Body.Close()
	return nil
}

func (c *ConexionRed) Escribir(ruta string, token string, payload []byte) ([]byte, int, error) {
	return c.ejecutar(http.MethodPost, ruta, token, payload)
}

func (c *ConexionRed) Leer(ruta string, token string) ([]byte, int, error) {
	return c.ejecutar(http.MethodGet, ruta, token, nil)
}

func (c *ConexionRed) Eliminar(ruta string, token string) ([]byte, int, error) {
	return c.ejecutar(http.MethodDelete, ruta, token, nil)
}

func (c *ConexionRed) ejecutar(metodo, ruta, token string, payload []byte) ([]byte, int, error) {
	var bodyReader io.Reader
	if payload != nil {
		bodyReader = bytes.NewBuffer(payload)
	}

	urlCompleta := c.uriBase + ruta
	req, err := http.NewRequest(metodo, urlCompleta, bodyReader)
	if err != nil {
		return nil, 0, fmt.Errorf("error construyendo petición HTTP: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if strings.TrimSpace(token) != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := c.clienteHTTP.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("error de red o timeout (%ds) al contactar %s: %w", c.timeoutSegundos, urlCompleta, err)
	}
	defer resp.Body.Close()

	datos, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("error leyendo respuesta del servidor: %w", err)
	}

	return datos, resp.StatusCode, nil
}

func (c *ConexionRed) Cerrar() error {
	c.clienteHTTP.CloseIdleConnections()
	return nil
}