# Sistema de Correo Interno Corporativo (Proyecto Integrador - Grupo 2)

## 1. Descripción y Arquitectura
Una empresa dedicada al desarrollo de soluciones tecnológicas ha abierto una segunda sede operativa y requiere una plataforma empresarial distribuida para mantener la comunicación interna entre ambas sedes, autenticar usuarios, proteger la información y evaluar el desempeño de la solución.

El sistema implementa una aplicación de mensajería interna bajo una arquitectura cliente-servidor distribuida compuesta por tres procesos independientes que se comunican mediante HTTP/JSON:

* **Servicio de Autenticación (`auth-fastapi`, puerto `8000`):** microservicio en Python con FastAPI y SQLite (`usuarios_auth.db`). Verifica contraseñas con `bcrypt` (factor de coste 12 y sal aleatoria), bloquea cuentas tras 5 intentos fallidos (`HTTP 423`), emite tokens JWT firmados con HMAC-SHA256 (vigencia de 30 minutos), valida destinatarios y registra auditoría de seguridad.
* **Servidor de Correo (`app-go/cmd/servidor`, puerto `8080`):** API REST en Go con persistencia en SQLite (`correo.db`). Valida cada petición contra FastAPI mediante token Bearer, garantiza aislamiento de buzones por propietario, aplica borrado lógico individual y restringe el acceso a buzones al rol administrador (`HTTP 403`).
* **Interfaz Gráfica Web (`app-go/cmd/gui`, puerto `8090`) y Cliente de Consola (`app-go/cmd/cliente`):** clientes en Go que reutilizan los paquetes internos de dominio, sesión, configuración y transporte (`app-go/internal/`). Permiten iniciar sesión, enviar mensajes, consultar bandejas de entrada y enviados, leer y eliminar correos (rol empleado/directivo) y desbloquear cuentas bloqueadas (rol administrador).

### Flujo de arquitectura
```text
[Cliente Go (GUI Web :8090 / CLI)] --(1. POST /login)--> [Servicio Auth FastAPI (:8000)] --> [SQLite usuarios_auth.db]
       |                                                                ^
       |--(2. Operaciones RF-SW-02 + Bearer Token)----------------------| (3. GET /auth/verify)
       v                                                                |
[Servidor Correo Go (:8080)] -------------------------------------------+
       |
       +--> [SQLite correo.db]
```

---

## 2. Integrantes y Roles

| Integrante | Rol en el Proyecto | Responsabilidades Principales |
| :--- | :--- | :--- |
| **David Torres** | Desarrollador Backend (Go) | Desarrollo de la aplicación cliente-servidor e interfaz en Go, modularidad, manejo de errores, estructuras de dominio y lógica de buzones. |
| **Francis Acuña** | Administrador de Infraestructura y Redes | Diseño e implementación de la topología distribuida con OpenWrt, direccionamiento VLSM, VLANs, OSPF, RSTP y segmentación de red. |
| **Iván Gualotuña** | Especialista en Seguridad y Analista de Datos | Desarrollo del servicio de autenticación en FastAPI, protección de contraseñas, recolección de datos y análisis estadístico. |

---

## 3. Requisitos Previos e Instalación

* **Go** 1.22 o superior.
* **Python** 3.10 o superior y `pip`.
* Conectividad de red entre el equipo cliente y el equipo servidor (red local o VPN como Hamachi) con los puertos **8000** y **8080** habilitados.

### 3.1. Clonar el repositorio
```bash
git clone https://github.com/Fran-KOU/Integrated-Project.git
cd Integrated-Project
```

### 3.2. Instalar dependencias del Servicio de Autenticación (FastAPI)
```bash
cd auth-fastapi
pip install fastapi uvicorn bcrypt pyjwt
```

### 3.3. Instalar dependencias y compilar la aplicación en Go
```bash
cd ../app-go
go mod tidy
go build ./...
```

### 3.4. Configurar variables de entorno (`app-go/.env`)
Crear un archivo `.env` dentro de la carpeta `app-go/` (este archivo se excluye de Git mediante `.gitignore`). Reemplazar `25.35.242.37` por la dirección IP real del equipo donde se ejecutan el servidor Go y FastAPI:

```env
SERVER_HOST=0.0.0.0
SERVER_PORT=8080
URL_SERVIDOR_CORREO=http://25.35.242.37:8080
URL_SERVICIO_AUTH=http://25.35.242.37:8000
DB_CORREO_PATH=./correo.db
TIMEOUT_SEGUNDOS=5
DURACION_SESION_MIN=30
GUI_PORT=8090
```

---

## 4. Cómo Ejecutar el Sistema

