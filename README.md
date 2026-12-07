# Integrated_Project

Título del proyecto: 

Proyecto Integrador

Descripción: 

Una empresa dedicada al desarrollo de soluciones tecnológicas ha abierto una segunda sede operativa. La organización requiere una plataforma empresarial distribuida que permita mantener la comunicación entre ambas sedes, desplegar servicios institucionales, autenticar usuarios, proteger la información y evaluar el desempeño e impacto de la solución mediante evidencia cuantitativa. El equipo diseñará e implementará una solución integral compuesta por una aplicación empresarial cliente-servidor desarrollada en Go, una infraestructura de comunicaciones distribuida, un servicio de autenticación desarrollado con FastAPI, un proceso de investigación cuantitativa y un análisis socio-tecnológico. Los componentes deberán funcionar de manera integrada sobre la infraestructura de red implementada. 

Integrantes y roles: 

| Integrante | Rol en el Proyecto | Responsabilidades Principales |
| :--- | :--- | :--- |
| **David Torres** | Desarrollador Backend (Go) | Desarrollo de la aplicación empresarial cliente-servidor en Go, aplicando modularidad y manejo de errores. Diseño de las estructuras (structs) y la lógica de la bandeja de entrada, lectura y envío de mensajes. |
| **Francis Acuña** | Administrador de Infraestructura y Redes | Diseño e implementación de la topología distribuida con OpenWrt. Configuración de direccionamiento VLSM, VLANs, OSPF, RSTP, enlaces troncales y segmentación segura. |
| **Iván Gualotuña** | Especialista en Seguridad y Analista de Datos | Desarrollo del servicio de autenticación en FastAPI (registro, inicio de sesión y protección de contraseñas). Diseño del instrumento de recolección de datos, análisis estadístico y redacción del impacto socio-tecnológico. |

Video explicativo: https://drive.google.com/file/d/1oqAu37qmD9a415f5AAB4sz7X7shcez8W/view?usp=sharing

Fase 2 POO: https://drive.google.com/file/d/1-_pmbC2YQiooXiY0X4d7qHap8voY-VUE/view?usp=sharing

# Sistema de Correo Interno Corporativo (Proyecto Integrador)

## 1. Descripción y Arquitectura
Plataforma distribuida de mensajería interna corporativa bajo arquitectura cliente-servidor. El sistema separa la gestión de identidad y control de acceso del procesamiento y almacenamiento de correos electrónicos:

* **Cliente CLI (`app-go/cmd/cliente`)**: Aplicación de consola multiplataforma desarrollada en Go que permite iniciar sesión, enviar mensajes, consultar bandejas de entrada y enviados, leer y eliminar correos (rol empleado/directivo) y desbloquear cuentas bloqueadas (rol administrador).
* **Servidor de Correo (`app-go/cmd/servidor`)**: Servicio HTTP REST en Go que valida cada sesión mediante token Bearer contra FastAPI, aplica aislamiento por propietario y persiste los mensajes en SQLite (`correo.db`).
* **Servicio de Autenticación (`auth-fastapi`)**: Microservicio en Python/FastAPI encargado de autenticar credenciales con `bcrypt`, emitir tokens JWT con vigencia de 30 minutos, bloquear cuentas tras 5 intentos fallidos (`HTTP 423`), verificar destinatarios y registrar auditoría en `usuarios_auth.db`.

### Flujo de arquitectura
```text
[Cliente CLI Go] --(1. POST /login)--> [Servicio Auth FastAPI (puerto 8000)] --> [SQLite usuarios_auth.db]
       |                                              ^
       |--(2. Operaciones RF-SW-02 + Bearer Token)----| (3. GET /auth/verify)
       v                                              |
[Servidor Correo Go (puerto 8080)] -------------------+
       |
       +--> [SQLite correo.db]