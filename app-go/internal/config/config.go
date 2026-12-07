package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// ConfiguracionServidor almacena los parámetros externos sin credenciales quemadas (RNF-07).
type ConfiguracionServidor struct {
	ServerHost        string
	ServerPort        string
	URLServidorCorreo string
	URLServicioAuth   string
	TimeoutSegundos   int
	DuracionSesionMin int
	DBCorreoPath      string
}

// Cargar lee variables desde un archivo .env (si existe) y desde el entorno del sistema operativo.
func Cargar(rutaArchivo string) (*ConfiguracionServidor, error) {
	if rutaArchivo != "" {
		_ = cargarArchivoEnv(rutaArchivo)
	}

	timeout, err := strconv.Atoi(obtenerEnv("TIMEOUT_SEGUNDOS", "5"))
	if err != nil || timeout <= 0 {
		return nil, fmt.Errorf("TIMEOUT_SEGUNDOS inválido en configuración")
	}

	duracion, err := strconv.Atoi(obtenerEnv("DURACION_SESION_MIN", "30"))
	if err != nil || duracion <= 0 {
		duracion = 30
	}

	cfg := &ConfiguracionServidor{
		ServerHost:        obtenerEnv("SERVER_HOST", "0.0.0.0"),
		ServerPort:        obtenerEnv("SERVER_PORT", "8080"),
		URLServidorCorreo: strings.TrimRight(obtenerEnv("URL_SERVIDOR_CORREO", "http://127.0.0.1:8080"), "/"),
		URLServicioAuth:   strings.TrimRight(obtenerEnv("URL_SERVICIO_AUTH", "http://127.0.0.1:8000"), "/"),
		TimeoutSegundos:   timeout,
		DuracionSesionMin: duracion,
		DBCorreoPath:      obtenerEnv("DB_CORREO_PATH", "./data/correo.db"),
	}

	if cfg.URLServidorCorreo == "" || cfg.URLServicioAuth == "" {
		return nil, fmt.Errorf("URL_SERVIDOR_CORREO y URL_SERVICIO_AUTH son obligatorias")
	}

	return cfg, nil
}

func cargarArchivoEnv(ruta string) error {
	f, err := os.Open(ruta)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		linea := strings.TrimSpace(scanner.Text())
		if linea == "" || strings.HasPrefix(linea, "#") {
			continue
		}
		partes := strings.SplitN(linea, "=", 2)
		if len(partes) != 2 {
			continue
		}
		clave := strings.TrimSpace(partes[0])
		valor := strings.Trim(strings.TrimSpace(partes[1]), `"'`)
		if os.Getenv(clave) == "" {
			_ = os.Setenv(clave, valor)
		}
	}
	return scanner.Err()
}

func obtenerEnv(clave, defecto string) string {
	if v := strings.TrimSpace(os.Getenv(clave)); v != "" {
		return v
	}
	return defecto
}