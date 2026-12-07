package almacenamiento

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/Fran-KOU/Integrated-Project/app-go/internal/dominio"
)

var (
	ErrMensajeNoEncontrado = errors.New("mensaje no encontrado")
	ErrAccesoProhibido     = errors.New("prohibido: el mensaje no pertenece al usuario autenticado")
)

// RepositorioBuzon persiste los mensajes en SQLite (correo.db) asegurando aislamiento por propietario (C-03).
type RepositorioBuzon struct {
	db *sql.DB
}

func NuevoRepositorioBuzon(rutaDB string) (*RepositorioBuzon, error) {
	if err := os.MkdirAll(filepath.Dir(rutaDB), 0o750); err != nil {
		return nil, fmt.Errorf("no se pudo crear directorio de base de datos: %w", err)
	}

	db, err := sql.Open("sqlite", rutaDB)
	if err != nil {
		return nil, fmt.Errorf("error abriendo SQLite en %s: %w", rutaDB, err)
	}

	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("error conectando a SQLite: %w", err)
	}

	repo := &RepositorioBuzon{db: db}
	if err := repo.inicializarEsquema(); err != nil {
		return nil, err
	}
	return repo, nil
}

func (r *RepositorioBuzon) inicializarEsquema() error {
	query := `
	CREATE TABLE IF NOT EXISTS mensajes (
		id TEXT PRIMARY KEY,
		remitente TEXT NOT NULL,
		destinatario TEXT NOT NULL,
		asunto TEXT NOT NULL,
		cuerpo TEXT NOT NULL,
		fecha_envio DATETIME NOT NULL,
		leido INTEGER NOT NULL DEFAULT 0,
		eliminado_remitente INTEGER NOT NULL DEFAULT 0,
		eliminado_destinatario INTEGER NOT NULL DEFAULT 0
	);
	CREATE INDEX IF NOT EXISTS idx_mensajes_destinatario ON mensajes(destinatario);
	CREATE INDEX IF NOT EXISTS idx_mensajes_remitente ON mensajes(remitente);
	`
	_, err := r.db.Exec(query)
	if err != nil {
		return fmt.Errorf("error creando esquema de mensajes en SQLite: %w", err)
	}
	return nil
}

// GuardarMensaje almacena un nuevo correo en SQLite usando el remitente verificado del token (PS-09).
func (r *RepositorioBuzon) GuardarMensaje(msg *dominio.Mensaje) error {
	if err := msg.ValidarCampos(); err != nil {
		return err
	}
	if strings.TrimSpace(msg.Remitente) == "" {
		return errors.New("el remitente autenticado es obligatorio")
	}

	if msg.ID == "" {
		msg.ID = generarID()
	}
	if msg.FechaEnvio.IsZero() {
		msg.FechaEnvio = time.Now().UTC()
	}

	query := `
	INSERT INTO mensajes (id, remitente, destinatario, asunto, cuerpo, fecha_envio, leido)
	VALUES (?, ?, ?, ?, ?, ?, 0)
	`
	_, err := r.db.Exec(
		query,
		msg.ID,
		strings.ToLower(strings.TrimSpace(msg.Remitente)),
		strings.ToLower(strings.TrimSpace(msg.Destinatario)),
		msg.Asunto,
		msg.Cuerpo,
		msg.FechaEnvio.Format(time.RFC3339),
	)
	if err != nil {
		return fmt.Errorf("error guardando mensaje en SQLite: %w", err)
	}
	return nil
}

// ObtenerBandejaEntrada devuelve únicamente los mensajes recibidos por el propietario autenticado (RF-SW-02.2 / C-03).
func (r *RepositorioBuzon) ObtenerBandejaEntrada(propietario string) ([]dominio.Mensaje, error) {
	query := `
	SELECT id, remitente, destinatario, asunto, cuerpo, fecha_envio, leido
	FROM mensajes
	WHERE destinatario = ? AND eliminado_destinatario = 0
	ORDER BY fecha_envio DESC
	`
	return r.consultarLista(query, strings.ToLower(strings.TrimSpace(propietario)))
}

// ObtenerBandejaEnviados devuelve los mensajes enviados por el propietario autenticado (RF-SW-02.5).
func (r *RepositorioBuzon) ObtenerBandejaEnviados(propietario string) ([]dominio.Mensaje, error) {
	query := `
	SELECT id, remitente, destinatario, asunto, cuerpo, fecha_envio, leido
	FROM mensajes
	WHERE remitente = ? AND eliminado_remitente = 0
	ORDER BY fecha_envio DESC
	`
	return r.consultarLista(query, strings.ToLower(strings.TrimSpace(propietario)))
}

