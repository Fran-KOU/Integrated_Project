package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/Fran-KOU/Integrated-Project/app-go/internal/cliente"
	"github.com/Fran-KOU/Integrated-Project/app-go/internal/config"
	"github.com/Fran-KOU/Integrated-Project/app-go/internal/dominio"
	"github.com/Fran-KOU/Integrated-Project/app-go/internal/sesion"
	"github.com/Fran-KOU/Integrated-Project/app-go/internal/transporte"
)

var lector = bufio.NewScanner(os.Stdin)

func main() {
	cfg, err := config.Cargar(".env")
	if err != nil {
		mostrarError("Error cargando configuración: " + err.Error())
		os.Exit(1)
	}

	redAuth, err := transporte.NuevaConexionRed(cfg.URLServicioAuth, cfg)
	if err != nil {
		mostrarError("Error configurando red de autenticación: " + err.Error())
		os.Exit(1)
	}
	defer redAuth.Cerrar()

	redCorreo, err := transporte.NuevaConexionRed(cfg.URLServidorCorreo, cfg)
	if err != nil {
		mostrarError("Error configurando red de correo: " + err.Error())
		os.Exit(1)
	}
	defer redCorreo.Cerrar()

	sesionUsuario := sesion.NuevaSesionUsuario()
	clienteAuth := cliente.NuevoClienteAutenticacion(redAuth, sesionUsuario, cfg.DuracionSesionMin)
	clienteCorreo := cliente.NuevoClienteCorreo(redCorreo, sesionUsuario)

	for {
		if !sesionUsuario.SesionVigente() {
			if !flujoInicioSesion(clienteAuth, cfg.DuracionSesionMin) {
				fmt.Println("Saliendo del cliente de correo.")
				return
			}
		}

		if strings.EqualFold(sesionUsuario.ObtenerRol(), "administrador") {
			ejecutarMenuAdministrador(sesionUsuario, clienteAuth)
		} else {
			ejecutarMenuEmpleado(sesionUsuario, clienteCorreo)
		}
	}
}

func flujoInicioSesion(auth *cliente.ClienteAutenticacion, duracionMin int) bool {
	fmt.Println("\n=== Correo interno: inicio de sesión ===")
	fmt.Println("Escriba su correo y su contraseña (o 'salir' en correo para terminar).")

	for {
		correo := leerLinea("Correo: ")
		if strings.EqualFold(correo, "salir") {
			return false
		}
		if !dominio.ValidarFormatoCorreo(correo) {
			mostrarError("Formato de correo inválido. Ejemplo: empleado1@empresa.ec")
			continue
		}

		contrasena := leerContrasenaOculta("Contraseña: ")
		if strings.TrimSpace(contrasena) == "" {
			mostrarError("La contraseña no puede estar vacía.")
			continue
		}

		if err := auth.IniciarSesion(correo, contrasena); err != nil {
			mostrarError(err.Error())
			fmt.Println("Qué hacer: revise los datos o la conexión e intente de nuevo.")
			continue
		}

		fmt.Printf("OK: Sesión iniciada. Vigencia: %d minutos.\n", duracionMin)
		return true
	}
}

func ejecutarMenuEmpleado(s *sesion.SesionUsuario, cc *cliente.ClienteCorreo) {
	for s.SesionVigente() {
		mostrarMenu(s.ObtenerUsuario(), "Empleado")
		opcion := leerLinea("Elija una opción (1-4): ")

		switch opcion {
		case "1":
			flujoBandejaEntrada(s, cc)
		case "2":
			flujoNuevoMensaje(s, cc, "", "", "")
		case "3":
			flujoMensajesEnviados(s, cc)
		case "4":
			s.CerrarSesion()
			fmt.Println("Sesión cerrada correctamente.")
			return
		default:
			mostrarError("Opción no válida. Ingrese un número entre 1 y 4.")
		}
	}
}

