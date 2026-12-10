package gui

import (
	"embed"
	"errors"
	"html/template"
	"net/http"
	"strings"

	"github.com/Fran-KOU/Integrated-Project/app-go/internal/cliente"
	"github.com/Fran-KOU/Integrated-Project/app-go/internal/config"
	"github.com/Fran-KOU/Integrated-Project/app-go/internal/dominio"
	"github.com/Fran-KOU/Integrated-Project/app-go/internal/sesion"
)

//go:embed templates/app.html
var plantillasFS embed.FS

// InterfazWeb actúa únicamente como capa de presentación reutilizando los clientes existentes.
type InterfazWeb struct {
	sesion        *sesion.SesionUsuario
	clienteAuth   *cliente.ClienteAutenticacion
	clienteCorreo *cliente.ClienteCorreo
	cfg           *config.ConfiguracionServidor
	tmpl          *template.Template
}

type datosVista struct {
	Vista             string // login, bandeja, enviados, nuevo, leer, admin
	Autenticado       bool
	Usuario           string
	Rol               string
	MensajeExito      string
	MensajeError      string
	Mensajes          []dominio.Mensaje
	MensajeDetalle    *dominio.Mensaje
	OrigenDetalle     string
	CuentasBloqueadas []string
	BorradorPara      string
	BorradorAsunto    string
	BorradorCuerpo    string
	URLServidor       string
	URLAuth           string
}

func NuevaInterfazWeb(
	s *sesion.SesionUsuario,
	ca *cliente.ClienteAutenticacion,
	cc *cliente.ClienteCorreo,
	cfg *config.ConfiguracionServidor,
) (*InterfazWeb, error) {
	tmpl, err := template.ParseFS(plantillasFS, "templates/app.html")
	if err != nil {
		return nil, err
	}
	return &InterfazWeb{
		sesion:        s,
		clienteAuth:   ca,
		clienteCorreo: cc,
		cfg:           cfg,
		tmpl:          tmpl,
	}, nil
}

func (iw *InterfazWeb) Rutas() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", iw.handleInicio)
	mux.HandleFunc("POST /login", iw.handleLogin)
	mux.HandleFunc("POST /logout", iw.handleLogout)
	mux.HandleFunc("GET /bandeja", iw.handleBandeja)
	mux.HandleFunc("GET /enviados", iw.handleEnviados)
	mux.HandleFunc("GET /nuevo", iw.handleVistaNuevo)
	mux.HandleFunc("POST /enviar", iw.handleEnviar)
	mux.HandleFunc("GET /mensaje", iw.handleLeerMensaje)
	mux.HandleFunc("POST /mensaje/eliminar", iw.handleEliminarMensaje)
	mux.HandleFunc("GET /admin", iw.handleAdmin)
	mux.HandleFunc("POST /admin/desbloquear", iw.handleDesbloquear)
	return mux
}