Ejecutar los servicios en el siguiente orden:

### Paso 1: Iniciar el Servicio de Autenticación (FastAPI)
En el equipo servidor, dentro de `auth-fastapi/`:
```bash
cd auth-fastapi
uvicorn main:app --host 0.0.0.0 --port 8000
```
Al arrancar por primera vez, el servicio crea automáticamente `./data/usuarios_auth.db` y carga los usuarios de prueba.

### Paso 2: Iniciar el Servidor de Correos (Go)
En otra terminal del equipo servidor, dentro de `app-go/`:
```bash
cd app-go
go run ./cmd/servidor
```
El servidor quedará escuchando en `http://0.0.0.0:8080` y validando sesiones contra la URL de FastAPI configurada en `.env`.

### Paso 3: Iniciar la Interfaz Gráfica (en el equipo cliente)
Verificar que `app-go/.env` apunte a la IP del equipo servidor y ejecutar:
```bash
cd app-go
go run ./cmd/gui
```
Luego abrir un navegador web en el mismo equipo cliente e ingresar a:
```text
http://127.0.0.1:8090
```
*(El puerto se puede cambiar mediante la variable `GUI_PORT` en el archivo `.env`.)*

### Paso 4 (Opcional): Ejecutar el Cliente de Consola (CLI - Fase 4)
```bash
cd app-go
go run ./cmd/cliente
```

---

## 5. Usuarios de Prueba

Al iniciar `auth-fastapi`, se registran automáticamente las siguientes cuentas de prueba:

| Rol | Correo | Contraseña | Permisos |
| :--- | :--- | :--- | :--- |
| Empleado 1 | `empleado1@empresa.ec` | `Empleado123!` | Enviar, bandeja de entrada, enviados, leer y eliminar correos |
| Empleado 2 | `empleado2@empresa.ec` | `Empleado123!` | Enviar, bandeja de entrada, enviados, leer y eliminar correos |
| Empleado 3 | `empleado3@empresa.ec` | `Empleado123!` | Enviar, bandeja de entrada, enviados, leer y eliminar correos |
| Directivo | `directivo1@empresa.ec` | `Directivo123!` | Enviar, bandeja de entrada, enviados, leer y eliminar correos |
| Administrador | `admin@empresa.ec` | `Admin1234!` | Ver usuarios bloqueados y desbloquear cuentas (sin acceso a buzones) |

---

## 6. Documentación del Proyecto

### Interfaz Gráfica
* **Informe de interfaz gráfica, accesibilidad, evaluación con usuarios y correcciones de Fase 4:** [Interfaz_POO_Grupo2.pdf](docs/Interfaz_POO_Grupo2.pdf)

### Fase 4
* **Informe técnico de arquitectura, implementación y pruebas:** [Fase4_POO_Grupo 2.pdf](docs/Fase4_POO_Grupo%202.pdf)

### Entregas Anteriores
* **Fase 2 POO:** [Ver documento en Google Drive](https://drive.google.com/file/d/1-_pmbC2YQiooXiY0X4d7qHap8voY-VUE/view?usp=sharing)
* **Video explicativo:** [Ver video en Google Drive](https://drive.google.com/file/d/1oqAu37qmD9a415f5AAB4sz7X7shcez8W/view?usp=sharing)

---

## 7. Créditos y Librerías Utilizadas

### Servicio de Autenticación (Python)
* **FastAPI:** framework web para la API de autenticación, verificación de tokens y auditoría.
* **Uvicorn:** servidor ASGI utilizado para ejecutar FastAPI.
* **bcrypt:** cifrado de contraseñas con sal aleatoria y factor de coste 12.
* **PyJWT:** generación y validación de tokens JWT (HMAC-SHA256).
* **SQLite (`sqlite3`):** motor de base de datos local para usuarios y registros de auditoría.

### Aplicación de Correo e Interfaz Gráfica (Go)
* **Biblioteca estándar de Go (`net/http`, `html/template`, `sync`, `regexp`, `bufio`):** servidor HTTP REST, servidor web local de la interfaz gráfica (`app-go/internal/gui`), renderizado de vistas HTML5/CSS3 sin dependencias externas de GUI, cliente de red con timeout estricto de 5 segundos y manejo seguro de concurrencia.
* **`modernc.org/sqlite`:** driver puro en Go para SQLite (sin dependencias C/CGO) utilizado en el servidor de correos.

### Uso de Inteligencia Artificial
* Se utilizaron herramientas de inteligencia artificial generativa (Gemini) como apoyo en la revisión de documentación técnica, depuración de errores de red y estructuración de pruebas. Todo el código y los documentos finales fueron revisados, probados y validados por los integrantes del grupo.