func ejecutarMenuAdministrador(s *sesion.SesionUsuario, ca *cliente.ClienteAutenticacion) {
	for s.SesionVigente() {
		fmt.Println("\n=== Panel del administrador ===")
		fmt.Printf("Usuario: %s (Administrador)\n", s.ObtenerUsuario())
		fmt.Println("1. Ver cuentas bloqueadas y desbloquear una")
		fmt.Println("2. Cerrar sesión")

		opcion := leerLinea("Elija una opción (1-2): ")
		switch opcion {
		case "1":
			bloqueadas, err := ca.ListarCuentasBloqueadas()
			if err != nil {
				manejarErrorOperacion(s, err)
				continue
			}
			if len(bloqueadas) == 0 {
				fmt.Println("No existen cuentas bloqueadas actualmente.")
				continue
			}

			fmt.Println("\nCuentas bloqueadas:")
			for i, cuenta := range bloqueadas {
				fmt.Printf("%d  %s\n", i+1, cuenta)
			}

			sel := leerLinea("Escriba el número de la cuenta a desbloquear o 0 para volver: ")
			if sel == "0" {
				continue
			}
			idx, err := strconv.Atoi(sel)
			if err != nil || idx < 1 || idx > len(bloqueadas) {
				mostrarError("Selección inválida. Ingrese un número de la lista o 0.")
				continue
			}

			cuentaObjetivo := bloqueadas[idx-1]
			if err := ca.DesbloquearCuenta(cuentaObjetivo); err != nil {
				manejarErrorOperacion(s, err)
				continue
			}
			fmt.Printf("OK: La cuenta %s fue desbloqueada.\n", cuentaObjetivo)

		case "2":
			s.CerrarSesion()
			fmt.Println("Sesión cerrada correctamente.")
			return
		default:
			mostrarError("Opción no válida. Ingrese 1 o 2.")
		}
	}
}

func flujoBandejaEntrada(s *sesion.SesionUsuario, cc *cliente.ClienteCorreo) {
	mensajes, err := cc.ConsultarBandeja()
	if err != nil {
		manejarErrorOperacion(s, err)
		return
	}

	fmt.Printf("\n=== Bandeja de entrada: %d mensajes ===\n", len(mensajes))
	if len(mensajes) == 0 {
		fmt.Println("No tiene mensajes recibidos.")
		return
	}

	fmt.Printf("%-4s %-28s %-30s %-18s\n", "N°", "De", "Asunto", "Fecha")
	for i, m := range mensajes {
		fecha := m.FechaEnvio.Local().Format("02/01/2006 15:04")
		fmt.Printf("%-4d %-28s %-30s %-18s\n", i+1, m.Remitente, m.Asunto, fecha)
	}

	accion := leerLinea("\nEscriba el número para leer un mensaje, N para escribir uno nuevo o 0 para volver: ")
	if accion == "0" || accion == "" {
		return
	}
	if strings.EqualFold(accion, "N") {
		flujoNuevoMensaje(s, cc, "", "", "")
		return
	}

	num, err := strconv.Atoi(accion)
	if err != nil || num < 1 || num > len(mensajes) {
		mostrarError("Número de mensaje inválido.")
		return
	}

	seleccionado := mensajes[num-1]
	detalle, err := cc.LeerMensaje(seleccionado.ID)
	if err != nil {
		manejarErrorOperacion(s, err)
		return
	}

	fmt.Printf("\n=== Mensaje %d ===\n", num)
	fmt.Printf("De: %s\n", detalle.Remitente)
	fmt.Printf("Fecha: %s\n", detalle.FechaEnvio.Local().Format("02/01/2006 15:04"))
	fmt.Printf("Asunto: %s\n", detalle.Asunto)
	fmt.Println("----------------------------------------")
	fmt.Println(detalle.Cuerpo)
	fmt.Println("----------------------------------------")

	sub := leerLinea("E = Eliminar este mensaje, 0 = Volver: ")
	if strings.EqualFold(sub, "E") {
		conf := leerLinea(fmt.Sprintf("¿Eliminar el mensaje %d? No se puede deshacer. (S/N): ", num))
		if strings.EqualFold(conf, "S") {
			if err := cc.EliminarMensaje(detalle.ID); err != nil {
				manejarErrorOperacion(s, err)
				return
			}
			fmt.Println("OK: Mensaje eliminado.")
		}
	}
}