func (iw *InterfazWeb) handleInicio(w http.ResponseWriter, r *http.Request) {
	if !iw.sesion.SesionVigente() {
		aviso := ""
		if r.URL.Query().Get("expirada") == "1" {
			aviso = "Su sesión de 30 minutos ha vencido. Por favor, inicie sesión nuevamente."
		}
		iw.renderizar(w, datosVista{
			Vista:        "login",
			MensajeError: aviso,
		})
		return
	}

	if strings.EqualFold(iw.sesion.ObtenerRol(), "administrador") {
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/bandeja", http.StatusSeeOther)
}

func (iw *InterfazWeb) handleLogin(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		iw.renderizar(w, datosVista{Vista: "login", MensajeError: "Dato inválido: no se pudo procesar el formulario."})
		return
	}

	correo := strings.TrimSpace(r.FormValue("correo"))
	contrasena := r.FormValue("contrasena")

	if !dominio.ValidarFormatoCorreo(correo) {
		iw.renderizar(w, datosVista{
			Vista:        "login",
			BorradorPara: correo,
			MensajeError: "Dato inválido: ingrese un correo electrónico válido (ejemplo: empleado1@empresa.ec).",
		})
		return
	}

	if err := iw.clienteAuth.IniciarSesion(correo, contrasena); err != nil {
		iw.renderizar(w, datosVista{
			Vista:        "login",
			BorradorPara: correo,
			MensajeError: formatearErrorAmigable(err),
		})
		return
	}

	if strings.EqualFold(iw.sesion.ObtenerRol(), "administrador") {
		http.Redirect(w, r, "/admin?ok=1", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/bandeja?ok=1", http.StatusSeeOther)
}

func (iw *InterfazWeb) handleLogout(w http.ResponseWriter, r *http.Request) {
	iw.sesion.CerrarSesion()
	iw.renderizar(w, datosVista{
		Vista:        "login",
		MensajeExito: "Sesión cerrada correctamente. El token fue eliminado de memoria.",
	})
}

func (iw *InterfazWeb) handleBandeja(w http.ResponseWriter, r *http.Request) {
	if !iw.verificarSesionActiva(w, r) {
		return
	}

	mensajes, err := iw.clienteCorreo.ConsultarBandeja()
	if err != nil {
		if iw.manejarSiExpiro(w, r, err) {
			return
		}
		iw.renderizar(w, datosVista{
			Vista:        "bandeja",
			MensajeError: formatearErrorAmigable(err),
		})
		return
	}

	exito := ""
	if r.URL.Query().Get("ok") == "1" {
		exito = "Sesión iniciada correctamente (vigencia de 30 minutos)."
	} else if r.URL.Query().Get("eliminado") == "1" {
		exito = "Operación exitosa: el mensaje fue eliminado de su bandeja."
	}

	iw.renderizar(w, datosVista{
		Vista:        "bandeja",
		Mensajes:     mensajes,
		MensajeExito: exito,
	})
}

func (iw *InterfazWeb) handleEnviados(w http.ResponseWriter, r *http.Request) {
	if !iw.verificarSesionActiva(w, r) {
		return
	}

	mensajes, err := iw.clienteCorreo.ConsultarEnviados()
	if err != nil {
		if iw.manejarSiExpiro(w, r, err) {
			return
		}
		iw.renderizar(w, datosVista{
			Vista:        "enviados",
			MensajeError: formatearErrorAmigable(err),
		})
		return
	}

	exito := ""
	if r.URL.Query().Get("enviado") == "1" {
		exito = "Operación exitosa: el correo fue enviado y almacenado en el servidor."
	}

	iw.renderizar(w, datosVista{
		Vista:        "enviados",
		Mensajes:     mensajes,
		MensajeExito: exito,
	})
}

func (iw *InterfazWeb) handleVistaNuevo(w http.ResponseWriter, r *http.Request) {
	if !iw.verificarSesionActiva(w, r) {
		return
	}
	iw.renderizar(w, datosVista{Vista: "nuevo"})
}

func (iw *InterfazWeb) handleEnviar(w http.ResponseWriter, r *http.Request) {
	if !iw.verificarSesionActiva(w, r) {
		return
	}

	_ = r.ParseForm()
	para := strings.TrimSpace(r.FormValue("para"))
	asunto := strings.TrimSpace(r.FormValue("asunto"))
	cuerpo := strings.TrimSpace(r.FormValue("cuerpo"))

	if err := iw.clienteCorreo.EnviarMensaje(para, asunto, cuerpo); err != nil {
		if iw.manejarSiExpiro(w, r, err) {
			return
		}
		iw.renderizar(w, datosVista{
			Vista:          "nuevo",
			BorradorPara:   para,
			BorradorAsunto: asunto,
			BorradorCuerpo: cuerpo,
			MensajeError:   formatearErrorAmigable(err),
		})
		return
	}

	http.Redirect(w, r, "/enviados?enviado=1", http.StatusSeeOther)
}

func (iw *InterfazWeb) handleLeerMensaje(w http.ResponseWriter, r *http.Request) {
	if !iw.verificarSesionActiva(w, r) {
		return
	}

	id := strings.TrimSpace(r.URL.Query().Get("id"))
	origen := strings.TrimSpace(r.URL.Query().Get("origen"))
	if origen != "enviados" {
		origen = "bandeja"
	}

	msg, err := iw.clienteCorreo.LeerMensaje(id)
	if err != nil {
		if iw.manejarSiExpiro(w, r, err) {
			return
		}
		iw.renderizar(w, datosVista{
			Vista:        origen,
			MensajeError: formatearErrorAmigable(err),
		})
		return
	}

	iw.renderizar(w, datosVista{
		Vista:          "leer",
		MensajeDetalle: msg,
		OrigenDetalle:  origen,
	})
}

func (iw *InterfazWeb) handleEliminarMensaje(w http.ResponseWriter, r *http.Request) {
	if !iw.verificarSesionActiva(w, r) {
		return
	}

	_ = r.ParseForm()
	id := strings.TrimSpace(r.FormValue("id"))

	if err := iw.clienteCorreo.EliminarMensaje(id); err != nil {
		if iw.manejarSiExpiro(w, r, err) {
			return
		}
		iw.renderizar(w, datosVista{
			Vista:        "bandeja",
			MensajeError: formatearErrorAmigable(err),
		})
		return
	}

	http.Redirect(w, r, "/bandeja?eliminado=1", http.StatusSeeOther)
}

func (iw *InterfazWeb) handleAdmin(w http.ResponseWriter, r *http.Request) {
	if !iw.verificarSesionActiva(w, r) {
		return
	}

	bloqueadas, err := iw.clienteAuth.ListarCuentasBloqueadas()
	if err != nil {
		if iw.manejarSiExpiro(w, r, err) {
			return
		}
		iw.renderizar(w, datosVista{
			Vista:        "admin",
			MensajeError: formatearErrorAmigable(err),
		})
		return
	}

	exito := ""
	if r.URL.Query().Get("ok") == "1" {
		exito = "Sesión de administrador iniciada correctamente."
	} else if cuenta := r.URL.Query().Get("desbloqueada"); cuenta != "" {
		exito = "Operación exitosa: la cuenta " + cuenta + " fue desbloqueada."
	}

	iw.renderizar(w, datosVista{
		Vista:             "admin",
		CuentasBloqueadas: bloqueadas,
		MensajeExito:      exito,
	})
}

func (iw *InterfazWeb) handleDesbloquear(w http.ResponseWriter, r *http.Request) {
	if !iw.verificarSesionActiva(w, r) {
		return
	}

	_ = r.ParseForm()
	cuenta := strings.TrimSpace(r.FormValue("cuenta"))

	if err := iw.clienteAuth.DesbloquearCuenta(cuenta); err != nil {
		if iw.manejarSiExpiro(w, r, err) {
			return
		}
		iw.renderizar(w, datosVista{
			Vista:        "admin",
			MensajeError: formatearErrorAmigable(err),
		})
		return
	}

	http.Redirect(w, r, "/admin?desbloqueada="+cuenta, http.StatusSeeOther)
}

func (iw *InterfazWeb) verificarSesionActiva(w http.ResponseWriter, r *http.Request) bool {
	if !iw.sesion.SesionVigente() {
		iw.sesion.CerrarSesion()
		http.Redirect(w, r, "/?expirada=1", http.StatusSeeOther)
		return false
	}
	return true
}

func (iw *InterfazWeb) manejarSiExpiro(w http.ResponseWriter, r *http.Request, err error) bool {
	if errors.Is(err, sesion.ErrSesionExpirada) || errors.Is(err, sesion.ErrSinSesionActiva) {
		iw.sesion.CerrarSesion()
		http.Redirect(w, r, "/?expirada=1", http.StatusSeeOther)
		return true
	}
	return false
}

func (iw *InterfazWeb) renderizar(w http.ResponseWriter, datos datosVista) {
	datos.Autenticado = iw.sesion.SesionVigente()
	datos.Usuario = iw.sesion.ObtenerUsuario()
	datos.Rol = iw.sesion.ObtenerRol()
	datos.URLServidor = iw.cfg.URLServidorCorreo
	datos.URLAuth = iw.cfg.URLServicioAuth

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = iw.tmpl.Execute(w, datos)
}

func formatearErrorAmigable(err error) string {
	msg := err.Error()
	lower := strings.ToLower(msg)

	switch {
	case strings.Contains(lower, "timeout") || strings.Contains(lower, "connection refused") || strings.Contains(lower, "no se pudo conectar") || strings.Contains(lower, "error de conexión"):
		return "Servidor sin respuesta: no se pudo contactar con el servicio remoto (verifique que FastAPI y el Servidor Go estén encendidos e intente nuevamente)."
	case strings.Contains(lower, "usuario o contraseña incorrectos"):
		return "Contraseña incorrecta: el correo o la contraseña ingresados no coinciden. Verifique sus credenciales e intente de nuevo."
	case strings.Contains(lower, "expirado") || strings.Contains(lower, "no hay una sesión"):
		return "Sesión vencida: su sesión expiró; vuelva a iniciar sesión."
	default:
		return "Dato inválido / Error en operación: " + msg
	}
}