// ObtenerMensajePorID devuelve el mensaje solo si el usuario es remitente o destinatario (RF-SW-02.3 / C-03).
func (r *RepositorioBuzon) ObtenerMensajePorID(id, propietario string) (*dominio.Mensaje, error) {
	propietario = strings.ToLower(strings.TrimSpace(propietario))
	query := `
	SELECT id, remitente, destinatario, asunto, cuerpo, fecha_envio, leido,
	       eliminado_remitente, eliminado_destinatario
	FROM mensajes
	WHERE id = ?
	`
	var msg dominio.Mensaje
	var fechaStr string
	var leidoInt, elimRem, elimDest int

	err := r.db.QueryRow(query, id).Scan(
		&msg.ID, &msg.Remitente, &msg.Destinatario, &msg.Asunto, &msg.Cuerpo,
		&fechaStr, &leidoInt, &elimRem, &elimDest,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrMensajeNoEncontrado
	}
	if err != nil {
		return nil, fmt.Errorf("error consultando mensaje: %w", err)
	}

	esDestinatario := msg.Destinatario == propietario && elimDest == 0
	esRemitente := msg.Remitente == propietario && elimRem == 0

	if !esDestinatario && !esRemitente {
		return nil, ErrAccesoProhibido
	}

	msg.FechaEnvio, _ = time.Parse(time.RFC3339, fechaStr)
	msg.Leido = leidoInt == 1

	if esDestinatario && !msg.Leido {
		_, _ = r.db.Exec(`UPDATE mensajes SET leido = 1 WHERE id = ?`, id)
		msg.Leido = true
	}

	return &msg, nil
}

// EliminarCorreo marca el mensaje como eliminado para el usuario propietario (RF-SW-02.6).
func (r *RepositorioBuzon) EliminarCorreo(id, propietario string) error {
	propietario = strings.ToLower(strings.TrimSpace(propietario))
	var remitente, destinatario string
	var elimRem, elimDest int

	err := r.db.QueryRow(`
		SELECT remitente, destinatario, eliminado_remitente, eliminado_destinatario
		FROM mensajes WHERE id = ?
	`, id).Scan(&remitente, &destinatario, &elimRem, &elimDest)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrMensajeNoEncontrado
	}
	if err != nil {
		return fmt.Errorf("error buscando mensaje a eliminar: %w", err)
	}

	switch {
	case destinatario == propietario && elimDest == 0:
		_, err = r.db.Exec(`UPDATE mensajes SET eliminado_destinatario = 1 WHERE id = ?`, id)
	case remitente == propietario && elimRem == 0:
		_, err = r.db.Exec(`UPDATE mensajes SET eliminado_remitente = 1 WHERE id = ?`, id)
	default:
		return ErrAccesoProhibido
	}

	if err != nil {
		return fmt.Errorf("error eliminando mensaje: %w", err)
	}

	// Limpieza física si ambas partes lo eliminaron
	_, _ = r.db.Exec(`DELETE FROM mensajes WHERE id = ? AND eliminado_remitente = 1 AND eliminado_destinatario = 1`, id)
	return nil
}

func (r *RepositorioBuzon) consultarLista(query, usuario string) ([]dominio.Mensaje, error) {
	rows, err := r.db.Query(query, usuario)
	if err != nil {
		return nil, fmt.Errorf("error ejecutando consulta de mensajes: %w", err)
	}
	defer rows.Close()

	lista := make([]dominio.Mensaje, 0)
	for rows.Next() {
		var msg dominio.Mensaje
		var fechaStr string
		var leidoInt int
		if err := rows.Scan(&msg.ID, &msg.Remitente, &msg.Destinatario, &msg.Asunto, &msg.Cuerpo, &fechaStr, &leidoInt); err != nil {
			return nil, fmt.Errorf("error leyendo fila de mensaje: %w", err)
		}
		msg.FechaEnvio, _ = time.Parse(time.RFC3339, fechaStr)
		msg.Leido = leidoInt == 1
		lista = append(lista, msg)
	}
	return lista, rows.Err()
}

func (r *RepositorioBuzon) Cerrar() error {
	return r.db.Close()
}

func generarID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}