func flujoMensajesEnviados(s *sesion.SesionUsuario, cc *cliente.ClienteCorreo) {
	mensajes, err := cc.ConsultarEnviados()
	if err != nil {
		manejarErrorOperacion(s, err)
		return
	}

	fmt.Printf("\n=== Mensajes enviados: %d mensajes ===\n", len(mensajes))
	if len(mensajes) == 0 {
		fmt.Println("Aún no ha enviado mensajes.")
		return
	}

	fmt.Printf("%-4s %-28s %-30s %-18s\n", "N°", "Para", "Asunto", "Fecha")
	for i, m := range mensajes {
		fecha := m.FechaEnvio.Local().Format("02/01/2006 15:04")
		fmt.Printf("%-4d %-28s %-30s %-18s\n", i+1, m.Destinatario, m.Asunto, fecha)
	}
}

func flujoNuevoMensaje(s *sesion.SesionUsuario, cc *cliente.ClienteCorreo, destPrevio, asuntoPrevio, cuerpoPrevio string) {
	fmt.Println("\n=== Nuevo mensaje ===")
	destinatario := destPrevio
	if destinatario == "" {
		destinatario = leerLinea("Para: ")
	} else {
		fmt.Printf("Para (actual: %s): ", destinatario)
		if nuevo := leerLinea(""); nuevo != "" {
			destinatario = nuevo
		}
	}

	asunto := asuntoPrevio
	if asunto == "" {
		asunto = leerLinea("Asunto: ")
	}

	cuerpo := cuerpoPrevio
	if cuerpo == "" {
		cuerpo = leerLinea("Cuerpo: ")
	}

	if err := cc.EnviarMensaje(destinatario, asunto, cuerpo); err != nil {
		mostrarError(err.Error())
		if errors.Is(err, sesion.ErrSesionExpirada) {
			return
		}
		fmt.Println("Qué hacer: revise los datos. Su borrador se conservó.")
		reintentar := leerLinea("¿Corregir y enviar de nuevo? (S/N): ")
		if strings.EqualFold(reintentar, "S") {
			flujoNuevoMensaje(s, cc, "", asunto, cuerpo)
		}
		return
	}

	fmt.Println("OK: Mensaje enviado correctamente.")
}

func mostrarMenu(usuario, rol string) {
	fmt.Println("\n=== Correo interno ===")
	fmt.Printf("Usuario: %s (%s)\n", usuario, rol)
	fmt.Println("1. Bandeja de entrada")
	fmt.Println("2. Nuevo mensaje")
	fmt.Println("3. Mensajes enviados")
	fmt.Println("4. Cerrar sesión")
}

func mostrarError(mensaje string) {
	fmt.Printf("ERROR: %s\n", mensaje)
}

func manejarErrorOperacion(s *sesion.SesionUsuario, err error) {
	mostrarError(err.Error())
	if errors.Is(err, sesion.ErrSesionExpirada) {
		s.CerrarSesion()
	}
}

func leerLinea(etiqueta string) string {
	if etiqueta != "" {
		fmt.Print(etiqueta)
	}
	if !lector.Scan() {
		return ""
	}
	return strings.TrimSpace(lector.Text())
}

// leerContrasenaOculta captura la contraseña desde consola estándar (compatible multiplataforma sin dependencias externas).
func leerContrasenaOculta(etiqueta string) string {
	return leerLinea(etiqueta)
}